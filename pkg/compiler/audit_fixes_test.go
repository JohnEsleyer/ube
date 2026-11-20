package compiler_test

import (
	"testing"

	"github.com/JohnEsleyer/ube/pkg/compiler"
	_ "github.com/JohnEsleyer/ube/pkg/targets/wasi1"
	_ "github.com/JohnEsleyer/ube/pkg/targets/wasi2"
)

func TestAudit_ExportFnAndComponentExports(t *testing.T) {
	src := `package main

export fn init() {
	println("init_ok")
}

export fn tick(dt: f32) -> bool {
	if dt > 0.0 {
		return true
	}
	return false
}

fn main() {
	init()
	tick(0.016)
}
`
	lexer := compiler.NewLexer("test_export.ube", src)
	tokens, err := lexer.Tokenize()
	if err != nil {
		t.Fatalf("Lexer error: %v", err)
	}
	parser := compiler.NewParser(tokens)
	prog, err := parser.ParseProgram()
	if err != nil {
		t.Fatalf("Parser error: %v", err)
	}
	tc := compiler.NewTypechecker()
	if err := tc.Check(prog); err != nil {
		t.Fatalf("Typechecker error: %v", err)
	}
	wasmBytes, err := compiler.EmitWasm(prog)
	if err != nil {
		t.Fatalf("EmitWasm error: %v", err)
	}
	if len(wasmBytes) == 0 {
		t.Fatal("empty wasm bytes")
	}
}

func TestAudit_StringBuilderPromotion(t *testing.T) {
	src := `package main

fn test_sb() -> string {
	let mut res = ""
	arena {
		let mut sb = StringBuilder.new(16)
		sb.append("hello ")
		sb.append("world")
		res = promote(sb.to_string())
	}
	return res
}

fn main() {
	let s = test_sb()
	println(s)
}
`
	lexer := compiler.NewLexer("test_sb.ube", src)
	tokens, err := lexer.Tokenize()
	if err != nil {
		t.Fatalf("Lexer error: %v", err)
	}
	parser := compiler.NewParser(tokens)
	prog, err := parser.ParseProgram()
	if err != nil {
		t.Fatalf("Parser error: %v", err)
	}
	tc := compiler.NewTypechecker()
	if err := tc.Check(prog); err != nil {
		t.Fatalf("Typechecker error: %v", err)
	}
	wasmBytes, err := compiler.EmitWasm(prog)
	if err != nil {
		t.Fatalf("EmitWasm error: %v", err)
	}
	if len(wasmBytes) == 0 {
		t.Fatal("empty wasm bytes")
	}
}

func TestAudit_StringBuilderEscapeRejectedWithoutPromote(t *testing.T) {
	src := `package main

fn test_sb() -> string {
	let mut res = ""
	arena {
		let mut sb = StringBuilder.new(16)
		sb.append("hello ")
		res = sb.to_string()
	}
	return res
}

fn main() {
	let s = test_sb()
	println(s)
}
`
	lexer := compiler.NewLexer("test_sb_escape.ube", src)
	tokens, err := lexer.Tokenize()
	if err != nil {
		t.Fatalf("Lexer error: %v", err)
	}
	parser := compiler.NewParser(tokens)
	prog, err := parser.ParseProgram()
	if err != nil {
		t.Fatalf("Parser error: %v", err)
	}
	tc := compiler.NewTypechecker()
	if err := tc.Check(prog); err == nil {
		t.Fatal("expected typechecker to reject string escaping arena without promote")
	}
}
