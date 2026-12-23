package nativec

import (
	"fmt"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
)

type Options struct {
	EmitLineDirectives bool
	SharedLib          bool
	Release            bool
	IsDev              bool
}

type ExtraFile struct {
	Name string
	Code string
}

type Output struct {
	HeaderName string
	HeaderCode string
	SourceName string
	SourceCode string
	ExtraFiles []ExtraFile // imported module .h/.c files in dependency order
}

type modCtx struct {
	prefix         string // empty for root package
	importPrefixes map[string]string
	localTypes     map[string]bool
	localEnums     map[string]bool
	localFuncs     map[string]bool
	localConsts    map[string]bool
	externSyms     map[string]bool
}

func buildModCtx(prog *ast.Program, prefix string) *modCtx {
	mc := &modCtx{
		prefix:         prefix,
		importPrefixes: make(map[string]string),
		localTypes:     make(map[string]bool),
		localEnums:     make(map[string]bool),
		localFuncs:     make(map[string]bool),
		localConsts:    make(map[string]bool),
		externSyms:     make(map[string]bool),
	}
	for _, imp := range prog.Imports {
		if imp.Prefix != "" {
			mc.importPrefixes[imp.EffectiveAlias()] = imp.Prefix
		}
	}
	for _, d := range prog.Decls {
		switch x := d.(type) {
		case *ast.StructDecl:
			if x.ExternC {
				mc.externSyms[x.Name] = true
			} else {
				mc.localTypes[x.Name] = true
			}
		case *ast.EnumDecl:
			mc.localTypes[x.Name] = true
			mc.localEnums[x.Name] = true
		case *ast.FnDecl:
			if x.Receiver == nil {
				if x.ExternC {
					mc.externSyms[x.Name] = true
				} else {
					mc.localFuncs[x.Name] = true
				}
			}
		case *ast.ConstDecl:
			mc.localConsts[x.Name] = true
		}
	}
	return mc
}

func (mc *modCtx) prefixSym(name string) string {
	if mc == nil || mc.prefix == "" || mc.externSyms[name] {
		return name
	}
	return mc.prefix + "_" + name
}

func (mc *modCtx) typeName(name string) string {
	if mc != nil && mc.localTypes[name] && mc.prefix != "" {
		return mc.prefix + "_" + name
	}
	return name
}

func (mc *modCtx) mapType(t ast.TypeExpr, loan ast.LoanKind) string {
	if t == nil {
		return "void"
	}
	base := ""
	switch x := t.(type) {
	case *ast.NamedType:
		if x.Namespace != "" && mc != nil {
			if p, ok := mc.importPrefixes[x.Namespace]; ok {
				base = p + "_" + x.Name
			} else {
				base = x.Namespace + "_" + x.Name
			}
		} else {
			switch x.Name {
			case "i8":
				base = "int8_t"
			case "i16":
				base = "int16_t"
			case "i32":
				base = "int32_t"
			case "i64":
				base = "int64_t"
			case "u8":
				base = "uint8_t"
			case "u16":
				base = "uint16_t"
			case "u32":
				base = "uint32_t"
			case "u64":
				base = "uint64_t"
			case "usize":
				base = "size_t"
			case "isize":
				base = "ptrdiff_t"
			case "f32":
				base = "float"
			case "f64":
				base = "double"
			case "bool":
				base = "bool"
			case "string":
				base = "ube_str"
			default:
				base = mc.typeName(x.Name)
			}
		}
	case *ast.SliceType:
		base = mc.mapType(x.Elem, ast.LoanNone) + "*"
	case *ast.LoanType:
		return mc.mapType(x.Inner, x.Kind)
	default:
		base = "int32_t"
	}
	switch loan {
	case ast.LoanView:
		return "const " + base + "*"
	case ast.LoanMut:
		return base + "*"
	default:
		return base
	}
}

func collectDepImports(prog *ast.Program) []*ast.ImportDecl {
	seen := make(map[*ast.Program]bool)
	seen[prog] = true
	var out []*ast.ImportDecl
	var visit func(p *ast.Program)
	visit = func(p *ast.Program) {
		for _, imp := range p.Imports {
			if imp.Program == nil || seen[imp.Program] {
				continue
			}
			seen[imp.Program] = true
			visit(imp.Program)
			out = append(out, imp)
		}
	}
	visit(prog)
	return out
}

// Emit generates a C11 header and source file for a single package, plus
// `.h`/`.c` ExtraFiles for any loaded imported modules.
func Emit(prog *ast.Program, opts Options) Output {
	pkg := prog.Package
	if pkg == "" {
		pkg = "main"
	}

	deps := collectDepImports(prog)
	var extras []ExtraFile
	for _, imp := range deps {
		depOut := emitUnit(imp.Program, imp.Prefix, imp.Prefix, opts)
		extras = append(extras,
			ExtraFile{Name: depOut.HeaderName, Code: depOut.HeaderCode},
			ExtraFile{Name: depOut.SourceName, Code: depOut.SourceCode},
		)
	}

	rootOut := emitUnit(prog, pkg, "", opts)
	rootOut.ExtraFiles = extras
	return rootOut
}

