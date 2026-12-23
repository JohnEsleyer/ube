package parser

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/lexer"
)

type Parser struct {
	tokens []lexer.Token
	pos    int
}

func Parse(file, src string) (*ast.Program, error) {
	lx := lexer.New(file, src)
	toks, err := lx.Tokenize()
	if err != nil {
		return nil, err
	}
	p := &Parser{tokens: toks}
	return p.parseProgram(file)
}

func (p *Parser) peek() lexer.Token {
	if p.pos >= len(p.tokens) {
		return lexer.Token{Kind: lexer.TokEOF}
	}
	return p.tokens[p.pos]
}

func (p *Parser) peekAt(offset int) lexer.Token {
	i := p.pos + offset
	if i >= len(p.tokens) || i < 0 {
		return lexer.Token{Kind: lexer.TokEOF}
	}
	return p.tokens[i]
}

func (p *Parser) advance() lexer.Token {
	tok := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *Parser) match(kind lexer.TokenKind) bool {
	if p.peek().Kind == kind {
		p.advance()
		return true
	}
	return false
}

func (p *Parser) expect(kind lexer.TokenKind, what string) (lexer.Token, error) {
	tok := p.peek()
	if tok.Kind != kind {
		return tok, fmt.Errorf("%s: expected %s, got %q", tok.Span, what, tok.Text)
	}
	return p.advance(), nil
}

func (p *Parser) expectIdentOrUnderscore(what string) (lexer.Token, error) {
	tok := p.peek()
	if tok.Kind != lexer.TokIdent && tok.Kind != lexer.TokUnderscore {
		return tok, fmt.Errorf("%s: expected %s, got %q", tok.Span, what, tok.Text)
	}
	return p.advance(), nil
}

func (p *Parser) parseProgram(file string) (*ast.Program, error) {
	prog := &ast.Program{
		Package: "main",
		Span:    ast.Span{File: file, Line: 1, Column: 1},
	}

	if p.match(lexer.TokPackage) {
		name, err := p.expect(lexer.TokIdent, "package name")
		if err != nil {
			return nil, err
		}
		prog.Package = name.Text
		p.match(lexer.TokSemi)
	}

	for p.peek().Kind == lexer.TokImport {
		imp, err := p.parseImport()
		if err != nil {
			return nil, err
		}
		prog.Imports = append(prog.Imports, imp)
	}

	for p.peek().Kind != lexer.TokEOF {
		decl, err := p.parseDecl()
		if err != nil {
			return nil, err
		}
		prog.Decls = append(prog.Decls, decl)
	}

	return prog, nil
}

func (p *Parser) parseImport() (*ast.ImportDecl, error) {
	tok := p.advance()
	pathTok, err := p.expect(lexer.TokString, "import path string")
	if err != nil {
		return nil, err
	}
	imp := &ast.ImportDecl{
		Path: pathTok.Text,
		Span: tok.Span,
	}
	if p.peek().Kind == lexer.TokIdent && p.peek().Text == "as" {
		p.advance()
		alias, err := p.expect(lexer.TokIdent, "import alias")
		if err != nil {
			return nil, err
		}
		imp.Alias = alias.Text
	}
	p.match(lexer.TokSemi)
	return imp, nil
}

func (p *Parser) parseDecl() (ast.Decl, error) {
	export := false
	externC := false
	sp := p.peek().Span

	if p.match(lexer.TokExport) {
		export = true
	}
	if p.match(lexer.TokExtern) {
		externC = true
		if p.peek().Kind == lexer.TokString {
			p.advance() // consume "C"
		}
	}

	switch p.peek().Kind {
	case lexer.TokStruct:
		return p.parseStructDecl(export, externC, sp)
	case lexer.TokEnum:
		return p.parseEnumDecl(export, sp)
	case lexer.TokTrait:
		return p.parseTraitDecl(export, sp)
	case lexer.TokFn:
		return p.parseFnDecl(export, externC, sp)
	case lexer.TokConst:
		return p.parseConstDecl(export, sp)
	default:
		tok := p.peek()
		return nil, fmt.Errorf("%s: unexpected token %q at top level", tok.Span, tok.Text)
	}
}

