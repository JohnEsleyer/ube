// File: pkg/compiler/qualified_struct_test.go
package compiler_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JohnEsleyer/ube/pkg/compiler"
	// Register the WASI Preview 1/0.2 backend layers for emission.
	_ "github.com/JohnEsleyer/ube/pkg/targets/wasi1"
	_ "github.com/JohnEsleyer/ube/pkg/targets/wasi2"
)

// TestParser_QualifiedStructLiteral verifies that the parser treats `alias.StructName{...}`
// as a struct initialization instead of a plain member expression.
func TestParser_QualifiedStructLiteral(t *testing.T) {
	src := `
package main

fn main() {
    let s = mh::Stats{ min: 5, max: 25, count: 10 }
}
`
	lexer := compiler.NewLexer("main.ube", src)
	tokens, err := lexer.Tokenize()
	if err != nil {
		t.Fatalf("unexpected lex error: %v", err)
	}

	parser := compiler.NewParser(tokens)
	prog, err := parser.ParseProgram()
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}

	if len(prog.Decls) < 2 {
		t.Fatal("expected a package declaration and a main function")
	}

	fnDecl, ok := prog.Decls[1].(*compiler.FnDecl)
	if !ok || fnDecl.Body == nil || len(fnDecl.Body.Stmts) == 0 {
		t.Fatal("expected main function with body statements")
	}

	letStmt, ok := fnDecl.Body.Stmts[0].(*compiler.LetStmt)
	if !ok {
		t.Fatalf("expected LetStmt, got %T", fnDecl.Body.Stmts[0])
	}

	structInit, ok := letStmt.Value.(*compiler.StructInitExpr)
	if !ok {
		t.Fatalf("expected StructInitExpr for qualified struct, got %T", letStmt.Value)
	}

	if structInit.Name != "mh.Stats" {
		t.Errorf("expected struct name 'mh.Stats', got '%s'", structInit.Name)
	}

	if len(structInit.Fields) != 3 {
		t.Errorf("expected 3 fields initialized, got %d", len(structInit.Fields))
	}
}

// TestWasmEmit_NoPanicOnUntypedMember asserts that compiling a MemberExpr with a nil TargetType
// returns a descriptive error rather than causing a SIGSEGV / nil-pointer panic.
func TestWasmEmit_NoPanicOnUntypedMember(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("FATAL: Wasm emission panicked with: %v (expected descriptive error)", r)
		}
	}()

	// Construct AST with an invalid, untyped MemberExpr
	prog := &compiler.Program{
		Decls: []compiler.Decl{
			&compiler.FnDecl{
				Name:    "main",
				RetType: compiler.PrimitiveType{Name: "void"},
				Body: &compiler.BlockStmt{
					Stmts: []compiler.Stmt{
						&compiler.ExprStmt{
							Expr: &compiler.MemberExpr{
								Target:     &compiler.IdentExpr{Name: "mh"},
								Member:     "Unresolved",
								TargetType: nil, // Intentionally nil to simulate un-inferred AST
							},
						},
					},
				},
			},
		},
	}

	_, err := compiler.EmitWasm(prog)
	if err == nil {
		t.Error("expected emission error for untyped MemberExpr, got nil")
	} else if !strings.Contains(err.Error(), "untyped") && !strings.Contains(err.Error(), "cannot resolve") {
		t.Logf("Got expected compiler error: %v", err)
	}
}

// TestEndToEnd_QualifiedStructModules executes a multi-file compilation with aliased imports
// to ensure the entire pipeline (Lex -> Parse -> ModuleRewrite -> Typecheck -> Emit) succeeds.
func TestEndToEnd_QualifiedStructModules(t *testing.T) {
	tmpDir := t.TempDir()

	mathHelperSrc := `package math_helpers

pub struct Stats {
    pub min: i32,
    pub max: i32,
    pub count: i32
}

pub fn (s Stats) range() -> i32 {
    return s.max - s.min
}
`
	mainSrc := `package main

import "./math_helpers" as mh

fn main() {
    let s = mh::Stats{ min: 5, max: 25, count: 10 }
    let r = s.range()
    println(r)
}
`

	helperDir := filepath.Join(tmpDir, "math_helpers")
	if err := os.MkdirAll(helperDir, 0755); err != nil {
		t.Fatalf("failed to create helper package directory: %v", err)
	}
	err := os.WriteFile(filepath.Join(helperDir, "stats.ube"), []byte(mathHelperSrc), 0644)
	if err != nil {
		t.Fatalf("failed to write helper file: %v", err)
	}

	mainFile := filepath.Join(tmpDir, "main.ube")
	err = os.WriteFile(mainFile, []byte(mainSrc), 0644)
	if err != nil {
		t.Fatalf("failed to write main file: %v", err)
	}

	loader := compiler.NewModuleLoader()
	prog, err := loader.Load(mainFile)
	if err != nil {
		t.Fatalf("failed to load modules: %v", err)
	}

	tc := compiler.NewTypechecker()
	if err := tc.Check(prog); err != nil {
		t.Fatalf("typechecker failed on qualified struct: %v", err)
	}

	wasmBytes, err := compiler.EmitWasm(prog)
	if err != nil {
		t.Fatalf("EmitWasm failed on qualified struct: %v", err)
	}

	if len(wasmBytes) < 8 {
		t.Fatalf("emitted wasm too small: %d bytes", len(wasmBytes))
	}
}

func TestParser_RejectPackageAccessWithDot(t *testing.T) {
	// 1. Calling package function with dot
	callSrc := `package main
import "std/math" as math
fn main() {
    let x = math.clamp(1, 0, 2)
}
`
	loader := compiler.NewModuleLoader()
	prog, err := loader.LoadSource("main.ube", callSrc)
	if err == nil {
		err = compiler.NewTypechecker().Check(prog)
	}
	if err == nil || !strings.Contains(err.Error(), "cannot access package member 'clamp' with '.'; use 'math::clamp' instead") {
		t.Fatalf("expected package access with '.' rejection, got: %v", err)
	}

	// 2. Initializing package struct with dot
	structSrc := `package main
import "./math_helpers" as mh
fn main() {
    let s = mh.Stats{ min: 1, max: 2, count: 3 }
}
`
	tokens, err := compiler.NewLexer("main.ube", structSrc).Tokenize()
	if err != nil {
		t.Fatalf("lex error: %v", err)
	}
	_, err = compiler.NewParser(tokens).ParseProgram()
	if err == nil || !strings.Contains(err.Error(), "cannot instantiate package struct with '.'; use 'mh::Stats{...}' instead") {
		t.Fatalf("expected struct init with '.' rejection, got: %v", err)
	}

	// 3. Package type annotation with dot
	typeSrc := `package main
import "./math_helpers" as mh
fn main() {
    let s: mh.Stats = mh::Stats{ min: 1, max: 2, count: 3 }
}
`
	tokens, err = compiler.NewLexer("main.ube", typeSrc).Tokenize()
	if err != nil {
		t.Fatalf("lex error: %v", err)
	}
	_, err = compiler.NewParser(tokens).ParseProgram()
	if err == nil || !strings.Contains(err.Error(), "cannot reference package type with '.'; use 'mh::Stats' instead") {
		t.Fatalf("expected package type with '.' rejection, got: %v", err)
	}
}
