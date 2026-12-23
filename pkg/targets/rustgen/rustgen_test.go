package rustgen

import (
	"strings"
	"testing"

	"github.com/ube-lang/ube-native/pkg/parser"
)

func TestRustEjectionRules(t *testing.T) {
	src := `package main
struct Stack[T] {
    items: []T,
}
fn inspect(view s: string, view xs: []i32, mut ys: []i32) -> i32 {
    defer println("done")
    return 0
}`
	prog, err := parser.Parse("eject.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	rs := Emit(prog)
	for _, want := range []string{
		"struct Stack<T>",
		"s: &str",
		"xs: &[i32]",
		"ys: &mut Vec<i32>",
		"struct Defer<F: FnOnce()>",
	} {
		if !strings.Contains(rs, want) {
			t.Fatalf("expected %q in ejected Rust:\n%s", want, rs)
		}
	}
}

func TestMonsterEngineEjectionSafeRust(t *testing.T) {
	src := `package game
extern "C" struct World {}
extern "C" struct Entity {}
extern "C" fn monster_spawn(mut w: World) -> Entity
extern "C" fn monster_count(view w: World) -> u32
export fn game_startup(mut w: World) {
    let e = monster::spawn(mut w)
    let c = monster::count(view w)
    let mut speed: f32 = 1.0
    if is_dev() {
        speed = devui::slider_f32("speed", speed, 0.0, 3.0)
    }
    println(c)
    println(e.index)
}
export fn game_update(mut w: World, dt: f32) {
    let e = monster::spawn(mut w)
    let elapsed = dt + 1.0
    println(e.index)
    println(elapsed)
}`
	prog, err := parser.Parse("game.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	rs := EmitWithOptions(prog, Options{
		EnginePrelude: "monster_prod::prelude::*",
		SafeExports:   true,
		ForceProd:     true,
	})
	for _, want := range []string{
		"use monster_prod::prelude::*;",
		"pub fn game_startup(w: &mut World)",
		"pub fn game_update(w: &mut World, dt: f32)",
		"monster::spawn(&mut *w)",
		"monster::count(&*w)",
		"if false {",
		"devui::slider_f32",
	} {
		if !strings.Contains(rs, want) {
			t.Fatalf("expected %q in monster-safe Rust:\n%s", want, rs)
		}
	}
	for _, bad := range []string{
		"struct World {",
		"struct Entity {",
		"#[no_mangle]",
		"pub extern \"C\" fn game_startup",
		"unsafe",
	} {
		if strings.Contains(rs, bad) {
			t.Fatalf("did not expect %q in monster-safe Rust:\n%s", bad, rs)
		}
	}
}

func TestDefaultEjectionKeepsExportsAndLoanReborrow(t *testing.T) {
	src := `package main
fn take(view a: i32, mut b: i32) -> i32 {
    return a
}
fn helper(view x: i32, mut y: i32) -> i32 {
    let a = take(view x, mut y)
    let b = take(view x, mut y)
    return a + b
}
export fn entry(dt: f32) -> f32 {
    if is_dev() {
        println(dt)
    }
    return dt
}`
	prog, err := parser.Parse("eject.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	rs := Emit(prog)
	for _, want := range []string{
		"take(&*x, &mut *y)",
		"#[no_mangle]",
		"pub extern \"C\" fn entry",
		"cfg!(debug_assertions)",
		"// Mode: standalone C-ABI",
	} {
		if !strings.Contains(rs, want) {
			t.Fatalf("expected %q in ejected Rust:\n%s", want, rs)
		}
	}
}

func TestMinimalParenthesesAndImportedModules(t *testing.T) {
	botSrc := `package bot
export fn calc(a: i32, b: i32, c: i32) -> i32 {
    let _ = c
    let sum = a + b
    let scaled = (a + b) * c
    let diff = a - (b - c)
    if sum == scaled {
        return diff
    } else if a < b {
        return sum + 1
    }
    return sum
}`
	mainSrc := `package main
import "bot" as b
fn main() {
    let r = b::calc(1, 2, 3)
    println(r)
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

	rs := Emit(mainProg)
	for _, want := range []string{
		"pub mod bot {",
		"use self::bot as b;",
		"let _ = c;",
		"let sum = a + b;",
		"let scaled = (a + b) * c;",
		"let diff = a - (b - c);",
		"if sum == scaled {",
		"} else if a < b {",
		"return sum + 1;",
		"b::calc(1, 2, 3)",
	} {
		if !strings.Contains(rs, want) {
			t.Fatalf("expected %q in ejected Rust:\n%s", want, rs)
		}
	}
	for _, bad := range []string{
		"let sum = (a + b);",
		"if (sum == scaled)",
		"return (sum + 1);",
	} {
		if strings.Contains(rs, bad) {
			t.Fatalf("did not expect noisy parens %q in ejected Rust:\n%s", bad, rs)
		}
	}
}
