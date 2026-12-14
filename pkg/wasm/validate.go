package wasm

import (
	"bytes"
	"fmt"
	"strings"
)

// ValidateOptions controls optional validation passes.
type ValidateOptions struct {
	CheckDefiniteAssignment bool
	UserFuncStart           uint32
	UserFuncEnd             uint32
}

// ValidationError reports a structural, type, stack, or definite-assignment
// failure inside a WebAssembly module or function body.
type ValidationError struct {
	FuncIdx int
	Offset  int
	Opcode  byte
	Message string
}

func (e *ValidationError) Error() string {
	if e.FuncIdx >= 0 {
		return fmt.Sprintf("func %d at offset 0x%x (opcode 0x%02x): %s", e.FuncIdx, e.Offset, e.Opcode, e.Message)
	}
	return fmt.Sprintf("at offset 0x%x: %s", e.Offset, e.Message)
}

const valUnknown ValType = 0x00

type parsedModInfo struct {
	types      []FuncType
	funcSigs   []FuncType
	numImports uint32
	globals    []GlobalType
	hasMemory  bool
	hasTable   bool
}

type ctrlFrame struct {
	opcode          byte
	startTypes      []ValType
	endTypes        []ValType
	height          int
	unreachable     bool
	daUnreachable   bool
	assignedOnEntry []bool
	assignedAtEnd   []bool
	hasEndBranch    bool
	thenAssigned    []bool
	thenUnreachable bool
}

