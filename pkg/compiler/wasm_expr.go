// File: pkg/compiler/wasm_expr.go
package compiler

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func (ctx *fnContext) compileExpr(buf *bytes.Buffer, expr Expr) error {
	switch e := expr.(type) {
	case *MoveExpr:
		return ctx.compileExpr(buf, e.Value)
	case *CastExpr:
		if err := ctx.compileExpr(buf, e.Expr); err != nil {
			return err
		}
		srcType := ctx.inferExprType(e.Expr)
		dstType := e.TargetType.String()
		emitCastOp(buf, srcType, dstType)
		return nil
	case *IfExpr:
		if err := ctx.compileExpr(buf, e.Cond); err != nil {
			return err
		}
		resultVal := byte(valTypeVoid)
		if e.Type != nil {
			switch e.Type.String() {
			case "f32":
				resultVal = valTypeF32
			case "f64":
				resultVal = valTypeF64
			case "i64":
				resultVal = valTypeI64
			case "void":
				resultVal = valTypeVoid
			default:
				resultVal = valTypeI32
			}
		} else {
			resultVal = valTypeI32
		}
		ctx.openLabel(buf, 0x04)
		buf.WriteByte(resultVal)
		if err := ctx.compileExprArm(buf, e.Then); err != nil {
			return err
		}
		buf.WriteByte(0x05)
		if err := ctx.compileExprArm(buf, e.Else); err != nil {
			return err
		}
		ctx.closeLabel(buf)
		return nil
	case *LiteralExpr:
		switch e.Type.String() {
		case "i8", "u8", "i16", "u16", "i32", "u32", "untyped int":
			val, _ := strconv.ParseInt(e.Val, 0, 64)
			buf.WriteByte(0x41)
			writeSleb128(buf, int32(val))
		case "i64", "u64":
			val, err := strconv.ParseInt(e.Val, 0, 64)
			if err != nil {
				uval, _ := strconv.ParseUint(e.Val, 0, 64)
				val = int64(uval)
			}
			buf.WriteByte(0x42)
			writeSleb128_64(buf, val)
		case "f32", "untyped float":
			var val float32
			fmt.Sscanf(e.Val, "%f", &val)
			buf.WriteByte(0x43)
			bits := math.Float32bits(val)
			var b [4]byte
			binary.LittleEndian.PutUint32(b[:], bits)
			buf.Write(b[:])
		case "f64":
			var val float64
			fmt.Sscanf(e.Val, "%f", &val)
			buf.WriteByte(0x44)
			bits := math.Float64bits(val)
			var b [8]byte
			binary.LittleEndian.PutUint64(b[:], bits)
			buf.Write(b[:])
		case "bool":
			buf.WriteByte(0x41)
			if e.Val == "true" {
				writeSleb128(buf, 1)
			} else {
				writeSleb128(buf, 0)
			}
		case "none":
			hdr := ctx.allocLocal(valTypeI32)
			ctx.emitAlloc(buf, 8, hdr)
			buf.WriteByte(0x20)
			writeUleb128(buf, hdr)
			buf.WriteByte(0x41)
			writeSleb128(buf, 0)
			buf.WriteByte(0x36)
			writeUleb128(buf, 2)
			writeUleb128(buf, 0)
			buf.WriteByte(0x20)
			writeUleb128(buf, hdr)
		case "string":
			off := ctx.emitter.internString(e.Val)
			buf.WriteByte(0x41)
			writeSleb128(buf, int32(off))
		default:
			buf.WriteByte(0x41)
			writeSleb128(buf, 0)
		}

	case *UnaryExpr:
		if err := ctx.compileExpr(buf, e.Operand); err != nil {
			return err
		}
		switch e.Op {
		case "!":
			buf.WriteByte(0x45)
		case "-":
			switch ctx.inferExprType(e.Operand) {
			case "f32":
				buf.WriteByte(0x8c)
			case "f64":
				buf.WriteByte(0x9a)
			case "i64", "u64":
				buf.WriteByte(0x42)
				writeSleb128_64(buf, -1)
				buf.WriteByte(0x7e) // i64.mul
			default:
				buf.WriteByte(0x41)
				writeSleb128(buf, -1)
				buf.WriteByte(0x6c)
			}
		case "~":
			if ctx.inferExprType(e.Operand) == "i64" || ctx.inferExprType(e.Operand) == "u64" {
				buf.WriteByte(0x42)
				writeSleb128_64(buf, -1)
				buf.WriteByte(0x85) // i64.xor
			} else {
				buf.WriteByte(0x41)
				writeSleb128(buf, -1)
				buf.WriteByte(0x73)
			}
		}

	case *IdentExpr:
		localIdx, exists := ctx.locals[e.Name]
		if !exists {
			return fmt.Errorf("unknown variable %s", e.Name)
		}
		buf.WriteByte(0x20)
		writeUleb128(buf, localIdx)

	case *BinaryExpr:
		if (e.Op == "==" || e.Op == "!=") && (e.Left != nil && (e.OperandType != nil && e.OperandType.String() == "string")) {
			if err := ctx.compileExpr(buf, e.Left); err != nil {
				return err
			}
			if err := ctx.compileExpr(buf, e.Right); err != nil {
				return err
			}
			buf.WriteByte(0x10)
			writeUleb128(buf, ctx.emitter.fnIndices["__str_eq"])
			if e.Op == "!=" {
				buf.WriteByte(0x45)
			}
			return nil
		}

		if e.Op == "+" && (e.Type != nil && e.Type.String() == "string") {
			if err := ctx.compileExpr(buf, e.Left); err != nil {
				return err
			}
			if err := ctx.compileExpr(buf, e.Right); err != nil {
				return err
			}
			buf.WriteByte(0x10)
			writeUleb128(buf, ctx.emitter.fnIndices["__str_concat"])
			return nil
		}

		opType := ""
		if e.OperandType != nil {
			opType = e.OperandType.String()
		} else if e.Type != nil {
			opType = e.Type.String()
		} else if lt := ctx.inferExprType(e.Left); lt != "" {
			opType = lt
		}

		if err := ctx.compileExpr(buf, e.Left); err != nil {
			return err
		}
		if err := ctx.compileExpr(buf, e.Right); err != nil {
			return err
		}

		// Mixed-width arithmetic: when an operation is evaluated at a
		// different integer width than the right operand was emitted at
		// (for example `i32 << i64`, `i64 & i32`, or a literal shift
		// count), normalise the right operand to the operation width.
		// Without this, the Wasm validator sees e.g. i32/i64 on the same
		// operand stack slot for a type-specific opcode.
		if isIntegerWidth(opType) {
			rt := ctx.inferExprType(e.Right)
			emitWidthCoercion(buf, opType, rt)
		}

		switch opType {
		case "f32":
			switch e.Op {
			case "+":
				buf.WriteByte(0x92)
			case "-":
				buf.WriteByte(0x93)
			case "*":
				buf.WriteByte(0x94)
			case "/":
				buf.WriteByte(0x95)
			case "==":
				buf.WriteByte(0x5b)
			case "!=":
				buf.WriteByte(0x5c)
			case "<":
				buf.WriteByte(0x5d)
			case "<=":
				buf.WriteByte(0x5f)
			case ">":
				buf.WriteByte(0x5e)
			case ">=":
				buf.WriteByte(0x60)
			}
		case "f64":
			switch e.Op {
			case "+":
				buf.WriteByte(0xa0)
			case "-":
				buf.WriteByte(0xa1)
			case "*":
				buf.WriteByte(0xa2)
			case "/":
				buf.WriteByte(0xa3)
			case "==":
				buf.WriteByte(0x61)
			case "!=":
				buf.WriteByte(0x62)
			case "<":
				buf.WriteByte(0x63)
			case "<=":
				buf.WriteByte(0x65)
			case ">":
				buf.WriteByte(0x64)
			case ">=":
				buf.WriteByte(0x66)
			}
		case "i64":
			switch e.Op {
			case "+":
				buf.WriteByte(0x7c)
			case "-":
				buf.WriteByte(0x7d)
			case "*":
				buf.WriteByte(0x7e)
			case "/":
				buf.WriteByte(0x7f)
			case "%":
				buf.WriteByte(0x81)
			case "==":
				buf.WriteByte(0x51)
			case "!=":
				buf.WriteByte(0x52)
			case "<":
				buf.WriteByte(0x53)
			case "<=":
				buf.WriteByte(0x57)
			case ">":
				buf.WriteByte(0x55)
			case ">=":
				buf.WriteByte(0x59)
			case "&":
				buf.WriteByte(0x83)
			case "|":
				buf.WriteByte(0x84)
			case "^":
				buf.WriteByte(0x85)
			case "<<":
				buf.WriteByte(0x86)
			case ">>":
				buf.WriteByte(0x87)
			}
		case "u64":
			switch e.Op {
			case "+":
				buf.WriteByte(0x7c)
			case "-":
				buf.WriteByte(0x7d)
			case "*":
				buf.WriteByte(0x7e)
			case "/":
				buf.WriteByte(0x80)
			case "%":
				buf.WriteByte(0x82)
			case "==":
				buf.WriteByte(0x51)
			case "!=":
				buf.WriteByte(0x52)
			case "<":
				buf.WriteByte(0x54)
			case "<=":
				buf.WriteByte(0x58)
			case ">":
				buf.WriteByte(0x56)
			case ">=":
				buf.WriteByte(0x5a)
			case "&":
				buf.WriteByte(0x83)
			case "|":
				buf.WriteByte(0x84)
			case "^":
				buf.WriteByte(0x85)
			case "<<":
				buf.WriteByte(0x86)
			case ">>":
				buf.WriteByte(0x88)
			}
		default:
			switch e.Op {
			case "+":
				buf.WriteByte(0x6a)
			case "-":
				buf.WriteByte(0x6b)
			case "*":
				buf.WriteByte(0x6c)
			case "/":
				if opType == "u32" || opType == "u16" || opType == "u8" {
					buf.WriteByte(0x6e)
				} else {
					buf.WriteByte(0x6d)
				}
			case "%":
				if opType == "u32" || opType == "u16" || opType == "u8" {
					buf.WriteByte(0x70)
				} else {
					buf.WriteByte(0x6f)
				}
			case "==":
				buf.WriteByte(0x46)
			case "!=":
				buf.WriteByte(0x47)
			case "<":
				if opType == "u32" || opType == "u16" || opType == "u8" {
					buf.WriteByte(0x49)
				} else {
					buf.WriteByte(0x48)
				}
			case "<=":
				if opType == "u32" || opType == "u16" || opType == "u8" {
					buf.WriteByte(0x4d)
				} else {
					buf.WriteByte(0x4c)
				}
			case ">":
				if opType == "u32" || opType == "u16" || opType == "u8" {
					buf.WriteByte(0x4b)
				} else {
					buf.WriteByte(0x4a)
				}
			case ">=":
				if opType == "u32" || opType == "u16" || opType == "u8" {
					buf.WriteByte(0x4f)
				} else {
					buf.WriteByte(0x4e)
				}
			case "&&", "&":
				buf.WriteByte(0x71)
			case "||", "|":
				buf.WriteByte(0x72)
			case "^":
				buf.WriteByte(0x73)
			case "<<":
				buf.WriteByte(0x74)
			case ">>":
				if opType == "u32" || opType == "u16" || opType == "u8" {
					buf.WriteByte(0x76)
				} else {
					buf.WriteByte(0x75)
				}
			}
		}

	case *IndexExpr:
		targetLocal := ctx.allocLocal(valTypeI32)
		if err := ctx.compileExpr(buf, e.Target); err != nil {
			return err
		}
		emitRawSetLocal(buf, targetLocal)

		idxLocal := ctx.allocLocal(valTypeI32)
		if err := ctx.compileExpr(buf, e.Index); err != nil {
			return err
		}
		emitRawSetLocal(buf, idxLocal)

		if st, isSlice := e.TargetType.(SliceType); isSlice {
			lenLocal := ctx.allocLocal(valTypeI32)
			emitRawGetLocal(buf, targetLocal)
			emitI32Load(buf, 4, 2)
			emitRawSetLocal(buf, lenLocal)
			ctx.emitBoundsCheck(buf, idxLocal, lenLocal)

			width, loadOp, _, align := sliceElemInfo(st.Elem)
			emitRawGetLocal(buf, targetLocal)
			emitI32Load(buf, 0, 2)
			emitRawGetLocal(buf, idxLocal)
			if width != 1 {
				emitRawConstI32(buf, width)
				buf.WriteByte(0x6c) // i32.mul
			}
			buf.WriteByte(0x6a) // i32.add
			buf.WriteByte(loadOp)
			writeUleb128(buf, align)
			writeUleb128(buf, 0)
			return nil
		} else if _, isStr := e.TargetType.(StringType); isStr {
			lenLocal := ctx.allocLocal(valTypeI32)
			emitRawGetLocal(buf, targetLocal)
			emitI32Load(buf, 4, 2)
			emitRawSetLocal(buf, lenLocal)
			ctx.emitBoundsCheck(buf, idxLocal, lenLocal)

			emitRawGetLocal(buf, targetLocal)
			emitI32Load(buf, 0, 2)
			emitRawGetLocal(buf, idxLocal)
			buf.WriteByte(0x6a)
			buf.WriteByte(0x2d)
			writeUleb128(buf, 0)
			writeUleb128(buf, 0)
			return nil
		} else if at, isArr := e.TargetType.(ArrayType); isArr {
			ctx.emitConstantBoundsCheck(buf, idxLocal, int32(at.Size))
			width, loadOp, _, align := sliceElemInfo(at.Elem)
			emitRawGetLocal(buf, targetLocal)
			emitRawGetLocal(buf, idxLocal)
			if width != 1 {
				emitRawConstI32(buf, width)
				buf.WriteByte(0x6c) // i32.mul
			}
			buf.WriteByte(0x6a) // i32.add
			buf.WriteByte(loadOp)
			writeUleb128(buf, align)
			writeUleb128(buf, 0)
			return nil
		}
		emitRawGetLocal(buf, targetLocal)
		emitRawGetLocal(buf, idxLocal)
		buf.WriteByte(0x41)
		writeSleb128(buf, 4)
		buf.WriteByte(0x6c)
		buf.WriteByte(0x6a)
		buf.WriteByte(0x28)
		writeUleb128(buf, 2)
		writeUleb128(buf, 0)

	case *MemberExpr:
		if e.Member == "ptr" {
			if _, ok := e.TargetType.(ArrayType); ok {
				return ctx.compileExpr(buf, e.Target)
			}
			if err := ctx.compileExpr(buf, e.Target); err != nil {
				return err
			}
			buf.WriteByte(0x28)
			writeUleb128(buf, 2)
			writeUleb128(buf, 0)
			return nil
		}
		if e.Member == "len" {
			if arr, ok := e.TargetType.(ArrayType); ok {
				buf.WriteByte(0x41)
				writeSleb128(buf, int32(arr.Size))
				return nil
			}
			if err := ctx.compileExpr(buf, e.Target); err != nil {
				return err
			}
			buf.WriteByte(0x28)
			writeUleb128(buf, 2)
			writeUleb128(buf, 4)
			return nil
		}
		if e.Member == "cap" {
			if arr, ok := e.TargetType.(ArrayType); ok {
				buf.WriteByte(0x41)
				writeSleb128(buf, int32(arr.Size))
				return nil
			}
			if err := ctx.compileExpr(buf, e.Target); err != nil {
				return err
			}
			buf.WriteByte(0x28)
			writeUleb128(buf, 2)
			writeUleb128(buf, 8)
			return nil
		}

		if targetId, ok := e.Target.(*IdentExpr); ok {
			if variants, ok := ctx.emitter.enums[targetId.Name]; ok {
				for tagIdx, v := range variants {
					if v.Name == e.Member {
						enumHdr := ctx.allocLocal(valTypeI32)
						ctx.emitAlloc(buf, 4, enumHdr)
						buf.WriteByte(0x20)
						writeUleb128(buf, enumHdr)
						buf.WriteByte(0x41)
						writeSleb128(buf, int32(tagIdx))
						buf.WriteByte(0x36)
						writeUleb128(buf, 2)
						writeUleb128(buf, 0)
						buf.WriteByte(0x20)
						writeUleb128(buf, enumHdr)
						return nil
					}
				}
			}
		}

		structName := e.TargetType.String()
		meta, ok := ctx.emitter.structs[structName]
		if !ok {
			return fmt.Errorf("unknown struct type %s", structName)
		}
		fieldKey := memberFieldKey(e)
		offset, ok := meta.fieldOffsets[fieldKey]
		if !ok {
			return fmt.Errorf("unknown field %s on struct %s", fieldKey, structName)
		}
		fieldType := meta.fieldTypes[fieldKey]
		if ctx.isInlineAggregate(fieldType) {
			// Compound-valued field (nested struct or fixed array): return a
			// pointer into the owner's inline storage, not a scalar load.
			if err := ctx.compileExpr(buf, e.Target); err != nil {
				return err
			}
			if offset != 0 {
				buf.WriteByte(0x41)
				writeSleb128(buf, int32(offset))
				buf.WriteByte(0x6a)
			}
			return nil
		}
		if err := ctx.compileExpr(buf, e.Target); err != nil {
			return err
		}
		loadOp, _, loadAl := fieldLoadStoreInfo(fieldType)
		buf.WriteByte(loadOp)
		writeUleb128(buf, loadAl)
		writeUleb128(buf, uint32(offset))

	case *SliceSubExpr:
		// Determine element width and header size from the target type.
		// A string is {ptr, len} = 8 bytes with byte elements (width 1).
		// A []T is {ptr, len, cap} = 12 bytes with element width sizeof(T).
		// For []T we currently assume 4-byte elements; this matches the
		// ArrayInitExpr lowering and covers i32/f32/bool. Widen to 8 when
		// i64/f64 element slices are added.
		elemWidth := int32(1)
		hdrSize := int32(8)
		isSlice := false
		if e.TargetType != nil {
			switch tt := e.TargetType.(type) {
			case StringType:
				elemWidth = 1
				hdrSize = 8
				isSlice = false
			case SliceType:
				elemWidth = 4
				hdrSize = 12
				isSlice = true
				if tt.Elem != nil {
					switch tt.Elem.String() {
					case "i64", "u64", "f64":
						elemWidth = 8
					}
				}
			case ArrayType:
				elemWidth = 4
				hdrSize = 12
				isSlice = true
				if tt.Elem != nil {
					switch tt.Elem.String() {
					case "i64", "u64", "f64":
						elemWidth = 8
					}
				}
			}
		}

		targetLocal := ctx.allocLocal(valTypeI32)
		if err := ctx.compileExpr(buf, e.Target); err != nil {
			return err
		}
		buf.WriteByte(0x21)
		writeUleb128(buf, targetLocal)

		startLocal := ctx.allocLocal(valTypeI32)
		if err := ctx.compileExpr(buf, e.Start); err != nil {
			return err
		}
		buf.WriteByte(0x21)
		writeUleb128(buf, startLocal)

		endLocal := ctx.allocLocal(valTypeI32)
		if err := ctx.compileExpr(buf, e.End); err != nil {
			return err
		}
		buf.WriteByte(0x21)
		writeUleb128(buf, endLocal)

		// Enforce 0 <= start <= end <= len with unsigned comparisons.
		// Without this, a slice expression could fabricate a header whose
		// length reaches outside the backing storage, defeating the index
		// bounds check performed on later element accesses.
		var lenLocal uint32
		switch tt := e.TargetType.(type) {
		case StringType, SliceType:
			lenLocal = ctx.allocLocal(valTypeI32)
			emitRawGetLocal(buf, targetLocal)
			emitI32Load(buf, 4, 2)
			emitRawSetLocal(buf, lenLocal)
		case ArrayType:
			lenLocal = ctx.allocLocal(valTypeI32)
			emitRawConstI32(buf, int32(tt.Size))
			emitRawSetLocal(buf, lenLocal)
		}
		if lenLocal != 0 {
			ctx.emitSliceBoundsCheck(buf, startLocal, endLocal, lenLocal)
		}

		hdrLocal := ctx.allocLocal(valTypeI32)
		ctx.emitAlloc(buf, hdrSize, hdrLocal)

		// hdr[0] = target.ptr + start * elemWidth
		buf.WriteByte(0x20)
		writeUleb128(buf, hdrLocal)
		buf.WriteByte(0x20)
		writeUleb128(buf, targetLocal)
		buf.WriteByte(0x28)
		writeUleb128(buf, 2)
		writeUleb128(buf, 0)
		buf.WriteByte(0x20)
		writeUleb128(buf, startLocal)
		buf.WriteByte(0x41)
		writeSleb128(buf, elemWidth)
		buf.WriteByte(0x6c)
		buf.WriteByte(0x6a)
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 0)

		// hdr[4] = end - start  (len)
		buf.WriteByte(0x20)
		writeUleb128(buf, hdrLocal)
		buf.WriteByte(0x20)
		writeUleb128(buf, endLocal)
		buf.WriteByte(0x20)
		writeUleb128(buf, startLocal)
		buf.WriteByte(0x6b)
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 4)

		// For []T only: hdr[8] = cap = end - start
		if isSlice {
			buf.WriteByte(0x20)
			writeUleb128(buf, hdrLocal)
			buf.WriteByte(0x20)
			writeUleb128(buf, endLocal)
			buf.WriteByte(0x20)
			writeUleb128(buf, startLocal)
			buf.WriteByte(0x6b)
			buf.WriteByte(0x36)
			writeUleb128(buf, 2)
			writeUleb128(buf, 8)
		}

		buf.WriteByte(0x20)
		writeUleb128(buf, hdrLocal)

	case *ArrayInitExpr:
		elemSize := 4
		storeOp := byte(0x36)
		storeAlign := uint32(2)
		if e.Elem != nil {
			elemSize = e.Elem.ByteSize()
			if elemSize < 1 {
				elemSize = 4
			}
			_, storeOp, storeAlign = fieldLoadStoreInfo(e.Elem)
		}
		arrayCount := e.Size
		if arrayCount < len(e.Elements) {
			arrayCount = len(e.Elements)
		}
		if arrayCount < 0 {
			arrayCount = 0
		}
		totalSize := int32(arrayCount * elemSize)
		baseLocal := ctx.allocLocal(valTypeI32)
		ctx.emitAlloc(buf, totalSize, baseLocal)
		if totalSize > 0 {
			// Zero-fill the whole declared array before storing any explicit
			// initializers, so omitted tail elements are deterministic.
			emitRawGetLocal(buf, baseLocal)
			emitRawConstI32(buf, 0)
			emitRawConstI32(buf, totalSize)
			buf.WriteByte(0xfc)
			writeUleb128(buf, 0x0b) // memory.fill
			writeUleb128(buf, 0x00)
		}

		for i, el := range e.Elements {
			buf.WriteByte(0x20)
			writeUleb128(buf, baseLocal)
			if err := ctx.compileExpr(buf, el); err != nil {
				return err
			}
			buf.WriteByte(storeOp)
			writeUleb128(buf, storeAlign)
			writeUleb128(buf, uint32(i*elemSize))
		}

		buf.WriteByte(0x20)
		writeUleb128(buf, baseLocal)

	case *SliceInitExpr:
		width := int32(4)
		storeOp := byte(0x36)
		storeAlign := uint32(2)
		if e.Elem != nil {
			width, _, storeOp, storeAlign = sliceElemInfo(e.Elem)
		}
		elemCount := len(e.Elements)
		capCount := elemCount
		if capCount < 4 {
			capCount = 4
		}
		dataLocal := ctx.allocLocal(valTypeI32)
		ctx.emitAlloc(buf, int32(capCount)*width, dataLocal)

		for i, el := range e.Elements {
			buf.WriteByte(0x20)
			writeUleb128(buf, dataLocal)
			if err := ctx.compileExpr(buf, el); err != nil {
				return err
			}
			buf.WriteByte(storeOp)
			writeUleb128(buf, storeAlign)
			writeUleb128(buf, uint32(int32(i)*width))
		}

		headerLocal := ctx.allocLocal(valTypeI32)
		ctx.emitAlloc(buf, 12, headerLocal)

		buf.WriteByte(0x20)
		writeUleb128(buf, headerLocal)
		buf.WriteByte(0x20)
		writeUleb128(buf, dataLocal)
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 0)

		buf.WriteByte(0x20)
		writeUleb128(buf, headerLocal)
		buf.WriteByte(0x41)
		writeSleb128(buf, int32(elemCount))
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 4)

		buf.WriteByte(0x20)
		writeUleb128(buf, headerLocal)
		buf.WriteByte(0x41)
		writeSleb128(buf, int32(capCount))
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 8)

		buf.WriteByte(0x20)
		writeUleb128(buf, headerLocal)

	case *ArrayToSliceExpr:
		arrLocal := ctx.allocLocal(valTypeI32)
		if err := ctx.compileExpr(buf, e.Value); err != nil {
			return err
		}
		buf.WriteByte(0x21)
		writeUleb128(buf, arrLocal)

		hdrLocal := ctx.allocLocal(valTypeI32)
		ctx.emitAlloc(buf, 12, hdrLocal)

		buf.WriteByte(0x20)
		writeUleb128(buf, hdrLocal)
		buf.WriteByte(0x20)
		writeUleb128(buf, arrLocal)
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 0)

		buf.WriteByte(0x20)
		writeUleb128(buf, hdrLocal)
		buf.WriteByte(0x41)
		writeSleb128(buf, int32(e.ArrayType.Size))
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 4)

		buf.WriteByte(0x20)
		writeUleb128(buf, hdrLocal)
		buf.WriteByte(0x41)
		writeSleb128(buf, int32(e.ArrayType.Size))
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 8)

		buf.WriteByte(0x20)
		writeUleb128(buf, hdrLocal)

	case *StructInitExpr:
		meta, ok := ctx.emitter.structs[e.Name]
		if !ok {
			return fmt.Errorf("unknown struct %s in init", e.Name)
		}
		structBase := ctx.allocLocal(valTypeI32)
		ctx.emitAlloc(buf, int32(meta.totalSize), structBase)

		for _, f := range e.Fields {
			offset := meta.fieldOffsets[f.Name]
			fieldType := meta.fieldTypes[f.Name]
			if ctx.isInlineAggregate(fieldType) {
				// mem.copy(structBase+offset, src_ptr, sizeofInline).
				// Stack order: [dst, src, len] then memory.copy.
				buf.WriteByte(0x20)
				writeUleb128(buf, structBase)
				if offset != 0 {
					buf.WriteByte(0x41)
					writeSleb128(buf, int32(offset))
					buf.WriteByte(0x6a)
				}
				if err := ctx.compileExpr(buf, f.Val); err != nil {
					return err
				}
				buf.WriteByte(0x41)
				writeSleb128(buf, int32(ctx.emitter.sizeofInline(fieldType)))
				ctx.emitMemoryCopy(buf)
				continue
			}
			buf.WriteByte(0x20)
			writeUleb128(buf, structBase)
			if err := ctx.compileExpr(buf, f.Val); err != nil {
				return err
			}
			_, storeOp, storeAl := fieldLoadStoreInfo(fieldType)
			buf.WriteByte(storeOp)
			writeUleb128(buf, storeAl)
			writeUleb128(buf, uint32(offset))
		}

		buf.WriteByte(0x20)
		writeUleb128(buf, structBase)

	case *TupleExpr:
		offset := 0
		type tupFieldInfo struct {
			t       UbeType
			offset  int
			storeOp byte
			align   uint32
		}
		var infos []tupFieldInfo
		for i, el := range e.Elems {
			var t UbeType
			if i < len(e.Types) {
				t = e.Types[i]
			} else {
				if inferred := ctx.inferExprType(el); inferred != "" {
					t = typeFromString(inferred)
				}
			}
			sz := 4
			al := uint32(2)
			storeOp := byte(0x36)
			if t != nil {
				_, storeOp, al = fieldLoadStoreInfo(t)
				if t.ByteSize() > 4 {
					sz = t.ByteSize()
					offset = alignUpInt(offset, t.Align())
				}
			}
			infos = append(infos, tupFieldInfo{t: t, offset: offset, storeOp: storeOp, align: al})
			offset += sz
		}
		totalSize := alignUpInt(offset, 4)
		if totalSize < 4 {
			totalSize = 4
		}
		tupBase := ctx.allocLocal(valTypeI32)
		ctx.emitAlloc(buf, int32(totalSize), tupBase)
		for i, el := range e.Elems {
			buf.WriteByte(0x20)
			writeUleb128(buf, tupBase)
			if err := ctx.compileExpr(buf, el); err != nil {
				return err
			}
			buf.WriteByte(infos[i].storeOp)
			writeUleb128(buf, infos[i].align)
			writeUleb128(buf, uint32(infos[i].offset))
		}
		buf.WriteByte(0x20)
		writeUleb128(buf, tupBase)

	case *PromoteExpr:
		valLocal := ctx.allocLocal(valTypeI32)
		if err := ctx.compileExpr(buf, e.Value); err != nil {
			return err
		}
		emitRawSetLocal(buf, valLocal)

		switch t := e.Type.(type) {
		case SliceType:
			width, _, _, _ := sliceElemInfo(t.Elem)
			if width <= 0 {
				width = 4
			}
			newHdr := ctx.allocLocal(valTypeI32)
			newBuf := ctx.allocLocal(valTypeI32)
			capBytes := ctx.allocLocal(valTypeI32)
			lenBytes := ctx.allocLocal(valTypeI32)

			emitRawGetLocal(buf, valLocal)
			emitI32Load(buf, 8, 2)
			emitRawConstI32(buf, width)
			buf.WriteByte(0x6c)
			emitRawSetLocal(buf, capBytes)

			ctx.emitAllocHeapDyn(buf, capBytes, newBuf)

			emitRawGetLocal(buf, valLocal)
			emitI32Load(buf, 4, 2)
			emitRawConstI32(buf, width)
			buf.WriteByte(0x6c)
			emitRawSetLocal(buf, lenBytes)

			emitRawGetLocal(buf, newBuf)
			emitRawGetLocal(buf, valLocal)
			emitI32Load(buf, 0, 2)
			emitRawGetLocal(buf, lenBytes)
			ctx.emitMemoryCopy(buf)

			ctx.emitAllocHeap(buf, 12, newHdr)
			emitRawGetLocal(buf, newHdr)
			emitRawGetLocal(buf, newBuf)
			emitI32Store(buf, 0, 2)
			emitRawGetLocal(buf, newHdr)
			emitRawGetLocal(buf, valLocal)
			emitI32Load(buf, 4, 2)
			emitI32Store(buf, 4, 2)
			emitRawGetLocal(buf, newHdr)
			emitRawGetLocal(buf, valLocal)
			emitI32Load(buf, 8, 2)
			emitI32Store(buf, 8, 2)
			emitRawGetLocal(buf, newHdr)

		case StringType:
			newHdr := ctx.allocLocal(valTypeI32)
			newBuf := ctx.allocLocal(valTypeI32)
			lenLocal := ctx.allocLocal(valTypeI32)

			emitRawGetLocal(buf, valLocal)
			emitI32Load(buf, 4, 2)
			emitRawSetLocal(buf, lenLocal)

			ctx.emitAllocHeapDyn(buf, lenLocal, newBuf)
			emitRawGetLocal(buf, newBuf)
			emitRawGetLocal(buf, valLocal)
			emitI32Load(buf, 0, 2)
			emitRawGetLocal(buf, lenLocal)
			ctx.emitMemoryCopy(buf)

			ctx.emitAllocHeap(buf, 8, newHdr)
			emitRawGetLocal(buf, newHdr)
			emitRawGetLocal(buf, newBuf)
			emitI32Store(buf, 0, 2)
			emitRawGetLocal(buf, newHdr)
			emitRawGetLocal(buf, lenLocal)
			emitI32Store(buf, 4, 2)
			emitRawGetLocal(buf, newHdr)

		case CustomType:
			if meta, ok := ctx.emitter.structs[t.Name]; ok {
				copySize := int32(meta.totalSize)
				newPtr := ctx.allocLocal(valTypeI32)
				ctx.emitAllocHeap(buf, copySize, newPtr)
				emitRawGetLocal(buf, newPtr)
				emitRawGetLocal(buf, valLocal)
				emitRawConstI32(buf, copySize)
				ctx.emitMemoryCopy(buf)
				emitRawGetLocal(buf, newPtr)
			} else {
				emitRawGetLocal(buf, valLocal)
			}

		case ArrayType:
			copySize := int32(t.ByteSize())
			newPtr := ctx.allocLocal(valTypeI32)
			ctx.emitAllocHeap(buf, copySize, newPtr)
			emitRawGetLocal(buf, newPtr)
			emitRawGetLocal(buf, valLocal)
			emitRawConstI32(buf, copySize)
			ctx.emitMemoryCopy(buf)
			emitRawGetLocal(buf, newPtr)

		case StringBuilderType:
			oldHdrLocal := ctx.allocLocal(valTypeI32)
			emitRawGetLocal(buf, valLocal)
			emitRawSetLocal(buf, oldHdrLocal)

			newHdrLocal := ctx.allocLocal(valTypeI32)
			ctx.emitAllocHeap(buf, 12, newHdrLocal)

			curPtrLocal := ctx.allocLocal(valTypeI32)
			curLenLocal := ctx.allocLocal(valTypeI32)
			curCapLocal := ctx.allocLocal(valTypeI32)

			emitRawGetLocal(buf, oldHdrLocal)
			emitI32Load(buf, 0, 2)
			emitRawSetLocal(buf, curPtrLocal)

			emitRawGetLocal(buf, oldHdrLocal)
			emitI32Load(buf, 4, 2)
			emitRawSetLocal(buf, curLenLocal)

			emitRawGetLocal(buf, oldHdrLocal)
			emitI32Load(buf, 8, 2)
			emitRawSetLocal(buf, curCapLocal)

			newBufLocal := ctx.allocLocal(valTypeI32)
			ctx.emitAllocHeapDyn(buf, curCapLocal, newBufLocal)

			emitRawGetLocal(buf, newBufLocal)
			emitRawGetLocal(buf, curPtrLocal)
			emitRawGetLocal(buf, curLenLocal)
			ctx.emitMemoryCopy(buf)

			emitRawGetLocal(buf, newHdrLocal)
			emitRawGetLocal(buf, newBufLocal)
			emitI32Store(buf, 0, 2)

			emitRawGetLocal(buf, newHdrLocal)
			emitRawGetLocal(buf, curLenLocal)
			emitI32Store(buf, 4, 2)

			emitRawGetLocal(buf, newHdrLocal)
			emitRawGetLocal(buf, curCapLocal)
			emitI32Store(buf, 8, 2)

			emitRawGetLocal(buf, newHdrLocal)

		default:
			emitRawGetLocal(buf, valLocal)
		}

		if ctx.emitter.memTrace {
			sizeEst := int32(16)
			if e.Type != nil {
				sz := e.Type.ByteSize()
				if sz > 0 {
					sizeEst = int32(sz)
				}
			}
			emitI32Const(buf, sizeEst)
			emitCallIdx(buf, ctx.emitter.traceImports["arena_promote"])
		}

	case *ArenaExpr:
		savedLocal := ctx.allocLocal(valTypeI32)
		buf.WriteByte(0x23)
		writeUleb128(buf, 0)
		buf.WriteByte(0x21)
		writeUleb128(buf, savedLocal)
		ctx.arenaUnwindLocals = append(ctx.arenaUnwindLocals, savedLocal)

		ctx.pushDeferScope()
		terminated := false
		hasResult := e.Type != nil && e.Type.String() != "void" && len(e.Body.Stmts) > 0
		var resLocal uint32
		if hasResult {
			resWasm := wasmTypeOrDefault(e.Type)
			resLocal = ctx.allocLocal(resWasm)
		}

		for i, stmt := range e.Body.Stmts {
			if hasResult && i == len(e.Body.Stmts)-1 {
				es, ok := stmt.(*ExprStmt)
				if !ok {
					ctx.popDeferScope()
					return fmt.Errorf("%s: arena expression's last statement must be an expression", stmt.Loc())
				}
				if err := ctx.compileExpr(buf, es.Expr); err != nil {
					ctx.popDeferScope()
					return err
				}
				buf.WriteByte(0x21)
				writeUleb128(buf, resLocal)
				break
			}
			if err := ctx.compileStmt(buf, stmt); err != nil {
				ctx.popDeferScope()
				return err
			}
			if stmtTerminated(stmt) {
				terminated = true
				break
			}
		}
		if !terminated {
			ctx.emitCurrentScopeDefers(buf)
		}
		ctx.popDeferScope()

		buf.WriteByte(0x20)
		writeUleb128(buf, savedLocal)
		buf.WriteByte(0x24)
		writeUleb128(buf, 0)
		if len(ctx.arenaUnwindLocals) > 0 {
			ctx.arenaUnwindLocals = ctx.arenaUnwindLocals[:len(ctx.arenaUnwindLocals)-1]
		}

		if hasResult {
			buf.WriteByte(0x20)
			writeUleb128(buf, resLocal)
		}

	case *TraitCoerceExpr:
		fatLocal := ctx.allocLocal(valTypeI32)
		ctx.emitAlloc(buf, 8, fatLocal)

		buf.WriteByte(0x20)
		writeUleb128(buf, fatLocal)
		if err := ctx.compileExpr(buf, e.Value); err != nil {
			return err
		}
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 0)

		typeID := ctx.emitter.typeIDs[e.Concrete.String()]
		buf.WriteByte(0x20)
		writeUleb128(buf, fatLocal)
		buf.WriteByte(0x41)
		writeSleb128(buf, typeID)
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 4)

		buf.WriteByte(0x20)
		writeUleb128(buf, fatLocal)

	case *TryExpr:
		okType := unwrapBindingType(ctx.exprStaticType(e.Operand))
		resWasm := wasmTypeForUbe(okType)
		resLocal := ctx.allocLocal(valTypeI32)
		if err := ctx.compileExpr(buf, e.Operand); err != nil {
			return err
		}
		buf.WriteByte(0x21)
		writeUleb128(buf, resLocal)

		buf.WriteByte(0x20)
		writeUleb128(buf, resLocal)
		buf.WriteByte(0x28)
		writeUleb128(buf, 2)
		writeUleb128(buf, 0)
		buf.WriteByte(0x45)
		buf.WriteByte(0x04)
		buf.WriteByte(valTypeVoid)

		ctx.emitAllDefers(buf)

		buf.WriteByte(0x20)
		writeUleb128(buf, resLocal)
		buf.WriteByte(0x0f)
		buf.WriteByte(0x0b)

		buf.WriteByte(0x20)
		writeUleb128(buf, resLocal)
		switch resWasm {
		case valTypeF32:
			buf.WriteByte(0x2a) // f32.load
			writeUleb128(buf, 2)
			writeUleb128(buf, 4)
		case valTypeF64:
			buf.WriteByte(0x2b) // f64.load
			writeUleb128(buf, 3)
			writeUleb128(buf, 4)
		case valTypeI64:
			buf.WriteByte(0x29) // i64.load
			writeUleb128(buf, 3)
			writeUleb128(buf, 4)
		default:
			buf.WriteByte(0x28) // i32.load
			writeUleb128(buf, 2)
			writeUleb128(buf, 4)
		}

	case *OrElseExpr:
		resWasm := byte(valTypeI32)
		switch ctx.inferExprType(e.Fallback) {
		case "f32":
			resWasm = valTypeF32
		case "f64":
			resWasm = valTypeF64
		case "i64", "u64":
			resWasm = valTypeI64
		}

		optLocal := ctx.allocLocal(valTypeI32)
		if err := ctx.compileExpr(buf, e.Primary); err != nil {
			return err
		}
		buf.WriteByte(0x21)
		writeUleb128(buf, optLocal)

		resLocal := ctx.allocLocal(resWasm)

		buf.WriteByte(0x20)
		writeUleb128(buf, optLocal)
		buf.WriteByte(0x28)
		writeUleb128(buf, 2)
		writeUleb128(buf, 0)
		buf.WriteByte(0x04)
		buf.WriteByte(valTypeVoid)

		buf.WriteByte(0x20)
		writeUleb128(buf, optLocal)
		switch resWasm {
		case valTypeF32:
			buf.WriteByte(0x2a) // f32.load
			writeUleb128(buf, 2)
			writeUleb128(buf, 4)
		case valTypeF64:
			buf.WriteByte(0x2b) // f64.load
			writeUleb128(buf, 3)
			writeUleb128(buf, 4)
		case valTypeI64:
			buf.WriteByte(0x29) // i64.load
			writeUleb128(buf, 3)
			writeUleb128(buf, 4)
		default:
			buf.WriteByte(0x28) // i32.load
			writeUleb128(buf, 2)
			writeUleb128(buf, 4)
		}
		buf.WriteByte(0x21)
		writeUleb128(buf, resLocal)

		buf.WriteByte(0x05)

		if err := ctx.compileExpr(buf, e.Fallback); err != nil {
			return err
		}
		buf.WriteByte(0x21)
		writeUleb128(buf, resLocal)

		buf.WriteByte(0x0b)

		buf.WriteByte(0x20)
		writeUleb128(buf, resLocal)

	case *ErrorExpr:
		errLocal := ctx.allocLocal(valTypeI32)
		ctx.emitAlloc(buf, 8, errLocal)

		buf.WriteByte(0x20)
		writeUleb128(buf, errLocal)
		buf.WriteByte(0x41)
		writeSleb128(buf, 0)
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 0)

		buf.WriteByte(0x20)
		writeUleb128(buf, errLocal)
		if err := ctx.compileExpr(buf, e.Arg); err != nil {
			return err
		}
		buf.WriteByte(0x36)
		writeUleb128(buf, 2)
		writeUleb128(buf, 4)

		buf.WriteByte(0x20)
		writeUleb128(buf, errLocal)

	case *InterpolatedStringExpr:
		resHdr := ctx.allocLocal(valTypeI32)
		emptyOff := ctx.emitter.internString("")
		buf.WriteByte(0x41)
		writeSleb128(buf, int32(emptyOff))
		buf.WriteByte(0x21)
		writeUleb128(buf, resHdr)

		for _, p := range e.Parts {
			buf.WriteByte(0x20)
			writeUleb128(buf, resHdr)
			if err := ctx.compileStringPart(buf, p); err != nil {
				return err
			}
			buf.WriteByte(0x10)
			writeUleb128(buf, ctx.emitter.fnIndices["__str_concat"])
			buf.WriteByte(0x21)
			writeUleb128(buf, resHdr)
		}
		buf.WriteByte(0x20)
		writeUleb128(buf, resHdr)

	case *CallExpr:
		if handled, err := ctx.compileSpecialCall(buf, e); handled {
			return err
		}
		if mem, ok := e.Callee.(*MemberExpr); ok {
			if targetId, ok := mem.Target.(*IdentExpr); ok {
				if variants, ok := ctx.emitter.enums[targetId.Name]; ok {
					for tagIdx, v := range variants {
						if v.Name == mem.Member {
							size := 4 + len(e.Args)*4
							enumHdr := ctx.allocLocal(valTypeI32)
							ctx.emitAlloc(buf, int32(size), enumHdr)

							buf.WriteByte(0x20)
							writeUleb128(buf, enumHdr)
							buf.WriteByte(0x41)
							writeSleb128(buf, int32(tagIdx))
							buf.WriteByte(0x36)
							writeUleb128(buf, 2)
							writeUleb128(buf, 0)

							for aIdx, arg := range e.Args {
								buf.WriteByte(0x20)
								writeUleb128(buf, enumHdr)
								if err := ctx.compileExpr(buf, arg); err != nil {
									return err
								}
								storeOp := byte(0x36)
								storeAl := uint32(2)
								if aIdx < len(v.Types) && v.Types[aIdx] != nil {
									switch v.Types[aIdx].String() {
									case "f32":
										storeOp = 0x38
									case "f64":
										storeOp = 0x39
										storeAl = 3
									case "i64", "u64":
										storeOp = 0x37
										storeAl = 3
									}
								}
								buf.WriteByte(storeOp)
								writeUleb128(buf, storeAl)
								writeUleb128(buf, uint32(4+aIdx*4))
							}

							buf.WriteByte(0x20)
							writeUleb128(buf, enumHdr)
							return nil
						}
					}
				}
			}
		}

		if mem, ok := e.Callee.(*MemberExpr); ok {
			if _, isSlice := mem.TargetType.(SliceType); isSlice {
				switch mem.Member {
				case "resize":
					if len(e.Args) != 1 {
						return nil
					}
					width := int32(4)
					if st, isSlice := mem.TargetType.(SliceType); isSlice {
						width, _, _, _ = sliceElemInfo(st.Elem)
					}

					slLocal := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					buf.WriteByte(0x21)
					writeUleb128(buf, slLocal)

					newLenL := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
						return err
					}
					buf.WriteByte(0x21)
					writeUleb128(buf, newLenL)

					oldLenL := ctx.allocLocal(valTypeI32)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)
					buf.WriteByte(0x21)
					writeUleb128(buf, oldLenL)

					// if newLen > cap { grow }
					newCapL := ctx.allocLocal(valTypeI32)
					newSizeL := ctx.allocLocal(valTypeI32)
					newBufL := ctx.allocLocal(valTypeI32)

					buf.WriteByte(0x20)
					writeUleb128(buf, newLenL)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 8)
					buf.WriteByte(0x4b) // i32.gt_u
					buf.WriteByte(0x04) // if
					buf.WriteByte(valTypeVoid)

					// newCap = select(newLen, cap*2+8, newLen > cap*2+8)
					// Wasm select returns the first value when the
					// condition is true, so the true value (newLen) is
					// pushed first and the false value (cap*2+8) second.
					buf.WriteByte(0x20)
					writeUleb128(buf, newLenL)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 8)
					buf.WriteByte(0x41)
					writeSleb128(buf, 2)
					buf.WriteByte(0x6c)
					buf.WriteByte(0x41)
					writeSleb128(buf, 8)
					buf.WriteByte(0x6a)
					//   condition: newLen > cap*2+8
					buf.WriteByte(0x20)
					writeUleb128(buf, newLenL)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 8)
					buf.WriteByte(0x41)
					writeSleb128(buf, 2)
					buf.WriteByte(0x6c)
					buf.WriteByte(0x41)
					writeSleb128(buf, 8)
					buf.WriteByte(0x6a)
					buf.WriteByte(0x4b) // i32.gt_u
					buf.WriteByte(0x1b) // select
					buf.WriteByte(0x21)
					writeUleb128(buf, newCapL)

					// newSize = newCap * width
					buf.WriteByte(0x20)
					writeUleb128(buf, newCapL)
					if width != 1 {
						buf.WriteByte(0x41)
						writeSleb128(buf, width)
						buf.WriteByte(0x6c)
					}
					buf.WriteByte(0x21)
					writeUleb128(buf, newSizeL)

					if ctx.emitter.memTrace {
						buf.WriteByte(0x20)
						writeUleb128(buf, slLocal)
						buf.WriteByte(0x28)
						writeUleb128(buf, 2)
						writeUleb128(buf, 8) // old cap
						buf.WriteByte(0x20)
						writeUleb128(buf, newCapL)
						emitI32Const(buf, width)
						emitCallIdx(buf, ctx.emitter.traceImports["slice_realloc"])
					}

					// newBuf = __arena_alloc_dyn(newSize)
					ctx.emitAllocDyn(buf, newSizeL, newBufL)

					// memory.copy(newBuf, slLocal.ptr, oldLen * width)
					buf.WriteByte(0x20)
					writeUleb128(buf, newBufL)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 0)
					buf.WriteByte(0x20)
					writeUleb128(buf, oldLenL)
					if width != 1 {
						buf.WriteByte(0x41)
						writeSleb128(buf, width)
						buf.WriteByte(0x6c)
					}
					ctx.emitMemoryCopy(buf)

					// slLocal.ptr = newBuf
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x20)
					writeUleb128(buf, newBufL)
					buf.WriteByte(0x36)
					writeUleb128(buf, 2)
					writeUleb128(buf, 0)

					// slLocal.cap = newCap
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x20)
					writeUleb128(buf, newCapL)
					buf.WriteByte(0x36)
					writeUleb128(buf, 2)
					writeUleb128(buf, 8)

					buf.WriteByte(0x0b) // end if

					// if newLen > oldLen { memory.fill tail with zeros }
					fillDstL := ctx.allocLocal(valTypeI32)
					fillLenL := ctx.allocLocal(valTypeI32)

					buf.WriteByte(0x20)
					writeUleb128(buf, newLenL)
					buf.WriteByte(0x20)
					writeUleb128(buf, oldLenL)
					buf.WriteByte(0x4b) // i32.gt_u
					buf.WriteByte(0x04)
					buf.WriteByte(valTypeVoid)

					// dst = ptr + oldLen*width
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 0)
					buf.WriteByte(0x20)
					writeUleb128(buf, oldLenL)
					if width != 1 {
						buf.WriteByte(0x41)
						writeSleb128(buf, width)
						buf.WriteByte(0x6c)
					}
					buf.WriteByte(0x6a)
					buf.WriteByte(0x21)
					writeUleb128(buf, fillDstL)

					// fillLen = (newLen - oldLen) * width
					buf.WriteByte(0x20)
					writeUleb128(buf, newLenL)
					buf.WriteByte(0x20)
					writeUleb128(buf, oldLenL)
					buf.WriteByte(0x6b) // i32.sub
					if width != 1 {
						buf.WriteByte(0x41)
						writeSleb128(buf, width)
						buf.WriteByte(0x6c)
					}
					buf.WriteByte(0x21)
					writeUleb128(buf, fillLenL)

					// memory.fill(dst, 0, fillLen)
					buf.WriteByte(0x20)
					writeUleb128(buf, fillDstL)
					buf.WriteByte(0x41)
					writeSleb128(buf, 0)
					buf.WriteByte(0x20)
					writeUleb128(buf, fillLenL)
					buf.WriteByte(0xfc)
					writeUleb128(buf, 0x0b)
					writeUleb128(buf, 0x00)

					buf.WriteByte(0x0b) // end if

					// slLocal.len = newLen
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x20)
					writeUleb128(buf, newLenL)
					buf.WriteByte(0x36)
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)
					return nil

				case "push":
					width := int32(4)
					storeOp := byte(0x36)
					storeAlign := uint32(2)
					if st, isSlice := mem.TargetType.(SliceType); isSlice {
						width, _, storeOp, storeAlign = sliceElemInfo(st.Elem)
					}

					slLocal := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					buf.WriteByte(0x21)
					writeUleb128(buf, slLocal)

					// if header.len >= header.cap {
					//     newCap = header.cap*2 + 8
					//     newSize = newCap * width
					//     newBuf = __arena_alloc_dyn(newSize)
					//     memory.copy(newBuf, header.ptr, header.len * width)
					//     header.ptr = newBuf
					//     header.cap = newCap
					// }
					newCapL := ctx.allocLocal(valTypeI32)
					newSizeL := ctx.allocLocal(valTypeI32)
					newBufL := ctx.allocLocal(valTypeI32)

					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28) // header.len
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28) // header.cap
					writeUleb128(buf, 2)
					writeUleb128(buf, 8)
					buf.WriteByte(0x4f) // i32.ge_u
					buf.WriteByte(0x04) // if
					buf.WriteByte(valTypeVoid)

					// newCap = cap*2 + 8
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 8)
					buf.WriteByte(0x41)
					writeSleb128(buf, 2)
					buf.WriteByte(0x6c)
					buf.WriteByte(0x41)
					writeSleb128(buf, 8)
					buf.WriteByte(0x6a)
					buf.WriteByte(0x21)
					writeUleb128(buf, newCapL)

					// newSize = newCap * width
					buf.WriteByte(0x20)
					writeUleb128(buf, newCapL)
					if width != 1 {
						buf.WriteByte(0x41)
						writeSleb128(buf, width)
						buf.WriteByte(0x6c)
					}
					buf.WriteByte(0x21)
					writeUleb128(buf, newSizeL)

					// newBuf = __arena_alloc_dyn(newSize)
					ctx.emitAllocDyn(buf, newSizeL, newBufL)

					// memory.copy(newBuf, header.ptr, header.len * width)
					buf.WriteByte(0x20)
					writeUleb128(buf, newBufL)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 0)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)
					if width != 1 {
						buf.WriteByte(0x41)
						writeSleb128(buf, width)
						buf.WriteByte(0x6c)
					}
					ctx.emitMemoryCopy(buf)

					// header.ptr = newBuf
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x20)
					writeUleb128(buf, newBufL)
					buf.WriteByte(0x36)
					writeUleb128(buf, 2)
					writeUleb128(buf, 0)

					// header.cap = newCap
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x20)
					writeUleb128(buf, newCapL)
					buf.WriteByte(0x36)
					writeUleb128(buf, 2)
					writeUleb128(buf, 8)

					buf.WriteByte(0x0b) // end if

					// header.ptr + header.len * width
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 0)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)
					if width != 1 {
						buf.WriteByte(0x41)
						writeSleb128(buf, width)
						buf.WriteByte(0x6c)
					}
					buf.WriteByte(0x6a)

					if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
						return err
					}
					buf.WriteByte(storeOp)
					writeUleb128(buf, storeAlign)
					writeUleb128(buf, 0)

					// header.len = header.len + 1
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)
					buf.WriteByte(0x41)
					writeSleb128(buf, 1)
					buf.WriteByte(0x6a)
					buf.WriteByte(0x36)
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)
					return nil

				case "clear":
					slLocal := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					emitRawSetLocal(buf, slLocal)
					emitRawGetLocal(buf, slLocal)
					emitRawConstI32(buf, 0)
					emitI32Store(buf, 4, 2) // header.len = 0, keep ptr/cap
					return nil

				case "reserve":
					if len(e.Args) != 1 {
						return nil
					}
					width := int32(4)
					if st, isSlice := mem.TargetType.(SliceType); isSlice {
						width, _, _, _ = sliceElemInfo(st.Elem)
					}
					if width <= 0 {
						width = 4
					}

					slLocal := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					emitRawSetLocal(buf, slLocal)

					reqCap := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
						return err
					}
					emitRawSetLocal(buf, reqCap)

					emitRawGetLocal(buf, reqCap)
					emitRawGetLocal(buf, slLocal)
					emitI32Load(buf, 8, 2)
					buf.WriteByte(0x4b) // i32.gt_u
					buf.WriteByte(0x04)
					buf.WriteByte(valTypeVoid)

					newSize := ctx.allocLocal(valTypeI32)
					newBuf := ctx.allocLocal(valTypeI32)
					emitRawGetLocal(buf, reqCap)
					emitRawConstI32(buf, width)
					buf.WriteByte(0x6c)
					emitRawSetLocal(buf, newSize)
					ctx.emitAllocDyn(buf, newSize, newBuf)

					emitRawGetLocal(buf, newBuf)
					emitRawGetLocal(buf, slLocal)
					emitI32Load(buf, 0, 2)
					emitRawGetLocal(buf, slLocal)
					emitI32Load(buf, 4, 2)
					emitRawConstI32(buf, width)
					buf.WriteByte(0x6c)
					ctx.emitMemoryCopy(buf)

					emitRawGetLocal(buf, slLocal)
					emitRawGetLocal(buf, newBuf)
					emitI32Store(buf, 0, 2)
					emitRawGetLocal(buf, slLocal)
					emitRawGetLocal(buf, reqCap)
					emitI32Store(buf, 8, 2)

					buf.WriteByte(0x0b)
					return nil

				case "pop":
					width := int32(4)
					loadOp := byte(0x28)
					storeOp := byte(0x36)
					loadAlign := uint32(2)
					if st, isSlice := mem.TargetType.(SliceType); isSlice {
						width, loadOp, storeOp, loadAlign = sliceElemInfo(st.Elem)
					}

					slLocal := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					buf.WriteByte(0x21)
					writeUleb128(buf, slLocal)

					optSize := int32(8)
					if width > 4 {
						optSize = 16
					}
					optHdr := ctx.allocLocal(valTypeI32)
					ctx.emitAlloc(buf, optSize, optHdr)

					// if header.len == 0 { optHdr[0] = 0 } else { ... }
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28) // i32.load header.len
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)
					buf.WriteByte(0x45) // i32.eqz
					buf.WriteByte(0x04) // if
					buf.WriteByte(valTypeVoid)

					// Empty slice: optHdr[0] = 0 (none)
					buf.WriteByte(0x20)
					writeUleb128(buf, optHdr)
					buf.WriteByte(0x41)
					writeSleb128(buf, 0)
					buf.WriteByte(0x36)
					writeUleb128(buf, 2)
					writeUleb128(buf, 0)

					buf.WriteByte(0x05) // else

					// Non-empty: header.len = header.len - 1
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)
					buf.WriteByte(0x41)
					writeSleb128(buf, 1)
					buf.WriteByte(0x6b)
					buf.WriteByte(0x36)
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)

					// optHdr[0] = 1 (some)
					buf.WriteByte(0x20)
					writeUleb128(buf, optHdr)
					buf.WriteByte(0x41)
					writeSleb128(buf, 1)
					buf.WriteByte(0x36)
					writeUleb128(buf, 2)
					writeUleb128(buf, 0)

					// optHdr[4] = header.ptr[header.len] (width-aware load)
					buf.WriteByte(0x20)
					writeUleb128(buf, optHdr)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 0)
					buf.WriteByte(0x20)
					writeUleb128(buf, slLocal)
					buf.WriteByte(0x28)
					writeUleb128(buf, 2)
					writeUleb128(buf, 4)
					if width != 1 {
						buf.WriteByte(0x41)
						writeSleb128(buf, width)
						buf.WriteByte(0x6c)
					}
					buf.WriteByte(0x6a)
					buf.WriteByte(loadOp)
					writeUleb128(buf, loadAlign)
					writeUleb128(buf, 0)
					buf.WriteByte(storeOp)
					writeUleb128(buf, loadAlign)
					writeUleb128(buf, 4)

					buf.WriteByte(0x0b) // end if

					buf.WriteByte(0x20)
					writeUleb128(buf, optHdr)
					return nil
				}
			}

			if pt, isPool := mem.TargetType.(PoolType); isPool {
				elemType := pt.Elem
				payloadSize, aggregate := ctx.payloadLayout(elemType)
				payloadStride := alignUpInt(int(payloadSize), 8)
				slotStride := int32(16 + payloadStride)
				switch mem.Member {
				case "new":
					capLocal := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
						return err
					}
					emitRawSetLocal(buf, capLocal)

					totalBytes := ctx.allocLocal(valTypeI32)
					emitRawGetLocal(buf, capLocal)
					emitRawConstI32(buf, slotStride)
					buf.WriteByte(0x6c)
					emitRawSetLocal(buf, totalBytes)

					slotsLocal := ctx.allocLocal(valTypeI32)
					ctx.emitAllocHeapDyn(buf, totalBytes, slotsLocal)
					// Zero the slot table so occupied/gen/next_free start clean.
					emitRawGetLocal(buf, slotsLocal)
					emitRawConstI32(buf, 0)
					emitRawGetLocal(buf, totalBytes)
					buf.WriteByte(0xfc)
					writeUleb128(buf, 0x0b)
					writeUleb128(buf, 0x00)

					poolHdr := ctx.allocLocal(valTypeI32)
					ctx.emitAllocHeap(buf, 24, poolHdr)
					emitRawGetLocal(buf, poolHdr)
					emitRawGetLocal(buf, capLocal)
					emitI32Store(buf, 0, 2) // capacity
					emitRawGetLocal(buf, poolHdr)
					emitRawConstI32(buf, slotStride)
					emitI32Store(buf, 4, 2) // slot stride
					emitRawGetLocal(buf, poolHdr)
					emitRawGetLocal(buf, slotsLocal)
					emitI32Store(buf, 8, 2) // slots pointer
					emitRawGetLocal(buf, poolHdr)
					emitRawConstI32(buf, -1)
					emitI32Store(buf, 12, 2) // free head
					emitRawGetLocal(buf, poolHdr)
					emitRawConstI32(buf, 0)
					emitI32Store(buf, 16, 2) // live count
					emitRawGetLocal(buf, poolHdr)
					emitRawConstI32(buf, 0)
					emitI32Store(buf, 20, 2) // next unallocated
					emitRawGetLocal(buf, poolHdr)
					return nil

				case "spawn":
					poolHdr := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					emitRawSetLocal(buf, poolHdr)

					var valLocal uint32
					if aggregate {
						valLocal = ctx.allocLocal(valTypeI32)
						if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
							return err
						}
						emitRawSetLocal(buf, valLocal)
					} else {
						valLocal = ctx.allocLocal(wasmTypeOrDefault(elemType))
						if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
							return err
						}
						emitRawSetLocal(buf, valLocal)
					}

					slotIdx := ctx.allocLocal(valTypeI32)
					genLocal := ctx.allocLocal(valTypeI32)
					slotAddr := ctx.allocLocal(valTypeI32)

					// Reuse a freed slot, or allocate a fresh one.
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 12, 2)
					emitRawConstI32(buf, -1)
					buf.WriteByte(0x47) // i32.ne
					buf.WriteByte(0x04)
					buf.WriteByte(valTypeVoid)

					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 12, 2)
					emitRawSetLocal(buf, slotIdx)

					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 8, 2)
					emitRawGetLocal(buf, slotIdx)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 4, 2)
					buf.WriteByte(0x6c)
					buf.WriteByte(0x6a)
					emitRawSetLocal(buf, slotAddr)

					// free_head = slot.next_free
					emitRawGetLocal(buf, poolHdr)
					emitRawGetLocal(buf, slotAddr)
					emitI32Load(buf, 8, 2)
					emitI32Store(buf, 12, 2)

					emitRawGetLocal(buf, slotAddr)
					emitI32Load(buf, 0, 2)
					emitRawSetLocal(buf, genLocal)

					buf.WriteByte(0x05) // else: fresh slot

					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 20, 2)
					emitRawSetLocal(buf, slotIdx)

					// Trap rather than write past the slot table.
					emitRawGetLocal(buf, slotIdx)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 0, 2)
					buf.WriteByte(0x4f) // i32.ge_u
					buf.WriteByte(0x04)
					buf.WriteByte(valTypeVoid)
					buf.WriteByte(0x00)
					buf.WriteByte(0x0b)

					emitRawGetLocal(buf, poolHdr)
					emitRawGetLocal(buf, slotIdx)
					emitRawConstI32(buf, 1)
					buf.WriteByte(0x6a)
					emitI32Store(buf, 20, 2)

					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 8, 2)
					emitRawGetLocal(buf, slotIdx)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 4, 2)
					buf.WriteByte(0x6c)
					buf.WriteByte(0x6a)
					emitRawSetLocal(buf, slotAddr)

					emitRawConstI32(buf, 1)
					emitRawSetLocal(buf, genLocal)
					emitRawGetLocal(buf, slotAddr)
					emitRawGetLocal(buf, genLocal)
					emitI32Store(buf, 0, 2)

					buf.WriteByte(0x0b) // end free/fresh

					emitRawGetLocal(buf, slotAddr)
					emitRawConstI32(buf, 1)
					emitI32Store(buf, 4, 2) // occupied = 1

					if aggregate {
						emitRawGetLocal(buf, slotAddr)
						emitRawConstI32(buf, 16)
						buf.WriteByte(0x6a)
						emitRawGetLocal(buf, valLocal)
						emitRawConstI32(buf, payloadSize)
						ctx.emitMemoryCopy(buf)
					} else {
						emitRawGetLocal(buf, slotAddr)
						emitRawConstI32(buf, 16)
						buf.WriteByte(0x6a)
						emitRawGetLocal(buf, valLocal)
						_, storeOp, align := fieldLoadStoreInfo(elemType)
						buf.WriteByte(storeOp)
						writeUleb128(buf, align)
						writeUleb128(buf, 0)
					}

					emitRawGetLocal(buf, poolHdr)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 16, 2)
					emitRawConstI32(buf, 1)
					buf.WriteByte(0x6a)
					emitI32Store(buf, 16, 2)

					handlePtr := ctx.allocLocal(valTypeI32)
					ctx.emitAllocHeap(buf, 8, handlePtr)
					emitRawGetLocal(buf, handlePtr)
					emitRawGetLocal(buf, slotIdx)
					emitI32Store(buf, 0, 2)
					emitRawGetLocal(buf, handlePtr)
					emitRawGetLocal(buf, genLocal)
					emitI32Store(buf, 4, 2)
					emitRawGetLocal(buf, handlePtr)
					return nil

				case "get":
					poolHdr := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					emitRawSetLocal(buf, poolHdr)

					hPtr := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
						return err
					}
					emitRawSetLocal(buf, hPtr)

					hIdx := ctx.allocLocal(valTypeI32)
					hGen := ctx.allocLocal(valTypeI32)
					emitRawGetLocal(buf, hPtr)
					emitI32Load(buf, 0, 2)
					emitRawSetLocal(buf, hIdx)
					emitRawGetLocal(buf, hPtr)
					emitI32Load(buf, 4, 2)
					emitRawSetLocal(buf, hGen)

					slotAddr := ctx.allocLocal(valTypeI32)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 8, 2)
					emitRawGetLocal(buf, hIdx)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 4, 2)
					buf.WriteByte(0x6c)
					buf.WriteByte(0x6a)
					emitRawSetLocal(buf, slotAddr)

					optSize := int32(8)
					if !aggregate && payloadSize > 4 {
						optSize = 16
					}
					optHdr := ctx.allocLocal(valTypeI32)
					ctx.emitAlloc(buf, optSize, optHdr)

					emitRawGetLocal(buf, hIdx)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 0, 2)
					buf.WriteByte(0x49) // hIdx < capacity (unsigned)
					emitRawGetLocal(buf, slotAddr)
					emitI32Load(buf, 4, 2)
					emitRawConstI32(buf, 1)
					buf.WriteByte(0x46)
					buf.WriteByte(0x71) // occupied
					emitRawGetLocal(buf, slotAddr)
					emitI32Load(buf, 0, 2)
					emitRawGetLocal(buf, hGen)
					buf.WriteByte(0x46)
					buf.WriteByte(0x71) // generation
					buf.WriteByte(0x04)
					buf.WriteByte(valTypeVoid)

					emitRawGetLocal(buf, optHdr)
					emitRawConstI32(buf, 1)
					emitI32Store(buf, 0, 2)

					if aggregate {
						newVal := ctx.allocLocal(valTypeI32)
						ctx.emitAlloc(buf, payloadSize, newVal)
						emitRawGetLocal(buf, newVal)
						emitRawGetLocal(buf, slotAddr)
						emitRawConstI32(buf, 16)
						buf.WriteByte(0x6a)
						emitRawConstI32(buf, payloadSize)
						ctx.emitMemoryCopy(buf)
						emitRawGetLocal(buf, optHdr)
						emitRawGetLocal(buf, newVal)
						emitI32Store(buf, 4, 2)
					} else {
						emitRawGetLocal(buf, optHdr)
						emitRawGetLocal(buf, slotAddr)
						emitRawConstI32(buf, 16)
						buf.WriteByte(0x6a)
						loadOp, storeOp, align := fieldLoadStoreInfo(elemType)
						buf.WriteByte(loadOp)
						writeUleb128(buf, align)
						writeUleb128(buf, 0)
						buf.WriteByte(storeOp)
						writeUleb128(buf, align)
						writeUleb128(buf, 4)
					}

					buf.WriteByte(0x05)
					emitRawGetLocal(buf, optHdr)
					emitRawConstI32(buf, 0)
					emitI32Store(buf, 0, 2)
					buf.WriteByte(0x0b)

					emitRawGetLocal(buf, optHdr)
					return nil

				case "despawn":
					poolHdr := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					emitRawSetLocal(buf, poolHdr)

					hPtr := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
						return err
					}
					emitRawSetLocal(buf, hPtr)

					hIdx := ctx.allocLocal(valTypeI32)
					hGen := ctx.allocLocal(valTypeI32)
					emitRawGetLocal(buf, hPtr)
					emitI32Load(buf, 0, 2)
					emitRawSetLocal(buf, hIdx)
					emitRawGetLocal(buf, hPtr)
					emitI32Load(buf, 4, 2)
					emitRawSetLocal(buf, hGen)

					slotAddr := ctx.allocLocal(valTypeI32)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 8, 2)
					emitRawGetLocal(buf, hIdx)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 4, 2)
					buf.WriteByte(0x6c)
					buf.WriteByte(0x6a)
					emitRawSetLocal(buf, slotAddr)

					emitRawGetLocal(buf, hIdx)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 0, 2)
					buf.WriteByte(0x49)
					emitRawGetLocal(buf, slotAddr)
					emitI32Load(buf, 4, 2)
					emitRawConstI32(buf, 1)
					buf.WriteByte(0x46)
					buf.WriteByte(0x71)
					emitRawGetLocal(buf, slotAddr)
					emitI32Load(buf, 0, 2)
					emitRawGetLocal(buf, hGen)
					buf.WriteByte(0x46)
					buf.WriteByte(0x71)
					buf.WriteByte(0x04)
					buf.WriteByte(valTypeI32)

					emitRawGetLocal(buf, slotAddr)
					emitRawConstI32(buf, 0)
					emitI32Store(buf, 4, 2) // occupied = 0

					emitRawGetLocal(buf, slotAddr)
					emitRawGetLocal(buf, slotAddr)
					emitI32Load(buf, 0, 2)
					emitRawConstI32(buf, 1)
					buf.WriteByte(0x6a)
					emitI32Store(buf, 0, 2) // generation++

					emitRawGetLocal(buf, slotAddr)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 12, 2)
					emitI32Store(buf, 8, 2) // slot.next_free = free_head

					emitRawGetLocal(buf, poolHdr)
					emitRawGetLocal(buf, hIdx)
					emitI32Store(buf, 12, 2) // free_head = hIdx

					emitRawGetLocal(buf, poolHdr)
					emitRawGetLocal(buf, poolHdr)
					emitI32Load(buf, 16, 2)
					emitRawConstI32(buf, 1)
					buf.WriteByte(0x6b)
					emitI32Store(buf, 16, 2) // live_count--

					emitRawConstI32(buf, 1)
					buf.WriteByte(0x05)
					emitRawConstI32(buf, 0)
					buf.WriteByte(0x0b)
					return nil
				}
			}

			if ct, isChan := mem.TargetType.(ChanType); isChan {
				elemType := ct.Elem
				payloadSize, aggregate := ctx.payloadLayout(elemType)
				switch mem.Member {
				case "new":
					capLocal := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
						return err
					}
					emitRawSetLocal(buf, capLocal)
					// A zero-capacity ring would divide by zero in rem_u.
					emitRawGetLocal(buf, capLocal)
					buf.WriteByte(0x45) // i32.eqz
					buf.WriteByte(0x04)
					buf.WriteByte(valTypeVoid)
					emitRawConstI32(buf, 1)
					emitRawSetLocal(buf, capLocal)
					buf.WriteByte(0x0b)

					bufSize := ctx.allocLocal(valTypeI32)
					emitRawGetLocal(buf, capLocal)
					emitRawConstI32(buf, payloadSize)
					buf.WriteByte(0x6c)
					emitRawSetLocal(buf, bufSize)

					dataPtr := ctx.allocLocal(valTypeI32)
					ctx.emitAllocHeapDyn(buf, bufSize, dataPtr)
					emitRawGetLocal(buf, dataPtr)
					emitRawConstI32(buf, 0)
					emitRawGetLocal(buf, bufSize)
					buf.WriteByte(0xfc)
					writeUleb128(buf, 0x0b)
					writeUleb128(buf, 0x00)

					chanHdr := ctx.allocLocal(valTypeI32)
					ctx.emitAllocHeap(buf, 24, chanHdr)
					emitRawGetLocal(buf, chanHdr)
					emitRawGetLocal(buf, capLocal)
					emitI32Store(buf, 0, 2) // capacity
					emitRawGetLocal(buf, chanHdr)
					emitRawConstI32(buf, payloadSize)
					emitI32Store(buf, 4, 2) // elem size
					emitRawGetLocal(buf, chanHdr)
					emitRawConstI32(buf, 0)
					emitI32Store(buf, 8, 2) // head
					emitRawGetLocal(buf, chanHdr)
					emitRawConstI32(buf, 0)
					emitI32Store(buf, 12, 2) // count
					emitRawGetLocal(buf, chanHdr)
					emitRawConstI32(buf, 0)
					emitI32Store(buf, 16, 2) // closed
					emitRawGetLocal(buf, chanHdr)
					emitRawGetLocal(buf, dataPtr)
					emitI32Store(buf, 20, 2) // data pointer
					emitRawGetLocal(buf, chanHdr)
					return nil

				case "send":
					chanLocal := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					emitRawSetLocal(buf, chanLocal)

					var valLocal uint32
					if aggregate {
						valLocal = ctx.allocLocal(valTypeI32)
						if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
							return err
						}
						emitRawSetLocal(buf, valLocal)
					} else {
						valLocal = ctx.allocLocal(wasmTypeOrDefault(elemType))
						if err := ctx.compileExpr(buf, e.Args[0]); err != nil {
							return err
						}
						emitRawSetLocal(buf, valLocal)
					}

					// Sending on a closed channel traps.
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 16, 2)
					buf.WriteByte(0x04)
					buf.WriteByte(valTypeVoid)
					buf.WriteByte(0x00)
					buf.WriteByte(0x0b)

					// A full channel traps instead of overwriting unread data.
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 12, 2)
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 0, 2)
					buf.WriteByte(0x4f) // count >= capacity
					buf.WriteByte(0x04)
					buf.WriteByte(valTypeVoid)
					buf.WriteByte(0x00)
					buf.WriteByte(0x0b)

					slotAddr := ctx.allocLocal(valTypeI32)
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 20, 2)
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 8, 2)
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 12, 2)
					buf.WriteByte(0x6a) // head + count
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 0, 2)
					buf.WriteByte(0x70) // % capacity
					emitRawConstI32(buf, payloadSize)
					buf.WriteByte(0x6c)
					buf.WriteByte(0x6a)
					emitRawSetLocal(buf, slotAddr)

					if aggregate {
						emitRawGetLocal(buf, slotAddr)
						emitRawGetLocal(buf, valLocal)
						emitRawConstI32(buf, payloadSize)
						ctx.emitMemoryCopy(buf)
					} else {
						emitRawGetLocal(buf, slotAddr)
						emitRawGetLocal(buf, valLocal)
						_, storeOp, align := fieldLoadStoreInfo(elemType)
						buf.WriteByte(storeOp)
						writeUleb128(buf, align)
						writeUleb128(buf, 0)
					}

					emitRawGetLocal(buf, chanLocal)
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 12, 2)
					emitRawConstI32(buf, 1)
					buf.WriteByte(0x6a)
					emitI32Store(buf, 12, 2) // count++
					return nil

				case "recv":
					chanLocal := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					emitRawSetLocal(buf, chanLocal)

					optSize := int32(8)
					if !aggregate && payloadSize > 4 {
						optSize = 16
					}
					optHdr := ctx.allocLocal(valTypeI32)
					ctx.emitAlloc(buf, optSize, optHdr)

					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 12, 2)
					emitRawConstI32(buf, 0)
					buf.WriteByte(0x4a) // count > 0
					buf.WriteByte(0x04)
					buf.WriteByte(valTypeVoid)

					emitRawGetLocal(buf, optHdr)
					emitRawConstI32(buf, 1)
					emitI32Store(buf, 0, 2)

					slotAddr := ctx.allocLocal(valTypeI32)
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 20, 2)
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 8, 2)
					emitRawConstI32(buf, payloadSize)
					buf.WriteByte(0x6c)
					buf.WriteByte(0x6a)
					emitRawSetLocal(buf, slotAddr)

					if aggregate {
						newVal := ctx.allocLocal(valTypeI32)
						ctx.emitAlloc(buf, payloadSize, newVal)
						emitRawGetLocal(buf, newVal)
						emitRawGetLocal(buf, slotAddr)
						emitRawConstI32(buf, payloadSize)
						ctx.emitMemoryCopy(buf)
						emitRawGetLocal(buf, optHdr)
						emitRawGetLocal(buf, newVal)
						emitI32Store(buf, 4, 2)
					} else {
						emitRawGetLocal(buf, optHdr)
						emitRawGetLocal(buf, slotAddr)
						loadOp, storeOp, align := fieldLoadStoreInfo(elemType)
						buf.WriteByte(loadOp)
						writeUleb128(buf, align)
						writeUleb128(buf, 0)
						buf.WriteByte(storeOp)
						writeUleb128(buf, align)
						writeUleb128(buf, 4)
					}

					emitRawGetLocal(buf, chanLocal)
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 8, 2)
					emitRawConstI32(buf, 1)
					buf.WriteByte(0x6a)
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 0, 2)
					buf.WriteByte(0x70)
					emitI32Store(buf, 8, 2) // head = (head+1)%cap

					emitRawGetLocal(buf, chanLocal)
					emitRawGetLocal(buf, chanLocal)
					emitI32Load(buf, 12, 2)
					emitRawConstI32(buf, 1)
					buf.WriteByte(0x6b)
					emitI32Store(buf, 12, 2) // count--

					buf.WriteByte(0x05)
					emitRawGetLocal(buf, optHdr)
					emitRawConstI32(buf, 0)
					emitI32Store(buf, 0, 2)
					buf.WriteByte(0x0b)

					emitRawGetLocal(buf, optHdr)
					return nil

				case "close":
					chanLocal := ctx.allocLocal(valTypeI32)
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					emitRawSetLocal(buf, chanLocal)
					emitRawGetLocal(buf, chanLocal)
					emitRawConstI32(buf, 1)
					emitI32Store(buf, 16, 2)
					return nil
				}
			}

			if _, isTrait := mem.TargetType.(TraitType); isTrait {
				fatLocal := ctx.allocLocal(valTypeI32)
				if err := ctx.compileExpr(buf, mem.Target); err != nil {
					return err
				}
				buf.WriteByte(0x21)
				writeUleb128(buf, fatLocal)

				buf.WriteByte(0x20)
				writeUleb128(buf, fatLocal)
				buf.WriteByte(0x28)
				writeUleb128(buf, 2)
				writeUleb128(buf, 0)

				for k, fnIdx := range ctx.emitter.methodIndices {
					if len(k) > len(mem.Member) && k[len(k)-len(mem.Member):] == mem.Member {
						buf.WriteByte(0x10)
						writeUleb128(buf, fnIdx)
						return nil
					}
				}
			}

			if target, isIdent := mem.Target.(*IdentExpr); isIdent {
				if canonical, isModule := ctx.emitter.moduleAliases[target.Name]; isModule {
					name := canonical + "." + mem.Member
					fnIdx, exists := ctx.emitter.fnIndices[name]
					if !exists {
						return fmt.Errorf("unknown function '%s' in module '%s' (expected '%s')", mem.Member, target.Name, name)
					}
					for _, arg := range e.Args {
						if err := ctx.compileExpr(buf, arg); err != nil {
							return err
						}
					}
					buf.WriteByte(0x10)
					writeUleb128(buf, fnIdx)
					return nil
				}
			}

			if mem.TargetType == nil {
				return fmt.Errorf("cannot resolve method call '%s' on untyped target", mem.Member)
			}
			methodKey := mem.TargetType.String() + "." + mem.Member
			if methodIdx, exists := ctx.emitter.methodIndices[methodKey]; exists {
				if err := ctx.compileExpr(buf, mem.Target); err != nil {
					return err
				}
				if len(mem.EmbedPath) > 0 {
					rootType := ctx.inferExprType(mem.Target)
					off, _, err := ctx.embedReceiverOffset(rootType, mem.EmbedPath)
					if err != nil {
						return err
					}
					if off != 0 {
						buf.WriteByte(0x41)
						writeSleb128(buf, int32(off))
						buf.WriteByte(0x6a)
					}
				}
				for _, arg := range e.Args {
					if err := ctx.compileExpr(buf, arg); err != nil {
						return err
					}
				}
				buf.WriteByte(0x10)
				writeUleb128(buf, methodIdx)
				return nil
			}
			{
				tt := mem.TargetType.String()
				short := tt
				if i := strings.LastIndexByte(tt, '.'); i >= 0 {
					short = tt[i+1:]
				} else if i := strings.LastIndex(tt, "__"); i >= 0 {
					short = tt[i+2:]
				}
				shortKey := short + "." + mem.Member
				if methodIdx, exists := ctx.emitter.methodIndices[shortKey]; exists {
					if err := ctx.compileExpr(buf, mem.Target); err != nil {
						return err
					}
					if len(mem.EmbedPath) > 0 {
						rootType := ctx.inferExprType(mem.Target)
						off, _, err := ctx.embedReceiverOffset(rootType, mem.EmbedPath)
						if err != nil {
							return err
						}
						if off != 0 {
							buf.WriteByte(0x41)
							writeSleb128(buf, int32(off))
							buf.WriteByte(0x6a)
						}
					}
					for _, arg := range e.Args {
						if err := ctx.compileExpr(buf, arg); err != nil {
							return err
						}
					}
					buf.WriteByte(0x10)
					writeUleb128(buf, methodIdx)
					return nil
				}
			}
		}

		name := ""
		if ident, ok := e.Callee.(*IdentExpr); ok {
			name = ident.Name
		}
		if name != "" {
			if name == "print" || name == "println" {
				return ctx.compilePrint(buf, e.Args, name == "println")
			}

			fnIdx, exists := ctx.emitter.fnIndices[name]
			if !exists {
				return fmt.Errorf("unknown function %s", name)
			}
			if _, indirect := ctx.emitter.externReturns[name]; indirect {
				// Allocate the (ptr, len) pair header and pass it as the
				// trailing return-pointer argument; the callee fills it in.
				hdr := ctx.allocLocal(valTypeI32)
				ctx.emitAlloc(buf, 8, hdr)
				for _, arg := range e.Args {
					if err := ctx.compileExpr(buf, arg); err != nil {
						return err
					}
				}
				buf.WriteByte(0x20)
				writeUleb128(buf, hdr)
				buf.WriteByte(0x10)
				writeUleb128(buf, fnIdx)
				buf.WriteByte(0x20)
				writeUleb128(buf, hdr)
				return nil
			}
			for _, arg := range e.Args {
				if err := ctx.compileExpr(buf, arg); err != nil {
					return err
				}
			}
			buf.WriteByte(0x10)
			writeUleb128(buf, fnIdx)
		}
	}
	return nil
}

