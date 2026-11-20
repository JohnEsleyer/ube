// File: pkg/compiler/lexer.go

package compiler

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

var keywords = map[string]TokenType{
	"package":  TokenPackage,
	"pub":      TokenPub,
	"fn":       TokenFn,
	"let":      TokenLet,
	"mut":      TokenMut,
	"struct":   TokenStruct,
	"enum":     TokenEnum,
	"match":    TokenMatch,
	"if":       TokenIf,
	"else":     TokenElse,
	"while":    TokenWhile,
	"for":      TokenFor,
	"in":       TokenIn,
	"return":   TokenReturn,
	"break":    TokenBreak,
	"continue": TokenContinue,
	"arena":    TokenArena,
	"promote":  TokenPromote,
	"move":     TokenMove,
	"view":     TokenView,
	"spawn":    TokenSpawn,
	"select":   TokenSelect,
	"extern":   TokenExtern,
	"export":   TokenExport,
	"or_else":  TokenOrElse,
	"import":   TokenImport,
	"defer":    TokenDefer,
	"trait":    TokenTrait,
	"as":       TokenAs,
	"true":     TokenBool,
	"false":    TokenBool,
	"none":     TokenNone,
}

type Lexer struct {
	file   string
	source []rune
	pos    int
	line   int
	col    int
}

func NewLexer(file, source string) *Lexer {
	return &Lexer{
		file:   file,
		source: []rune(source),
		pos:    0,
		line:   1,
		col:    1,
	}
}

func (l *Lexer) peek(offset int) rune {
	if l.pos+offset >= len(l.source) {
		return 0
	}
	return l.source[l.pos+offset]
}

func (l *Lexer) advance() rune {
	if l.pos >= len(l.source) {
		return 0
	}
	ch := l.source[l.pos]
	l.pos++
	if ch == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return ch
}

