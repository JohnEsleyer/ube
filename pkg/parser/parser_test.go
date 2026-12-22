package parser

import (
	"strings"
	"testing"

	"github.com/ube-lang/ube-native/pkg/ast"
)

func TestRejectAnonymousEmbedding(t *testing.T) {
	src := `package main
struct Player {
    id: i32,
    Transform
}`
	_, err := Parse("test.ube", src)
	if err == nil {
		t.Fatalf("expected error for anonymous struct embedding")
	}
	if !strings.Contains(err.Error(), "anonymous struct embedding") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseForwardDecl(t *testing.T) {
	src := `package main
struct RigidBody {
    mass: f32,
    pos: Vec2,
    forward pos { translate, distance_to }
}`
	prog, err := Parse("test.ube", src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	sd := prog.Decls[0].(*ast.StructDecl)
	if len(sd.Forwards) != 1 || sd.Forwards[0].Field != "pos" || len(sd.Forwards[0].Methods) != 2 {
		t.Fatalf("unexpected forwards: %+v", sd.Forwards)
	}
}

func TestParseOptionalResultAndOrElse(t *testing.T) {
	src := `package main
fn find(x: i32) -> i32? {
    return none
}
fn parse(x: i32) -> i32 ! string {
    return error("bad")
}
fn main() {
    let v = find(1) or_else 42
}`
	if _, err := Parse("test.ube", src); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