func (p *Parser) parseTypeParams() ([]string, error) {
	if !p.match(lexer.TokLBracket) {
		return nil, nil
	}
	var params []string
	for p.peek().Kind != lexer.TokRBracket && p.peek().Kind != lexer.TokEOF {
		id, err := p.expect(lexer.TokIdent, "type parameter name")
		if err != nil {
			return nil, err
		}
		params = append(params, id.Text)
		if !p.match(lexer.TokComma) {
			break
		}
	}
	if _, err := p.expect(lexer.TokRBracket, "']'"); err != nil {
		return nil, err
	}
	return params, nil
}

func (p *Parser) parseStructDecl(export, externC bool, sp ast.Span) (*ast.StructDecl, error) {
	p.advance() // struct
	name, err := p.expect(lexer.TokIdent, "struct name")
	if err != nil {
		return nil, err
	}
	tparams, err := p.parseTypeParams()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	sd := &ast.StructDecl{
		Export:     export,
		ExternC:    externC,
		Name:       name.Text,
		TypeParams: tparams,
		Span:       sp,
	}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		if p.match(lexer.TokForward) {
			fieldTok, err := p.expect(lexer.TokIdent, "forwarded field name")
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
				return nil, err
			}
			var methods []string
			for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
				m, err := p.expect(lexer.TokIdent, "forwarded method name")
				if err != nil {
					return nil, err
				}
				methods = append(methods, m.Text)
				if !p.match(lexer.TokComma) {
					break
				}
			}
			if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
				return nil, err
			}
			sd.Forwards = append(sd.Forwards, ast.ForwardDecl{
				Field:   fieldTok.Text,
				Methods: methods,
				Span:    fieldTok.Span,
			})
			p.match(lexer.TokComma)
			continue
		}

		fname, err := p.expect(lexer.TokIdent, "field name")
		if err != nil {
			return nil, err
		}
		if p.peek().Kind != lexer.TokColon {
			return nil, fmt.Errorf("%s: anonymous struct embedding is not supported in Ube Native; use a named field (e.g. %s: %s) and optional 'forward'", fname.Span, strings.ToLower(fname.Text), fname.Text)
		}
		p.advance() // :
		ft, err := p.parseType()
		if err != nil {
			return nil, err
		}
		sd.Fields = append(sd.Fields, ast.FieldDecl{
			Name: fname.Text,
			Type: ft,
			Span: fname.Span,
		})
		p.match(lexer.TokComma)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	return sd, nil
}

func (p *Parser) parseEnumDecl(export bool, sp ast.Span) (*ast.EnumDecl, error) {
	p.advance() // enum
	name, err := p.expect(lexer.TokIdent, "enum name")
	if err != nil {
		return nil, err
	}
	tparams, err := p.parseTypeParams()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	ed := &ast.EnumDecl{
		Export:     export,
		Name:       name.Text,
		TypeParams: tparams,
		Span:       sp,
	}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		vn, err := p.expect(lexer.TokIdent, "variant name")
		if err != nil {
			return nil, err
		}
		v := ast.EnumVariant{Name: vn.Text, Span: vn.Span}
		if p.match(lexer.TokLParen) {
			for p.peek().Kind != lexer.TokRParen && p.peek().Kind != lexer.TokEOF {
				ft, err := p.parseType()
				if err != nil {
					return nil, err
				}
				v.Fields = append(v.Fields, ft)
				if !p.match(lexer.TokComma) {
					break
				}
			}
			if _, err := p.expect(lexer.TokRParen, "')'"); err != nil {
				return nil, err
			}
		}
		ed.Variants = append(ed.Variants, v)
		p.match(lexer.TokComma)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	return ed, nil
}

func (p *Parser) parseTraitDecl(export bool, sp ast.Span) (*ast.TraitDecl, error) {
	p.advance() // trait
	name, err := p.expect(lexer.TokIdent, "trait name")
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	td := &ast.TraitDecl{
		Export: export,
		Name:   name.Text,
		Span:   sp,
	}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		msp := p.peek().Span
		m, err := p.parseFnDecl(false, false, msp)
		if err != nil {
			return nil, err
		}
		td.Methods = append(td.Methods, m)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	return td, nil
}

