package compiler

import (
	"bytes"
	"testing"

	"github.com/JohnEsleyer/ube/pkg/wasm"
)

// TestPeepholeWasm_RespectsInstructionBoundaries reproduces the byte pattern
// that produced invalid Wasm in the 2026-12-14 incident. A byte-at-a-time scan
// misread the operand byte 0x21 (local index 33) as a local.set opcode and
// rewrote the stream. The instruction-boundary-aware scan must leave it intact.
func TestPeepholeWasm_RespectsInstructionBoundaries(t *testing.T) {
	code := []byte{
		wasm.OpLocalSet, 0x20, // local.set 32
		wasm.OpLocalSet, 0x21, // local.set 33
		wasm.OpLocalGet, 0x20, // local.get 32
		wasm.OpLocalGet, 0x21, // local.get 33
		wasm.OpI32GeU,
		wasm.OpEnd,
	}
	got := peepholeOptimizeWasm(code)
	if !bytes.Equal(got, code) {
		t.Fatalf("instruction-boundary peephole corrupted body:\n got % x\nwant % x", got, code)
	}
}

func TestPeepholeWasm_StillFoldsSetGetTee(t *testing.T) {
	code := []byte{
		wasm.OpLocalSet, 0x21, // local.set 33
		wasm.OpLocalGet, 0x21, // local.get 33
		wasm.OpI32Add,
	}
	want := []byte{wasm.OpLocalTee, 0x21, wasm.OpI32Add}
	got := peepholeOptimizeWasm(code)
	if !bytes.Equal(got, want) {
		t.Fatalf("set/get folding failed:\n got % x\nwant % x", got, want)
	}
}

func TestWasmInsnLen_Immediates(t *testing.T) {
	cases := []struct {
		name string
		code []byte
		want int
	}{
		{"local.get 33", []byte{wasm.OpLocalGet, 0x21}, 2},
		{"i32.const 0", []byte{wasm.OpI32Const, 0x00}, 2},
		{"i32.const -1", []byte{wasm.OpI32Const, 0x7f}, 2},
		{"f32.const", append([]byte{wasm.OpF32Const}, make([]byte, 4)...), 5},
		{"f64.const", append([]byte{wasm.OpF64Const}, make([]byte, 8)...), 9},
		{"br_table", []byte{wasm.OpBrTable, 0x01, 0x00, 0x01}, 4},
		{"i32.load", []byte{wasm.OpI32Load, 0x02, 0x00}, 3},
	}
	for _, tc := range cases {
		if got := wasmInsnLen(tc.code); got != tc.want {
			t.Errorf("%s: wasmInsnLen = %d, want %d", tc.name, got, tc.want)
		}
	}
}
