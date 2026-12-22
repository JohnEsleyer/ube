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