func emitUnit(prog *ast.Program, unitName string, prefix string, opts Options) Output {
	g := &gen{
		opts:      opts,
		ctx:       buildModCtx(prog, prefix),
		structs:   make(map[string]*ast.StructDecl),
		structCtx: make(map[string]*modCtx),
		enums:     make(map[string]*ast.EnumDecl),
		enumCtx:   make(map[string]*modCtx),
		methods:   make(map[string]*ast.FnDecl),
		methodCtx: make(map[string]*modCtx),
		fnRet:     make(map[string]string),
		varTypes:  make(map[string]string),
		localVars: make(map[string]bool),
	}

	// Register imported modules' symbols so cross-module types, methods, enums, and calls resolve.
	for _, imp := range collectDepImports(prog) {
		dmc := buildModCtx(imp.Program, imp.Prefix)
		g.registerDecls(imp.Program, dmc)
	}
	g.registerDecls(prog, g.ctx)

	hdr := g.emitHeader(prog, unitName)
	src := g.emitSource(prog, unitName)
	return Output{
		HeaderName: unitName + ".h",
		HeaderCode: hdr,
		SourceName: unitName + ".c",
		SourceCode: src,
	}
}

func (g *gen) registerDecls(prog *ast.Program, mc *modCtx) {
	for _, d := range prog.Decls {
		switch x := d.(type) {
		case *ast.StructDecl:
			cName := mc.typeName(x.Name)
			g.structs[cName] = x
			g.structCtx[cName] = mc
		case *ast.EnumDecl:
			cName := mc.typeName(x.Name)
			g.enums[cName] = x
			g.enumCtx[cName] = mc
		case *ast.FnDecl:
			if x.Receiver != nil {
				cRecv := mc.typeName(x.Receiver.TypeName)
				key := cRecv + "." + x.Name
				g.methods[key] = x
				g.methodCtx[key] = mc
				g.fnRet[key] = mc.mapType(x.ReturnType, ast.LoanNone)
			} else {
				key := mc.prefixSym(x.Name)
				g.fnRet[key] = mc.mapType(x.ReturnType, ast.LoanNone)
			}
		}
	}
}

type gen struct {
	opts      Options
	ctx       *modCtx
	structs   map[string]*ast.StructDecl
	structCtx map[string]*modCtx
	enums     map[string]*ast.EnumDecl
	enumCtx   map[string]*modCtx
	methods   map[string]*ast.FnDecl
	methodCtx map[string]*modCtx
	fnRet     map[string]string
	varTypes  map[string]string
	ptrVars   map[string]bool
	localVars map[string]bool
}

func (g *gen) lineDirective(sb *strings.Builder, sp ast.Span) {
	if g.opts.EmitLineDirectives && sp.File != "" && sp.Line > 0 {
		fmt.Fprintf(sb, "#line %d %q\n", sp.Line, sp.File)
	}
}

