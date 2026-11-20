// File: pkg/compiler/parser.go
package compiler

import (
	"fmt"
	"strconv"
	"strings"
)

type parseError struct {
	loc SourceLocation
	msg string
}

type Parser struct {
	tokens []Token
	pos    int
	errors []parseError
}

func NewParser(tokens []Token) *Parser {
	return &Parser{tokens: tokens, pos: 0}
}

func (p *Parser) peek(offset int) Token {
	idx := p.pos + offset
	if idx >= len(p.tokens) {
		if len(p.tokens) > 0 {
			return p.tokens[len(p.tokens)-1]
		}
		return Token{Type: TokenEOF}
	}
	return p.tokens[idx]
}

func (p *Parser) check(t TokenType) bool {
	return p.peek(0).Type == t
}

func (p *Parser) advance() Token {
	tok := p.peek(0)
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *Parser) errorAt(loc SourceLocation, msg string) {
	panic(parseError{loc: loc, msg: msg})
}

func (p *Parser) expect(t TokenType, msg string) Token {
	if p.check(t) {
		return p.advance()
	}
	tok := p.peek(0)
	p.errorAt(tok.Loc, fmt.Sprintf("%s (expected '%s', got '%s')", msg, t, tok.Type))
	return Token{}
}

func (p *Parser) ParseProgram() (*Program, error) {
	loc := p.peek(0).Loc
	if !p.check(TokenPackage) {
		found := p.peek(0)
		foundText := found.Val
		if found.Type == TokenEOF {
			foundText = "end of file"
		} else if foundText == "" {
			foundText = string(found.Type)
		}
		return nil, fmt.Errorf("[%s] Syntax Error: expected 'package <name>' at beginning of file, found '%s'", loc, foundText)
	}

	pkgLoc := p.advance().Loc
	pkgName := p.expect(TokenIdent, "Expected package name after 'package'").Val
	pkgDecl := &PackageDecl{At: pkgLoc, Name: pkgName}

	decls := []Decl{pkgDecl}
	for !p.check(TokenEOF) {
		before := p.pos
		d, perr := p.parseDeclSafe()
		if perr != nil {
			p.errors = append(p.errors, *perr)
			p.synchronizeDecl()
		} else if d != nil {
			setDeclPackage(d, pkgName)
			decls = append(decls, d)
		}
		if p.pos == before && !p.check(TokenEOF) {
			p.advance()
		}
	}
	if len(p.errors) > 0 {
		msgs := make([]string, 0, len(p.errors))
		for _, pe := range p.errors {
			msgs = append(msgs, fmt.Sprintf("[%s] Syntax Error: %s", pe.loc, pe.msg))
		}
		return nil, fmt.Errorf("%s", strings.Join(msgs, "\n"))
	}
	return &Program{
		At:            loc,
		Package:       pkgName,
		Decls:         decls,
		ModuleAliases: map[string]string{},
		EntryModule:   pkgName,
	}, nil
}

func setDeclPackage(d Decl, pkg string) {
	switch decl := d.(type) {
	case *StructDecl:
		decl.Package = pkg
	case *EnumDecl:
		decl.Package = pkg
	case *TraitDecl:
		decl.Package = pkg
	case *FnDecl:
		decl.Package = pkg
	case *ExternFnDecl:
		decl.Package = pkg
	}
}

func (p *Parser) synchronizeDecl() {
	for !p.check(TokenEOF) {
		switch p.peek(0).Type {
		case TokenPackage, TokenPub, TokenExport, TokenFn, TokenStruct, TokenEnum, TokenExtern, TokenImport, TokenTrait:
			return
		}
		p.advance()
	}
}

func (p *Parser) parseDeclSafe() (d Decl, perr *parseError) {
	defer func() {
		if r := recover(); r != nil {
			if pe, ok := r.(parseError); ok {
				perr = &pe
				d = nil
			} else {
				panic(r)
			}
		}
	}()
	return p.parseDecl(), nil
}

