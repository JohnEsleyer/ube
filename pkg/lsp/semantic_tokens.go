package lsp

import (
	"unicode/utf16"

	"github.com/JohnEsleyer/ube/pkg/compiler"
)

var semanticTokenTypes = []string{
	"namespace",     // 0: packages (platform3d, math, color)
	"type",          // 1: primitive types (f32, i32, bool)
	"struct",        // 2: structs (Player, Vec3)
	"enum",          // 3: enums
	"interface",     // 4: traits
	"enumMember",    // 5: enum variants
	"function",      // 6: free & module functions (load_model, clamp_f32)
	"method",        // 7: receiver & trait methods
	"property",      // 8: struct fields & member fields (.x, vy)
	"parameter",     // 9: function/method parameters (v, lo, hi, rate)
	"variable",      // 10: local variables (x, pi, two_pi)
	"typeParameter", // 11: generic type params (T, A, B)
}

const (
	semTokNamespace = iota
	semTokType
	semTokStruct
	semTokEnum
	semTokInterface
	semTokEnumMember
	semTokFunction
	semTokMethod
	semTokProperty
	semTokParameter
	semTokVariable
	semTokTypeParameter
)

var semanticTokenModifiers = []string{
	"declaration",    // bit 0
	"readonly",       // bit 1
	"modification",   // bit 2
	"defaultLibrary", // bit 3
}

const (
	semModDeclaration = 1 << iota
	semModReadonly
	semModModification
	semModDefaultLibrary
)

type localSym struct {
	kind  int
	isMut bool
}

type blockKind int

const (
	blockCode blockKind = iota
	blockStruct
	blockEnum
	blockTrait
	blockMatch
)

type scopeFrame struct {
	kind blockKind
	vars map[string]localSym
}

type semProgramIndex struct {
	namespaces   map[string]bool
	structs      map[string]bool
	enums        map[string]bool
	traits       map[string]bool
	functions    map[string]bool
	methods      map[string]bool
	enumVariants map[string]bool
	fields       map[string]bool
}

func buildSemProgramIndex(uri, source string) *semProgramIndex {
	idx := &semProgramIndex{
		namespaces:   map[string]bool{},
		structs:      map[string]bool{},
		enums:        map[string]bool{},
		traits:       map[string]bool{},
		functions:    map[string]bool{},
		methods:      map[string]bool{},
		enumVariants: map[string]bool{},
		fields:       map[string]bool{},
	}
	prog, err := getProgram(uri, source)
	if err != nil || prog == nil {
		return idx
	}
	for alias := range prog.ModuleAliases {
		idx.namespaces[alias] = true
	}
	for _, decl := range prog.Decls {
		switch d := decl.(type) {
		case *compiler.ImportDecl:
			alias := d.Alias
			if alias == "" {
				alias = defaultAlias(d.Path)
			}
			idx.namespaces[alias] = true
		case *compiler.StructDecl:
			idx.structs[shortName(d.Name)] = true
			for _, f := range d.Fields {
				idx.fields[f.Name] = true
			}
		case *compiler.EnumDecl:
			idx.enums[shortName(d.Name)] = true
			for _, v := range d.Variants {
				idx.enumVariants[v.Name] = true
			}
		case *compiler.TraitDecl:
			idx.traits[shortName(d.Name)] = true
			for _, m := range d.Methods {
				idx.methods[m.Name] = true
			}
		case *compiler.FnDecl:
			if d.Receiver != nil {
				idx.methods[shortName(d.Name)] = true
			} else {
				idx.functions[shortName(d.Name)] = true
			}
		case *compiler.ExternFnDecl:
			idx.functions[shortName(d.Name)] = true
		}
	}
	return idx
}