func (p *Parser) parseConstDecl(export bool, sp ast.Span) (*ast.ConstDecl, error) {
	p.advance() // const
	name, err := p.expect(lexer.TokIdent, "const name")
	if err != nil {
		return nil, err
	}
	var typ ast.TypeExpr
	if p.match(lexer.TokColon) {
		t, err := p.parseType()
		if err != nil {
			return nil, err
		}
		typ = t
	}
	if _, err := p.expect(lexer.TokEq, "'='"); err != nil {
		return nil, err
	}
	val, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	p.match(lexer.TokSemi)
	return &ast.ConstDecl{
		Export: export,
		Name:   name.Text,
		Type:   typ,
		Value:  val,
		Span:   sp,
	}, nil
}

func (p *Parser) parseFnDecl(export, externC bool, sp ast.Span) (*ast.FnDecl, error) {
	p.advance() // fn
	fd := &ast.FnDecl{
		Export:  export,
		ExternC: externC,
		Span:    sp,
	}

	// Optional receiver: fn (view s Struct) name(...)
	if p.match(lexer.TokLParen) {
		rsp := p.peek().Span
		loan := ast.LoanNone
		if p.match(lexer.TokView) {
			loan = ast.LoanView
		} else if p.match(lexer.TokMut) {
			loan = ast.LoanMut
		}
		rname, err := p.expect(lexer.TokIdent, "receiver name")
		if err != nil {
			return nil, err
		}
		rtype, err := p.expect(lexer.TokIdent, "receiver type")
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokRParen, "')'"); err != nil {
			return nil, err
		}
		fd.Receiver = &ast.Receiver{
			Name:     rname.Text,
			TypeName: rtype.Text,
			Loan:     loan,
			Span:     rsp,
		}
	}

	name, err := p.expect(lexer.TokIdent, "function name")
	if err != nil {
		return nil, err
	}
	fd.Name = name.Text

	tparams, err := p.parseTypeParams()
	if err != nil {
		return nil, err
	}
	fd.TypeParams = tparams

	if _, err := p.expect(lexer.TokLParen, "'('"); err != nil {
		return nil, err
	}
	for p.peek().Kind != lexer.TokRParen && p.peek().Kind != lexer.TokEOF {
		psp := p.peek().Span
		loan := ast.LoanNone
		if p.match(lexer.TokView) {
			loan = ast.LoanView
		} else if p.match(lexer.TokMut) {
			loan = ast.LoanMut
		}
		pname, err := p.expectIdentOrUnderscore("parameter name or '_'")
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokColon, "':'"); err != nil {
			return nil, err
		}
		pt, err := p.parseType()
		if err != nil {
			return nil, err
		}
		fd.Params = append(fd.Params, ast.Param{
			Name: pname.Text,
			Type: pt,
			Loan: loan,
			Span: psp,
		})
		if !p.match(lexer.TokComma) {
			break
		}
	}
	if _, err := p.expect(lexer.TokRParen, "')'"); err != nil {
		return nil, err
	}

	if p.match(lexer.TokArrow) {
		rt, err := p.parseType()
		if err != nil {
			return nil, err
		}
		fd.ReturnType = rt
	}

	if p.peek().Kind == lexer.TokLBrace {
		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		fd.Body = body
	} else {
		p.match(lexer.TokSemi)
	}
	return fd, nil
}

func (p *Parser) parseType() (ast.TypeExpr, error) {
	t, err := p.parseBaseType()
	if err != nil {
		return nil, err
	}
	for {
		if p.match(lexer.TokQuestion) {
			t = &ast.OptionalType{Inner: t, Span: t.GetSpan()}
		} else if p.match(lexer.TokBang) {
			errType, err := p.parseBaseType()
			if err != nil {
				return nil, err
			}
			t = &ast.ResultType{Ok: t, Err: errType, Span: t.GetSpan()}
		} else {
			break
		}
	}
	return t, nil
}

