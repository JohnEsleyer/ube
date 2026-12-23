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

func TestExternCOpaqueTypesLoansMathAndIsDev(t *testing.T) {
	src := `package game
extern "C" struct World {}
extern "C" struct Entity {}
extern "C" fn monster_spawn(mut w: World) -> Entity
extern "C" fn monster_count(view w: World) -> u32
struct Vec2 { x: f32, y: f32 }
fn (view v Vec2) sum() -> f32 { return v.x + sin(v.y) }
export fn tick(mut w: World, view r: World, dt: f32, n: u32, flag: bool) -> f32 {
    let e = monster::spawn(mut w)
    let c = monster::count(view r)
    let v = Vec2 { x: 1.0, y: 0.5 }
    let m = v.sum() + cos(dt)
    println(m)
    println(n)
    println(flag)
    println(c)
    if is_dev() {
        println("dev only")
    }
    return m + e.index
}`
	prog, err := parser.Parse("game.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	emitted := Emit(prog, Options{IsDev: true, SharedLib: true})
	out := emitted.HeaderCode + "\n" + emitted.SourceCode
	// Opaque extern structs must not get definitions.
	if strings.Contains(out, "struct World {") || strings.Contains(out, "struct Entity {") {
		t.Fatalf("opaque extern structs must not be defined:\n%s", out)
	}
	for _, want := range []string{
		"#define UBE_DEV 1",
		"Entity monster_spawn(World* w);",
		"uint32_t monster_count(const World* w);",
		"const Entity e = monster_spawn(w);",
		"const uint32_t c = monster_count(r);",
		"float Vec2_sum(const Vec2* v);",
		"Vec2_sum(&v)",
		"sinf(",
		"cosf(",
		"ube_println_f32(m)",
		"ube_println_u32((uint32_t)(n))",
		"ube_println_bool(flag)",
		"if (UBE_DEV) {",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in emitted C source:\n%s", want, out)
		}
	}
	prodOut := Emit(prog, Options{IsDev: false, Release: true})
	prod := prodOut.HeaderCode + "\n" + prodOut.SourceCode
	if !strings.Contains(prod, "#define UBE_DEV 0") {
		t.Fatalf("expected UBE_DEV 0 in release C header:\n%s", prod)
	}
}

func TestTypedPrintlnAndMatchBindings(t *testing.T) {
	src := `package main
enum Shape {
    Circle(f32),
    Point,
}
fn area(s: Shape) -> f32 {
    match s {
        Shape::Circle(r) => { return r * r }
        Shape::Point => { return 0.0 }
    }
    return 0.0
}
fn main() {
    let mut x: i64 = 5
    let u: u64 = 7
    println(x)
    println(u)
    println(area(Shape::Circle(2.0)))
}`
	prog, err := parser.Parse("match.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	out := Emit(prog, Options{}).SourceCode
	for _, want := range []string{
		"float r = (s).data.Circle._0;",
		"ube_println_i64(x)",
		"ube_println_u64(u)",
		"ube_println_f32(area(",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in emitted C source:\n%s", want, out)
		}
	}
}

func TestEmitDiscardIdentifiersAndImportedModules(t *testing.T) {
	botSrc := `package bot
struct Vec2 { x: i32, y: i32 }
fn (view v Vec2) sum() -> i32 { return v.x + v.y }
fn make_vec(x: i32, y: i32) -> Vec2 { return Vec2 { x: x, y: y } }
export fn setup_scene(n: i32, _: i32) -> i32 {
    let _ = n
    let v = make_vec(n, 2)
    return v.sum()
}`
	mainSrc := `package main
import "bot" as bot
fn main() {
    let _ = 1
    let _ = 2
    let v = bot::make_vec(3, 4)
    let total = v.sum() + bot::setup_scene(5, 6)
    println(total)
}`
	botProg, err := parser.Parse("bot.ube", botSrc)
	if err != nil {
		t.Fatalf("parse bot: %v", err)
	}
	mainProg, err := parser.Parse("main.ube", mainSrc)
	if err != nil {
		t.Fatalf("parse main: %v", err)
	}
	mainProg.Imports[0].Program = botProg
	mainProg.Imports[0].Prefix = "bot"

	out := Emit(mainProg, Options{})
	if len(out.ExtraFiles) != 2 {
		t.Fatalf("expected bot.h and bot.c in ExtraFiles, got %d files", len(out.ExtraFiles))
	}
	botC := out.ExtraFiles[0].Code + "\n" + out.ExtraFiles[1].Code
	for _, want := range []string{
		"struct bot_Vec2 {",
		"int32_t bot_Vec2_sum(const bot_Vec2* v);",
		"int32_t bot_setup_scene(int32_t n, int32_t _unused_1);",
		"(void)(n);",
		"bot_Vec2_sum(&v)",
	} {
		if !strings.Contains(botC, want) {
			t.Fatalf("expected %q in emitted bot C:\n%s", want, botC)
		}
	}
	mainAll := out.HeaderCode + "\n" + out.SourceCode
	for _, want := range []string{
		`#include "bot.h"`,
		"(void)(1);",
		"(void)(2);",
		"const bot_Vec2 v = bot_make_vec(3, 4);",
		"bot_Vec2_sum(&v)",
		"bot_setup_scene(5, 6)",
	} {
		if !strings.Contains(mainAll, want) {
			t.Fatalf("expected %q in emitted main C:\n%s", want, mainAll)
		}
	}
}
