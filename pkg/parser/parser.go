package parser

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/lexer"
)

type Parser struct {
	tokens      []lexer.Token
	pos         int
	noStructLit bool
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

func (p *Parser) advance() lexer.Token {
	tok := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *Parser) prevLine() int {
	if p.pos > 0 && p.pos-1 < len(p.tokens) {
		return p.tokens[p.pos-1].Span.Line
	}
	return 1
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

func (p *Parser) parseTags() []string {
	var tags []string
	for p.peek().Kind == lexer.TokTag {
		tags = append(tags, p.advance().Text)
	}
	return tags
}

func (p *Parser) parseProgram(file string) (*ast.Program, error) {
	prog := &ast.Program{
		File: file,
		Span: ast.Span{File: file, Line: 1, Column: 1},
	}
	for p.peek().Kind != lexer.TokEOF {
		tok := p.peek()
		switch tok.Kind {
		case lexer.TokWorld:
			w, err := p.parseWorldDecl()
			if err != nil {
				return nil, err
			}
			if prog.World != nil {
				return nil, fmt.Errorf("%s: only one 'world' declaration is allowed per file", w.Span)
			}
			prog.World = w
		case lexer.TokContract:
			c, err := p.parseContractDecl()
			if err != nil {
				return nil, err
			}
			if prog.Contract != nil {
				return nil, fmt.Errorf("%s: only one 'contract' declaration is allowed per file", c.Span)
			}
			prog.Contract = c
		case lexer.TokUnit:
			u, err := p.parseUnitDecl()
			if err != nil {
				return nil, err
			}
			if prog.Unit != nil {
				return nil, fmt.Errorf("%s: only one 'unit' declaration is allowed per file", u.Span)
			}
			prog.Unit = u
		case lexer.TokStruct:
			sd, err := p.parseStructDecl()
			if err != nil {
				return nil, err
			}
			prog.Structs = append(prog.Structs, sd)
		case lexer.TokEnum:
			ed, err := p.parseEnumDecl()
			if err != nil {
				return nil, err
			}
			prog.Enums = append(prog.Enums, ed)
		case lexer.TokFn:
			fn, err := p.parseFnDecl()
			if err != nil {
				return nil, err
			}
			prog.Fns = append(prog.Fns, fn)
		case lexer.TokVerify:
			vd, err := p.parseVerifyDecl()
			if err != nil {
				return nil, err
			}
			prog.Verifies = append(prog.Verifies, vd)
		case lexer.TokUse:
			return nil, fmt.Errorf("%s: units stay import-free; declare 'use' inside world.ube instead", tok.Span)
		case lexer.TokExport:
			return nil, fmt.Errorf("%s: 'export' is only allowed inside world.ube", tok.Span)
		default:
			if tok.Kind == lexer.TokIdent && (tok.Text == "import" || tok.Text == "package") {
				return nil, fmt.Errorf("%s: '%s' was removed in Ube 0.0.1-alpha; declare a sealed 'unit', 'contract', or 'world' instead", tok.Span, tok.Text)
			}
			return nil, fmt.Errorf("%s: unexpected token %q at top level", tok.Span, tok.Text)
		}
	}
	return prog, nil
}

func (p *Parser) parseWorldDecl() (*ast.WorldDecl, error) {
	tok := p.advance() // world
	name, err := p.expect(lexer.TokIdent, "world name")
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	w := &ast.WorldDecl{Name: name.Text, Span: tok.Span}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		switch p.peek().Kind {
		case lexer.TokSummary:
			p.advance()
			s, err := p.expect(lexer.TokString, "world summary string")
			if err != nil {
				return nil, err
			}
			w.Summary = s.Text
		case lexer.TokTags:
			p.advance()
			w.Tags = append(w.Tags, p.parseTags()...)
		case lexer.TokUse:
			uTok := p.advance()
			pkg, err := p.expect(lexer.TokIdent, "package name")
			if err != nil {
				return nil, err
			}
			alias := pkg.Text
			if p.match(lexer.TokAs) {
				a, err := p.expect(lexer.TokIdent, "package alias")
				if err != nil {
					return nil, err
				}
				alias = a.Text
			}
			w.Uses = append(w.Uses, ast.WorldUse{
				Package: pkg.Text,
				Alias:   alias,
				Span:    uTok.Span,
			})
		case lexer.TokExport:
			eTok := p.advance()
			var kind string
			switch p.peek().Kind {
			case lexer.TokContract:
				p.advance()
				kind = "contract"
			case lexer.TokUnit:
				p.advance()
				kind = "unit"
			default:
				t := p.peek()
				return nil, fmt.Errorf("%s: expected 'contract' or 'unit' after 'export', got %q", t.Span, t.Text)
			}
			sym, err := p.expect(lexer.TokIdent, kind+" name")
			if err != nil {
				return nil, err
			}
			w.Exports = append(w.Exports, ast.WorldExport{
				Kind: kind,
				Name: sym.Text,
				Span: eTok.Span,
			})
		case lexer.TokUnit:
			bTok := p.advance()
			uName, err := p.expect(lexer.TokIdent, "unit name")
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(lexer.TokImplements, "'implements'"); err != nil {
				return nil, err
			}
			cName, err := p.expect(lexer.TokIdent, "contract name")
			if err != nil {
				return nil, err
			}
			b := ast.WorldBinding{
				UnitName:     uName.Text,
				ContractName: cName.Text,
				Span:         bTok.Span,
			}
			if p.match(lexer.TokNeeds) {
				if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
					return nil, err
				}
				for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
					nc, err := p.expect(lexer.TokIdent, "required contract name")
					if err != nil {
						return nil, err
					}
					if _, err := p.expect(lexer.TokColon, "':'"); err != nil {
						return nil, err
					}
					first, err := p.expect(lexer.TokIdent, "target unit or package name")
					if err != nil {
						return nil, err
					}
					targetPkg := ""
					targetUnit := first.Text
					if p.match(lexer.TokColonColon) {
						sub, err := p.expect(lexer.TokIdent, "qualified target unit or foreign contract name")
						if err != nil {
							return nil, err
						}
						targetPkg = first.Text
						targetUnit = sub.Text
					}
					b.Needs = append(b.Needs, ast.NeedBinding{
						Contract:      nc.Text,
						TargetPackage: targetPkg,
						TargetUnit:    targetUnit,
						Span:          nc.Span,
					})
					if !p.match(lexer.TokComma) {
						break
					}
				}
				if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
					return nil, err
				}
			}
			w.Bindings = append(w.Bindings, b)
		case lexer.TokEntry:
			p.advance()
			ec, err := p.expect(lexer.TokIdent, "entry unit or contract name")
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(lexer.TokColonColon, "'::'"); err != nil {
				return nil, err
			}
			ef, err := p.expect(lexer.TokIdent, "entry function name")
			if err != nil {
				return nil, err
			}
			w.EntryContract = ec.Text
			w.EntryFn = ef.Text
		default:
			t := p.peek()
			return nil, fmt.Errorf("%s: unexpected token %q in world block", t.Span, t.Text)
		}
		p.match(lexer.TokSemi)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	w.Span.EndLine = p.prevLine()
	return w, nil
}