func (g *gen) emitHeader(prog *ast.Program, unitName string) string {
	var sb strings.Builder
	guard := strings.ToUpper(ast.SanitizeIdent(unitName)) + "_UBE_H"
	fmt.Fprintf(&sb, "#ifndef %s\n#define %s\n\n", guard, guard)
	sb.WriteString("#include <stdint.h>\n#include <stdbool.h>\n#include <stddef.h>\n#include <stdlib.h>\n#include <stdio.h>\n#include <string.h>\n#include <math.h>\n\n")

	devVal := 0
	if g.opts.IsDev {
		devVal = 1
	}
	fmt.Fprintf(&sb, "#ifndef UBE_DEV\n#define UBE_DEV %d\n#endif\n\n", devVal)

	// Core Ube Native ABI types: 64-bit native layout matching C and Rust slice idioms.
	sb.WriteString("#ifndef UBE_STR_DEFINED\n#define UBE_STR_DEFINED\n")
	sb.WriteString("typedef struct ube_str { const char* ptr; size_t len; } ube_str;\n")
	sb.WriteString("#endif\n")
	sb.WriteString("#ifndef UBE_PRINT_HELPERS\n#define UBE_PRINT_HELPERS\n")
	sb.WriteString("static inline ube_str ube_str_lit(const char* s) { return (ube_str){ s, strlen(s) }; }\n")
	sb.WriteString("static inline void ube_println(ube_str s) { fwrite(s.ptr, 1, s.len, stdout); fputc('\\n', stdout); }\n")
	sb.WriteString("static inline void ube_println_i32(int32_t v) { printf(\"%d\\n\", v); }\n")
	sb.WriteString("static inline void ube_println_u32(uint32_t v) { printf(\"%u\\n\", v); }\n")
	sb.WriteString("static inline void ube_println_i64(int64_t v) { printf(\"%lld\\n\", (long long)v); }\n")
	sb.WriteString("static inline void ube_println_u64(uint64_t v) { printf(\"%llu\\n\", (unsigned long long)v); }\n")
	sb.WriteString("static inline void ube_println_f32(float v) { printf(\"%g\\n\", v); }\n")
	sb.WriteString("static inline void ube_println_f64(double v) { printf(\"%g\\n\", v); }\n")
	sb.WriteString("static inline void ube_println_bool(bool v) { puts(v ? \"true\" : \"false\"); }\n")
	sb.WriteString("#endif\n\n")

	// Include headers for direct imported modules.
	included := make(map[string]bool)
	for _, imp := range prog.Imports {
		if imp.Program != nil && imp.Prefix != "" && !included[imp.Prefix] {
			included[imp.Prefix] = true
			fmt.Fprintf(&sb, "#include \"%s.h\"\n", imp.Prefix)
		}
	}
	if len(included) > 0 {
		sb.WriteString("\n")
	}

	// Forward declarations for structs and enums
	for _, d := range prog.Decls {
		switch x := d.(type) {
		case *ast.StructDecl:
			if len(x.TypeParams) > 0 {
				continue
			}
			cName := g.ctx.typeName(x.Name)
			fmt.Fprintf(&sb, "typedef struct %s %s;\n", cName, cName)
		case *ast.EnumDecl:
			if len(x.TypeParams) > 0 {
				continue
			}
			cName := g.ctx.typeName(x.Name)
			fmt.Fprintf(&sb, "typedef struct %s %s;\n", cName, cName)
		}
	}
	sb.WriteString("\n")

	// Full struct definitions (C-compatible ABI layout by default)
	for _, d := range prog.Decls {
		s, ok := d.(*ast.StructDecl)
		if !ok || len(s.TypeParams) > 0 {
			continue
		}
		if s.ExternC && len(s.Fields) == 0 {
			continue // layout comes from the host C header / ABI contract
		}
		cName := g.ctx.typeName(s.Name)
		g.lineDirective(&sb, s.Span)
		fmt.Fprintf(&sb, "struct %s {\n", cName)
		for _, f := range s.Fields {
			fmt.Fprintf(&sb, "    %s %s;\n", g.ctx.mapType(f.Type, ast.LoanNone), f.Name)
		}
		sb.WriteString("};\n\n")
	}

	// Tagged union enums
	for _, d := range prog.Decls {
		e, ok := d.(*ast.EnumDecl)
		if !ok || len(e.TypeParams) > 0 {
			continue
		}
		cName := g.ctx.typeName(e.Name)
		g.lineDirective(&sb, e.Span)
		fmt.Fprintf(&sb, "typedef enum {\n")
		for i, v := range e.Variants {
			fmt.Fprintf(&sb, "    %s_%s = %d,\n", cName, v.Name, i)
		}
		fmt.Fprintf(&sb, "} %s_Tag;\n\n", cName)
		fmt.Fprintf(&sb, "struct %s {\n    %s_Tag tag;\n", cName, cName)
		hasPayload := false
		for _, v := range e.Variants {
			if len(v.Fields) > 0 {
				hasPayload = true
				break
			}
		}
		if hasPayload {
			sb.WriteString("    union {\n")
			for _, v := range e.Variants {
				if len(v.Fields) == 0 {
					continue
				}
				sb.WriteString("        struct { ")
				for fi, ft := range v.Fields {
					fmt.Fprintf(&sb, "%s _%d; ", g.ctx.mapType(ft, ast.LoanNone), fi)
				}
				fmt.Fprintf(&sb, "} %s;\n", v.Name)
			}
			sb.WriteString("    } data;\n")
		}
		sb.WriteString("};\n\n")
	}

	// Constants
	for _, d := range prog.Decls {
		cd, ok := d.(*ast.ConstDecl)
		if !ok {
			continue
		}
		cName := g.ctx.prefixSym(cd.Name)
		if sl, ok := cd.Value.(*ast.StringLit); ok {
			fmt.Fprintf(&sb, "static const ube_str %s = { %q, %d };\n", cName, sl.Value, len(sl.Value))
			continue
		}
		fmt.Fprintf(&sb, "static const %s %s = %s;\n", g.inferCType(cd.Type, cd.Value), cName, g.emitExpr(cd.Value))
	}

	// Forward wrapper prototypes
	g.emitForwards(&sb, prog, true)

	// Function prototypes (including extern "C" declarations)
	for _, d := range prog.Decls {
		fn, ok := d.(*ast.FnDecl)
		if !ok || len(fn.TypeParams) > 0 {
			continue
		}
		if fn.ExternC && fn.Body != nil {
			continue
		}
		sb.WriteString(g.fnSignature(fn))
		sb.WriteString(";\n")
	}

	sb.WriteString("\n#endif\n")
	return sb.String()
}

