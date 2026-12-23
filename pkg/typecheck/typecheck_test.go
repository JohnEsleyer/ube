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

func TestLoanCallSiteConflicts(t *testing.T) {
	src := `package main
fn take(view a: i32, mut b: i32) -> i32 {
    return a
}
fn bad(view x: i32, mut y: i32) {
    let z = take(mut x, mut x)
    let q = take(view y, mut y)
}`
	prog, err := parser.Parse("loans.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, diags := Check(prog)
	codes := []string{}
	for _, d := range diags {
		codes = append(codes, d.Code)
	}
	joined := strings.Join(codes, ",")
	if !strings.Contains(joined, "E0502") {
		t.Fatalf("expected E0502 view/mut overlap, got: %+v", diags)
	}
	if !strings.Contains(joined, "E0499") {
		t.Fatalf("expected E0499 double mut borrow, got: %+v", diags)
	}
}

func TestMutLoanOfImmutableAndFieldMutationThroughView(t *testing.T) {
	src := `package main
struct P { x: i32 }
fn take(mut a: i32) -> i32 { return a }
fn bump(view p: P) {
    p.x = 2
}
fn bad() {
    let x = 1
    let y = take(mut x)
}`
	prog, err := parser.Parse("loans2.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, diags := Check(prog)
	msgs := ""
	for _, d := range diags {
		msgs += d.Code + ":" + d.Message + "\n"
	}
	if !strings.Contains(msgs, "cannot take `mut` loan of immutable") {
		t.Fatalf("expected immutable mut-loan diagnostic, got: %s", msgs)
	}
	if !strings.Contains(msgs, "E0502") || !strings.Contains(msgs, "through `view` loan") {
		t.Fatalf("expected field mutation through view diagnostic, got: %s", msgs)
	}
}

func TestDiscardIdentifierAllowedMultipleTimes(t *testing.T) {
	src := `package main
fn f(_: i32, dt: f32) {
    let _ = dt
    let _ = 123
}`
	prog, err := parser.Parse("discard.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, diags := Check(prog)
	if len(diags) != 0 {
		t.Fatalf("expected no diagnostics, got: %+v", diags)
	}
}

func TestQualifiedCallDiagnostics(t *testing.T) {
	src := `package main
fn main() {
    let _ = bot::setup_scene(1)
}`
	prog, err := parser.Parse("q.ube", src)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	_, diags := Check(prog)
	if len(diags) == 0 || diags[0].Code != "E0425" || !strings.Contains(diags[0].Message, "bot_setup_scene") {
		t.Fatalf("expected E0425 diagnostic mentioning bot_setup_scene, got: %+v", diags)
	}
}

func TestImportedModuleCallChecked(t *testing.T) {
	botSrc := `package bot
fn setup_scene(n: i32) -> i32 { return n }`
	mainSrc := `package main
import "bot" as bot
fn main() {
    let _ = bot::setup_scene(1)
    let _ = bot::missing(1)
}`
	botProg, err := parser.Parse("bot.ube", botSrc)
	if err != nil {
		t.Fatalf("parse bot error: %v", err)
	}
	mainProg, err := parser.Parse("main.ube", mainSrc)
	if err != nil {
		t.Fatalf("parse main error: %v", err)
	}
	mainProg.Imports[0].Program = botProg
	mainProg.Imports[0].Prefix = "bot"

	_, diags := Check(mainProg)
	if len(diags) != 1 || diags[0].Code != "E0425" || !strings.Contains(diags[0].Message, "missing") {
		t.Fatalf("expected single E0425 for bot::missing, got: %+v", diags)
	}
}