// ValidateModule parses and validates a core WebAssembly binary module.
func ValidateModule(wasmBytes []byte, opts ValidateOptions) error {
	if len(wasmBytes) < 8 {
		return &ValidationError{FuncIdx: -1, Offset: 0, Message: "module shorter than 8-byte header"}
	}
	if !bytes.Equal(wasmBytes[:4], Magic[:]) {
		return &ValidationError{FuncIdx: -1, Offset: 0, Message: "invalid WebAssembly magic header"}
	}
	if !bytes.Equal(wasmBytes[4:8], Version[:]) {
		return &ValidationError{FuncIdx: -1, Offset: 4, Message: "invalid WebAssembly core version"}
	}

	var info parsedModInfo
	var codeSec []byte
	hasCodeSec := false

	pos := 8
	for pos < len(wasmBytes) {
		secOff := pos
		secID := SectionID(wasmBytes[pos])
		pos++
		secLen, n, err := valReadUleb(wasmBytes[pos:])
		if err != nil {
			return &ValidationError{FuncIdx: -1, Offset: secOff, Message: fmt.Sprintf("invalid section %d length: %v", secID, err)}
		}
		pos += n
		if pos+int(secLen) > len(wasmBytes) {
			return &ValidationError{FuncIdx: -1, Offset: secOff, Message: fmt.Sprintf("truncated section %d", secID)}
		}
		sec := wasmBytes[pos : pos+int(secLen)]
		pos += int(secLen)

		switch secID {
		case SectionType:
			cnt, off, err := valReadUleb(sec)
			if err != nil {
				return &ValidationError{FuncIdx: -1, Offset: secOff, Message: fmt.Sprintf("type section: %v", err)}
			}
			for i := uint32(0); i < cnt; i++ {
				if off >= len(sec) || sec[off] != 0x60 {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: "expected functype 0x60"}
				}
				off++
				pCnt, n, err := valReadUleb(sec[off:])
				if err != nil {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: err.Error()}
				}
				off += n
				if off+int(pCnt) > len(sec) {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: "truncated type params"}
				}
				params := make([]ValType, pCnt)
				for j := uint32(0); j < pCnt; j++ {
					params[j] = ValType(sec[off])
					off++
				}
				rCnt, n, err := valReadUleb(sec[off:])
				if err != nil {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: err.Error()}
				}
				off += n
				if off+int(rCnt) > len(sec) {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: "truncated type results"}
				}
				results := make([]ValType, rCnt)
				for j := uint32(0); j < rCnt; j++ {
					results[j] = ValType(sec[off])
					off++
				}
				info.types = append(info.types, FuncType{Params: params, Results: results})
			}

		case SectionImport:
			cnt, off, err := valReadUleb(sec)
			if err != nil {
				return &ValidationError{FuncIdx: -1, Offset: secOff, Message: fmt.Sprintf("import section: %v", err)}
			}
			for i := uint32(0); i < cnt; i++ {
				mLen, n, err := valReadUleb(sec[off:])
				if err != nil || off+n+int(mLen) > len(sec) {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: "invalid import module name"}
				}
				off += n + int(mLen)
				fLen, n, err := valReadUleb(sec[off:])
				if err != nil || off+n+int(fLen) > len(sec) {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: "invalid import field name"}
				}
				off += n + int(fLen)
				if off >= len(sec) {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: "truncated import kind"}
				}
				kind := ExternalKind(sec[off])
				off++
				switch kind {
				case KindFunc:
					tIdx, n, err := valReadUleb(sec[off:])
					if err != nil {
						return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: err.Error()}
					}
					off += n
					if int(tIdx) >= len(info.types) {
						return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: fmt.Sprintf("import references out-of-range type index %d", tIdx)}
					}
					info.funcSigs = append(info.funcSigs, info.types[tIdx])
					info.numImports++
				case KindTable:
					info.hasTable = true
					if off >= len(sec) {
						return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: "truncated table import"}
					}
					off++ // elemtype
					nextOff, err := skipLimits(sec, off)
					if err != nil {
						return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: err.Error()}
					}
					off = nextOff
				case KindMemory:
					info.hasMemory = true
					nextOff, err := skipLimits(sec, off)
					if err != nil {
						return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: err.Error()}
					}
					off = nextOff
				case KindGlobal:
					if off+2 > len(sec) {
						return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: "truncated global import"}
					}
					info.globals = append(info.globals, GlobalType{Type: ValType(sec[off]), Mut: Mutability(sec[off+1])})
					off += 2
				default:
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: fmt.Sprintf("unknown import kind %d", kind)}
				}
			}

		case SectionFunction:
			cnt, off, err := valReadUleb(sec)
			if err != nil {
				return &ValidationError{FuncIdx: -1, Offset: secOff, Message: fmt.Sprintf("function section: %v", err)}
			}
			for i := uint32(0); i < cnt; i++ {
				tIdx, n, err := valReadUleb(sec[off:])
				if err != nil {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: err.Error()}
				}
				off += n
				if int(tIdx) >= len(info.types) {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: fmt.Sprintf("function %d references out-of-range type index %d", i, tIdx)}
				}
				info.funcSigs = append(info.funcSigs, info.types[tIdx])
			}

		case SectionTable:
			cnt, _, err := valReadUleb(sec)
			if err != nil {
				return &ValidationError{FuncIdx: -1, Offset: secOff, Message: err.Error()}
			}
			if cnt > 0 {
				info.hasTable = true
			}

		case SectionMemory:
			cnt, _, err := valReadUleb(sec)
			if err != nil {
				return &ValidationError{FuncIdx: -1, Offset: secOff, Message: err.Error()}
			}
			if cnt > 0 {
				info.hasMemory = true
			}

		case SectionGlobal:
			cnt, off, err := valReadUleb(sec)
			if err != nil {
				return &ValidationError{FuncIdx: -1, Offset: secOff, Message: err.Error()}
			}
			for i := uint32(0); i < cnt; i++ {
				if off+2 > len(sec) {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: "truncated global entry"}
				}
				gt := GlobalType{Type: ValType(sec[off]), Mut: Mutability(sec[off+1])}
				off += 2
				info.globals = append(info.globals, gt)
				nextOff, err := skipInitExpr(sec, off)
				if err != nil {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: err.Error()}
				}
				off = nextOff
			}

		case SectionExport:
			cnt, off, err := valReadUleb(sec)
			if err != nil {
				return &ValidationError{FuncIdx: -1, Offset: secOff, Message: err.Error()}
			}
			for i := uint32(0); i < cnt; i++ {
				nLen, n, err := valReadUleb(sec[off:])
				if err != nil || off+n+int(nLen) >= len(sec) {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: "invalid export name"}
				}
				off += n + int(nLen)
				kind := ExternalKind(sec[off])
				off++
				idx, n, err := valReadUleb(sec[off:])
				if err != nil {
					return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: err.Error()}
				}
				off += n
				switch kind {
				case KindFunc:
					if int(idx) >= len(info.funcSigs) {
						return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: fmt.Sprintf("export references invalid func %d", idx)}
					}
				case KindMemory:
					if !info.hasMemory || idx != 0 {
						return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: fmt.Sprintf("export references invalid memory %d", idx)}
					}
				case KindTable:
					if !info.hasTable || idx != 0 {
						return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: fmt.Sprintf("export references invalid table %d", idx)}
					}
				case KindGlobal:
					if int(idx) >= len(info.globals) {
						return &ValidationError{FuncIdx: -1, Offset: secOff + off, Message: fmt.Sprintf("export references invalid global %d", idx)}
					}
				}
			}

		case SectionCode:
			codeSec = sec
			hasCodeSec = true
		}
	}

	numDefined := uint32(len(info.funcSigs)) - info.numImports
	if !hasCodeSec {
		if numDefined > 0 {
			return &ValidationError{FuncIdx: -1, Offset: len(wasmBytes), Message: "missing code section"}
		}
		return nil
	}

	cnt, off, err := valReadUleb(codeSec)
	if err != nil {
		return &ValidationError{FuncIdx: -1, Offset: 0, Message: fmt.Sprintf("code section: %v", err)}
	}
	if cnt != numDefined {
		return &ValidationError{FuncIdx: -1, Offset: 0, Message: fmt.Sprintf("code section count %d does not match function count %d", cnt, numDefined)}
	}

	for i := uint32(0); i < cnt; i++ {
		bodySize, n, err := valReadUleb(codeSec[off:])
		if err != nil {
			return &ValidationError{FuncIdx: int(info.numImports + i), Offset: 0, Message: err.Error()}
		}
		off += n
		if off+int(bodySize) > len(codeSec) {
			return &ValidationError{FuncIdx: int(info.numImports + i), Offset: 0, Message: "truncated function body"}
		}
		body := codeSec[off : off+int(bodySize)]
		off += int(bodySize)

		funcIdx := info.numImports + i
		sig := info.funcSigs[funcIdx]
		localCnt, bOff, err := valReadUleb(body)
		if err != nil {
			return &ValidationError{FuncIdx: int(funcIdx), Offset: 0, Message: err.Error()}
		}
		var declLocals []ValType
		for l := uint32(0); l < localCnt; l++ {
			rep, n, err := valReadUleb(body[bOff:])
			if err != nil {
				return &ValidationError{FuncIdx: int(funcIdx), Offset: bOff, Message: err.Error()}
			}
			bOff += n
			if bOff >= len(body) {
				return &ValidationError{FuncIdx: int(funcIdx), Offset: bOff, Message: "truncated local type"}
			}
			vt := ValType(body[bOff])
			bOff++
			for r := uint32(0); r < rep; r++ {
				declLocals = append(declLocals, vt)
			}
		}

		fnOpts := opts
		if opts.CheckDefiniteAssignment && opts.UserFuncEnd > opts.UserFuncStart {
			if funcIdx < opts.UserFuncStart || funcIdx >= opts.UserFuncEnd {
				fnOpts.CheckDefiniteAssignment = false
			}
		}

		if err := validateFuncBodyInternal(int(funcIdx), &info, sig, declLocals, body[bOff:], fnOpts); err != nil {
			return err
		}
	}

	return nil
}