func (g *gen) emitSource(prog *ast.Program, unitName string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "#include \"%s.h\"\n\n", unitName)

	// Emit forward wrapper methods generated from `forward field { m1, m2 }`
	g.emitForwards(&sb, prog, false)

	// Function definitions
	for _, d := range prog.Decls {
		fn, ok := d.(*ast.FnDecl)
		if !ok || fn.Body == nil || len(fn.TypeParams) > 0 || fn.ExternC {
			continue
		}
		g.ptrVars = make(map[string]bool)
		g.varTypes = make(map[string]string)
		g.localVars = make(map[string]bool)
		if fn.Receiver != nil && fn.Receiver.Name != "_" {
			g.varTypes[fn.Receiver.Name] = g.ctx.typeName(fn.Receiver.TypeName)
			g.localVars[fn.Receiver.Name] = true
			if fn.Receiver.Loan != ast.LoanNone {
				g.ptrVars[fn.Receiver.Name] = true
			}
		}
		for _, p := range fn.Params {
			if p.Name == "_" {
				continue
			}
			g.varTypes[p.Name] = g.ctx.mapType(p.Type, ast.LoanNone)
			g.localVars[p.Name] = true
			if p.Loan != ast.LoanNone {
				g.ptrVars[p.Name] = true
			}
		}
		g.lineDirective(&sb, fn.Span)
		sb.WriteString(g.fnSignature(fn))
		sb.WriteString(" {\n")
		var defers []ast.Expr
		g.emitBlock(&sb, fn.Body, 1, &defers)
		for i := len(defers) - 1; i >= 0; i-- {
			fmt.Fprintf(&sb, "    %s;\n", g.emitExpr(defers[i]))
		}
		if g.ctx.prefix == "" && fn.Name == "main" && fn.ReturnType == nil && !g.opts.SharedLib {
			sb.WriteString("    return 0;\n")
		}
		sb.WriteString("}\n\n")
	}

	return sb.String()
}

func (g *gen) emitForwards(sb *strings.Builder, prog *ast.Program, protoOnly bool) {
	for _, d := range prog.Decls {
		s, ok := d.(*ast.StructDecl)
		if !ok || len(s.Forwards) == 0 {
			continue
		}
		cStruct := g.ctx.typeName(s.Name)
		fieldTypes := make(map[string]string)
		for _, f := range s.Fields {
			if nt, ok := f.Type.(*ast.NamedType); ok {
				if nt.Namespace != "" {
					if p, ok := g.ctx.importPrefixes[nt.Namespace]; ok {
						fieldTypes[f.Name] = p + "_" + nt.Name
					} else {
						fieldTypes[f.Name] = nt.Namespace + "_" + nt.Name
					}
				} else {
					fieldTypes[f.Name] = g.ctx.typeName(nt.Name)
				}
			}
		}
		for _, fwd := range s.Forwards {
			ft := fieldTypes[fwd.Field]
			for _, mname := range fwd.Methods {
				key := ft + "." + mname
				target := g.methods[key]
				if target == nil {
					continue
				}
				tmc := g.methodCtx[key]
				if tmc == nil {
					tmc = g.ctx
				}
				ret := tmc.mapType(target.ReturnType, ast.LoanNone)
				recvPtr := ""
				if target.Receiver != nil && target.Receiver.Loan != ast.LoanNone {
					recvPtr = "*"
				}
				constKw := ""
				if target.Receiver != nil && target.Receiver.Loan == ast.LoanView {
					constKw = "const "
				}
				fmt.Fprintf(sb, "%s %s_%s(%s%s%s self", ret, cStruct, mname, constKw, cStruct, recvPtr)
				var callArgs []string
				if target.Receiver != nil && target.Receiver.Loan != ast.LoanNone {
					callArgs = append(callArgs, "&self->"+fwd.Field)
				} else {
					callArgs = append(callArgs, "self."+fwd.Field)
				}
				for i, p := range target.Params {
					pname := p.Name
					if pname == "_" {
						pname = fmt.Sprintf("_unused_%d", i)
					}
					fmt.Fprintf(sb, ", %s %s", tmc.mapType(p.Type, p.Loan), pname)
					callArgs = append(callArgs, pname)
				}
				if protoOnly {
					sb.WriteString(");\n")
					continue
				}
				sb.WriteString(") {\n    ")
				if target.ReturnType != nil {
					sb.WriteString("return ")
				}
				fmt.Fprintf(sb, "%s_%s(%s);\n}\n\n", ft, mname, strings.Join(callArgs, ", "))
			}
		}
	}
}