func (l *Lexer) Tokenize() ([]Token, error) {
	var tokens []Token

	for l.pos < len(l.source) {
		ch := l.peek(0)

		if unicode.IsSpace(ch) {
			l.advance()
			continue
		}

		if ch == '/' && l.peek(1) == '/' {
			for l.pos < len(l.source) && l.peek(0) != '\n' {
				l.advance()
			}
			continue
		}
		if ch == '/' && l.peek(1) == '*' {
			l.advance()
			l.advance()
			for l.pos < len(l.source) && !(l.peek(0) == '*' && l.peek(1) == '/') {
				l.advance()
			}
			if l.pos < len(l.source) {
				l.advance()
				l.advance()
			}
			continue
		}

		loc := SourceLocation{File: l.file, Line: l.line, Col: l.col}
		if ch == ':' && l.peek(1) == ':' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenColonColon, Val: "::", Loc: loc})
			continue
		}
		if ch == '.' && l.peek(1) == '.' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenDotDot, Val: "..", Loc: loc})
			continue
		}
		if ch == '<' && l.peek(1) == '<' && l.peek(2) == '=' {
			l.advance()
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenShlAssign, Val: "<<=", Loc: loc})
			continue
		}
		if ch == '>' && l.peek(1) == '>' && l.peek(2) == '=' {
			l.advance()
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenShrAssign, Val: ">>=", Loc: loc})
			continue
		}
		if ch == '<' && l.peek(1) == '<' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenShl, Val: "<<", Loc: loc})
			continue
		}
		if ch == '>' && l.peek(1) == '>' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenShr, Val: ">>", Loc: loc})
			continue
		}
		if ch == '+' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenPlusAssign, Val: "+=", Loc: loc})
			continue
		}
		if ch == '-' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenMinusAssign, Val: "-=", Loc: loc})
			continue
		}
		if ch == '*' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenStarAssign, Val: "*=", Loc: loc})
			continue
		}
		if ch == '/' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenSlashAssign, Val: "/=", Loc: loc})
			continue
		}
		if ch == '%' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenPercentAssign, Val: "%=", Loc: loc})
			continue
		}
		if ch == '&' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenAmpAssign, Val: "&=", Loc: loc})
			continue
		}
		if ch == '|' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenPipeAssign, Val: "|=", Loc: loc})
			continue
		}
		if ch == '^' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenCaretAssign, Val: "^=", Loc: loc})
			continue
		}
		if ch == '&' && l.peek(1) == '&' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenAnd, Val: "&&", Loc: loc})
			continue
		}
		if ch == '|' && l.peek(1) == '|' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenOr, Val: "||", Loc: loc})
			continue
		}

		if ch == '-' && l.peek(1) == '>' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenArrow, Val: "->", Loc: loc})
			continue
		}
		if ch == '=' && l.peek(1) == '>' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenFatArrow, Val: "=>", Loc: loc})
			continue
		}
		if ch == '=' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenEq, Val: "==", Loc: loc})
			continue
		}
		if ch == '!' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenNeq, Val: "!=", Loc: loc})
			continue
		}
		if ch == '<' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenLte, Val: "<=", Loc: loc})
			continue
		}
		if ch == '>' && l.peek(1) == '=' {
			l.advance()
			l.advance()
			tokens = append(tokens, Token{Type: TokenGte, Val: ">=", Loc: loc})
			continue
		}

		simple := map[rune]TokenType{
			':': TokenColon, ',': TokenComma, '.': TokenDot, ';': TokenSemicolon,
			'=': TokenAssign, '?': TokenQuestion, '!': TokenBang, '<': TokenLt,
			'>': TokenGt, '+': TokenPlus, '-': TokenMinus, '*': TokenStar,
			'/': TokenSlash, '%': TokenPercent, '&': TokenAmp, '|': TokenPipe,
			'^': TokenCaret, '~': TokenTilde, '(': TokenLParen,
			')': TokenRParen, '{': TokenLBrace, '}': TokenRBrace, '[': TokenLBracket,
			']': TokenRBracket,
		}
		if tokType, ok := simple[ch]; ok {
			tokens = append(tokens, Token{Type: tokType, Val: string(l.advance()), Loc: loc})
			continue
		}

		if (ch == 'f' || ch == 'F') && l.peek(1) == '"' {
			l.advance() // consume 'f'
			l.advance() // consume '"'
			var buf strings.Builder
			for l.pos < len(l.source) && l.peek(0) != '"' {
				if l.peek(0) == '\\' {
					l.advance()
					if l.pos < len(l.source) {
						esc := l.advance()
						switch esc {
						case 'n':
							buf.WriteRune('\n')
						case 'r':
							buf.WriteRune('\r')
						case '0':
							buf.WriteRune(0)
						case 't':
							buf.WriteRune('\t')
						case '"':
							buf.WriteRune('"')
						case '\\':
							buf.WriteRune('\\')
						default:
							buf.WriteRune('\\')
							buf.WriteRune(esc)
						}
					}
				} else {
					buf.WriteRune(l.advance())
				}
			}
			if l.peek(0) != '"' {
				return nil, fmt.Errorf("[%s] Error: Unterminated string literal", loc)
			}
			l.advance()
			tokens = append(tokens, Token{Type: TokenFormatString, Val: buf.String(), Loc: loc})
			continue
		}

		if ch == '`' {
			loc := SourceLocation{File: l.file, Line: l.line, Col: l.col}
			l.advance() // consume opening '`'
			var buf strings.Builder
			for l.pos < len(l.source) && l.peek(0) != '`' {
				buf.WriteRune(l.advance())
			}
			if l.peek(0) != '`' {
				return nil, fmt.Errorf("[%s] Error: Unterminated raw string literal", loc)
			}
			l.advance() // consume closing '`'
			tokens = append(tokens, Token{Type: TokenRawString, Val: buf.String(), Loc: loc})
			continue
		}

		if ch == '"' {
			l.advance()
			var buf strings.Builder
			for l.pos < len(l.source) && l.peek(0) != '"' {
				if l.peek(0) == '\\' {
					l.advance()
					esc := l.advance()
					switch esc {
					case 'n':
						buf.WriteRune('\n')
					case 'r':
						buf.WriteRune('\r')
					case '0':
						buf.WriteRune(0)
					case 't':
						buf.WriteRune('\t')
					case 'x', 'u':
						n := 2
						if esc == 'u' {
							n = 4
						}
						var digits strings.Builder
						for i := 0; i < n; i++ {
							if l.pos >= len(l.source) {
								return nil, fmt.Errorf("[%s] incomplete escape", loc)
							}
							digits.WriteRune(l.advance())
						}
						v, err := strconv.ParseInt(digits.String(), 16, 32)
						if err != nil {
							return nil, fmt.Errorf("[%s] invalid escape \\%c%s", loc, esc, digits.String())
						}
						buf.WriteRune(rune(v))
					case '"':
						buf.WriteRune('"')
					case '\\':
						buf.WriteRune('\\')
					default:
						buf.WriteRune(esc)
					}
				} else {
					buf.WriteRune(l.advance())
				}
			}
			if l.peek(0) != '"' {
				return nil, fmt.Errorf("[%s] Error: Unterminated string literal", loc)
			}
			l.advance()
			tokens = append(tokens, Token{Type: TokenString, Val: buf.String(), Loc: loc})
			continue
		}

		if ch == '0' && (l.peek(1) == 'x' || l.peek(1) == 'X') {
			l.advance()
			l.advance()
			var buf strings.Builder
			buf.WriteString("0x")
			digits := 0
			for l.pos < len(l.source) {
				c := l.peek(0)
				if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F') {
					buf.WriteRune(l.advance())
					digits++
					continue
				}
				break
			}
			if digits == 0 || unicode.IsLetter(l.peek(0)) || unicode.IsDigit(l.peek(0)) || l.peek(0) == '_' {
				return nil, fmt.Errorf("[%s] Error: Invalid hexadecimal literal", loc)
			}
			tokens = append(tokens, Token{Type: TokenInt, Val: buf.String(), Loc: loc})
			continue
		}

		if ch == '0' && (l.peek(1) == 'b' || l.peek(1) == 'B') {
			l.advance()
			l.advance()
			var buf strings.Builder
			buf.WriteString("0b")
			digits := 0
			for l.pos < len(l.source) && (l.peek(0) == '0' || l.peek(0) == '1') {
				buf.WriteRune(l.advance())
				digits++
			}
			if digits == 0 || unicode.IsLetter(l.peek(0)) || unicode.IsDigit(l.peek(0)) || l.peek(0) == '_' {
				return nil, fmt.Errorf("[%s] Error: Invalid binary literal", loc)
			}
			tokens = append(tokens, Token{Type: TokenInt, Val: buf.String(), Loc: loc})
			continue
		}

		if unicode.IsDigit(ch) {
			var buf strings.Builder
			isFloat := false
			for l.pos < len(l.source) && (unicode.IsDigit(l.peek(0)) || l.peek(0) == '.') {
				if l.peek(0) == '.' {
					if l.peek(1) == '.' {
						break
					}
					if unicode.IsDigit(l.peek(1)) {
						isFloat = true
						buf.WriteRune(l.advance())
					} else {
						break
					}
				} else {
					buf.WriteRune(l.advance())
				}
			}
			if isFloat {
				tokens = append(tokens, Token{Type: TokenFloat, Val: buf.String(), Loc: loc})
			} else {
				tokens = append(tokens, Token{Type: TokenInt, Val: buf.String(), Loc: loc})
			}
			continue
		}

		if unicode.IsLetter(ch) || ch == '_' {
			var buf strings.Builder
			for l.pos < len(l.source) && (unicode.IsLetter(l.peek(0)) || unicode.IsDigit(l.peek(0)) || l.peek(0) == '_') {
				buf.WriteRune(l.advance())
			}
			id := buf.String()
			switch id {
			case "unsafe":
				return nil, fmt.Errorf("[%s] 'unsafe' is forbidden: 'unsafe' expressions are forbidden in 100%% sandboxed WebAssembly", loc)
			case "null":
				return nil, fmt.Errorf("[%s] 'null' is not a Ube literal; use 'none' for optional values", loc)
			}
			tokType, ok := keywords[id]
			if !ok {
				tokType = TokenIdent
			}
			tokens = append(tokens, Token{Type: tokType, Val: id, Loc: loc})
			continue
		}

		if ch == '#' {
			for l.pos < len(l.source) && l.peek(0) != '\n' {
				l.advance()
			}
			continue
		}

		return nil, fmt.Errorf("[%s] Error: Unexpected character: '%c'", loc, ch)
	}

	tokens = append(tokens, Token{Type: TokenEOF, Val: "", Loc: SourceLocation{File: l.file, Line: l.line, Col: l.col}})
	return tokens, nil
}