func (p *Parser) parseDecl() Decl {
	if p.check(TokenExport) {
		p.advance()
		if p.check(TokenFn) {
			fn := p.parseFnDecl()
			fn.IsExport = true
			fn.IsPub = true
			return fn
		}
		p.errorAt(p.peek(0).Loc, "expected 'fn' after 'export'")
		return nil
	}

	isPub := false
	if p.check(TokenPub) {
		p.advance()
		isPub = true
	}

	tok := p.peek(0)
	switch tok.Type {
	case TokenPackage:
		p.errorAt(tok.Loc, "multiple package declarations or misplaced 'package' clause; 'package' must appear exactly once on the first line")
		return nil
	case TokenImport:
		if isPub {
			p.errorAt(tok.Loc, "'pub' cannot be applied to 'import'")
		}
		loc := p.advance().Loc
		path := p.expect(TokenString, "Expected import path").Val
		alias := ""
		if p.check(TokenAs) {
			p.advance()
			alias = p.expect(TokenIdent, "Expected identifier after 'as'").Val
		}
		return &ImportDecl{At: loc, Path: path, Alias: alias}
	case TokenStruct:
		d := p.parseStructDecl()
		d.IsPub = isPub
		return d
	case TokenEnum:
		d := p.parseEnumDecl()
		d.IsPub = isPub
		return d
	case TokenTrait:
		d := p.parseTraitDecl()
		d.IsPub = isPub
		return d
	case TokenExtern:
		d := p.parseExternDecl()
		d.IsPub = isPub
		return d
	case TokenFn:
		d := p.parseFnDecl()
		d.IsPub = isPub
		return d
	default:
		p.errorAt(tok.Loc, fmt.Sprintf("Unexpected top-level token '%s'", tok.Val))
		return nil
	}
}

func (p *Parser) parseTraitDecl() *TraitDecl {
	loc := p.expect(TokenTrait, "Expected 'trait'").Loc
	name := p.expect(TokenIdent, "Expected trait name").Val
	var supertraits []string
	if p.check(TokenColon) {
		p.advance()
		supertraits = append(supertraits, p.expect(TokenIdent, "Expected supertrait name").Val)
		for p.check(TokenPlus) {
			p.advance()
			supertraits = append(supertraits, p.expect(TokenIdent, "Expected supertrait name after '+'").Val)
		}
	}
	p.expect(TokenLBrace, "Expected '{' after trait name")

	var methods []TraitMethodDecl
	for !p.check(TokenRBrace) && !p.check(TokenEOF) {
		mLoc := p.expect(TokenFn, "Expected 'fn' in trait declaration").Loc
		mName := p.expect(TokenIdent, "Expected method name").Val
		p.expect(TokenLParen, "Expected '(' for method parameters")
		var params []FieldDecl
		for !p.check(TokenRParen) && !p.check(TokenEOF) {
			pMut, pView := p.parseParamModifiers("parameter")
			pName := p.expect(TokenIdent, "Expected parameter name").Val
			p.expect(TokenColon, "Expected ':'")
			pType := p.parseType()
			params = append(params, FieldDecl{Name: pName, Type: pType, IsMut: pMut, IsView: pView})
			if p.check(TokenComma) {
				p.advance()
			}
		}
		p.expect(TokenRParen, "Expected ')'")
		var retType UbeType = PrimitiveType{Name: "void"}
		if p.check(TokenArrow) {
			p.advance()
			retType = p.parseType()
		}
		methods = append(methods, TraitMethodDecl{
			At:      mLoc,
			Name:    mName,
			Params:  params,
			RetType: retType,
		})
		if p.check(TokenSemicolon) || p.check(TokenComma) {
			p.advance()
		}
	}
	p.expect(TokenRBrace, "Expected '}' closing trait")
	return &TraitDecl{At: loc, Name: name, Supertraits: supertraits, Methods: methods}
}