// ValidateFunctionBody validates a single function's instruction stream
// (excluding RLE local declarations).
func ValidateFunctionBody(
	funcIdx int,
	types []FuncType,
	funcSigs []FuncType,
	globals []GlobalType,
	hasMemory, hasTable bool,
	sig FuncType,
	declLocals []ValType,
	insns []byte,
	opts ValidateOptions,
) error {
	info := &parsedModInfo{
		types:     types,
		funcSigs:  funcSigs,
		globals:   globals,
		hasMemory: hasMemory,
		hasTable:  hasTable,
	}
	return validateFuncBodyInternal(funcIdx, info, sig, declLocals, insns, opts)
}

func validateFuncBodyInternal(funcIdx int, info *parsedModInfo, sig FuncType, declLocals []ValType, insns []byte, opts ValidateOptions) error {
	locals := make([]ValType, 0, len(sig.Params)+len(declLocals))
	locals = append(locals, sig.Params...)
	locals = append(locals, declLocals...)

	assigned := make([]bool, len(locals))
	for i := 0; i < len(sig.Params); i++ {
		assigned[i] = true
	}

	stack := make([]ValType, 0, 16)
	frames := []ctrlFrame{
		{
			opcode:          0x00,
			startTypes:      nil,
			endTypes:        sig.Results,
			height:          0,
			assignedOnEntry: cloneBools(assigned),
		},
	}

	topFrame := func() *ctrlFrame {
		return &frames[len(frames)-1]
	}

	popAny := func(off int, op byte) (ValType, error) {
		f := topFrame()
		if len(stack) == f.height {
			if f.unreachable {
				return valUnknown, nil
			}
			return 0, &ValidationError{FuncIdx: funcIdx, Offset: off, Opcode: op, Message: "type mismatch: expected value on stack, found nothing"}
		}
		if len(stack) < f.height {
			return 0, &ValidationError{FuncIdx: funcIdx, Offset: off, Opcode: op, Message: "operand stack underflow"}
		}
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return v, nil
	}

	popExpected := func(want ValType, off int, op byte) (ValType, error) {
		got, err := popAny(off, op)
		if err != nil {
			return 0, err
		}
		if got != valUnknown && want != valUnknown && got != want {
			return 0, &ValidationError{
				FuncIdx: funcIdx,
				Offset:  off,
				Opcode:  op,
				Message: fmt.Sprintf("type mismatch: expected %s, got %s", valTypeName(want), valTypeName(got)),
			}
		}
		return got, nil
	}

	popSlice := func(wants []ValType, off int, op byte) error {
		for i := len(wants) - 1; i >= 0; i-- {
			if _, err := popExpected(wants[i], off, op); err != nil {
				return err
			}
		}
		return nil
	}

	pushSlice := func(vals []ValType) {
		stack = append(stack, vals...)
	}

	labelTypes := func(f *ctrlFrame) []ValType {
		if f.opcode == OpLoop {
			return f.startTypes
		}
		return f.endTypes
	}

	recordBranchAssigned := func(target *ctrlFrame, cur []bool, curUnreach bool) {
		if curUnreach || target.opcode == OpLoop {
			return
		}
		if !target.hasEndBranch {
			target.assignedAtEnd = cloneBools(cur)
			target.hasEndBranch = true
		} else {
			intersectBools(target.assignedAtEnd, cur)
		}
	}

	pos := 0
	for pos < len(insns) {
		opOff := pos
		op := insns[pos]
		pos++

		switch op {
		case OpUnreachable:
			f := topFrame()
			f.unreachable = true
			f.daUnreachable = true
			stack = stack[:f.height]

		case OpNop:

		case OpBlock, OpLoop, OpIf:
			startT, endT, n, err := readBlockType(insns[pos:], info.types)
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			if op == OpIf {
				if _, err := popExpected(ValI32, opOff, op); err != nil {
					return err
				}
			}
			if err := popSlice(startT, opOff, op); err != nil {
				return err
			}
			parentDAUnreach := topFrame().daUnreachable
			entryHeight := len(stack)
			frames = append(frames, ctrlFrame{
				opcode:          op,
				startTypes:      startT,
				endTypes:        endT,
				height:          entryHeight,
				daUnreachable:   parentDAUnreach,
				assignedOnEntry: cloneBools(assigned),
			})
			pushSlice(startT)

		case OpElse:
			f := topFrame()
			if f.opcode != OpIf {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "unexpected else outside if"}
			}
			if err := popSlice(f.endTypes, opOff, op); err != nil {
				return err
			}
			if !f.unreachable && len(stack) != f.height {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "values remaining on stack at end of if-then arm"}
			}
			f.thenAssigned = cloneBools(assigned)
			f.thenUnreachable = f.daUnreachable

			assigned = cloneBools(f.assignedOnEntry)
			f.opcode = OpElse
			f.unreachable = false
			f.daUnreachable = false
			if len(frames) >= 2 && frames[len(frames)-2].daUnreachable {
				f.daUnreachable = true
			}
			stack = stack[:f.height]
			pushSlice(f.startTypes)

		case OpEnd:
			if len(frames) == 0 {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "unexpected end"}
			}
			f := topFrame()
			if err := popSlice(f.endTypes, opOff, op); err != nil {
				return err
			}
			if !f.unreachable && len(stack) != f.height {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("type mismatch: values remaining on stack at end of block (expected %d, got %d)", f.height, len(stack))}
			}
			stack = stack[:f.height]
			pushSlice(f.endTypes)

			switch f.opcode {
			case OpIf:
				if !f.daUnreachable {
					intersectBools(assigned, f.assignedOnEntry)
				} else {
					assigned = cloneBools(f.assignedOnEntry)
				}
				f.daUnreachable = false
				if f.hasEndBranch {
					intersectBools(assigned, f.assignedAtEnd)
				}
			case OpElse:
				if f.thenUnreachable && f.daUnreachable && !f.hasEndBranch {
					assigned = cloneBools(f.assignedOnEntry)
					f.daUnreachable = true
				} else {
					var merged []bool
					if !f.thenUnreachable {
						merged = cloneBools(f.thenAssigned)
					}
					if !f.daUnreachable {
						if merged == nil {
							merged = cloneBools(assigned)
						} else {
							intersectBools(merged, assigned)
						}
					}
					if f.hasEndBranch {
						if merged == nil {
							merged = cloneBools(f.assignedAtEnd)
						} else {
							intersectBools(merged, f.assignedAtEnd)
						}
					}
					if merged != nil {
						assigned = merged
					}
					f.daUnreachable = false
				}
			case OpBlock:
				if f.hasEndBranch {
					if f.daUnreachable {
						assigned = cloneBools(f.assignedAtEnd)
					} else {
						intersectBools(assigned, f.assignedAtEnd)
					}
					f.daUnreachable = false
				}
			case OpLoop:
				// Loop fallthrough retains f.daUnreachable.
			}

			parentDA := f.daUnreachable
			frames = frames[:len(frames)-1]
			if len(frames) == 0 {
				if pos != len(insns) {
					return &ValidationError{FuncIdx: funcIdx, Offset: pos, Opcode: insns[pos], Message: "trailing bytes after function end"}
				}
				return nil
			}
			if parentDA {
				topFrame().daUnreachable = true
			}

		case OpBr:
			depth, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			if int(depth) >= len(frames) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("branch depth %d exceeds label depth %d", depth, len(frames)-1)}
			}
			target := &frames[len(frames)-1-int(depth)]
			if err := popSlice(labelTypes(target), opOff, op); err != nil {
				return err
			}
			f := topFrame()
			recordBranchAssigned(target, assigned, f.daUnreachable)
			f.unreachable = true
			f.daUnreachable = true
			stack = stack[:f.height]

		case OpBrIf:
			depth, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			if _, err := popExpected(ValI32, opOff, op); err != nil {
				return err
			}
			if int(depth) >= len(frames) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("branch depth %d exceeds label depth %d", depth, len(frames)-1)}
			}
			target := &frames[len(frames)-1-int(depth)]
			lt := labelTypes(target)
			if err := popSlice(lt, opOff, op); err != nil {
				return err
			}
			pushSlice(lt)
			recordBranchAssigned(target, assigned, topFrame().daUnreachable)

		case OpBrTable:
			cnt, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			targets := make([]uint32, cnt+1)
			for i := uint32(0); i <= cnt; i++ {
				d, n, err := valReadUleb(insns[pos:])
				if err != nil {
					return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
				}
				pos += n
				if int(d) >= len(frames) {
					return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("br_table depth %d exceeds label depth %d", d, len(frames)-1)}
				}
				targets[i] = d
			}
			if _, err := popExpected(ValI32, opOff, op); err != nil {
				return err
			}
			defTarget := &frames[len(frames)-1-int(targets[cnt])]
			lt := labelTypes(defTarget)
			if err := popSlice(lt, opOff, op); err != nil {
				return err
			}
			f := topFrame()
			for _, d := range targets {
				t := &frames[len(frames)-1-int(d)]
				recordBranchAssigned(t, assigned, f.daUnreachable)
			}
			f.unreachable = true
			f.daUnreachable = true
			stack = stack[:f.height]

		case OpReturn:
			if err := popSlice(frames[0].endTypes, opOff, op); err != nil {
				return err
			}
			f := topFrame()
			f.unreachable = true
			f.daUnreachable = true
			stack = stack[:f.height]

		case OpCall:
			fIdx, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			if int(fIdx) >= len(info.funcSigs) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("call to out-of-range function %d", fIdx)}
			}
			callee := info.funcSigs[fIdx]
			if err := popSlice(callee.Params, opOff, op); err != nil {
				return err
			}
			pushSlice(callee.Results)

		case OpCallIndirect:
			tIdx, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			_, n2, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n2
			if !info.hasTable {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "call_indirect without table"}
			}
			if int(tIdx) >= len(info.types) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("call_indirect out-of-range type %d", tIdx)}
			}
			if _, err := popExpected(ValI32, opOff, op); err != nil {
				return err
			}
			callee := info.types[tIdx]
			if err := popSlice(callee.Params, opOff, op); err != nil {
				return err
			}
			pushSlice(callee.Results)

		case OpDrop:
			if _, err := popAny(opOff, op); err != nil {
				return err
			}

		case OpSelect:
			if _, err := popExpected(ValI32, opOff, op); err != nil {
				return err
			}
			v2, err := popAny(opOff, op)
			if err != nil {
				return err
			}
			v1, err := popAny(opOff, op)
			if err != nil {
				return err
			}
			if v1 != valUnknown && v2 != valUnknown && v1 != v2 {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("select type mismatch: %s vs %s", valTypeName(v1), valTypeName(v2))}
			}
			if v1 == valUnknown {
				stack = append(stack, v2)
			} else {
				stack = append(stack, v1)
			}

		case OpLocalGet:
			idx, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			if int(idx) >= len(locals) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("local index %d out of range (%d locals)", idx, len(locals))}
			}
			if opts.CheckDefiniteAssignment && !topFrame().daUnreachable && !assigned[idx] {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("unassigned local %d read", idx)}
			}
			stack = append(stack, locals[idx])

		case OpLocalSet:
			idx, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			if int(idx) >= len(locals) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("local index %d out of range (%d locals)", idx, len(locals))}
			}
			if _, err := popExpected(locals[idx], opOff, op); err != nil {
				return err
			}
			if !topFrame().daUnreachable {
				assigned[idx] = true
			}

		case OpLocalTee:
			idx, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			if int(idx) >= len(locals) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("local index %d out of range (%d locals)", idx, len(locals))}
			}
			if _, err := popExpected(locals[idx], opOff, op); err != nil {
				return err
			}
			stack = append(stack, locals[idx])
			if !topFrame().daUnreachable {
				assigned[idx] = true
			}

		case OpGlobalGet:
			idx, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			if int(idx) >= len(info.globals) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("global index %d out of range", idx)}
			}
			stack = append(stack, info.globals[idx].Type)

		case OpGlobalSet:
			idx, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			if int(idx) >= len(info.globals) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("global index %d out of range", idx)}
			}
			if info.globals[idx].Mut != MutVar {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("cannot set immutable global %d", idx)}
			}
			if _, err := popExpected(info.globals[idx].Type, opOff, op); err != nil {
				return err
			}

		case OpI32Load, OpI64Load, OpF32Load, OpF64Load,
			OpI32Load8S, OpI32Load8U, OpI32Load16S, OpI32Load16U,
			OpI64Load8S, OpI64Load8U, OpI64Load16S, OpI64Load16U,
			OpI64Load32S, OpI64Load32U,
			OpI32Store, OpI64Store, OpF32Store, OpF64Store,
			OpI32Store8, OpI32Store16, OpI64Store8, OpI64Store16, OpI64Store32:
			if !info.hasMemory {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "memory operation without declared memory"}
			}
			align, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			_, n2, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n2
			maxAlign, isStore, memValType := memOpInfo(op)
			if align > maxAlign {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("alignment %d exceeds natural alignment %d", align, maxAlign)}
			}
			if isStore {
				if _, err := popExpected(memValType, opOff, op); err != nil {
					return err
				}
				if _, err := popExpected(ValI32, opOff, op); err != nil {
					return err
				}
			} else {
				if _, err := popExpected(ValI32, opOff, op); err != nil {
					return err
				}
				stack = append(stack, memValType)
			}

		case OpMemorySize:
			if !info.hasMemory {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "memory.size without memory"}
			}
			if pos >= len(insns) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "truncated memory.size"}
			}
			pos++
			stack = append(stack, ValI32)

		case OpMemoryGrow:
			if !info.hasMemory {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "memory.grow without memory"}
			}
			if pos >= len(insns) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "truncated memory.grow"}
			}
			pos++
			if _, err := popExpected(ValI32, opOff, op); err != nil {
				return err
			}
			stack = append(stack, ValI32)

		case OpI32Const:
			_, n, err := valReadSleb32(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			stack = append(stack, ValI32)

		case OpI64Const:
			_, n, err := valReadSleb64(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			stack = append(stack, ValI64)

		case OpF32Const:
			if pos+4 > len(insns) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "truncated f32.const"}
			}
			pos += 4
			stack = append(stack, ValF32)

		case OpF64Const:
			if pos+8 > len(insns) {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "truncated f64.const"}
			}
			pos += 8
			stack = append(stack, ValF64)

		case 0xFC:
			subop, n, err := valReadUleb(insns[pos:])
			if err != nil {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
			}
			pos += n
			switch subop {
			case 0, 1: // i32.trunc_sat_f32_*
				if _, err := popExpected(ValF32, opOff, op); err != nil {
					return err
				}
				stack = append(stack, ValI32)
			case 2, 3: // i32.trunc_sat_f64_*
				if _, err := popExpected(ValF64, opOff, op); err != nil {
					return err
				}
				stack = append(stack, ValI32)
			case 4, 5: // i64.trunc_sat_f32_*
				if _, err := popExpected(ValF32, opOff, op); err != nil {
					return err
				}
				stack = append(stack, ValI64)
			case 6, 7: // i64.trunc_sat_f64_*
				if _, err := popExpected(ValF64, opOff, op); err != nil {
					return err
				}
				stack = append(stack, ValI64)
			case 10: // memory.copy
				if !info.hasMemory {
					return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "memory.copy without memory"}
				}
				_, n1, err := valReadUleb(insns[pos:])
				if err != nil {
					return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
				}
				pos += n1
				_, n2, err := valReadUleb(insns[pos:])
				if err != nil {
					return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
				}
				pos += n2
				if err := popSlice([]ValType{ValI32, ValI32, ValI32}, opOff, op); err != nil {
					return err
				}
			case 11: // memory.fill
				if !info.hasMemory {
					return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: "memory.fill without memory"}
				}
				_, n1, err := valReadUleb(insns[pos:])
				if err != nil {
					return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: err.Error()}
				}
				pos += n1
				if err := popSlice([]ValType{ValI32, ValI32, ValI32}, opOff, op); err != nil {
					return err
				}
			default:
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("unsupported 0xfc subopcode %d", subop)}
			}

		default:
			inT, outT, ok := numericOpSignature(op)
			if !ok {
				return &ValidationError{FuncIdx: funcIdx, Offset: opOff, Opcode: op, Message: fmt.Sprintf("unsupported or invalid opcode 0x%02x", op)}
			}
			if err := popSlice(inT, opOff, op); err != nil {
				return err
			}
			pushSlice(outT)
		}
	}

	return &ValidationError{FuncIdx: funcIdx, Offset: len(insns), Message: "unexpected end of function body without OpEnd (0x0b)"}
}