func (p *Parser) parseContractDecl() (*ast.ContractDecl, error) {
	tok := p.advance() // contract
	name, err := p.expect(lexer.TokIdent, "contract name")
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	c := &ast.ContractDecl{Name: name.Text, Span: tok.Span}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		switch p.peek().Kind {
		case lexer.TokSummary:
			p.advance()
			s, err := p.expect(lexer.TokString, "contract summary string")
			if err != nil {
				return nil, err
			}
			c.Summary = s.Text
		case lexer.TokTags:
			p.advance()
			c.Tags = append(c.Tags, p.parseTags()...)
		case lexer.TokStruct:
			sd, err := p.parseStructDecl()
			if err != nil {
				return nil, err
			}
			c.Structs = append(c.Structs, sd)
		case lexer.TokEnum:
			ed, err := p.parseEnumDecl()
			if err != nil {
				return nil, err
			}
			c.Enums = append(c.Enums, ed)
		case lexer.TokFn:
			cf, err := p.parseContractFnDecl()
			if err != nil {
				return nil, err
			}
			c.Fns = append(c.Fns, cf)
		default:
			t := p.peek()
			return nil, fmt.Errorf("%s: unexpected token %q in contract block", t.Span, t.Text)
		}
		p.match(lexer.TokSemi)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	c.Span.EndLine = p.prevLine()
	return c, nil
}

