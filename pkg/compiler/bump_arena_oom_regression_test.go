package compiler_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JohnEsleyer/ube/pkg/compiler"
	"github.com/JohnEsleyer/ube/pkg/targets"
	"github.com/JohnEsleyer/ube/pkg/targets/wasi1"
	"github.com/JohnEsleyer/ube/pkg/targets/wasi2"
)

func loadAndCheckProgramForTest(t *testing.T, source string) *compiler.Program {
	t.Helper()
	dir := t.TempDir()
	entry := filepath.Join(dir, "main.ube")
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	prog, err := compiler.NewModuleLoader().Load(entry)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if err := compiler.NewTypechecker().Check(prog); err != nil {
		t.Fatalf("typecheck failed: %v", err)
	}
	return prog
}

func TestBumpArena_TransitiveCallAutoArena(t *testing.T) {
	source := `package main

struct GameState {
    running: bool,
    frame: i32
}

fn fmt_f32_1(v: i32) -> string {
    return f"val={v}"
}

fn draw_xyz_label(x: i32, y: i32, z: i32) {
    let label = f"{fmt_f32_1(x)},{fmt_f32_1(y)},{fmt_f32_1(z)}"
    if label.len < 0 {
        println(label)
    }
}

fn main() {
    let mut g = GameState{ running: true, frame: 0 }
    while g.running {
        draw_xyz_label(g.frame, g.frame + 1, g.frame + 2)
        g.frame += 1
        if g.frame >= 200000 {
            g.running = false
        }
    }
    println(g.frame)
}
`
	prog := loadAndCheckProgramForTest(t, source)
	foundAuto := false
	for _, note := range prog.ArenaNotes {
		if strings.Contains(note, "implicit arena scope inserted") {
			foundAuto = true
			break
		}
	}
	if !foundAuto {
		t.Fatalf("expected transitive allocating loop to be auto-arenified, got notes: %v", prog.ArenaNotes)
	}

	wasmBytes := compileToWasm(t, source)
	out := runWasm(t, wasmBytes)
	if strings.TrimSpace(out) != "200000" {
		t.Fatalf("expected 200000 after 200k allocating iterations, got %q", out)
	}
}

func TestBumpArena_RuntimeAllocatorsGrowMemory(t *testing.T) {
	// Deliberately keep an outer slice so auto-arena is skipped and the
	// runtime string allocators (__i32_to_str, __i64_to_str, __f64_to_str,
	// __str_concat, StringBuilder) must grow linear memory past the initial
	// 16 MiB arena mark without faulting.
	source := `package main

fn main() {
    let mut keep = []string{}
    let mut i = 0
    while i < 200000 {
        let s = f"n={i}:{i as f64}"
        if i % 100000 == 0 {
            keep.push(move s)
        }
        i += 1
    }
    let mut sb = StringBuilder.new(1024)
    sb.append_str("done:")
    sb.append_int(keep.len as i64)
    println(sb.to_string())
}
`
	wasmBytes := compileToWasm(t, source)
	out := runWasm(t, wasmBytes)
	if strings.TrimSpace(out) != "done:2" {
		t.Fatalf("expected done:2, got %q", out)
	}
}

func TestBumpArena_UnscopedLoopAllocRecorded(t *testing.T) {
	source := `package main

fn main() {
    let mut keep = []string{}
    let mut i = 0
    while i < 5 {
        keep.push(f"item-{i}")
        i += 1
    }
    println(keep.len)
}
`
	prog := loadAndCheckProgramForTest(t, source)
	foundUnscoped := false
	for _, note := range prog.ArenaNotes {
		if strings.Contains(note, "unscoped loop allocation") {
			foundUnscoped = true
			break
		}
	}
	if !foundUnscoped {
		t.Fatalf("expected unscoped loop allocation note when outer slice is mutated, got: %v", prog.ArenaNotes)
	}

	wasmBytes := compileToWasm(t, source)
	out := runWasm(t, wasmBytes)
	if strings.TrimSpace(out) != "5" {
		t.Fatalf("expected 5, got %q", out)
	}
}

func TestBumpArena_ReturnInsideArenaLoopUnwinds(t *testing.T) {
	source := `package main

fn find_val(target: i32) -> i32 {
    arena for i in 0..10 {
        let tmp = f"checking {i}"
        if i == target && tmp.len > 0 {
            return i
        }
    }
    return -1
}

fn main() {
    println(find_val(7))
}
`
	wasmBytes := compileToWasm(t, source)
	out := runWasm(t, wasmBytes)
	if strings.TrimSpace(out) != "7" {
		t.Fatalf("expected 7, got %q", out)
	}
}

func TestWasm_IndexCompoundAssignAndU64Ops(t *testing.T) {
	source := `package main

fn opt_u64(flag: bool) -> u64? {
    if flag {
        return 40 as u64
    }
    return none
}

fn main() {
    let mut arr = [3]i32{1, 2, 3}
    arr[1] += 10
    let mut sl = []i32{4, 5}
    sl[0] += 6
    let mut text = "hi"
    text += "!"
    let mut big: u64 = 100
    big += 23
    let u = opt_u64(true) or_else (0 as u64)
    println(arr[1])
    println(sl[0])
    println(text)
    println(big)
    println(u)
}
`
	wasmBytes := compileToWasm(t, source)
	out := runWasm(t, wasmBytes)
	want := "12\n10\nhi!\n123\n40"
	if strings.TrimSpace(out) != want {
		t.Fatalf("expected %q, got %q", want, out)
	}
}

func TestWasi2_CabiReallocCompilesWithGrowMemory(t *testing.T) {
	source := `package main

fn main() {
    println("wasi2 ok")
}
`
	compiler.SetStdlibRoutes(wasi2.NewBackend().StdlibOverlay())
	defer compiler.SetStdlibRoutes(wasi1.NewBackend().StdlibOverlay())
	compiler.RegisterHostLayer(wasi2.NewHostLayer())
	compiler.RegisterAbiLayer(wasi2.NewAbiLayer())
	defer compiler.RegisterHostLayer(wasi1.NewHostLayer())

	prog := loadAndCheckProgramForTest(t, source)
	outBytes, err := wasi2.NewBackend().Compile(prog, targets.TargetConfig{})
	if err != nil {
		t.Fatalf("wasi2 compile failed: %v", err)
	}
	if len(outBytes) < 8 {
		t.Fatalf("unexpected short component binary")
	}
}
