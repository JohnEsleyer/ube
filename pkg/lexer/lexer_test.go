package lexer

import (
	"strings"
	"testing"
)

func TestTokenizeBasics(t *testing.T) {
	src := `package main
// line comment
/* block comment */
enum Cmd { Move(i32, i32) }
let x = Cmd::Move(10, 20)`
	toks, err := New("test.ube", src).Tokenize()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	foundColonColon := false
	for _, tok := range toks {
		if tok.Kind == TokColonColon {
			foundColonColon = true
		}
	}
	if !foundColonColon {
		t.Fatalf("expected TokColonColon token")
	}
}

func TestRejectRawAmpersand(t *testing.T) {
	_, err := New("test.ube", "fn f(x: &i32) {}").Tokenize()
	if err == nil {
		t.Fatalf("expected error for raw '&'")
	}
	if !strings.Contains(err.Error(), "view") {
		t.Fatalf("expected hint about 'view'/'mut', got: %v", err)
	}
}

func TestStringEscapes(t *testing.T) {
	toks, err := New("test.ube", `"hello\nworld\t\"!"`).Tokenize()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if toks[0].Kind != TokString || toks[0].Text != "hello\nworld\t\"!" {
		t.Fatalf("unexpected string token: %+v", toks[0])
	}
}