func emitRawGetLocal(buf *bytes.Buffer, idx uint32) {
	buf.WriteByte(0x20)
	writeUleb128(buf, idx)
}

func emitRawSetLocal(buf *bytes.Buffer, idx uint32) {
	buf.WriteByte(0x21)
	writeUleb128(buf, idx)
}

func emitRawConstI32(buf *bytes.Buffer, val int32) {
	buf.WriteByte(0x41)
	writeSleb128(buf, val)
}

func emitRawSetGlobal(buf *bytes.Buffer, idx uint32) {
	buf.WriteByte(0x24)
	writeUleb128(buf, idx)
}

func emitRawCall(buf *bytes.Buffer, fnIdx uint32) {
	buf.WriteByte(0x10)
	writeUleb128(buf, fnIdx)
}

// payloadLayout returns the byte size of a value when copied inline into a
// pool/channel slot, and whether the value is an aggregate (pointer to bytes)
// rather than a scalar. Named structs and fixed arrays are copied inline.
func (ctx *fnContext) payloadLayout(t UbeType) (int32, bool) {
	switch tt := t.(type) {
	case CustomType:
		if meta, ok := ctx.emitter.structs[tt.Name]; ok && meta.totalSize > 0 {
			return int32(meta.totalSize), true
		}
	case ArrayType:
		if sz := tt.ByteSize(); sz > 0 {
			return int32(sz), true
		}
	}
	if t != nil {
		if sz := t.ByteSize(); sz > 0 {
			return int32(sz), false
		}
	}
	return 4, false
}