func (p *Parser) parseBaseType() (ast.TypeExpr, error) {
	sp := p.peek().Span
	if p.match(lexer.TokView) {
		inner, err := p.parseBaseType()
		if err != nil {
			return nil, err
		}
		return &ast.LoanType{Kind: ast.LoanView, Inner: inner, Span: sp}, nil
	}
	if p.match(lexer.TokMut) {
		inner, err := p.parseBaseType()
		if err != nil {
			return nil, err
		}
		return &ast.LoanType{Kind: ast.LoanMut, Inner: inner, Span: sp}, nil
	}
	if p.match(lexer.TokLBracket) {
		if _, err := p.expect(lexer.TokRBracket, "']'"); err != nil {
			return nil, err
		}
		elem, err := p.parseType()
		if err != nil {
			return nil, err
		}
		return &ast.SliceType{Elem: elem, Span: sp}, nil
	}
	id, err := p.expect(lexer.TokIdent, "type name")
	if err != nil {
		return nil, err
	}
	nt := &ast.NamedType{Name: id.Text, Span: sp}
	if p.match(lexer.TokColonColon) {
		sub, err := p.expect(lexer.TokIdent, "qualified type name")
		if err != nil {
			return nil, err
		}
		nt.Namespace = id.Text
		nt.Name = sub.Text
	}
	if p.match(lexer.TokLBracket) {
		for p.peek().Kind != lexer.TokRBracket && p.peek().Kind != lexer.TokEOF {
			arg, err := p.parseType()
			if err != nil {
				return nil, err
			}
			nt.TypeArgs = append(nt.TypeArgs, arg)
			if !p.match(lexer.TokComma) {
				break
			}
		}
		if _, err := p.expect(lexer.TokRBracket, "']'"); err != nil {
			return nil, err
		}
	}
	return nt, nil
}

func (p *Parser) parseBlock() (*ast.BlockStmt, error) {
	open, err := p.expect(lexer.TokLBrace, "'{'")
	if err != nil {
		return nil, err
	}
	blk := &ast.BlockStmt{Span: open.Span}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		st, err := p.parseStmt()
		if err != nil {
			return nil, err
		}
		blk.Stmts = append(blk.Stmts, st)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	return blk, nil
}

func (p *Parser) parseStmt() (ast.Stmt, error) {
	sp := p.peek().Span
	switch p.peek().Kind {
	case lexer.TokLet:
		return p.parseLetStmt()
	case lexer.TokReturn:
		p.advance()
		var val ast.Expr
		if p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokSemi && p.peek().Kind != lexer.TokEOF {
			v, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			val = v
		}
		p.match(lexer.TokSemi)
		return &ast.ReturnStmt{Value: val, Span: sp}, nil
	case lexer.TokDefer:
		p.advance()
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		p.match(lexer.TokSemi)
		return &ast.DeferStmt{Expr: e, Span: sp}, nil
	case lexer.TokIf:
		return p.parseIfStmt()
	case lexer.TokWhile:
		return p.parseWhileStmt()
	case lexer.TokFor:
		return p.parseForStmt()
	case lexer.TokMatch:
		return p.parseMatchStmt()
	case lexer.TokBreak:
		p.advance()
		p.match(lexer.TokSemi)
		return &ast.BreakStmt{Span: sp}, nil
	case lexer.TokContinue:
		p.advance()
		p.match(lexer.TokSemi)
		return &ast.ContinueStmt{Span: sp}, nil
	}

	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	switch p.peek().Kind {
	case lexer.TokEq, lexer.TokPlusEq, lexer.TokMinusEq, lexer.TokStarEq, lexer.TokSlashEq:
		op := p.advance().Text
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		p.match(lexer.TokSemi)
		return &ast.AssignStmt{Target: expr, Op: op, Value: val, Span: sp}, nil
	}
	p.match(lexer.TokSemi)
	return &ast.ExprStmt{Expr: expr, Span: sp}, nil
}

func (p *Parser) parseLetStmt() (*ast.LetStmt, error) {
	tok := p.advance() // let
	mutable := p.match(lexer.TokMut)
	name, err := p.expectIdentOrUnderscore("variable name or '_'")
	if err != nil {
		return nil, err
	}
	var typ ast.TypeExpr
	if p.match(lexer.TokColon) {
		t, err := p.parseType()
		if err != nil {
			return nil, err
		}
		typ = t
	}
	if _, err := p.expect(lexer.TokEq, "'='"); err != nil {
		return nil, err
	}
	val, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	p.match(lexer.TokSemi)
	return &ast.LetStmt{
		Mutable: mutable,
		Name:    name.Text,
		Type:    typ,
		Value:   val,
		Span:    tok.Span,
	}, nil
}