func (p *Parser) parseContractFnDecl() (*ast.ContractFnDecl, error) {
	tok := p.advance() // fn
	name, err := p.expect(lexer.TokIdent, "contract function name")
	if err != nil {
		return nil, err
	}
	params, err := p.parseParams()
	if err != nil {
		return nil, err
	}
	var retType ast.TypeExpr
	if p.match(lexer.TokArrow) {
		rt, err := p.parseType()
		if err != nil {
			return nil, err
		}
		retType = rt
	}
	cf := &ast.ContractFnDecl{
		Name:       name.Text,
		Params:     params,
		ReturnType: retType,
		Span:       tok.Span,
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		switch p.peek().Kind {
		case lexer.TokIntent:
			p.advance()
			s, err := p.expect(lexer.TokString, "intent string")
			if err != nil {
				return nil, err
			}
			cf.Intent = s.Text
		case lexer.TokTags:
			p.advance()
			cf.Tags = append(cf.Tags, p.parseTags()...)
		case lexer.TokRequire:
			cl, err := p.parseClause()
			if err != nil {
				return nil, err
			}
			cf.Requires = append(cf.Requires, cl)
		case lexer.TokEnsure:
			cl, err := p.parseClause()
			if err != nil {
				return nil, err
			}
			cf.Ensures = append(cf.Ensures, cl)
		case lexer.TokUses:
			uses, err := p.parseUses()
			if err != nil {
				return nil, err
			}
			cf.Uses = append(cf.Uses, uses...)
		default:
			t := p.peek()
			return nil, fmt.Errorf("%s: unexpected token %q in contract fn spec", t.Span, t.Text)
		}
		p.match(lexer.TokSemi)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	cf.Span.EndLine = p.prevLine()
	return cf, nil
}

func (p *Parser) parseClause() (ast.Clause, error) {
	tok := p.advance() // require or ensure
	saved := p.noStructLit
	p.noStructLit = true
	cond, err := p.parseExpr()
	p.noStructLit = saved
	if err != nil {
		return ast.Clause{}, err
	}
	msg := ""
	if p.peek().Kind == lexer.TokString {
		msg = p.advance().Text
	}
	return ast.Clause{Cond: cond, Message: msg, Span: tok.Span}, nil
}

func (p *Parser) parseUses() ([]string, error) {
	p.advance() // uses
	var out []string
	for {
		tok := p.peek()
		if tok.Kind == lexer.TokPure {
			p.advance()
			out = append(out, "pure")
		} else if tok.Kind == lexer.TokIdent {
			p.advance()
			out = append(out, tok.Text)
		} else {
			return nil, fmt.Errorf("%s: expected capability name or 'pure', got %q", tok.Span, tok.Text)
		}
		if !p.match(lexer.TokComma) {
			break
		}
	}
	return out, nil
}

func (p *Parser) parseUnitDecl() (*ast.UnitDecl, error) {
	tok := p.advance() // unit
	name, err := p.expect(lexer.TokIdent, "unit name")
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	u := &ast.UnitDecl{Name: name.Text, Span: tok.Span}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		switch p.peek().Kind {
		case lexer.TokSummary:
			p.advance()
			s, err := p.expect(lexer.TokString, "unit summary string")
			if err != nil {
				return nil, err
			}
			u.Summary = s.Text
		case lexer.TokTags:
			p.advance()
			u.Tags = append(u.Tags, p.parseTags()...)
		case lexer.TokImplements:
			p.advance()
			c, err := p.expect(lexer.TokIdent, "implemented contract name")
			if err != nil {
				return nil, err
			}
			u.Implements = c.Text
		case lexer.TokRequires:
			p.advance()
			for {
				c, err := p.expect(lexer.TokIdent, "required contract name")
				if err != nil {
					return nil, err
				}
				u.Requires = append(u.Requires, c.Text)
				if !p.match(lexer.TokComma) {
					break
				}
			}
		default:
			t := p.peek()
			return nil, fmt.Errorf("%s: unexpected token %q in unit block", t.Span, t.Text)
		}
		p.match(lexer.TokSemi)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	u.Span.EndLine = p.prevLine()
	return u, nil
}

func (p *Parser) parseStructDecl() (*ast.StructDecl, error) {
	tok := p.advance() // struct
	name, err := p.expect(lexer.TokIdent, "struct name")
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	sd := &ast.StructDecl{Name: name.Text, Span: tok.Span}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		if p.match(lexer.TokSummary) {
			s, err := p.expect(lexer.TokString, "struct summary string")
			if err != nil {
				return nil, err
			}
			sd.Summary = s.Text
			p.match(lexer.TokComma)
			continue
		}
		if p.match(lexer.TokTags) {
			sd.Tags = append(sd.Tags, p.parseTags()...)
			p.match(lexer.TokComma)
			continue
		}
		fname, err := p.expect(lexer.TokIdent, "field name")
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokColon, "':'"); err != nil {
			return nil, err
		}
		ft, err := p.parseType()
		if err != nil {
			return nil, err
		}
		sd.Fields = append(sd.Fields, ast.FieldDecl{Name: fname.Text, Type: ft, Span: fname.Span})
		p.match(lexer.TokComma)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	sd.Span.EndLine = p.prevLine()
	return sd, nil
}

