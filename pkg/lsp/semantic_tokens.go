package lsp

import (
	"strings"
	"unicode/utf16"

	"github.com/JohnEsleyer/ube/pkg/compiler"
)

var semanticTokenTypes = []string{
	"namespace",     // 0: imported packages (platform3d, math, color)
	"type",          // 1: general types
	"struct",        // 2: struct declarations/usages
	"enum",          // 3: enum declarations/usages
	"interface",     // 4: trait declarations/usages
	"enumMember",    // 5: enum variants (Get, Move, Idle)
	"function",      // 6: free / package functions (load_model)
	"method",        // 7: receiver / trait methods (begin_frame, push)
	"property",      // 8: struct fields (is_running, width)
	"parameter",     // 9: function/method parameters
	"variable",      // 10: local variables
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

type semIndex struct {
	namespaces   map[string]bool
	structs      map[string]bool
	enums        map[string]bool
	traits       map[string]bool
	functions    map[string]bool
	methods      map[string]bool
	enumVariants map[string]bool
	fields       map[string]bool
	typeParams   map[string]bool
	mutVars      map[string]bool
	readonlyVars map[string]bool
	params       map[string]bool
}

func newSemIndex() *semIndex {
	return &semIndex{
		namespaces:   map[string]bool{},
		structs:      map[string]bool{},
		enums:        map[string]bool{},
		traits:       map[string]bool{},
		functions:    map[string]bool{},
		methods:      map[string]bool{},
		enumVariants: map[string]bool{},
		fields:       map[string]bool{},
		typeParams:   map[string]bool{},
		mutVars:      map[string]bool{},
		readonlyVars: map[string]bool{},
		params:       map[string]bool{},
	}
}

func SemanticTokensFull(uri, source string) map[string]any {
	tokens, err := compiler.NewLexer(uri, source).Tokenize()
	if err != nil {
		return map[string]any{"data": []uint32{}}
	}

	idx := newSemIndex()
	if prog, err := getProgram(uri, source); err == nil && prog != nil {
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
				for _, tp := range d.TypeParams {
					idx.typeParams[tp.Name] = true
				}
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
					idx.params[d.Receiver.Name] = true
					if d.Receiver.IsMut {
						idx.mutVars[d.Receiver.Name] = true
					} else {
						idx.readonlyVars[d.Receiver.Name] = true
					}
				} else {
					idx.functions[shortName(d.Name)] = true
				}
				for _, tp := range d.TypeParams {
					idx.typeParams[tp.Name] = true
				}
				for _, param := range d.Params {
					idx.params[param.Name] = true
					if param.IsMut {
						idx.mutVars[param.Name] = true
					} else {
						idx.readonlyVars[param.Name] = true
					}
				}
				if d.Body != nil {
					collectBlockBindings(d.Body, idx)
				}
			case *compiler.ExternFnDecl:
				idx.functions[shortName(d.Name)] = true
			}
		}
	}

	var data []uint32
	prevLine, prevCol := 0, 0

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok.Type != compiler.TokenIdent {
			continue
		}

		var prevTok, nextTok compiler.Token
		if i > 0 {
			prevTok = tokens[i-1]
		}
		if i+1 < len(tokens) {
			nextTok = tokens[i+1]
		}

		tokType, tokMod, ok := classifyIdent(tok.Val, prevTok, nextTok, idx)
		if !ok {
			continue
		}

		line := tok.Loc.Line - 1
		col := tok.Loc.Col - 1
		if line < 0 || col < 0 {
			continue
		}
		if line < prevLine || (line == prevLine && col < prevCol) {
			continue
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

	if data == nil {
		data = []uint32{}
	}
	return map[string]any{"data": data}
}