// isIntegerWidth reports whether a Ube type name is an integer evaluated at
// 32-bit (i32/u32/u16/u8/bool) or 64-bit (i64/u64) Wasm width.
func isIntegerWidth(t string) bool {
	switch t {
	case "i32", "u32", "u16", "u8", "i64", "u64":
		return true
	}
	return false
}

// emitWidthCoercion adapts an already-emitted integer value from actualType to
// targetType. It is a no-op when both operands share a width or when either
// side is a float (floats need explicit casts in source).
func emitWidthCoercion(buf *bytes.Buffer, targetType, actualType string) {
	if !isIntegerWidth(targetType) || actualType == "" {
		return
	}
	target64 := targetType == "i64" || targetType == "u64"
	if target64 {
		if actualType == "i64" || actualType == "u64" {
			return
		}
		if targetType == "u64" {
			buf.WriteByte(0xad) // i64.extend_i32_u
		} else {
			buf.WriteByte(0xac) // i64.extend_i32_s
		}
		return
	}
	if actualType == "i64" || actualType == "u64" {
		buf.WriteByte(0xa7) // i32.wrap_i64
	}
}

// emitBoundsCheck traps when idx >= bound using an unsigned comparison, which
// also rejects negative indices because they appear as huge u32 values.
func (ctx *fnContext) emitBoundsCheck(buf *bytes.Buffer, idxLocal, boundLocal uint32) {
	emitRawGetLocal(buf, idxLocal)
	emitRawGetLocal(buf, boundLocal)
	buf.WriteByte(0x4f) // i32.ge_u
	buf.WriteByte(0x04)
	buf.WriteByte(valTypeVoid)
	buf.WriteByte(0x00) // unreachable
	buf.WriteByte(0x0b)
}