func memOpInfo(op byte) (maxAlign uint32, isStore bool, vt ValType) {
	switch op {
	case OpI32Load8S, OpI32Load8U:
		return 0, false, ValI32
	case OpI32Load16S, OpI32Load16U:
		return 1, false, ValI32
	case OpI32Load:
		return 2, false, ValI32
	case OpI64Load8S, OpI64Load8U:
		return 0, false, ValI64
	case OpI64Load16S, OpI64Load16U:
		return 1, false, ValI64
	case OpI64Load32S, OpI64Load32U:
		return 2, false, ValI64
	case OpI64Load:
		return 3, false, ValI64
	case OpF32Load:
		return 2, false, ValF32
	case OpF64Load:
		return 3, false, ValF64
	case OpI32Store8:
		return 0, true, ValI32
	case OpI32Store16:
		return 1, true, ValI32
	case OpI32Store:
		return 2, true, ValI32
	case OpI64Store8:
		return 0, true, ValI64
	case OpI64Store16:
		return 1, true, ValI64
	case OpI64Store32:
		return 2, true, ValI64
	case OpI64Store:
		return 3, true, ValI64
	case OpF32Store:
		return 2, true, ValF32
	case OpF64Store:
		return 3, true, ValF64
	}
	return 2, false, ValI32
}