func (g *gen) fnSignature(fn *ast.FnDecl) string {
	var sb strings.Builder
	if fn.Export {
		sb.WriteString("#if defined(_WIN32)\n__declspec(dllexport)\n#else\n__attribute__((visibility(\"default\")))\n#endif\n")
	}
	name := g.ctx.prefixSym(fn.Name)
	if fn.Receiver != nil {
		name = g.ctx.typeName(fn.Receiver.TypeName) + "_" + fn.Name
	}
	ret := "void"
	if g.ctx.prefix == "" && fn.Name == "main" && fn.ReturnType == nil && !g.opts.SharedLib {
		ret = "int"
	} else if fn.ReturnType != nil {
		ret = g.ctx.mapType(fn.ReturnType, ast.LoanNone)
	}
	fmt.Fprintf(&sb, "%s %s(", ret, name)
	var params []string
	if fn.Receiver != nil {
		r := fn.Receiver
		rType := g.ctx.typeName(r.TypeName)
		rName := r.Name
		if rName == "_" {
			rName = "_self_unused"
		}
		switch r.Loan {
		case ast.LoanView:
			params = append(params, fmt.Sprintf("const %s* %s", rType, rName))
		case ast.LoanMut:
			params = append(params, fmt.Sprintf("%s* %s", rType, rName))
		default:
			params = append(params, fmt.Sprintf("%s %s", rType, rName))
		}
	}
	for i, p := range fn.Params {
		pname := p.Name
		if pname == "_" {
			pname = fmt.Sprintf("_unused_%d", i)
		}
		params = append(params, fmt.Sprintf("%s %s", g.ctx.mapType(p.Type, p.Loan), pname))
	}
	if len(params) == 0 {
		sb.WriteString("void")
	} else {
		sb.WriteString(strings.Join(params, ", "))
	}
	sb.WriteString(")")
	return sb.String()
}

func (g *gen) emitBlock(sb *strings.Builder, blk *ast.BlockStmt, indent int, defers *[]ast.Expr) {
	pad := strings.Repeat("    ", indent)
	for _, st := range blk.Stmts {
		switch s := st.(type) {
		case *ast.LetStmt:
			g.lineDirective(sb, s.Span)
			if s.Name == "_" {
				fmt.Fprintf(sb, "%s(void)(%s);\n", pad, g.emitExpr(s.Value))
				continue
			}
			typ := g.inferCType(s.Type, s.Value)
			g.varTypes[s.Name] = typ
			g.localVars[s.Name] = true
			if s.Mutable {
				fmt.Fprintf(sb, "%s%s %s = %s;\n", pad, typ, s.Name, g.emitExpr(s.Value))
			} else {
				fmt.Fprintf(sb, "%sconst %s %s = %s;\n", pad, typ, s.Name, g.emitExpr(s.Value))
			}
		case *ast.AssignStmt:
			g.lineDirective(sb, s.Span)
			fmt.Fprintf(sb, "%s%s %s %s;\n", pad, g.emitExpr(s.Target), s.Op, g.emitExpr(s.Value))
		case *ast.DeferStmt:
			*defers = append(*defers, s.Expr)
		case *ast.ReturnStmt:
			for i := len(*defers) - 1; i >= 0; i-- {
				fmt.Fprintf(sb, "%s%s;\n", pad, g.emitExpr((*defers)[i]))
			}
			if s.Value != nil {
				fmt.Fprintf(sb, "%sreturn %s;\n", pad, g.emitExpr(s.Value))
			} else {
				fmt.Fprintf(sb, "%sreturn;\n", pad)
			}
		case *ast.ExprStmt:
			g.lineDirective(sb, s.Span)
			fmt.Fprintf(sb, "%s%s;\n", pad, g.emitExpr(s.Expr))
		case *ast.IfStmt:
			fmt.Fprintf(sb, "%sif (%s) {\n", pad, g.emitExpr(s.Cond))
			g.emitBlock(sb, s.Then, indent+1, defers)
			if s.Else != nil {
				if eb, ok := s.Else.(*ast.BlockStmt); ok {
					fmt.Fprintf(sb, "%s} else {\n", pad)
					g.emitBlock(sb, eb, indent+1, defers)
					fmt.Fprintf(sb, "%s}\n", pad)
				} else if ei, ok := s.Else.(*ast.IfStmt); ok {
					fmt.Fprintf(sb, "%s} else ", pad)
					g.emitBlock(sb, &ast.BlockStmt{Stmts: []ast.Stmt{ei}}, 0, defers)
				}
			} else {
				fmt.Fprintf(sb, "%s}\n", pad)
			}
		case *ast.WhileStmt:
			fmt.Fprintf(sb, "%swhile (%s) {\n", pad, g.emitExpr(s.Cond))
			g.emitBlock(sb, s.Body, indent+1, defers)
			fmt.Fprintf(sb, "%s}\n", pad)
		case *ast.BreakStmt:
			fmt.Fprintf(sb, "%sbreak;\n", pad)
		case *ast.ContinueStmt:
			fmt.Fprintf(sb, "%scontinue;\n", pad)
		case *ast.MatchStmt:
			subj := g.emitExpr(s.Subject)
			fmt.Fprintf(sb, "%sswitch ((%s).tag) {\n", pad, subj)
			for _, arm := range s.Arms {
				if arm.Pattern.IsWildcard {
					fmt.Fprintf(sb, "%sdefault: {\n", pad)
				} else {
					cEnum := g.resolveEnumName(arm.Pattern.EnumName)
					fmt.Fprintf(sb, "%scase %s_%s: {\n", pad, cEnum, arm.Pattern.Variant)
					emc := g.enumCtx[cEnum]
					if emc == nil {
						emc = g.ctx
					}
					for bi, b := range arm.Pattern.Bindings {
						if b == "_" {
							continue
						}
						bt := "int32_t"
						if ed, ok := g.enums[cEnum]; ok {
							for _, v := range ed.Variants {
								if v.Name == arm.Pattern.Variant && bi < len(v.Fields) {
									bt = emc.mapType(v.Fields[bi], ast.LoanNone)
									break
								}
							}
						}
						g.varTypes[b] = bt
						g.localVars[b] = true
						fmt.Fprintf(sb, "%s    %s %s = (%s).data.%s._%d;\n", pad, bt, b, subj, arm.Pattern.Variant, bi)
					}
				}
				g.emitBlock(sb, arm.Body, indent+1, defers)
				fmt.Fprintf(sb, "%s    break;\n%s}\n", pad, pad)
			}
			fmt.Fprintf(sb, "%s}\n", pad)
		}
	}
}

