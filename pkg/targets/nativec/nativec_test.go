package nativec

import (
	"strings"
	"testing"

	"github.com/ube-lang/ube-native/pkg/parser"
)

func TestEmitLineDirectivesAndPointerReceiver(t *testing.T) {
	src := `package main
struct Vec2 { x: i32, y: i32 }
fn (view v Vec2) sum() -> i32 { return v.x + v.y }
export fn tick(dt: f32) -> f32 { return dt }`
	prog, err := parser.Parse("game.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	out := Emit(prog, Options{EmitLineDirectives: true, SharedLib: true})
	if !strings.Contains(out.SourceCode, "#line ") {
		t.Fatalf("expected #line directive in emitted C source")
	}
	if !strings.Contains(out.SourceCode, "v->x") {
		t.Fatalf("expected pointer arrow access v->x, got:\n%s", out.SourceCode)
	}
	if !strings.Contains(out.SourceCode, `visibility("default")`) {
		t.Fatalf("expected export visibility attribute in emitted C source")
	}
}

func TestEmitForwardWrapper(t *testing.T) {
	src := `package main
struct Vec2 { x: i32, y: i32 }
fn (view v Vec2) sum() -> i32 { return v.x + v.y }
struct Player { pos: Vec2, forward pos { sum } }`
	prog, err := parser.Parse("fwd.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	out := Emit(prog, Options{})
	if !strings.Contains(out.SourceCode, "Player_sum(") || !strings.Contains(out.SourceCode, "Vec2_sum(&self->pos)") {
		t.Fatalf("expected forwarded wrapper Player_sum calling Vec2_sum, got:\n%s", out.SourceCode)
	}
}