func numericOpSignature(op byte) (in []ValType, out []ValType, ok bool) {
	switch {
	case op == OpI32Eqz:
		return []ValType{ValI32}, []ValType{ValI32}, true
	case op >= OpI32Eq && op <= OpI32GeU:
		return []ValType{ValI32, ValI32}, []ValType{ValI32}, true
	case op == OpI64Eqz:
		return []ValType{ValI64}, []ValType{ValI32}, true
	case op >= OpI64Eq && op <= OpI64GeU:
		return []ValType{ValI64, ValI64}, []ValType{ValI32}, true
	case op >= OpF32Eq && op <= OpF32Ge:
		return []ValType{ValF32, ValF32}, []ValType{ValI32}, true
	case op >= OpF64Eq && op <= OpF64Ge:
		return []ValType{ValF64, ValF64}, []ValType{ValI32}, true
	case op >= OpI32Clz && op <= OpI32Popcnt:
		return []ValType{ValI32}, []ValType{ValI32}, true
	case op >= OpI32Add && op <= OpI32Rotr:
		return []ValType{ValI32, ValI32}, []ValType{ValI32}, true
	case op >= OpI64Clz && op <= OpI64Popcnt:
		return []ValType{ValI64}, []ValType{ValI64}, true
	case op >= OpI64Add && op <= OpI64Rotr:
		return []ValType{ValI64, ValI64}, []ValType{ValI64}, true
	case op >= OpF32Abs && op <= OpF32Sqrt:
		return []ValType{ValF32}, []ValType{ValF32}, true
	case op >= OpF32Add && op <= OpF32Copysign:
		return []ValType{ValF32, ValF32}, []ValType{ValF32}, true
	case op >= OpF64Abs && op <= OpF64Sqrt:
		return []ValType{ValF64}, []ValType{ValF64}, true
	case op >= OpF64Add && op <= OpF64Copysign:
		return []ValType{ValF64, ValF64}, []ValType{ValF64}, true
	case op == OpI32WrapI64:
		return []ValType{ValI64}, []ValType{ValI32}, true
	case op == OpI32TruncF32S || op == OpI32TruncF32U:
		return []ValType{ValF32}, []ValType{ValI32}, true
	case op == OpI32TruncF64S || op == OpI32TruncF64U:
		return []ValType{ValF64}, []ValType{ValI32}, true
	case op == OpI64ExtendI32S || op == OpI64ExtendI32U:
		return []ValType{ValI32}, []ValType{ValI64}, true
	case op == OpI64TruncF32S || op == OpI64TruncF32U:
		return []ValType{ValF32}, []ValType{ValI64}, true
	case op == OpI64TruncF64S || op == OpI64TruncF64U:
		return []ValType{ValF64}, []ValType{ValI64}, true
	case op == OpF32ConvertI32S || op == OpF32ConvertI32U:
		return []ValType{ValI32}, []ValType{ValF32}, true
	case op == OpF32ConvertI64S || op == OpF32ConvertI64U:
		return []ValType{ValI64}, []ValType{ValF32}, true
	case op == OpF32DemoteF64:
		return []ValType{ValF64}, []ValType{ValF32}, true
	case op == OpF64ConvertI32S || op == OpF64ConvertI32U:
		return []ValType{ValI32}, []ValType{ValF64}, true
	case op == OpF64ConvertI64S || op == OpF64ConvertI64U:
		return []ValType{ValI64}, []ValType{ValF64}, true
	case op == OpF64PromoteF32:
		return []ValType{ValF32}, []ValType{ValF64}, true
	case op == OpI32ReinterpretF32:
		return []ValType{ValF32}, []ValType{ValI32}, true
	case op == OpI64ReinterpretF64:
		return []ValType{ValF64}, []ValType{ValI64}, true
	case op == OpF32ReinterpretI32:
		return []ValType{ValI32}, []ValType{ValF32}, true
	case op == OpF64ReinterpretI64:
		return []ValType{ValI64}, []ValType{ValF64}, true
	case op == 0xC0 || op == 0xC1: // i32.extend8_s, i32.extend16_s
		return []ValType{ValI32}, []ValType{ValI32}, true
	case op == 0xC2 || op == 0xC3 || op == 0xC4: // i64.extend8_s/16_s/32_s
		return []ValType{ValI64}, []ValType{ValI64}, true
	}
	return nil, nil, false
}