func (g *gen) resolveEnumName(name string) string {
	if strings.Contains(name, "::") {
		parts := strings.SplitN(name, "::", 2)
		if p, ok := g.ctx.importPrefixes[parts[0]]; ok {
			return p + "_" + parts[1]
		}
		return parts[0] + "_" + parts[1]
	}
	return g.ctx.typeName(name)
}

func (g *gen) resolvePathKey(parts []string) string {
	if len(parts) >= 2 {
		if p, ok := g.ctx.importPrefixes[parts[0]]; ok {
			return p + "_" + strings.Join(parts[1:], "_")
		}
	}
	return strings.Join(parts, "_")
}

var cMathBuiltins = map[string]string{
	"sin": "sinf", "cos": "cosf", "tan": "tanf",
	"asin": "asinf", "acos": "acosf", "atan": "atanf", "atan2": "atan2f",
	"sqrt": "sqrtf", "abs": "fabsf", "floor": "floorf", "ceil": "ceilf",
	"pow": "powf",
}

// typeOfExpr resolves the C type of simple expressions for typed lowering.
func (g *gen) typeOfExpr(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.IdentExpr:
		return g.varTypes[e.Name]
	case *ast.FieldExpr:
		ot := g.typeOfExpr(e.Object)
		if sd, ok := g.structs[ot]; ok {
			smc := g.structCtx[ot]
			if smc == nil {
				smc = g.ctx
			}
			for _, f := range sd.Fields {
				if f.Name == e.Field {
					return smc.mapType(f.Type, ast.LoanNone)
				}
			}
		}
	case *ast.CallExpr:
		if id, ok := e.Callee.(*ast.IdentExpr); ok {
			if _, isMath := cMathBuiltins[id.Name]; isMath {
				return "float"
			}
		}
		if fe, ok := e.Callee.(*ast.FieldExpr); ok {
			ot := g.typeOfExpr(fe.Object)
			if rt, ok := g.fnRet[ot+"."+fe.Field]; ok {
				return rt
			}
		}
		if pe, ok := e.Callee.(*ast.PathExpr); ok {
			if len(pe.Parts) == 2 {
				cEnum := g.ctx.typeName(pe.Parts[0])
				if _, isEnum := g.enums[cEnum]; isEnum {
					return cEnum
				}
			}
			if len(pe.Parts) == 3 {
				if p, ok := g.ctx.importPrefixes[pe.Parts[0]]; ok {
					cEnum := p + "_" + pe.Parts[1]
					if _, isEnum := g.enums[cEnum]; isEnum {
						return cEnum
					}
				}
			}
			key := g.resolvePathKey(pe.Parts)
			if rt, ok := g.fnRet[key]; ok {
				return rt
			}
		}
		if id, ok := e.Callee.(*ast.IdentExpr); ok {
			if !g.localVars[id.Name] {
				if rt, ok := g.fnRet[g.ctx.prefixSym(id.Name)]; ok {
					return rt
				}
			}
			if rt, ok := g.fnRet[id.Name]; ok {
				return rt
			}
		}
	case *ast.LoanExpr:
		return g.typeOfExpr(e.Expr)
	}
	return ""
}