func (ctx *fnContext) emitConstantBoundsCheck(buf *bytes.Buffer, idxLocal uint32, limit int32) {
	emitRawGetLocal(buf, idxLocal)
	emitRawConstI32(buf, limit)
	buf.WriteByte(0x4f) // i32.ge_u
	buf.WriteByte(0x04)
	buf.WriteByte(valTypeVoid)
	buf.WriteByte(0x00) // unreachable
	buf.WriteByte(0x0b)
}

// emitSliceBoundsCheck verifies start <= end <= len. All comparisons are
// unsigned, so negative start/end values are rejected as huge u32 values.
func (ctx *fnContext) emitSliceBoundsCheck(buf *bytes.Buffer, startLocal, endLocal, lenLocal uint32) {
	// start > end -> trap
	emitRawGetLocal(buf, startLocal)
	emitRawGetLocal(buf, endLocal)
	buf.WriteByte(0x4b) // i32.gt_u
	buf.WriteByte(0x04)
	buf.WriteByte(valTypeVoid)
	buf.WriteByte(0x00)
	buf.WriteByte(0x0b)

	// end > len -> trap
	emitRawGetLocal(buf, endLocal)
	emitRawGetLocal(buf, lenLocal)
	buf.WriteByte(0x4b) // i32.gt_u
	buf.WriteByte(0x04)
	buf.WriteByte(valTypeVoid)
	buf.WriteByte(0x00)
	buf.WriteByte(0x0b)
}