func (p *Parser) parseEnumDecl() (*ast.EnumDecl, error) {
	tok := p.advance() // enum
	name, err := p.expect(lexer.TokIdent, "enum name")
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	ed := &ast.EnumDecl{Name: name.Text, Span: tok.Span}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		if p.match(lexer.TokSummary) {
			s, err := p.expect(lexer.TokString, "enum summary string")
			if err != nil {
				return nil, err
			}
			ed.Summary = s.Text
			p.match(lexer.TokComma)
			continue
		}
		if p.match(lexer.TokTags) {
			ed.Tags = append(ed.Tags, p.parseTags()...)
			p.match(lexer.TokComma)
			continue
		}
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
	ed.Span.EndLine = p.prevLine()
	return ed, nil
}

func (p *Parser) parseParams() ([]ast.Param, error) {
	if _, err := p.expect(lexer.TokLParen, "'('"); err != nil {
		return nil, err
	}
	var params []ast.Param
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
		// Normalize `items: view []T` and `view items: []T` to the same representation.
		if lt, ok := pt.(*ast.LoanType); ok {
			loan = lt.Kind
			pt = lt.Inner
		}
		params = append(params, ast.Param{Name: pname.Text, Type: pt, Loan: loan, Span: psp})
		if !p.match(lexer.TokComma) {
			break
		}
	}
	if _, err := p.expect(lexer.TokRParen, "')'"); err != nil {
		return nil, err
	}
	return params, nil
}

func (p *Parser) parseFnDecl() (*ast.FnDecl, error) {
	tok := p.advance() // fn
	name, err := p.expect(lexer.TokIdent, "function name")
	if err != nil {
		return nil, err
	}
	params, err := p.parseParams()
	if err != nil {
		return nil, err
	}
	var retType ast.TypeExpr
	if p.match(lexer.TokArrow) {
		rt, err := p.parseType()
		if err != nil {
			return nil, err
		}
		retType = rt
	}
	if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
		return nil, err
	}
	fn := &ast.FnDecl{
		Name:       name.Text,
		Params:     params,
		ReturnType: retType,
		Span:       tok.Span,
	}
	for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
		switch p.peek().Kind {
		case lexer.TokIntent:
			p.advance()
			s, err := p.expect(lexer.TokString, "function intent string")
			if err != nil {
				return nil, err
			}
			fn.Intent = s.Text
		case lexer.TokTags:
			p.advance()
			fn.Tags = append(fn.Tags, p.parseTags()...)
		case lexer.TokUses:
			uses, err := p.parseUses()
			if err != nil {
				return nil, err
			}
			fn.Uses = append(fn.Uses, uses...)
		case lexer.TokEntry:
			p.advance()
			id, err := p.expect(lexer.TokIdent, "entry step id")
			if err != nil {
				return nil, err
			}
			fn.EntryStep = id.Text
		case lexer.TokStep:
			st, err := p.parseStepDecl()
			if err != nil {
				return nil, err
			}
			fn.Steps = append(fn.Steps, st)
		default:
			t := p.peek()
			return nil, fmt.Errorf("%s: unexpected token %q in fn %q (Ube 0.0.1-alpha functions must organize logic into typed 'step' blocks)", t.Span, t.Text, fn.Name)
		}
		p.match(lexer.TokSemi)
	}
	if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
		return nil, err
	}
	fn.Span.EndLine = p.prevLine()
	return fn, nil
}