func (p *Parser) parseIfStmt() (*ast.IfStmt, error) {
	tok := p.advance() // if
	cond, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	thenBlk, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	var elseStmt ast.Stmt
	if p.match(lexer.TokElse) {
		if p.peek().Kind == lexer.TokIf {
			elseStmt, err = p.parseIfStmt()
		} else {
			elseStmt, err = p.parseBlock()
		}
		if err != nil {
			return nil, err
		}
	}
	return &ast.IfStmt{Cond: cond, Then: thenBlk, Else: elseStmt, Span: tok.Span}, nil
}

func (p *Parser) parseWhileStmt() (ast.Stmt, error) {
	tok := p.advance() // while
	if p.match(lexer.TokLet) {
		name, err := p.expectIdentOrUnderscore("binding name or '_'")
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokEq, "'='"); err != nil {
			return nil, err
		}
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock()
		if err != nil {
			return nil, err
		}
		return &ast.WhileLetStmt{Name: name.Text, Value: val, Body: body, Span: tok.Span}, nil
	}
	cond, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ast.WhileStmt{Cond: cond, Body: body, Span: tok.Span}, nil
}

func (p *Parser) parseForStmt() (*ast.ForInStmt, error) {
	tok := p.advance() // for
	name, err := p.expectIdentOrUnderscore("loop variable or '_'")
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokIn, "'in'"); err != nil {
		return nil, err
	}
	iter, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	return &ast.ForInStmt{Name: name.Text, Iter: iter, Body: body, Span: tok.Span}, nil
}

func (p *Parser) parseMatchStmt() (*ast.MatchStmt, error) {
	tok := p.advance() // match
	subj, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	ms := &ast.MatchStmt{Subject: subj, Span: tok.Span}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		pat, err := p.parsePattern()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokFatArrow, "'=>'"); err != nil {
			return nil, err
		}
		var body *ast.BlockStmt
		if p.peek().Kind == lexer.TokLBrace {
			body, err = p.parseBlock()
			if err != nil {
				return nil, err
			}
		} else {
			st, err := p.parseStmt()
			if err != nil {
				return nil, err
			}
			body = &ast.BlockStmt{Stmts: []ast.Stmt{st}, Span: st.GetSpan()}
		}
		ms.Arms = append(ms.Arms, ast.MatchArm{Pattern: pat, Body: body, Span: pat.Span})
		p.match(lexer.TokComma)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	return ms, nil
}

func (p *Parser) parsePattern() (ast.Pattern, error) {
	tok := p.peek()
	if p.match(lexer.TokUnderscore) {
		return ast.Pattern{IsWildcard: true, Span: tok.Span}, nil
	}
	if p.match(lexer.TokNone) {
		return ast.Pattern{IsNone: true, Span: tok.Span}, nil
	}
	if tok.Kind == lexer.TokIdent {
		id := p.advance()
		pat := ast.Pattern{Variant: id.Text, Span: id.Span}
		if p.match(lexer.TokColonColon) {
			seg, err := p.expect(lexer.TokIdent, "variant or enum name")
			if err != nil {
				return pat, err
			}
			if p.match(lexer.TokColonColon) {
				vn, err := p.expect(lexer.TokIdent, "variant name")
				if err != nil {
					return pat, err
				}
				pat.EnumName = id.Text + "::" + seg.Text
				pat.Variant = vn.Text
			} else {
				pat.EnumName = id.Text
				pat.Variant = seg.Text
			}
		}
		if p.match(lexer.TokLParen) {
			for p.peek().Kind != lexer.TokRParen && p.peek().Kind != lexer.TokEOF {
				b, err := p.expectIdentOrUnderscore("binding name or '_'")
				if err != nil {
					return pat, err
				}
				pat.Bindings = append(pat.Bindings, b.Text)
				if !p.match(lexer.TokComma) {
					break
				}
			}
			if _, err := p.expect(lexer.TokRParen, "')'"); err != nil {
				return pat, err
			}
		}
		return pat, nil
	}
	lit, err := p.parsePrimary()
	if err != nil {
		return ast.Pattern{}, err
	}
	return ast.Pattern{Literal: lit, Span: tok.Span}, nil
}

