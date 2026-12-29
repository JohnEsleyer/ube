package lexer

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ube-lang/ube-native/pkg/ast"
)

type TokenKind int

const (
	TokEOF TokenKind = iota
	TokIdent
	TokTag // #billing, #wall-call
	TokInt
	TokFloat
	TokString

	// Glass-box architecture keywords
	TokWorld
	TokContract
	TokUnit
	TokImplements
	TokRequires
	TokNeeds
	TokUse
	TokExport
	TokEntry
	TokSummary
	TokIntent
	TokTags
	TokUses
	TokPure
	TokRequire
	TokEnsure
	TokVerify
	TokAssert

	// Typed execution-flow keywords
	TokStep
	TokNext
	TokBranch
	TokRoute
	TokRepeat
	TokAgain
	TokFinish
	TokCall
	TokDone
	TokFail

	// Core language keywords
	TokStruct
	TokEnum
	TokFn
	TokLet
	TokMut
	TokView
	TokMove
	TokAs
	TokIf
	TokElse
	TokTrue
	TokFalse
	TokNone
	TokOrElse

	// Punctuation & operators
	TokLParen     // (
	TokRParen     // )
	TokLBrace     // {
	TokRBrace     // }
	TokLBracket   // [
	TokRBracket   // ]
	TokComma      // ,
	TokDot        // .
	TokColon      // :
	TokColonColon // ::
	TokSemi       // ;
	TokArrow      // ->
	TokFatArrow   // =>
	TokQuestion   // ?
	TokBang       // !
	TokEq         // =
	TokEqEq       // ==
	TokNotEq      // !=
	TokLt         // <
	TokLtEq       // <=
	TokGt         // >
	TokGtEq       // >=
	TokPlus       // +
	TokMinus      // -
	TokStar       // *
	TokSlash      // /
	TokPercent    // %
	TokPlusEq     // +=
	TokMinusEq    // -=
	TokStarEq     // *=
	TokSlashEq    // /=
	TokAndAnd     // &&
	TokOrOr       // ||
	TokUnderscore // _
)

var keywords = map[string]TokenKind{
	"world":      TokWorld,
	"contract":   TokContract,
	"unit":       TokUnit,
	"implements": TokImplements,
	"requires":   TokRequires,
	"needs":      TokNeeds,
	"use":        TokUse,
	"export":     TokExport,
	"entry":      TokEntry,
	"summary":    TokSummary,
	"intent":     TokIntent,
	"tags":       TokTags,
	"uses":       TokUses,
	"pure":       TokPure,
	"require":    TokRequire,
	"ensure":     TokEnsure,
	"verify":     TokVerify,
	"assert":     TokAssert,
	"step":       TokStep,
	"next":       TokNext,
	"branch":     TokBranch,
	"route":      TokRoute,
	"repeat":     TokRepeat,
	"again":      TokAgain,
	"finish":     TokFinish,
	"call":       TokCall,
	"done":       TokDone,
	"fail":       TokFail,
	"struct":     TokStruct,
	"enum":       TokEnum,
	"fn":         TokFn,
	"let":        TokLet,
	"mut":        TokMut,
	"view":       TokView,
	"move":       TokMove,
	"as":         TokAs,
	"if":         TokIf,
	"else":       TokElse,
	"true":       TokTrue,
	"false":      TokFalse,
	"none":       TokNone,
	"or_else":    TokOrElse,
}

type Token struct {
	Kind TokenKind
	Text string
	Span ast.Span
}

func (t Token) String() string {
	if t.Kind == TokEOF {
		return fmt.Sprintf("EOF at %s", t.Span)
	}
	return fmt.Sprintf("Tok#%d(%q) at %s", int(t.Kind), t.Text, t.Span)
}

type Lexer struct {
	src    string
	file   string
	pos    int
	line   int
	column int
}

func New(file, src string) *Lexer {
	return &Lexer{src: src, file: file, line: 1, column: 1}
}

func (l *Lexer) Tokenize() ([]Token, error) {
	var tokens []Token
	for {
		tok, err := l.Next()
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, tok)
		if tok.Kind == TokEOF {
			break
		}
	}
	return tokens, nil
}