func readBlockType(data []byte, types []FuncType) (start, end []ValType, n int, err error) {
	if len(data) == 0 {
		return nil, nil, 0, fmt.Errorf("truncated block type")
	}
	b := data[0]
	switch ValType(b) {
	case ValVoid:
		return nil, nil, 1, nil
	case ValI32, ValI64, ValF32, ValF64, ValFuncRef, ValExternRef:
		return nil, []ValType{ValType(b)}, 1, nil
	}
	idx, n, err := valReadSleb64(data)
	if err != nil {
		return nil, nil, 0, err
	}
	if idx < 0 || int(idx) >= len(types) {
		return nil, nil, 0, fmt.Errorf("invalid block type index %d", idx)
	}
	ft := types[idx]
	return ft.Params, ft.Results, n, nil
}

func valTypeName(vt ValType) string {
	switch vt {
	case ValI32:
		return "i32"
	case ValI64:
		return "i64"
	case ValF32:
		return "f32"
	case ValF64:
		return "f64"
	case ValVoid:
		return "void"
	case valUnknown:
		return "unknown"
	default:
		return fmt.Sprintf("0x%02x", byte(vt))
	}
}

func cloneBools(b []bool) []bool {
	out := make([]bool, len(b))
	copy(out, b)
	return out
}