// ---- Expressions ----

func (p *Parser) parseExpr() (ast.Expr, error) {
	return p.parseOrElse()
}

func (p *Parser) parseOrElse() (ast.Expr, error) {
	left, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	for p.match(lexer.TokOrElse) {
		fb, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		left = &ast.OrElseExpr{Expr: left, Fallback: fb, Span: left.GetSpan()}
	}
	return left, nil
}

func (p *Parser) parseOr() (ast.Expr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.match(lexer.TokOrOr) {
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: "||", Left: left, Right: right, Span: left.GetSpan()}
	}
	return left, nil
}

func (p *Parser) parseAnd() (ast.Expr, error) {
	left, err := p.parseEq()
	if err != nil {
		return nil, err
	}
	for p.match(lexer.TokAndAnd) {
		right, err := p.parseEq()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: "&&", Left: left, Right: right, Span: left.GetSpan()}
	}
	return left, nil
}

func (p *Parser) parseEq() (ast.Expr, error) {
	left, err := p.parseCmp()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokEqEq || p.peek().Kind == lexer.TokNotEq {
		op := p.advance().Text
		right, err := p.parseCmp()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right, Span: left.GetSpan()}
	}
	return left, nil
}

func (p *Parser) parseCmp() (ast.Expr, error) {
	left, err := p.parseAdd()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokLt || p.peek().Kind == lexer.TokLtEq ||
		p.peek().Kind == lexer.TokGt || p.peek().Kind == lexer.TokGtEq {
		op := p.advance().Text
		right, err := p.parseAdd()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right, Span: left.GetSpan()}
	}
	return left, nil
}

func (p *Parser) parseAdd() (ast.Expr, error) {
	left, err := p.parseMul()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokPlus || p.peek().Kind == lexer.TokMinus {
		op := p.advance().Text
		right, err := p.parseMul()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right, Span: left.GetSpan()}
	}
	return left, nil
}

func (p *Parser) parseMul() (ast.Expr, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokStar || p.peek().Kind == lexer.TokSlash || p.peek().Kind == lexer.TokPercent {
		op := p.advance().Text
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right, Span: left.GetSpan()}
	}
	return left, nil
}

func (p *Parser) parseUnary() (ast.Expr, error) {
	sp := p.peek().Span
	if p.match(lexer.TokMove) {
		e, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &ast.MoveExpr{Expr: e, Span: sp}, nil
	}
	if p.match(lexer.TokView) {
		e, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &ast.LoanExpr{Kind: ast.LoanView, Expr: e, Span: sp}, nil
	}
	if p.match(lexer.TokMut) {
		e, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &ast.LoanExpr{Kind: ast.LoanMut, Expr: e, Span: sp}, nil
	}
	if p.peek().Kind == lexer.TokMinus || p.peek().Kind == lexer.TokBang {
		op := p.advance().Text
		e, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &ast.UnaryExpr{Op: op, Expr: e, Span: sp}, nil
	}
	return p.parsePostfix()
}

func (p *Parser) parsePostfix() (ast.Expr, error) {
	expr, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		switch p.peek().Kind {
		case lexer.TokLParen:
			p.advance()
			var args []ast.Expr
			for p.peek().Kind != lexer.TokRParen && p.peek().Kind != lexer.TokEOF {
				a, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				args = append(args, a)
				if !p.match(lexer.TokComma) {
					break
				}
			}
			if _, err := p.expect(lexer.TokRParen, "')'"); err != nil {
				return nil, err
			}
			expr = &ast.CallExpr{Callee: expr, Args: args, Span: expr.GetSpan()}
		case lexer.TokDot:
			p.advance()
			f, err := p.expect(lexer.TokIdent, "field or method name")
			if err != nil {
				return nil, err
			}
			expr = &ast.FieldExpr{Object: expr, Field: f.Text, Span: expr.GetSpan()}
		case lexer.TokLBracket:
			p.advance()
			idx, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(lexer.TokRBracket, "']'"); err != nil {
				return nil, err
			}
			expr = &ast.IndexExpr{Object: expr, Index: idx, Span: expr.GetSpan()}
		case lexer.TokQuestion:
			p.advance()
			expr = &ast.TryExpr{Expr: expr, Span: expr.GetSpan()}
		default:
			return expr, nil
		}
	}
}

