package wasm_test

import (
	"strings"
	"testing"

	"github.com/JohnEsleyer/ube/pkg/wasm"
)

func TestValidateModule_RejectsUnassignedLocalRead(t *testing.T) {
	// Reproduces the exact 2026-12-14 invalid Wasm pattern:
	// local 0 set, local 1 never assigned, local.get 1 -> i32.ge_u.
	m := wasm.NewModule()
	tIdx := m.AddType(wasm.FuncType{Params: []wasm.ValType{wasm.ValI32}})
	m.Functions = append(m.Functions, tIdx)

	var code wasm.Buffer
	code.Emit(wasm.OpLocalGet)
	code.EmitUleb128(0)
	code.Emit(wasm.OpLocalGet)
	code.EmitUleb128(1) // unassigned local 1
	code.Emit(wasm.OpI32GeU)
	code.Emit(wasm.OpIf)
	code.Emit(byte(wasm.ValVoid))
	code.Emit(wasm.OpUnreachable)
	code.Emit(wasm.OpEnd)
	code.Emit(wasm.OpEnd)

	m.Bodies = append(m.Bodies, wasm.FunctionBody{
		Locals: []wasm.LocalEntry{{Count: 1, Type: wasm.ValI32}},
		Code:   code.Bytes,
	})

	raw, err := m.Encode()
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}

	err = wasm.ValidateModule(raw, wasm.ValidateOptions{CheckDefiniteAssignment: true})
	if err == nil {
		t.Fatal("expected unassigned local validation error, got nil")
	}
	if !wasm.IsUnassignedLocalError(err) {
		t.Fatalf("expected unassigned local error, got: %v", err)
	}
}

func TestValidateModule_RejectsStackTypeMismatch(t *testing.T) {
	m := wasm.NewModule()
	tIdx := m.AddType(wasm.FuncType{Results: []wasm.ValType{wasm.ValI32}})
	m.Functions = append(m.Functions, tIdx)

	var code wasm.Buffer
	code.EmitF32Const(1.5)
	code.Emit(wasm.OpEnd)

	m.Bodies = append(m.Bodies, wasm.FunctionBody{Code: code.Bytes})
	raw, err := m.Encode()
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}

	err = wasm.ValidateModule(raw, wasm.ValidateOptions{})
	if err == nil || !strings.Contains(err.Error(), "type mismatch") {
		t.Fatalf("expected stack type mismatch error, got: %v", err)
	}
}

func TestValidateModule_WhileArenaLoopDefiniteAssignment(t *testing.T) {
	// Simulates WhileStmt with IsArena=true:
	// local 0 allocated before block, assigned inside loop before br_if exit,
	// then read after block end.
	m := wasm.NewModule()
	tIdx := m.AddType(wasm.FuncType{})
	m.Functions = append(m.Functions, tIdx)
	m.Globals = append(m.Globals, wasm.GlobalEntry{
		Type:     wasm.GlobalType{Type: wasm.ValI32, Mut: wasm.MutVar},
		InitExpr: []byte{wasm.OpI32Const, 0x00, wasm.OpEnd},
	})

	var code wasm.Buffer
	code.Emit(wasm.OpBlock)
	code.Emit(byte(wasm.ValVoid))
	code.Emit(wasm.OpLoop)
	code.Emit(byte(wasm.ValVoid))
	code.Emit(wasm.OpGlobalGet)
	code.EmitUleb128(0)
	code.Emit(wasm.OpLocalSet)
	code.EmitUleb128(0)
	code.EmitI32Const(1)
	code.Emit(wasm.OpBrIf)
	code.EmitUleb128(1)
	code.Emit(wasm.OpBr)
	code.EmitUleb128(0)
	code.Emit(wasm.OpEnd)
	code.Emit(wasm.OpEnd)
	code.Emit(wasm.OpLocalGet)
	code.EmitUleb128(0)
	code.Emit(wasm.OpGlobalSet)
	code.EmitUleb128(0)
	code.Emit(wasm.OpEnd)

	m.Bodies = append(m.Bodies, wasm.FunctionBody{
		Locals: []wasm.LocalEntry{{Count: 1, Type: wasm.ValI32}},
		Code:   code.Bytes,
	})
	raw, err := m.Encode()
	if err != nil {
		t.Fatalf("encode failed: %v", err)
	}

	if err := wasm.ValidateModule(raw, wasm.ValidateOptions{CheckDefiniteAssignment: true}); err != nil {
		t.Fatalf("expected valid loop definite assignment, got: %v", err)
	}
}
