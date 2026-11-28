package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseUbeMod(t *testing.T) {
	content := `
// This is a comment
# Another comment
module github.com/username/myproject

require (
    github.com/JohnEsleyer/groot v0.1.0
    example.com/other/lib v1.2.3
)

replace (
    github.com/JohnEsleyer/groot => ../../pkgs
    example.com/other/lib => /local/lib
)
`
	manifest := ParseUbeMod(content)
	if manifest.Module != "github.com/username/myproject" {
		t.Fatalf("expected module github.com/username/myproject, got %q", manifest.Module)
	}
	if len(manifest.Require) != 2 {
		t.Fatalf("expected 2 require entries, got %d", len(manifest.Require))
	}
	if manifest.Require["github.com/JohnEsleyer/groot"] != "v0.1.0" {
		t.Errorf("expected groot v0.1.0, got %q", manifest.Require["github.com/JohnEsleyer/groot"])
	}
	if manifest.Require["example.com/other/lib"] != "v1.2.3" {
		t.Errorf("expected other lib v1.2.3, got %q", manifest.Require["example.com/other/lib"])
	}
	if len(manifest.Replace) != 2 {
		t.Fatalf("expected 2 replace entries, got %d", len(manifest.Replace))
	}
	if manifest.Replace["github.com/JohnEsleyer/groot"] != "../../pkgs" {
		t.Errorf("expected groot replace ../../pkgs, got %q", manifest.Replace["github.com/JohnEsleyer/groot"])
	}
}

func TestModuleReplaceResolution(t *testing.T) {
	tempDir := t.TempDir()

	// Create lib package
	libDir := filepath.Join(tempDir, "mylib", "sub")
	if err := os.MkdirAll(libDir, 0755); err != nil {
		t.Fatal(err)
	}
	subCode := `package sub

pub fn hello() -> string {
    return "hello from replaced lib"
}
`
	if err := os.WriteFile(filepath.Join(libDir, "sub.ube"), []byte(subCode), 0644); err != nil {
		t.Fatal(err)
	}

	// Create app package
	appDir := filepath.Join(tempDir, "myapp")
	if err := os.MkdirAll(appDir, 0755); err != nil {
		t.Fatal(err)
	}
	modCode := `module myapp

require (
    github.com/example/lib v1.0.0
)

replace (
    github.com/example/lib => ../mylib
)
`
	if err := os.WriteFile(filepath.Join(appDir, "ube.mod"), []byte(modCode), 0644); err != nil {
		t.Fatal(err)
	}

	mainCode := `package main

import "github.com/example/lib/sub" as sub

fn main() {
    let s = sub::hello()
    println(s)
}
`
	if err := os.WriteFile(filepath.Join(appDir, "main.ube"), []byte(mainCode), 0644); err != nil {
		t.Fatal(err)
	}

	loader := NewModuleLoader()
	prog, err := loader.Load(filepath.Join(appDir, "main.ube"))
	if err != nil {
		t.Fatalf("failed to load program with replace: %v", err)
	}
	if prog.Package != "main" {
		t.Fatalf("expected entry package main, got %q", prog.Package)
	}
	if prog.ModuleAliases["sub"] != "sub" {
		t.Fatalf("expected module alias for sub, got %q", prog.ModuleAliases["sub"])
	}
}