func (ctx *fnContext) emitAlloc(buf *bytes.Buffer, size int32, resultLocal uint32) {
	// Keep all heap allocations 8-byte aligned. WASI writes u64 fields (for
	// example in filestat) and requires the destination pointer to be aligned.
	buf.WriteByte(0x23)
	writeUleb128(buf, 0)
	buf.WriteByte(0x41)
	writeSleb128(buf, 7)
	buf.WriteByte(0x6a)
	buf.WriteByte(0x41)
	writeSleb128(buf, -8)
	buf.WriteByte(0x71)
	buf.WriteByte(0x21)
	writeUleb128(buf, resultLocal)

	buf.WriteByte(0x20)
	writeUleb128(buf, resultLocal)
	buf.WriteByte(0x41)
	writeSleb128(buf, size)
	buf.WriteByte(0x6a)
	emitRawCall(buf, ctx.emitter.FnIndex("__ube_grow_memory"))

	buf.WriteByte(0x20)
	writeUleb128(buf, resultLocal)
	buf.WriteByte(0x41)
	writeSleb128(buf, size)
	buf.WriteByte(0x6a)
	buf.WriteByte(0x24)
	writeUleb128(buf, 0)

	if ctx.emitter.memTrace {
		emitI32Const(buf, size)
		emitI32Const(buf, 0)
		emitCallIdx(buf, ctx.emitter.traceImports["arena_alloc"])
	}
}

