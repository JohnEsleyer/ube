package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JohnEsleyer/ube/pkg/compiler"
	"github.com/JohnEsleyer/ube/pkg/targets"
)

func TestCheckParityActivatesBackendBeforeLoading(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "main.ube")
	src := `package main

import "std/fs"

fn main() {
    let exists = fs::exists("nonexistent.txt")
    println(exists)
}
`
	if err := os.WriteFile(entry, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tgt := range []string{"wasi2", "wasi1"} {
		backend := activateBackend(tgt)
		prog, _, err := loadAndCheck(entry)
		if err != nil {
			t.Fatalf("target %s loadAndCheck failed: %v", tgt, err)
		}
		if _, err := backend.Compile(prog, targets.TargetConfig{}); err != nil {
			t.Fatalf("target %s Compile failed: %v", tgt, err)
		}
	}
}

func TestClassifyDiagnosticCodesAndLowercaseTypeMismatch(t *testing.T) {
	class, fields := classifyMessage("field 'x' type mismatch: expected 'i32', got 'string'")
	if class != "type_mismatch" || fields != "expected:i32|got:string" {
		t.Fatalf("unexpected classification: class=%q fields=%q", class, fields)
	}
	class, fields = classifyMessage("error[UBE-CODEGEN-001] internal compiler error")
	if class != "internal_compiler_error" || !strings.Contains(fields, "UBE-CODEGEN-001") {
		t.Fatalf("unexpected ICE classification: class=%q fields=%q", class, fields)
	}

	prog := &compiler.Program{
		Decls: []compiler.Decl{
			&compiler.ExternFnDecl{
				At:         compiler.SourceLocation{File: "app.ube", Line: 3, Col: 1},
				Name:       "save_bytes",
				ImportName: "save-bytes",
				Module:     "ube:graphics/storage@0.2.0",
			},
		},
	}
	enriched := enrichWITError(prog, os.ErrNotExist)
	if enriched != os.ErrNotExist {
		t.Fatalf("expected unrelated error to pass through")
	}
}