func (g *gen) emitExpr(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.IntLit:
		return e.Raw
	case *ast.FloatLit:
		return e.Raw + "f"
	case *ast.StringLit:
		return fmt.Sprintf("ube_str_lit(%q)", e.Value)
	case *ast.BoolLit:
		if e.Value {
			return "true"
		}
		return "false"
	case *ast.IdentExpr:
		if !g.localVars[e.Name] && (g.ctx.localFuncs[e.Name] || g.ctx.localConsts[e.Name]) {
			return g.ctx.prefixSym(e.Name)
		}
		return e.Name
	case *ast.MoveExpr:
		return g.emitExpr(e.Expr)
	case *ast.LoanExpr:
		inner := g.emitExpr(e.Expr)
		if g.ptrVars[inner] {
			return inner // re-borrowing an already-pointer loan param
		}
		return "&" + inner
	case *ast.UnaryExpr:
		return fmt.Sprintf("(%s%s)", e.Op, g.emitExpr(e.Expr))
	case *ast.BinaryExpr:
		return fmt.Sprintf("(%s %s %s)", g.emitExpr(e.Left), e.Op, g.emitExpr(e.Right))
	case *ast.FieldExpr:
		obj := g.emitExpr(e.Object)
		if g.ptrVars[obj] {
			return fmt.Sprintf("%s->%s", obj, e.Field)
		}
		return fmt.Sprintf("%s.%s", obj, e.Field)
	case *ast.IndexExpr:
		return fmt.Sprintf("%s.ptr[%s]", g.emitExpr(e.Object), g.emitExpr(e.Index))
	case *ast.PathExpr:
		if len(e.Parts) == 2 {
			// Local Enum::Variant -> (Enum){ .tag = Enum_Variant }
			cEnum := g.ctx.typeName(e.Parts[0])
			if ed, ok := g.enums[cEnum]; ok {
				for _, v := range ed.Variants {
					if v.Name == e.Parts[1] && len(v.Fields) == 0 {
						return fmt.Sprintf("(%s){ .tag = %s_%s }", cEnum, cEnum, e.Parts[1])
					}
				}
			}
			// Imported module const/symbol: alias::SYM -> prefix_SYM
			if p, ok := g.ctx.importPrefixes[e.Parts[0]]; ok {
				return p + "_" + e.Parts[1]
			}
		}
		if len(e.Parts) == 3 {
			// Imported Enum::Variant: alias::Enum::Variant
			if p, ok := g.ctx.importPrefixes[e.Parts[0]]; ok {
				cEnum := p + "_" + e.Parts[1]
				if ed, ok := g.enums[cEnum]; ok {
					for _, v := range ed.Variants {
						if v.Name == e.Parts[2] && len(v.Fields) == 0 {
							return fmt.Sprintf("(%s){ .tag = %s_%s }", cEnum, cEnum, e.Parts[2])
						}
					}
				}
			}
		}
		return g.resolvePathKey(e.Parts)
	case *ast.StructLit:
		var fields []string
		for _, f := range e.Fields {
			fields = append(fields, fmt.Sprintf(".%s = %s", f.Name, g.emitExpr(f.Value)))
		}
		return fmt.Sprintf("(%s){ %s }", g.ctx.typeName(e.Name), strings.Join(fields, ", "))
	case *ast.CallExpr:
		// Compile-time dev/prod switch
		if id, ok := e.Callee.(*ast.IdentExpr); ok && id.Name == "is_dev" && len(e.Args) == 0 {
			return "UBE_DEV"
		}
		// Typed println routing
		if id, ok := e.Callee.(*ast.IdentExpr); ok && id.Name == "println" && len(e.Args) == 1 {
			ct := g.inferCType(nil, e.Args[0])
			switch ct {
			case "ube_str":
				return fmt.Sprintf("ube_println(%s)", g.emitExpr(e.Args[0]))
			case "float":
				return fmt.Sprintf("ube_println_f32(%s)", g.emitExpr(e.Args[0]))
			case "double":
				return fmt.Sprintf("ube_println_f64(%s)", g.emitExpr(e.Args[0]))
			case "bool":
				return fmt.Sprintf("ube_println_bool(%s)", g.emitExpr(e.Args[0]))
			case "int64_t":
				return fmt.Sprintf("ube_println_i64(%s)", g.emitExpr(e.Args[0]))
			case "uint64_t":
				return fmt.Sprintf("ube_println_u64(%s)", g.emitExpr(e.Args[0]))
			case "uint32_t", "uint16_t", "uint8_t", "size_t":
				return fmt.Sprintf("ube_println_u32((uint32_t)(%s))", g.emitExpr(e.Args[0]))
			default:
				return fmt.Sprintf("ube_println_i32((int32_t)(%s))", g.emitExpr(e.Args[0]))
			}
		}
		// Math builtins: Ube f32 math lowers to C float intrinsics.
		if id, ok := e.Callee.(*ast.IdentExpr); ok {
			if cname, isMath := cMathBuiltins[id.Name]; isMath {
				var args []string
				for _, a := range e.Args {
					args = append(args, g.emitExpr(a))
				}
				return fmt.Sprintf("%s(%s)", cname, strings.Join(args, ", "))
			}
		}
		// Method call lowering: obj.method(args...) -> Type_method(&obj, args...)
		if fe, ok := e.Callee.(*ast.FieldExpr); ok {
			objName := g.emitExpr(fe.Object)
			objType := g.typeOfExpr(fe.Object)
			if objType == "" {
				objType = g.varTypes[objName]
			}
			if m, isMethod := g.methods[objType+"."+fe.Field]; isMethod {
				recvArg := objName
				if m.Receiver != nil && m.Receiver.Loan != ast.LoanNone && !g.ptrVars[objName] {
					recvArg = "&" + objName
				}
				args := []string{recvArg}
				for _, a := range e.Args {
					args = append(args, g.emitExpr(a))
				}
				return fmt.Sprintf("%s_%s(%s)", objType, fe.Field, strings.Join(args, ", "))
			}
		}
		// Enum variant constructor: Enum::Variant(args...) or alias::Enum::Variant(args...)
		if pe, ok := e.Callee.(*ast.PathExpr); ok {
			if len(pe.Parts) == 2 {
				cEnum := g.ctx.typeName(pe.Parts[0])
				if _, isEnum := g.enums[cEnum]; isEnum {
					var inits []string
					for i, a := range e.Args {
						inits = append(inits, fmt.Sprintf("._%d = %s", i, g.emitExpr(a)))
					}
					return fmt.Sprintf("(%s){ .tag = %s_%s, .data.%s = { %s } }", cEnum, cEnum, pe.Parts[1], pe.Parts[1], strings.Join(inits, ", "))
				}
			}
			if len(pe.Parts) == 3 {
				if p, ok := g.ctx.importPrefixes[pe.Parts[0]]; ok {
					cEnum := p + "_" + pe.Parts[1]
					if _, isEnum := g.enums[cEnum]; isEnum {
						var inits []string
						for i, a := range e.Args {
							inits = append(inits, fmt.Sprintf("._%d = %s", i, g.emitExpr(a)))
						}
						return fmt.Sprintf("(%s){ .tag = %s_%s, .data.%s = { %s } }", cEnum, cEnum, pe.Parts[2], pe.Parts[2], strings.Join(inits, ", "))
					}
				}
			}
		}
		var args []string
		for _, a := range e.Args {
			args = append(args, g.emitExpr(a))
		}
		return fmt.Sprintf("%s(%s)", g.emitExpr(e.Callee), strings.Join(args, ", "))
	default:
		return "0"
	}
}