// emitAllocDyn is emitAlloc with a runtime size. sizeLocal must hold a
// non-negative i32 byte count; resultLocal receives the 8-byte-aligned
// allocation address. Used by slice growth paths where the required size
// depends on the current length and capacity.
func (ctx *fnContext) emitAllocDyn(buf *bytes.Buffer, sizeLocal, resultLocal uint32) {
	buf.WriteByte(0x23) // global.get __arena_pointer
	writeUleb128(buf, 0)
	buf.WriteByte(0x41) // i32.const 7
	writeSleb128(buf, 7)
	buf.WriteByte(0x6a) // i32.add
	buf.WriteByte(0x41) // i32.const -8
	writeSleb128(buf, -8)
	buf.WriteByte(0x71) // i32.and
	buf.WriteByte(0x21) // local.set resultLocal
	writeUleb128(buf, resultLocal)

	buf.WriteByte(0x20) // local.get resultLocal
	writeUleb128(buf, resultLocal)
	buf.WriteByte(0x20) // local.get sizeLocal
	writeUleb128(buf, sizeLocal)
	buf.WriteByte(0x6a) // i32.add
	emitRawCall(buf, ctx.emitter.FnIndex("__ube_grow_memory"))

	buf.WriteByte(0x20) // local.get resultLocal
	writeUleb128(buf, resultLocal)
	buf.WriteByte(0x20) // local.get sizeLocal
	writeUleb128(buf, sizeLocal)
	buf.WriteByte(0x6a) // i32.add
	buf.WriteByte(0x24) // global.set __arena_pointer
	writeUleb128(buf, 0)

	if ctx.emitter.memTrace {
		buf.WriteByte(0x20)
		writeUleb128(buf, sizeLocal)
		emitI32Const(buf, 1) // 1 = dynamic slice buffer
		emitCallIdx(buf, ctx.emitter.traceImports["arena_alloc"])
	}
}