func (l *Lexer) span() ast.Span {
	return ast.Span{File: l.file, Line: l.line, Column: l.column, EndLine: l.line}
}

func (l *Lexer) peek() rune {
	if l.pos >= len(l.src) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.src[l.pos:])
	return r
}

func (l *Lexer) peekNext() rune {
	if l.pos >= len(l.src) {
		return 0
	}
	_, w := utf8.DecodeRuneInString(l.src[l.pos:])
	if l.pos+w >= len(l.src) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.src[l.pos+w:])
	return r
}

func (l *Lexer) advance() rune {
	r, w := utf8.DecodeRuneInString(l.src[l.pos:])
	l.pos += w
	if r == '\n' {
		l.line++
		l.column = 1
	} else {
		l.column++
	}
	return r
}

func (l *Lexer) skipWhitespaceAndComments() {
	for l.pos < len(l.src) {
		r := l.peek()
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			l.advance()
			continue
		}
		if r == '/' && l.peekNext() == '/' {
			for l.pos < len(l.src) && l.peek() != '\n' {
				l.advance()
			}
			continue
		}
		if r == '/' && l.peekNext() == '*' {
			l.advance()
			l.advance()
			for l.pos < len(l.src) {
				if l.peek() == '*' && l.peekNext() == '/' {
					l.advance()
					l.advance()
					break
				}
				l.advance()
			}
			continue
		}
		break
	}
}

