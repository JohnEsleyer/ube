package typecheck

import (
	"strings"
	"testing"

	"github.com/ube-lang/ube-native/pkg/parser"
)

func TestUseAfterMove(t *testing.T) {
	src := `package main
fn main() {
    let x = 10
    let y = move x
    println(x)
}`
	prog, err := parser.Parse("test.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, diags := Check(prog)
	if len(diags) == 0 || diags[0].Code != "E0382" {
		t.Fatalf("expected E0382 diagnostic, got: %+v", diags)
	}
}

func TestImmutableAssignmentRejected(t *testing.T) {
	src := `package main
fn main() {
    let x = 1
    x = 2
}`
	prog, err := parser.Parse("test.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, diags := Check(prog)
	if len(diags) == 0 || !strings.Contains(diags[0].Message, "immutable") {
		t.Fatalf("expected immutable assignment error, got: %+v", diags)
	}
}

func TestSecondClassLoanRejected(t *testing.T) {
	src := `package main
struct Bad {
    r: view i32,
}
fn leak(x: i32) -> view i32 {
    return x
}`
	prog, err := parser.Parse("test.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, diags := Check(prog)
	if len(diags) != 2 || diags[0].Code != "E0597" || diags[1].Code != "E0597" {
		t.Fatalf("expected two E0597 diagnostics, got: %+v", diags)
	}
}

func TestInvalidForwardField(t *testing.T) {
	src := `package main
struct Body {
    mass: f32,
    forward missing { translate }
}`
	prog, err := parser.Parse("test.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, diags := Check(prog)
	if len(diags) == 0 || !strings.Contains(diags[0].Message, "unknown field") {
		t.Fatalf("expected unknown field diagnostic, got: %+v", diags)
	}
}