func classifyIdent(name string, prev, next compiler.Token, idx *semIndex) (int, int, bool) {
	// Built-in types & functions
	switch name {
	case "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "f32", "f64", "bool", "string", "void":
		return semTokType, semModDefaultLibrary, true
	case "Chan", "Pool", "UbeHandle", "StringBuilder":
		return semTokStruct, semModDefaultLibrary, true
	case "println", "print", "format", "time_now_ms", "time_now_ns", "sleep_ms", "yield", "exit_process":
		return semTokFunction, semModDefaultLibrary, true
	}

	// Package qualifier before "::" (e.g. platform3d::load_model)
	if next.Type == compiler.TokenColonColon {
		return semTokNamespace, 0, true
	}

	// Member after "::" (e.g. platform3d::load_model, math::Vec3, http::Method)
	if prev.Type == compiler.TokenColonColon {
		if idx.structs[name] {
			return semTokStruct, 0, true
		}
		if idx.enums[name] {
			return semTokEnum, 0, true
		}
		if idx.traits[name] {
			return semTokInterface, 0, true
		}
		if next.Type == compiler.TokenLParen || next.Type == compiler.TokenLBracket || idx.functions[name] {
			return semTokFunction, 0, true
		}
		if len(name) > 0 && name[0] >= 'A' && name[0] <= 'Z' {
			return semTokStruct, 0, true
		}
		return semTokFunction, 0, true
	}

	// Member after "." (e.g. game.begin_frame(), game.is_running, Method.Get)
	if prev.Type == compiler.TokenDot {
		if next.Type == compiler.TokenLParen || next.Type == compiler.TokenLBracket {
			return semTokMethod, 0, true
		}
		if idx.enumVariants[name] || (len(name) > 0 && name[0] >= 'A' && name[0] <= 'Z') {
			return semTokEnumMember, semModReadonly, true
		}
		return semTokProperty, 0, true
	}

	// Declarations
	switch prev.Type {
	case compiler.TokenStruct:
		return semTokStruct, semModDeclaration, true
	case compiler.TokenEnum:
		return semTokEnum, semModDeclaration, true
	case compiler.TokenTrait:
		return semTokInterface, semModDeclaration, true
	case compiler.TokenFn:
		return semTokFunction, semModDeclaration, true
	case compiler.TokenLet:
		return semTokVariable, semModDeclaration | semModReadonly, true
	case compiler.TokenMut:
		// Could be `let mut x` or `(mut x Type)`
		if next.Type == compiler.TokenIdent || next.Type == compiler.TokenColon {
			return semTokVariable, semModDeclaration | semModModification, true
		}
	case compiler.TokenAs:
		return semTokNamespace, semModDeclaration, true
	}

	// Struct literal field key (`width: 1280`) vs param (`width: i32`)
	if next.Type == compiler.TokenColon && idx.fields[name] && !idx.params[name] {
		return semTokProperty, 0, true
	}

	// Known symbol lookups
	if idx.typeParams[name] {
		return semTokTypeParameter, 0, true
	}
	if idx.structs[name] {
		return semTokStruct, 0, true
	}
	if idx.enums[name] {
		return semTokEnum, 0, true
	}
	if idx.traits[name] {
		return semTokInterface, 0, true
	}
	if idx.enumVariants[name] {
		return semTokEnumMember, semModReadonly, true
	}
	if idx.namespaces[name] {
		return semTokNamespace, 0, true
	}
	if next.Type == compiler.TokenLParen || next.Type == compiler.TokenLBracket {
		if idx.functions[name] {
			return semTokFunction, 0, true
		}
		if idx.methods[name] {
			return semTokMethod, 0, true
		}
		return semTokFunction, 0, true
	}
	if idx.params[name] {
		if idx.mutVars[name] {
			return semTokParameter, semModModification, true
		}
		return semTokParameter, semModReadonly, true
	}
	if idx.mutVars[name] {
		return semTokVariable, semModModification, true
	}
	if idx.readonlyVars[name] {
		return semTokVariable, semModReadonly, true
	}
	if strings.HasPrefix(name, "__") {
		return semTokVariable, 0, true
	}

	return semTokVariable, 0, true
}

func collectBlockBindings(b *compiler.BlockStmt, idx *semIndex) {
	if b == nil {
		return
	}
	for _, st := range b.Stmts {
		switch s := st.(type) {
		case *compiler.LetStmt:
			names := s.Names
			if s.Name != "" {
				names = append([]string{s.Name}, names...)
			}
			for _, n := range names {
				if s.Mut {
					idx.mutVars[n] = true
				} else {
					idx.readonlyVars[n] = true
				}
			}
		case *compiler.IfStmt:
			collectBlockBindings(s.Then, idx)
			if els, ok := s.Else.(*compiler.BlockStmt); ok {
				collectBlockBindings(els, idx)
			}
		case *compiler.IfLetStmt:
			idx.readonlyVars[s.VarName] = true
			collectBlockBindings(s.Then, idx)
			if els, ok := s.Else.(*compiler.BlockStmt); ok {
				collectBlockBindings(els, idx)
			}
		case *compiler.WhileStmt:
			collectBlockBindings(s.Body, idx)
		case *compiler.WhileLetStmt:
			idx.readonlyVars[s.VarName] = true
			collectBlockBindings(s.Body, idx)
		case *compiler.ForStmt:
			idx.readonlyVars[s.ItemName] = true
			collectBlockBindings(s.Body, idx)
		case *compiler.ArenaStmt:
			collectBlockBindings(s.Body, idx)
		case *compiler.MatchStmt:
			for _, arm := range s.Arms {
				for _, bName := range arm.Bindings {
					idx.readonlyVars[bName] = true
				}
				if blk, ok := arm.Body.(*compiler.BlockStmt); ok {
					collectBlockBindings(blk, idx)
				}
			}
		case *compiler.SelectStmt:
			for _, c := range s.Cases {
				idx.readonlyVars[c.VarName] = true
				collectBlockBindings(c.Body, idx)
			}
			collectBlockBindings(s.Default, idx)
		}
	}
}