func (p *Parser) parseStructDecl() *StructDecl {
	loc := p.expect(TokenStruct, "Expected 'struct'").Loc
	name := p.expect(TokenIdent, "Expected struct name").Val
	var typeParams []TypeParam
	if p.check(TokenLBracket) {
		p.advance()
		for !p.check(TokenRBracket) && !p.check(TokenEOF) {
			tName := p.expect(TokenIdent, "Expected type parameter").Val
			constraint := ""
			if p.check(TokenColon) {
				p.advance()
				constraint = p.expect(TokenIdent, "Expected trait constraint").Val
				for p.check(TokenPlus) {
					p.advance()
					constraint += "+" + p.expect(TokenIdent, "Expected trait constraint after '+'").Val
				}
			}
			typeParams = append(typeParams, TypeParam{Name: tName, Constraint: constraint})
			if p.check(TokenComma) {
				p.advance()
			}
		}
		p.expect(TokenRBracket, "Expected ']' after type parameters")
	}

	p.expect(TokenLBrace, "Expected '{' after struct name")

	var fields []FieldDecl
	for !p.check(TokenRBrace) && !p.check(TokenEOF) {
		fPub := false
		fMut := false
		for p.check(TokenPub) || p.check(TokenMut) || p.check(TokenView) {
			if p.check(TokenPub) {
				p.advance()
				fPub = true
			} else if p.check(TokenMut) {
				p.advance()
				fMut = true
			} else if p.check(TokenView) {
				p.errorAt(p.peek(0).Loc, "'view' modifier is not allowed on struct fields")
			}
		}
		fName := p.expect(TokenIdent, "Expected field name").Val
		var fType UbeType
		anonymous := false
		if p.check(TokenColon) {
			p.advance()
			fType = p.parseType()
		} else {
			fType = CustomType{Name: fName}
			anonymous = true
		}
		tag := ""
		if p.check(TokenRawString) {
			tag = p.advance().Val
		}
		fields = append(fields, FieldDecl{Name: fName, Type: fType, IsMut: fMut, IsPub: fPub, Anonymous: anonymous, Tag: tag})
		if p.check(TokenComma) {
			p.advance()
		}
	}
	p.expect(TokenRBrace, "Expected '}' closing struct")
	return &StructDecl{At: loc, Name: name, TypeParams: typeParams, Fields: fields}
}

func (p *Parser) parseEnumDecl() *EnumDecl {
	loc := p.expect(TokenEnum, "Expected 'enum'").Loc
	name := p.expect(TokenIdent, "Expected enum name").Val
	p.expect(TokenLBrace, "Expected '{' after enum name")

	var variants []VariantDecl
	for !p.check(TokenRBrace) && !p.check(TokenEOF) {
		vName := p.expect(TokenIdent, "Expected variant name").Val
		var vTypes []UbeType
		if p.check(TokenLParen) {
			p.advance()
			for !p.check(TokenRParen) && !p.check(TokenEOF) {
				vTypes = append(vTypes, p.parseType())
				if p.check(TokenComma) {
					p.advance()
				}
			}
			p.expect(TokenRParen, "Expected ')' after variant parameters")
		}
		variants = append(variants, VariantDecl{Name: vName, Types: vTypes})
		if p.check(TokenComma) {
			p.advance()
		}
	}
	p.expect(TokenRBrace, "Expected '}' closing enum")
	return &EnumDecl{At: loc, Name: name, Variants: variants}
}

// parseParamModifiers consumes an optional parameter modifier. Parameters and
// receivers may be either `mut` or `view`, but never both.
func (p *Parser) parseParamModifiers(kind string) (isMut, isView bool) {
	if (p.check(TokenMut) && p.peek(1).Type == TokenView) || (p.check(TokenView) && p.peek(1).Type == TokenMut) {
		p.errorAt(p.peek(0).Loc, kind+" cannot be both 'mut' and 'view'")
	}
	if p.check(TokenMut) {
		p.advance()
		return true, false
	}
	if p.check(TokenView) {
		p.advance()
		return false, true
	}
	return false, false
}