func (p *Parser) parseStepDecl() (*ast.StepDecl, error) {
	tok := p.advance() // step
	id, err := p.expect(lexer.TokIdent, "step id")
	if err != nil {
		return nil, err
	}
	sum, err := p.expect(lexer.TokString, "step narrative summary string")
	if err != nil {
		return nil, err
	}
	tags := p.parseTags()
	var inputs []ast.Param
	if p.peek().Kind == lexer.TokLParen {
		inputs, err = p.parseParams()
		if err != nil {
			return nil, err
		}
	}
	var outType ast.TypeExpr
	if p.match(lexer.TokArrow) {
		outType, err = p.parseType()
		if err != nil {
			return nil, err
		}
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	sp := tok.Span
	sp.EndLine = body.Span.EndLine
	return &ast.StepDecl{
		ID:      id.Text,
		Summary: sum.Text,
		Tags:    tags,
		Inputs:  inputs,
		Output:  outType,
		Body:    body,
		Span:    sp,
	}, nil
}

func (p *Parser) parseVerifyDecl() (*ast.VerifyDecl, error) {
	tok := p.advance() // verify
	name, err := p.expect(lexer.TokString, "verify test description")
	if err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	sp := tok.Span
	sp.EndLine = body.Span.EndLine
	return &ast.VerifyDecl{Name: name.Text, Body: body, Span: sp}, nil
}

// ---- Types ----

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
		elem, err := p.parseBaseType()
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
	return nt, nil
}

// ---- Statements ----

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
	blk.Span.EndLine = p.prevLine()
	return blk, nil
}

func (p *Parser) parseArmBody() (*ast.BlockStmt, error) {
	if p.peek().Kind == lexer.TokLBrace {
		return p.parseBlock()
	}
	st, err := p.parseStmt()
	if err != nil {
		return nil, err
	}
	return &ast.BlockStmt{Stmts: []ast.Stmt{st}, Span: st.GetSpan()}, nil
}