func (l *Lexer) Next() (Token, error) {
	l.skipWhitespaceAndComments()
	sp := l.span()
	if l.pos >= len(l.src) {
		return Token{Kind: TokEOF, Span: sp}, nil
	}

	r := l.peek()

	// Searchable narrative tag: #billing, #wall-call, #guard
	if r == '#' {
		start := l.pos
		l.advance()
		if !unicode.IsLetter(l.peek()) && l.peek() != '_' {
			return Token{}, fmt.Errorf("%s: expected tag identifier after '#'", sp)
		}
		for l.pos < len(l.src) {
			c := l.peek()
			if unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_' || c == '-' {
				l.advance()
			} else {
				break
			}
		}
		return Token{Kind: TokTag, Text: l.src[start:l.pos], Span: sp}, nil
	}

	// Identifiers and keywords
	if unicode.IsLetter(r) || r == '_' {
		start := l.pos
		for l.pos < len(l.src) {
			c := l.peek()
			if unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_' {
				l.advance()
			} else {
				break
			}
		}
		text := l.src[start:l.pos]
		if text == "_" {
			return Token{Kind: TokUnderscore, Text: text, Span: sp}, nil
		}
		if kw, ok := keywords[text]; ok {
			return Token{Kind: kw, Text: text, Span: sp}, nil
		}
		return Token{Kind: TokIdent, Text: text, Span: sp}, nil
	}

	// Numbers
	if unicode.IsDigit(r) {
		start := l.pos
		isFloat := false
		for l.pos < len(l.src) && (unicode.IsDigit(l.peek()) || l.peek() == '_') {
			l.advance()
		}
		if l.peek() == '.' && unicode.IsDigit(l.peekNext()) {
			isFloat = true
			l.advance()
			for l.pos < len(l.src) && (unicode.IsDigit(l.peek()) || l.peek() == '_') {
				l.advance()
			}
		}
		kind := TokInt
		if isFloat {
			kind = TokFloat
		}
		return Token{Kind: kind, Text: l.src[start:l.pos], Span: sp}, nil
	}

	// String literal
	if r == '"' {
		l.advance()
		var sb strings.Builder
		for l.pos < len(l.src) && l.peek() != '"' {
			c := l.advance()
			if c == '\\' && l.pos < len(l.src) {
				esc := l.advance()
				switch esc {
				case 'n':
					sb.WriteByte('\n')
				case 't':
					sb.WriteByte('\t')
				case 'r':
					sb.WriteByte('\r')
				case '\\':
					sb.WriteByte('\\')
				case '"':
					sb.WriteByte('"')
				default:
					sb.WriteRune('\\')
					sb.WriteRune(esc)
				}
			} else {
				sb.WriteRune(c)
			}
		}
		if l.pos >= len(l.src) {
			return Token{}, fmt.Errorf("%s: unterminated string literal", sp)
		}
		l.advance()
		sp.EndLine = l.line
		return Token{Kind: TokString, Text: sb.String(), Span: sp}, nil
	}

	c := l.advance()
	next := l.peek()
	switch c {
	case ':':
		if next == ':' {
			l.advance()
			return Token{Kind: TokColonColon, Text: "::", Span: sp}, nil
		}
		return Token{Kind: TokColon, Text: ":", Span: sp}, nil
	case '-':
		if next == '>' {
			l.advance()
			return Token{Kind: TokArrow, Text: "->", Span: sp}, nil
		}
		if next == '=' {
			l.advance()
			return Token{Kind: TokMinusEq, Text: "-=", Span: sp}, nil
		}
		return Token{Kind: TokMinus, Text: "-", Span: sp}, nil
	case '+':
		if next == '=' {
			l.advance()
			return Token{Kind: TokPlusEq, Text: "+=", Span: sp}, nil
		}
		return Token{Kind: TokPlus, Text: "+", Span: sp}, nil
	case '*':
		if next == '=' {
			l.advance()
			return Token{Kind: TokStarEq, Text: "*=", Span: sp}, nil
		}
		return Token{Kind: TokStar, Text: "*", Span: sp}, nil
	case '/':
		if next == '=' {
			l.advance()
			return Token{Kind: TokSlashEq, Text: "/=", Span: sp}, nil
		}
		return Token{Kind: TokSlash, Text: "/", Span: sp}, nil
	case '=':
		if next == '=' {
			l.advance()
			return Token{Kind: TokEqEq, Text: "==", Span: sp}, nil
		}
		if next == '>' {
			l.advance()
			return Token{Kind: TokFatArrow, Text: "=>", Span: sp}, nil
		}
		return Token{Kind: TokEq, Text: "=", Span: sp}, nil
	case '!':
		if next == '=' {
			l.advance()
			return Token{Kind: TokNotEq, Text: "!=", Span: sp}, nil
		}
		return Token{Kind: TokBang, Text: "!", Span: sp}, nil
	case '<':
		if next == '=' {
			l.advance()
			return Token{Kind: TokLtEq, Text: "<=", Span: sp}, nil
		}
		return Token{Kind: TokLt, Text: "<", Span: sp}, nil
	case '>':
		if next == '=' {
			l.advance()
			return Token{Kind: TokGtEq, Text: ">=", Span: sp}, nil
		}
		return Token{Kind: TokGt, Text: ">", Span: sp}, nil
	case '&':
		if next == '&' {
			l.advance()
			return Token{Kind: TokAndAnd, Text: "&&", Span: sp}, nil
		}
		return Token{}, fmt.Errorf("%s: unexpected '&' (Ube uses 'view'/'mut' instead of '&')", sp)
	case '|':
		if next == '|' {
			l.advance()
			return Token{Kind: TokOrOr, Text: "||", Span: sp}, nil
		}
		return Token{}, fmt.Errorf("%s: unexpected '|'", sp)
	case '(':
		return Token{Kind: TokLParen, Text: "(", Span: sp}, nil
	case ')':
		return Token{Kind: TokRParen, Text: ")", Span: sp}, nil
	case '{':
		return Token{Kind: TokLBrace, Text: "{", Span: sp}, nil
	case '}':
		return Token{Kind: TokRBrace, Text: "}", Span: sp}, nil
	case '[':
		return Token{Kind: TokLBracket, Text: "[", Span: sp}, nil
	case ']':
		return Token{Kind: TokRBracket, Text: "]", Span: sp}, nil
	case ',':
		return Token{Kind: TokComma, Text: ",", Span: sp}, nil
	case '.':
		return Token{Kind: TokDot, Text: ".", Span: sp}, nil
	case ';':
		return Token{Kind: TokSemi, Text: ";", Span: sp}, nil
	case '?':
		return Token{Kind: TokQuestion, Text: "?", Span: sp}, nil
	case '%':
		return Token{Kind: TokPercent, Text: "%", Span: sp}, nil
	}
	return Token{}, fmt.Errorf("%s: unexpected character %q", sp, c)
}