func (p *Parser) parseExternDecl() *ExternFnDecl {
	loc := p.expect(TokenExtern, "Expected 'extern'").Loc
	module := ""
	if p.check(TokenString) {
		module = p.advance().Val
	}
	p.expect(TokenFn, "Expected 'fn' after extern")
	importName := ""
	if p.check(TokenString) {
		importName = p.advance().Val
	}
	name := p.expect(TokenIdent, "Expected extern function name").Val
	if importName == "" {
		importName = name
	}
	p.expect(TokenLParen, "Expected '(' for parameter list")

	var params []FieldDecl
	for !p.check(TokenRParen) && !p.check(TokenEOF) {
		pMut, pView := p.parseParamModifiers("parameter")
		pName := p.expect(TokenIdent, "Expected parameter name").Val
		p.expect(TokenColon, "Expected ':' after parameter name")
		pType := p.parseType()
		params = append(params, FieldDecl{Name: pName, Type: pType, IsMut: pMut, IsView: pView})
		if p.check(TokenComma) {
			p.advance()
		}
	}
	p.expect(TokenRParen, "Expected ')'")

	var retType UbeType = PrimitiveType{Name: "void"}
	if p.check(TokenArrow) {
		p.advance()
		retType = p.parseType()
	}
	return &ExternFnDecl{At: loc, Name: name, ImportName: importName, Module: module, Params: params, RetType: retType}
}

func (p *Parser) parseFnDecl() *FnDecl {
	loc := p.expect(TokenFn, "Expected 'fn'").Loc
	var receiver *FieldDecl
	if p.check(TokenLParen) {
		p.advance()
		isMutRecv, isViewRecv := p.parseParamModifiers("receiver")
		rName := p.expect(TokenIdent, "Expected receiver variable name").Val
		rType := p.parseType()
		p.expect(TokenRParen, "Expected ')' closing receiver")
		receiver = &FieldDecl{Name: rName, Type: rType, IsMut: isMutRecv, IsView: isViewRecv}
	}

	name := p.expect(TokenIdent, "Expected function name").Val
	var typeParams []TypeParam
	if p.check(TokenLBracket) {
		p.advance()
		for !p.check(TokenRBracket) && !p.check(TokenEOF) {
			tName := p.expect(TokenIdent, "Expected type parameter").Val
			constraint := ""
			if p.check(TokenColon) {
				p.advance()
				constraint = p.expect(TokenIdent, "Expected trait constraint").Val
				for p.check(TokenPlus) {
					p.advance()
					constraint += "+" + p.expect(TokenIdent, "Expected trait constraint after '+'").Val
				}
			}
			typeParams = append(typeParams, TypeParam{Name: tName, Constraint: constraint})
			if p.check(TokenComma) {
				p.advance()
			}
		}
		p.expect(TokenRBracket, "Expected ']' after type parameters")
	}

	p.expect(TokenLParen, "Expected '(' for arguments")

	var params []FieldDecl
	for !p.check(TokenRParen) && !p.check(TokenEOF) {
		pMut, pView := p.parseParamModifiers("parameter")
		pName := p.expect(TokenIdent, "Expected parameter name").Val
		p.expect(TokenColon, "Expected ':'")
		pType := p.parseType()
		params = append(params, FieldDecl{Name: pName, Type: pType, IsMut: pMut, IsView: pView})
		if p.check(TokenComma) {
			p.advance()
		}
	}
	p.expect(TokenRParen, "Expected ')'")

	var retType UbeType = PrimitiveType{Name: "void"}
	if p.check(TokenArrow) {
		p.advance()
		retType = p.parseType()
	}

	body := p.parseBlock()
	return &FnDecl{
		At:         loc,
		Name:       name,
		TypeParams: typeParams,
		Receiver:   receiver,
		Params:     params,
		RetType:    retType,
		Body:       body,
	}
}