func (p *Parser) parseStmt() (ast.Stmt, error) {
	sp := p.peek().Span
	switch p.peek().Kind {
	case lexer.TokLet:
		return p.parseLetStmt()
	case lexer.TokIf:
		return p.parseIfStmt()
	case lexer.TokAssert:
		p.advance()
		saved := p.noStructLit
		p.noStructLit = true
		cond, err := p.parseExpr()
		p.noStructLit = saved
		if err != nil {
			return nil, err
		}
		msg := ""
		if p.peek().Kind == lexer.TokString {
			msg = p.advance().Text
		}
		p.match(lexer.TokSemi)
		return &ast.AssertStmt{Cond: cond, Message: msg, Span: sp}, nil
	case lexer.TokNext:
		p.advance()
		target, err := p.expect(lexer.TokIdent, "target step id")
		if err != nil {
			return nil, err
		}
		args, err := p.parseArgList()
		if err != nil {
			return nil, err
		}
		p.match(lexer.TokSemi)
		return &ast.NextStmt{Target: target.Text, Args: args, Span: sp}, nil
	case lexer.TokBranch:
		p.advance()
		saved := p.noStructLit
		p.noStructLit = true
		cond, err := p.parseExpr()
		p.noStructLit = saved
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
			return nil, err
		}
		var thenBlk, elseBlk *ast.BlockStmt
		for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
			if p.match(lexer.TokTrue) {
				if _, err := p.expect(lexer.TokFatArrow, "'=>'"); err != nil {
					return nil, err
				}
				b, err := p.parseArmBody()
				if err != nil {
					return nil, err
				}
				thenBlk = b
			} else if p.match(lexer.TokFalse) {
				if _, err := p.expect(lexer.TokFatArrow, "'=>'"); err != nil {
					return nil, err
				}
				b, err := p.parseArmBody()
				if err != nil {
					return nil, err
				}
				elseBlk = b
			} else {
				t := p.peek()
				return nil, fmt.Errorf("%s: branch arm must be 'true =>' or 'false =>', got %q", t.Span, t.Text)
			}
			p.match(lexer.TokComma)
		}
		if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
			return nil, err
		}
		if thenBlk == nil || elseBlk == nil {
			return nil, fmt.Errorf("%s: branch must specify both 'true =>' and 'false =>' arms", sp)
		}
		return &ast.BranchStmt{Cond: cond, Then: thenBlk, Else: elseBlk, Span: sp}, nil
	case lexer.TokRoute:
		p.advance()
		saved := p.noStructLit
		p.noStructLit = true
		subj, err := p.parseExpr()
		p.noStructLit = saved
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokLBrace, "'{'"); err != nil {
			return nil, err
		}
		rs := &ast.RouteStmt{Subject: subj, Span: sp}
		for p.peek().Kind != lexer.TokRBrace && p.peek().Kind != lexer.TokEOF {
			arm, err := p.parseRouteArm()
			if err != nil {
				return nil, err
			}
			rs.Arms = append(rs.Arms, arm)
			p.match(lexer.TokComma)
		}
		if _, err := p.expect(lexer.TokRBrace, "'}'"); err != nil {
			return nil, err
		}
		return rs, nil
	case lexer.TokAgain:
		p.advance()
		args, err := p.parseArgList()
		if err != nil {
			return nil, err
		}
		p.match(lexer.TokSemi)
		return &ast.AgainStmt{Args: args, Span: sp}, nil
	case lexer.TokFinish:
		p.advance()
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		p.match(lexer.TokSemi)
		return &ast.FinishStmt{Value: val, Span: sp}, nil
	case lexer.TokDone:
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
		return &ast.DoneStmt{Value: val, Span: sp}, nil
	case lexer.TokFail:
		p.advance()
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		p.match(lexer.TokSemi)
		return &ast.FailStmt{Value: val, Span: sp}, nil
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

func (p *Parser) parseRouteArm() (ast.RouteArm, error) {
	tok := p.peek()
	arm := ast.RouteArm{Span: tok.Span}
	if p.match(lexer.TokUnderscore) {
		arm.IsWildcard = true
	} else if p.match(lexer.TokNone) {
		arm.IsNone = true
	} else if tok.Kind == lexer.TokIdent {
		id := p.advance()
		arm.Variant = id.Text
		if p.match(lexer.TokColonColon) {
			v, err := p.expect(lexer.TokIdent, "variant name")
			if err != nil {
				return arm, err
			}
			arm.EnumName = id.Text
			arm.Variant = v.Text
		}
		if p.match(lexer.TokLParen) {
			for p.peek().Kind != lexer.TokRParen && p.peek().Kind != lexer.TokEOF {
				b, err := p.expectIdentOrUnderscore("binding name or '_'")
				if err != nil {
					return arm, err
				}
				arm.Bindings = append(arm.Bindings, b.Text)
				if !p.match(lexer.TokComma) {
					break
				}
			}
			if _, err := p.expect(lexer.TokRParen, "')'"); err != nil {
				return arm, err
			}
		}
	} else {
		lit, err := p.parsePrimary()
		if err != nil {
			return arm, err
		}
		arm.Literal = lit
	}
	if _, err := p.expect(lexer.TokFatArrow, "'=>'"); err != nil {
		return arm, err
	}
	body, err := p.parseArmBody()
	if err != nil {
		return arm, err
	}
	arm.Body = body
	return arm, nil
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
	return &ast.LetStmt{Mutable: mutable, Name: name.Text, Type: typ, Value: val, Span: tok.Span}, nil
}