func intersectBools(dst, src []bool) {
	for i := range dst {
		if i < len(src) {
			dst[i] = dst[i] && src[i]
		}
	}
}

func valReadUleb(data []byte) (uint32, int, error) {
	var res uint32
	var shift uint
	for i, b := range data {
		res |= uint32(b&0x7f) << shift
		if b&0x80 == 0 {
			return res, i + 1, nil
		}
		shift += 7
		if shift >= 35 {
			return 0, 0, fmt.Errorf("invalid uleb128")
		}
	}
	return 0, 0, fmt.Errorf("truncated uleb128")
}

func valReadSleb32(data []byte) (int32, int, error) {
	v, n, err := valReadSleb64(data)
	return int32(v), n, err
}

func valReadSleb64(data []byte) (int64, int, error) {
	var res int64
	var shift uint
	for i, b := range data {
		res |= int64(b&0x7f) << shift
		shift += 7
		if b&0x80 == 0 {
			if shift < 64 && (b&0x40) != 0 {
				res |= ^int64(0) << shift
			}
			return res, i + 1, nil
		}
		if shift >= 70 {
			return 0, 0, fmt.Errorf("invalid sleb128")
		}
	}
	return 0, 0, fmt.Errorf("truncated sleb128")
}

func skipLimits(sec []byte, off int) (int, error) {
	if off >= len(sec) {
		return 0, fmt.Errorf("truncated limits")
	}
	flags := sec[off]
	off++
	_, n, err := valReadUleb(sec[off:])
	if err != nil {
		return 0, err
	}
	off += n
	if flags&1 != 0 {
		_, n2, err := valReadUleb(sec[off:])
		if err != nil {
			return 0, err
		}
		off += n2
	}
	return off, nil
}

func skipInitExpr(sec []byte, off int) (int, error) {
	for off < len(sec) {
		op := sec[off]
		off++
		switch op {
		case OpEnd:
			return off, nil
		case OpI32Const:
			_, n, err := valReadSleb32(sec[off:])
			if err != nil {
				return 0, err
			}
			off += n
		case OpI64Const:
			_, n, err := valReadSleb64(sec[off:])
			if err != nil {
				return 0, err
			}
			off += n
		case OpF32Const:
			off += 4
		case OpF64Const:
			off += 8
		case OpGlobalGet:
			_, n, err := valReadUleb(sec[off:])
			if err != nil {
				return 0, err
			}
			off += n
		default:
			return 0, fmt.Errorf("unsupported opcode 0x%02x in init expr", op)
		}
	}
	return 0, fmt.Errorf("unterminated init expr")
}

// IsUnassignedLocalError reports whether err describes an unassigned-local read.
func IsUnassignedLocalError(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "unassigned local")
}