func (p *Parser) parseType() UbeType {
	tok := p.peek(0)
	var t UbeType

	if tok.Type == TokenStar {
		p.advance()
		p.errorAt(tok.Loc, "raw pointers '*T' are forbidden: Ube is 100% sandboxed WebAssembly")
	} else if tok.Type == TokenLParen {
		p.advance()
		var elems []UbeType
		elems = append(elems, p.parseType())
		for p.check(TokenComma) {
			p.advance()
			if p.check(TokenRParen) {
				break
			}
			elems = append(elems, p.parseType())
		}
		p.expect(TokenRParen, "Expected ')' after tuple type")
		if len(elems) < 2 {
			p.errorAt(tok.Loc, "tuple types must contain at least two elements")
		}
		t = TupleType{Elems: elems}
	} else if tok.Type == TokenLBracket && p.peek(1).Type == TokenRBracket {
		p.advance()
		p.advance()
		elem := p.parseType()
		if rt, ok := elem.(ResultType); ok {
			return ResultType{Ok: SliceType{Elem: rt.Ok}, Err: rt.Err}
		}
		t = SliceType{Elem: elem}
	} else if tok.Type == TokenLBracket && p.peek(1).Type == TokenInt {
		p.advance()
		n, _ := strconv.Atoi(p.advance().Val)
		if n <= 0 {
			p.errorAt(tok.Loc, "array size must be greater than 0")
		}
		p.expect(TokenRBracket, "Expected ']' after array size")
		elem := p.parseType()
		if rt, ok := elem.(ResultType); ok {
			return ResultType{Ok: ArrayType{Elem: rt.Ok, Size: n}, Err: rt.Err}
		}
		t = ArrayType{Elem: elem, Size: n}
	} else if tok.Type == TokenIdent && tok.Val == "Chan" {
		p.advance()
		p.expect(TokenLBracket, "Expected '[' for Chan element type")
		elem := p.parseType()
		p.expect(TokenRBracket, "Expected ']' after Chan element type")
		t = ChanType{Elem: elem}
	} else if tok.Type == TokenIdent && tok.Val == "Pool" {
		p.advance()
		p.expect(TokenLBracket, "Expected '[' for Pool element type")
		elem := p.parseType()
		p.expect(TokenRBracket, "Expected ']' after Pool element type")
		t = PoolType{Elem: elem}
	} else if tok.Type == TokenIdent && tok.Val == "StringBuilder" {
		p.advance()
		t = StringBuilderType{}
	} else if tok.Type == TokenIdent {
		idName := p.advance().Val
		// Qualified type name: `module::Type`.
		for p.check(TokenColonColon) {
			p.advance()
			idName += "." + p.expect(TokenIdent, "Expected type name after '::'").Val
		}
		if p.check(TokenDot) && p.peek(1).Type == TokenIdent {
			p.errorAt(p.peek(0).Loc, fmt.Sprintf("cannot reference package type with '.'; use '%s::%s' instead", idName, p.peek(1).Val))
		}
		if p.check(TokenLBracket) {
			p.advance()
			var typeArgs []UbeType
			for !p.check(TokenRBracket) && !p.check(TokenEOF) {
				typeArgs = append(typeArgs, p.parseType())
				if p.check(TokenComma) {
					p.advance()
				}
			}
			p.expect(TokenRBracket, "Expected ']' after type arguments")
			t = GenericInstanceType{Base: idName, TypeArgs: typeArgs}
		} else {
			switch idName {
			case "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "f32", "f64", "bool", "void":
				t = PrimitiveType{Name: idName}
			case "string":
				t = StringType{}
			default:
				t = CustomType{Name: idName}
			}
		}
	} else {
		p.errorAt(tok.Loc, fmt.Sprintf("Invalid type annotation: '%s'", tok.Val))
	}

	if p.check(TokenQuestion) {
		p.advance()
		t = OptionalType{Inner: t}
	}

	if p.check(TokenBang) {
		p.advance()
		errT := p.parseType()
		t = ResultType{Ok: t, Err: errT}
	}

	return t
}