func SemanticTokensFull(uri, source string) map[string]any {
	tokens, err := compiler.NewLexer(uri, source).Tokenize()
	if err != nil {
		return map[string]any{"data": []uint32{}}
	}
	idx := buildSemProgramIndex(uri, source)

	var (
		stack        = []scopeFrame{{kind: blockCode, vars: map[string]localSym{}}}
		pendingNext  = map[string]localSym{}
		pendingKind  = blockCode
		inFnHeader   = false
		inTypeParams = false
		parenDepth   = 0
		bracketDepth = 0
		data         []uint32
		prevLine     = 0
		prevCol      = 0
	)

	lookupLocal := func(name string) (localSym, bool) {
		for s := len(stack) - 1; s >= 0; s-- {
			if sym, ok := stack[s].vars[name]; ok {
				return sym, true
			}
		}
		return localSym{}, false
	}

	currentBlockKind := func() blockKind {
		return stack[len(stack)-1].kind
	}

	emit := func(tok compiler.Token, tokType, tokMod int) {
		line := tok.Loc.Line - 1
		col := tok.Loc.Col - 1
		if line < 0 || col < 0 {
			return
		}
		if line < prevLine || (line == prevLine && col < prevCol) {
			return
		}
		deltaLine := line - prevLine
		deltaStart := col
		if deltaLine == 0 {
			deltaStart = col - prevCol
		}
		length := len(utf16.Encode([]rune(tok.Val)))
		data = append(data,
			uint32(deltaLine),
			uint32(deltaStart),
			uint32(length),
			uint32(tokType),
			uint32(tokMod),
		)
		prevLine, prevCol = line, col
	}

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		var prev, prev2, next compiler.Token
		if i > 0 {
			prev = tokens[i-1]
		}
		if i > 1 {
			prev2 = tokens[i-2]
		}
		if i+1 < len(tokens) {
			next = tokens[i+1]
		}

		// Track structure and block boundaries
		switch tok.Type {
		case compiler.TokenFn:
			inFnHeader = true
			pendingNext = map[string]localSym{}
		case compiler.TokenStruct:
			pendingKind = blockStruct
		case compiler.TokenEnum:
			pendingKind = blockEnum
		case compiler.TokenTrait:
			pendingKind = blockTrait
		case compiler.TokenMatch:
			pendingKind = blockMatch
		case compiler.TokenLParen:
			parenDepth++
		case compiler.TokenRParen:
			if parenDepth > 0 {
				parenDepth--
			}
		case compiler.TokenLBracket:
			if inFnHeader && parenDepth == 0 {
				inTypeParams = true
			}
			bracketDepth++
		case compiler.TokenRBracket:
			if bracketDepth > 0 {
				bracketDepth--
			}
			if inTypeParams && bracketDepth == 0 {
				inTypeParams = false
			}
		case compiler.TokenLBrace:
			k := pendingKind
			pendingKind = blockCode
			inFnHeader = false
			stack = append(stack, scopeFrame{kind: k, vars: pendingNext})
			pendingNext = map[string]localSym{}
		case compiler.TokenRBrace:
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
		}

		if tok.Type != compiler.TokenIdent {
			continue
		}

		// Built-in primitives, containers, and core functions
		if isBuiltinPrimitive(tok.Val) {
			emit(tok, semTokType, semModDefaultLibrary)
			continue
		}
		if isBuiltinStruct(tok.Val) {
			emit(tok, semTokStruct, semModDefaultLibrary)
			continue
		}
		if isBuiltinFunc(tok.Val) && prev.Type != compiler.TokenDot {
			emit(tok, semTokFunction, semModDefaultLibrary)
			continue
		}

		// Qualified package::member
		if next.Type == compiler.TokenColonColon {
			emit(tok, semTokNamespace, 0)
			continue
		}
		if prev.Type == compiler.TokenColonColon {
			if idx.structs[tok.Val] {
				emit(tok, semTokStruct, 0)
			} else if idx.enums[tok.Val] {
				emit(tok, semTokEnum, 0)
			} else if idx.traits[tok.Val] {
				emit(tok, semTokInterface, 0)
			} else if next.Type == compiler.TokenLParen || next.Type == compiler.TokenLBracket || idx.functions[tok.Val] {
				emit(tok, semTokFunction, 0)
			} else if len(tok.Val) > 0 && tok.Val[0] >= 'A' && tok.Val[0] <= 'Z' {
				emit(tok, semTokStruct, 0)
			} else {
				emit(tok, semTokFunction, 0)
			}
			continue
		}

		// Member access after "."
		if prev.Type == compiler.TokenDot {
			if next.Type == compiler.TokenLParen || next.Type == compiler.TokenLBracket {
				emit(tok, semTokMethod, 0)
			} else if idx.enumVariants[tok.Val] || (len(tok.Val) > 0 && tok.Val[0] >= 'A' && tok.Val[0] <= 'Z') {
				emit(tok, semTokEnumMember, semModReadonly)
			} else {
				emit(tok, semTokProperty, 0)
			}
			continue
		}

		// Top-level declarations & alias
		switch prev.Type {
		case compiler.TokenStruct:
			emit(tok, semTokStruct, semModDeclaration)
			continue
		case compiler.TokenEnum:
			emit(tok, semTokEnum, semModDeclaration)
			continue
		case compiler.TokenTrait:
			emit(tok, semTokInterface, semModDeclaration)
			continue
		case compiler.TokenAs:
			emit(tok, semTokNamespace, semModDeclaration)
			continue
		}

		// Inside struct / enum / trait definitions
		if currentBlockKind() == blockStruct {
			if next.Type == compiler.TokenColon {
				emit(tok, semTokProperty, semModDeclaration)
				continue
			}
		} else if currentBlockKind() == blockEnum && parenDepth == 0 {
			emit(tok, semTokEnumMember, semModDeclaration)
			continue
		} else if currentBlockKind() == blockTrait && prev.Type == compiler.TokenFn {
			emit(tok, semTokMethod, semModDeclaration)
			continue
		}

		// Inside function signature header
		if inFnHeader {
			if inTypeParams {
				pendingNext[tok.Val] = localSym{kind: semTokTypeParameter}
				emit(tok, semTokTypeParameter, semModDeclaration)
				continue
			}
			if parenDepth == 0 && (prev.Type == compiler.TokenFn || prev.Type == compiler.TokenRParen) {
				if prev.Type == compiler.TokenRParen {
					emit(tok, semTokMethod, semModDeclaration)
				} else {
					emit(tok, semTokFunction, semModDeclaration)
				}
				continue
			}
			// Receiver `(mut r Type)` or param `(mut x: Type, view y: Type, z: Type)`
			if parenDepth > 0 && (next.Type == compiler.TokenColon || (prev.Type == compiler.TokenMut || prev.Type == compiler.TokenView || prev.Type == compiler.TokenLParen) && next.Type == compiler.TokenIdent) {
				isMut := prev.Type == compiler.TokenMut
				mod := semModDeclaration | semModReadonly
				if isMut {
					mod = semModDeclaration
				}
				pendingNext[tok.Val] = localSym{kind: semTokParameter, isMut: isMut}
				emit(tok, semTokParameter, mod)
				continue
			}
		}

		// Variable declarations: `let x`, `let mut x`, `for item in`, `if let v =`, `while let v =`
		if prev.Type == compiler.TokenLet || (prev.Type == compiler.TokenMut && prev2.Type == compiler.TokenLet) {
			isMut := prev.Type == compiler.TokenMut
			mod := semModDeclaration | semModReadonly
			if isMut {
				mod = semModDeclaration
			}
			stack[len(stack)-1].vars[tok.Val] = localSym{kind: semTokVariable, isMut: isMut}
			emit(tok, semTokVariable, mod)
			continue
		}
		if prev.Type == compiler.TokenFor {
			pendingNext[tok.Val] = localSym{kind: semTokVariable, isMut: false}
			emit(tok, semTokVariable, semModDeclaration|semModReadonly)
			continue
		}

		// Struct literal field key: `Player{ pos: ..., vy: ... }`
		if next.Type == compiler.TokenColon && (prev.Type == compiler.TokenLBrace || prev.Type == compiler.TokenComma) {
			emit(tok, semTokProperty, 0)
			continue
		}

		// Local parameter / variable in current lexical scope
		if sym, ok := lookupLocal(tok.Val); ok {
			mod := semModReadonly
			if sym.isMut {
				mod = 0
			}
			if sym.kind == semTokTypeParameter {
				mod = 0
			}
			emit(tok, sym.kind, mod)
			continue
		}

		// Known package-level symbols
		if idx.structs[tok.Val] {
			emit(tok, semTokStruct, 0)
		} else if idx.enums[tok.Val] {
			emit(tok, semTokEnum, 0)
		} else if idx.traits[tok.Val] {
			emit(tok, semTokInterface, 0)
		} else if idx.enumVariants[tok.Val] {
			emit(tok, semTokEnumMember, semModReadonly)
		} else if idx.namespaces[tok.Val] {
			emit(tok, semTokNamespace, 0)
		} else if next.Type == compiler.TokenLParen || next.Type == compiler.TokenLBracket {
			if idx.methods[tok.Val] && !idx.functions[tok.Val] {
				emit(tok, semTokMethod, 0)
			} else {
				emit(tok, semTokFunction, 0)
			}
		} else if len(tok.Val) > 0 && tok.Val[0] >= 'A' && tok.Val[0] <= 'Z' {
			emit(tok, semTokStruct, 0)
		} else {
			emit(tok, semTokVariable, 0)
		}
	}

	if data == nil {
		data = []uint32{}
	}
	return map[string]any{"data": data}
}

func isBuiltinPrimitive(s string) bool {
	switch s {
	case "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "f32", "f64", "bool", "string", "void":
		return true
	}
	return false
}

func isBuiltinStruct(s string) bool {
	switch s {
	case "Chan", "Pool", "UbeHandle", "StringBuilder":
		return true
	}
	return false
}

func isBuiltinFunc(s string) bool {
	switch s {
	case "println", "print", "format", "promote", "error", "time_now_ms", "time_now_ns", "sleep_ms", "yield", "exit_process":
		return true
	}
	return false
}