// emitAllocHeap allocates from the persistent heap (global 1), which is never
// rewound by arena exit. Used by promote() and by long-lived pool/channel
// metadata.
func (ctx *fnContext) emitAllocHeap(buf *bytes.Buffer, size int32, resultLocal uint32) {
	buf.WriteByte(0x23) // global.get __heap_pointer
	writeUleb128(buf, 1)
	buf.WriteByte(0x41)
	writeSleb128(buf, 7)
	buf.WriteByte(0x6a)
	buf.WriteByte(0x41)
	writeSleb128(buf, -8)
	buf.WriteByte(0x71)
	buf.WriteByte(0x21)
	writeUleb128(buf, resultLocal)

	buf.WriteByte(0x20)
	writeUleb128(buf, resultLocal)
	buf.WriteByte(0x41)
	writeSleb128(buf, size)
	buf.WriteByte(0x6a)
	emitRawCall(buf, ctx.emitter.FnIndex("__ube_grow_memory"))

	buf.WriteByte(0x20)
	writeUleb128(buf, resultLocal)
	buf.WriteByte(0x41)
	writeSleb128(buf, size)
	buf.WriteByte(0x6a)
	buf.WriteByte(0x24) // global.set __heap_pointer
	writeUleb128(buf, 1)
}

// emitAllocHeapDyn is emitAllocHeap with a runtime byte count.
func (ctx *fnContext) emitAllocHeapDyn(buf *bytes.Buffer, sizeLocal, resultLocal uint32) {
	buf.WriteByte(0x23)
	writeUleb128(buf, 1)
	buf.WriteByte(0x41)
	writeSleb128(buf, 7)
	buf.WriteByte(0x6a)
	buf.WriteByte(0x41)
	writeSleb128(buf, -8)
	buf.WriteByte(0x71)
	buf.WriteByte(0x21)
	writeUleb128(buf, resultLocal)

	buf.WriteByte(0x20)
	writeUleb128(buf, resultLocal)
	buf.WriteByte(0x20)
	writeUleb128(buf, sizeLocal)
	buf.WriteByte(0x6a)
	emitRawCall(buf, ctx.emitter.FnIndex("__ube_grow_memory"))

	buf.WriteByte(0x20)
	writeUleb128(buf, resultLocal)
	buf.WriteByte(0x20)
	writeUleb128(buf, sizeLocal)
	buf.WriteByte(0x6a)
	buf.WriteByte(0x24)
	writeUleb128(buf, 1)
}