func (p *Parser) parsePrimary() (ast.Expr, error) {
	tok := p.peek()
	switch tok.Kind {
	case lexer.TokInt:
		p.advance()
		cleaned := strings.ReplaceAll(tok.Text, "_", "")
		v, err := strconv.ParseInt(cleaned, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: invalid integer %q", tok.Span, tok.Text)
		}
		return &ast.IntLit{Value: v, Raw: cleaned, Span: tok.Span}, nil
	case lexer.TokFloat:
		p.advance()
		cleaned := strings.ReplaceAll(tok.Text, "_", "")
		v, err := strconv.ParseFloat(cleaned, 64)
		if err != nil {
			return nil, fmt.Errorf("%s: invalid float %q", tok.Span, tok.Text)
		}
		return &ast.FloatLit{Value: v, Raw: cleaned, Span: tok.Span}, nil
	case lexer.TokString:
		p.advance()
		return &ast.StringLit{Value: tok.Text, Span: tok.Span}, nil
	case lexer.TokTrue:
		p.advance()
		return &ast.BoolLit{Value: true, Span: tok.Span}, nil
	case lexer.TokFalse:
		p.advance()
		return &ast.BoolLit{Value: false, Span: tok.Span}, nil
	case lexer.TokNone:
		p.advance()
		return &ast.NoneLit{Span: tok.Span}, nil
	case lexer.TokError:
		p.advance()
		if _, err := p.expect(lexer.TokLParen, "'('"); err != nil {
			return nil, err
		}
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokRParen, "')'"); err != nil {
			return nil, err
		}
		return &ast.ErrorExpr{Value: val, Span: tok.Span}, nil
	case lexer.TokLParen:
		p.advance()
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokRParen, "')'"); err != nil {
			return nil, err
		}
		return e, nil
	case lexer.TokLBracket:
		p.advance()
		var elems []ast.Expr
		for p.peek().Kind != lexer.TokRBracket && p.peek().Kind != lexer.TokEOF {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			elems = append(elems, e)
			if !p.match(lexer.TokComma) {
				break
			}
		}
		if _, err := p.expect(lexer.TokRBracket, "']'"); err != nil {
			return nil, err
		}
		return &ast.SliceLit{Elems: elems, Span: tok.Span}, nil
	case lexer.TokIdent:
		id := p.advance()
		// Path: Enum::Variant or pkg::Symbol
		if p.peek().Kind == lexer.TokColonColon {
			parts := []string{id.Text}
			for p.match(lexer.TokColonColon) {
				seg, err := p.expect(lexer.TokIdent, "path segment")
				if err != nil {
					return nil, err
				}
				parts = append(parts, seg.Text)
			}
			return &ast.PathExpr{Parts: parts, Span: id.Span}, nil
		}
		// Struct literal: Name { field: val, ... }
		// Only treat `{` as a struct literal when the identifier starts with uppercase
		// (avoids ambiguity with `if cond { ... }` / `while cond { ... }` / `match x { ... }`).
		if p.peek().Kind == lexer.TokLBrace && len(id.Text) > 0 && id.Text[0] >= 'A' && id.Text[0] <= 'Z' {
			p.advance() // {
			lit := &ast.StructLit{Name: id.Text, Span: id.Span}
			for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
				fn, err := p.expect(lexer.TokIdent, "field name")
				if err != nil {
					return nil, err
				}
				if _, err := p.expect(lexer.TokColon, "':'"); err != nil {
					return nil, err
				}
				fv, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				lit.Fields = append(lit.Fields, ast.StructLitField{
					Name:  fn.Text,
					Value: fv,
					Span:  fn.Span,
				})
				if !p.match(lexer.TokComma) {
					break
				}
			}
			if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
				return nil, err
			}
			return lit, nil
		}
		return &ast.IdentExpr{Name: id.Text, Span: id.Span}, nil
	default:
		return nil, fmt.Errorf("%s: unexpected token %q in expression", tok.Span, tok.Text)
	}
}