func (g *gen) inferCType(t ast.TypeExpr, val ast.Expr) string {
	if t != nil {
		return g.ctx.mapType(t, ast.LoanNone)
	}
	if val == nil {
		return "int32_t"
	}
	switch v := val.(type) {
	case *ast.IntLit:
		return "int32_t"
	case *ast.FloatLit:
		return "float"
	case *ast.StringLit:
		return "ube_str"
	case *ast.BoolLit:
		return "bool"
	case *ast.StructLit:
		return g.ctx.typeName(v.Name)
	case *ast.IdentExpr:
		if ct, ok := g.varTypes[v.Name]; ok && ct != "" {
			return ct
		}
	case *ast.LoanExpr:
		return g.inferCType(nil, v.Expr)
	case *ast.FieldExpr:
		if ct := g.typeOfExpr(v); ct != "" {
			return ct
		}
	case *ast.PathExpr:
		if len(v.Parts) == 2 {
			cEnum := g.ctx.typeName(v.Parts[0])
			if _, ok := g.enums[cEnum]; ok {
				return cEnum
			}
		}
		if len(v.Parts) == 3 {
			if p, ok := g.ctx.importPrefixes[v.Parts[0]]; ok {
				cEnum := p + "_" + v.Parts[1]
				if _, ok := g.enums[cEnum]; ok {
					return cEnum
				}
			}
		}
	case *ast.CallExpr:
		if ct := g.typeOfExpr(v); ct != "" && ct != "void" {
			return ct
		}
	case *ast.BinaryExpr:
		switch v.Op {
		case "==", "!=", "<", "<=", ">", ">=", "&&", "||":
			return "bool"
		}
		return cPromote(g.inferCType(nil, v.Left), g.inferCType(nil, v.Right))
	case *ast.UnaryExpr:
		if v.Op == "!" {
			return "bool"
		}
		return g.inferCType(nil, v.Expr)
	}
	return "int32_t"
}

// cPromote applies C usual arithmetic conversions to the common cases that
// appear in Ube expressions so `let` bindings preserve f32/f64/i64 widths.
func cPromote(a, b string) string {
	rank := map[string]int{
		"bool": 0, "int8_t": 1, "uint8_t": 1, "int16_t": 2, "uint16_t": 2,
		"int32_t": 3, "uint32_t": 3, "int64_t": 4, "uint64_t": 5,
		"float": 6, "double": 7,
	}
	ra, oka := rank[a]
	rb, okb := rank[b]
	if !oka {
		return b
	}
	if !okb {
		return a
	}
	if a == b {
		return a
	}
	if ra >= 6 || rb >= 6 {
		if ra > rb {
			return a
		}
		return b
	}
	if a == "uint64_t" || b == "uint64_t" {
		return "uint64_t"
	}
	if a == "int64_t" || b == "int64_t" {
		return "int64_t"
	}
	if a == "uint32_t" || b == "uint32_t" {
		return "uint32_t"
	}
	return "int32_t"
}