func (p *Parser) parseIfStmt() (*ast.IfStmt, error) {
	tok := p.advance() // if
	saved := p.noStructLit
	p.noStructLit = true
	cond, err := p.parseExpr()
	p.noStructLit = saved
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

func (p *Parser) parseArgList() ([]ast.Expr, error) {
	if _, err := p.expect(lexer.TokLParen, "'('"); err != nil {
		return nil, err
	}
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
	return args, nil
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
	left, err := p.parseCast()
	if err != nil {
		return nil, err
	}
	for p.peek().Kind == lexer.TokStar || p.peek().Kind == lexer.TokSlash || p.peek().Kind == lexer.TokPercent {
		op := p.advance().Text
		right, err := p.parseCast()
		if err != nil {
			return nil, err
		}
		left = &ast.BinaryExpr{Op: op, Left: left, Right: right, Span: left.GetSpan()}
	}
	return left, nil
}

func (p *Parser) parseCast() (ast.Expr, error) {
	expr, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.match(lexer.TokAs) {
		t, err := p.parseBaseType()
		if err != nil {
			return nil, err
		}
		expr = &ast.CastExpr{Expr: expr, Type: t, Span: expr.GetSpan()}
	}
	return expr, nil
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
			args, err := p.parseArgList()
			if err != nil {
				return nil, err
			}
			expr = &ast.CallExpr{Callee: expr, Args: args, Span: expr.GetSpan()}
		case lexer.TokDot:
			p.advance()
			f, err := p.expect(lexer.TokIdent, "field name")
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
	case lexer.TokCall:
		p.advance()
		cName, err := p.expect(lexer.TokIdent, "contract name")
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokColonColon, "'::'"); err != nil {
			return nil, err
		}
		mName, err := p.expect(lexer.TokIdent, "contract function name")
		if err != nil {
			return nil, err
		}
		args, err := p.parseArgList()
		if err != nil {
			return nil, err
		}
		return &ast.CallExpr{
			IsContractCall: true,
			Contract:       cName.Text,
			Method:         mName.Text,
			Args:           args,
			Span:           tok.Span,
		}, nil
	case lexer.TokRepeat:
		return p.parseRepeatExpr()
	case lexer.TokLParen:
		p.advance()
		saved := p.noStructLit
		p.noStructLit = false
		e, err := p.parseExpr()
		p.noStructLit = saved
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
		if !p.noStructLit && p.peek().Kind == lexer.TokLBrace && len(id.Text) > 0 && id.Text[0] >= 'A' && id.Text[0] <= 'Z' {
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
				lit.Fields = append(lit.Fields, ast.StructLitField{Name: fn.Text, Value: fv, Span: fn.Span})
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

func (p *Parser) parseRepeatExpr() (*ast.RepeatExpr, error) {
	tok := p.advance() // repeat
	label, err := p.expect(lexer.TokIdent, "repeat label")
	if err != nil {
		return nil, err
	}
	sum, err := p.expect(lexer.TokString, "repeat narrative summary string")
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokLParen, "'('"); err != nil {
		return nil, err
	}
	var states []ast.RepeatState
	for p.peek().Kind != lexer.TokRParen && p.peek().Kind != lexer.TokEOF {
		sn, err := p.expect(lexer.TokIdent, "state variable name")
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokColon, "':'"); err != nil {
			return nil, err
		}
		st, err := p.parseType()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(lexer.TokEq, "'='"); err != nil {
			return nil, err
		}
		initExpr, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		states = append(states, ast.RepeatState{Name: sn.Text, Type: st, Init: initExpr, Span: sn.Span})
		if !p.match(lexer.TokComma) {
			break
		}
	}
	if _, err := p.expect(lexer.TokRParen, "')'"); err != nil {
		return nil, err
	}
	if _, err := p.expect(lexer.TokArrow, "'->'"); err != nil {
		return nil, err
	}
	retType, err := p.parseType()
	if err != nil {
		return nil, err
	}
	body, err := p.parseBlock()
	if err != nil {
		return nil, err
	}
	sp := tok.Span
	sp.EndLine = body.Span.EndLine
	return &ast.RepeatExpr{
		Label:      label.Text,
		Summary:    sum.Text,
		States:     states,
		ReturnType: retType,
		Body:       body,
		Span:       sp,
	}, nil
}