// emitMemoryCopy emits wasm memory.copy (bulk-memory, 0xfc 0x0a). Stack
// consumption: dst, src, len, in that push order. Wasmtime/Cranelift enable
// bulk-memory by default, so no module feature declaration is required.
func (ctx *fnContext) emitMemoryCopy(buf *bytes.Buffer) {
	buf.WriteByte(0xfc)
	writeUleb128(buf, 0x0a)
	writeUleb128(buf, 0x00) // dst memory index 0
	writeUleb128(buf, 0x00) // src memory index 0
}

func (ctx *fnContext) compilePrint(buf *bytes.Buffer, args []Expr, newline bool) error {
	nlVal := int32(0)
	if newline {
		nlVal = 1
	}

	for i, arg := range args {
		isLast := i == len(args)-1
		currentNL := int32(0)
		if isLast {
			currentNL = nlVal
		}

		argT := ctx.inferExprType(arg)

		if argT == "string" {
			strLocal := ctx.allocLocal(valTypeI32)
			if err := ctx.compileExpr(buf, arg); err != nil {
				return err
			}
			buf.WriteByte(0x21)
			writeUleb128(buf, strLocal)

			buf.WriteByte(0x20)
			writeUleb128(buf, strLocal)
			buf.WriteByte(0x28)
			writeUleb128(buf, 2)
			writeUleb128(buf, 0)

			buf.WriteByte(0x20)
			writeUleb128(buf, strLocal)
			buf.WriteByte(0x28)
			writeUleb128(buf, 2)
			writeUleb128(buf, 4)

			buf.WriteByte(0x41)
			writeSleb128(buf, currentNL)
			buf.WriteByte(0x10)
			writeUleb128(buf, ctx.emitter.fnIndices["__print_str"])
		} else if argT == "bool" {
			if err := ctx.compileExpr(buf, arg); err != nil {
				return err
			}
			buf.WriteByte(0x41)
			writeSleb128(buf, currentNL)
			buf.WriteByte(0x10)
			writeUleb128(buf, ctx.emitter.fnIndices["__print_bool"])
		} else if argT == "i64" || argT == "u64" {
			if err := ctx.compileExpr(buf, arg); err != nil {
				return err
			}
			buf.WriteByte(0x41)
			writeSleb128(buf, currentNL)
			buf.WriteByte(0x10)
			writeUleb128(buf, ctx.emitter.fnIndices["__print_i64"])
		} else if argT == "f32" {
			if err := ctx.compileExpr(buf, arg); err != nil {
				return err
			}
			buf.WriteByte(0xbb) // f64.promote_f32
			buf.WriteByte(0x41)
			writeSleb128(buf, currentNL)
			buf.WriteByte(0x10)
			writeUleb128(buf, ctx.emitter.fnIndices["__print_f64"])
		} else if argT == "f64" {
			if err := ctx.compileExpr(buf, arg); err != nil {
				return err
			}
			buf.WriteByte(0x41)
			writeSleb128(buf, currentNL)
			buf.WriteByte(0x10)
			writeUleb128(buf, ctx.emitter.fnIndices["__print_f64"])
		} else {
			if err := ctx.compileExpr(buf, arg); err != nil {
				return err
			}
			buf.WriteByte(0x41)
			writeSleb128(buf, currentNL)
			buf.WriteByte(0x10)
			writeUleb128(buf, ctx.emitter.fnIndices["__print_i32"])
		}
	}
	return nil
}

// compileExprArm emits a block whose value is the final ExprStmt. Earlier
// statements are emitted as normal, with any values they leave on the stack
// dropped at the ExprStmt site (see compileStmt's *ExprStmt case).
func (ctx *fnContext) compileExprArm(buf *bytes.Buffer, b *BlockStmt) error {
	if b == nil || len(b.Stmts) == 0 {
		return fmt.Errorf("%s: if-expression branch has no value", b.Loc())
	}
	for i, stmt := range b.Stmts {
		if i == len(b.Stmts)-1 {
			es, ok := stmt.(*ExprStmt)
			if !ok {
				return fmt.Errorf("%s: if-expression branch's last statement must be an expression", stmt.Loc())
			}
			return ctx.compileExpr(buf, es.Expr)
		}
		if err := ctx.compileStmt(buf, stmt); err != nil {
			return err
		}
	}
	return nil
}

func (ctx *fnContext) inferExprType(expr Expr) string {
	if expr == nil {
		return ""
	}
	switch e := expr.(type) {
	case *MoveExpr:
		if e.Type != nil {
			return e.Type.String()
		}
		return ctx.inferExprType(e.Value)
	case *CastExpr:
		if e.TargetType != nil {
			return e.TargetType.String()
		}
	case *IndexExpr:
		if e.TargetType != nil {
			if st, ok := e.TargetType.(SliceType); ok && st.Elem != nil {
				return st.Elem.String()
			}
			if at, ok := e.TargetType.(ArrayType); ok && at.Elem != nil {
				return at.Elem.String()
			}
			if _, ok := e.TargetType.(StringType); ok {
				return "u8"
			}
		}
	case *LiteralExpr:
		return e.Type.String()
	case *IdentExpr:
		if t, ok := ctx.localTypes[e.Name]; ok && t != nil {
			return t.String()
		}
	case *InterpolatedStringExpr:
		return "string"
	case *StructInitExpr:
		return e.Name
	case *MemberExpr:
		if e.TargetType != nil {
			if meta, ok := ctx.emitter.structs[e.TargetType.String()]; ok {
				if ft, ok := meta.fieldTypes[memberFieldKey(e)]; ok && ft != nil {
					return ft.String()
				}
			}
		}
	case *SliceSubExpr:
		if e.TargetType != nil {
			switch e.TargetType.(type) {
			case StringType:
				return "string"
			case SliceType:
				return e.TargetType.String()
			case ArrayType:
				// [N]T coerces to []T; the caller wraps in ArrayToSliceExpr,
				// so a bare ArrayType target here still means the result is
				// a slice of the same element.
				if at, ok := e.TargetType.(ArrayType); ok && at.Elem != nil {
					return SliceType{Elem: at.Elem}.String()
				}
			}
		}
	case *UnaryExpr:
		if t := ctx.inferExprType(e.Operand); t != "" {
			return t
		}
	case *BinaryExpr:
		if e.Type != nil {
			return e.Type.String()
		}
		if lt := ctx.inferExprType(e.Left); lt != "" {
			return lt
		}
		if rt := ctx.inferExprType(e.Right); rt != "" {
			return rt
		}
	case *IfExpr:
		if e.Type != nil {
			return e.Type.String()
		}
	case *ArenaExpr:
		if e.Type != nil {
			return e.Type.String()
		}
	case *CallExpr:
		if t := ctx.callReturnUbeType(e); t != nil {
			return t.String()
		}
	case *TryExpr:
		if call, ok := e.Operand.(*CallExpr); ok {
			if t := ctx.callReturnUbeType(call); t != nil {
				if res, ok := t.(ResultType); ok {
					return res.Ok.String()
				}
			}
		}
		if id, ok := e.Operand.(*IdentExpr); ok {
			if t, ok := ctx.localTypes[id.Name]; ok && t != nil {
				if res, ok := t.(ResultType); ok {
					return res.Ok.String()
				}
			}
		}
	case *OrElseExpr:
		if e.PrimaryType != nil {
			switch pt := e.PrimaryType.(type) {
			case ResultType:
				return pt.Ok.String()
			case OptionalType:
				return pt.Inner.String()
			}
		}
	}
	return ""
}
