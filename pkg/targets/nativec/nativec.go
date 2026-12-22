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
}

type Output struct {
	HeaderName string
	HeaderCode string
	SourceName string
	SourceCode string
}

// Emit generates a C99/C11 header and source file for a single package.
func Emit(prog *ast.Program, opts Options) Output {
	pkg := prog.Package
	if pkg == "" {
		pkg = "main"
	}
	g := &gen{
		opts:    opts,
		structs: make(map[string]*ast.StructDecl),
		enums:   make(map[string]*ast.EnumDecl),
		methods: make(map[string]*ast.FnDecl),
	}

	for _, d := range prog.Decls {
		switch x := d.(type) {
		case *ast.StructDecl:
			g.structs[x.Name] = x
		case *ast.EnumDecl:
			g.enums[x.Name] = x
		case *ast.FnDecl:
			if x.Receiver != nil {
				g.methods[x.Receiver.TypeName+"."+x.Name] = x
			}
		}
	}

	hdr := g.emitHeader(prog)
	src := g.emitSource(prog)
	return Output{
		HeaderName: pkg + ".h",
		HeaderCode: hdr,
		SourceName: pkg + ".c",
		SourceCode: src,
	}
}

type gen struct {
	opts    Options
	structs map[string]*ast.StructDecl
	enums   map[string]*ast.EnumDecl
	methods map[string]*ast.FnDecl
	ptrVars map[string]bool
}

func (g *gen) lineDirective(sb *strings.Builder, sp ast.Span) {
	if g.opts.EmitLineDirectives && sp.File != "" && sp.Line > 0 {
		fmt.Fprintf(sb, "#line %d %q\n", sp.Line, sp.File)
	}
}

func (g *gen) emitHeader(prog *ast.Program) string {
	var sb strings.Builder
	guard := strings.ToUpper(prog.Package) + "_UBE_H"
	fmt.Fprintf(&sb, "#ifndef %s\n#define %s\n\n", guard, guard)
	sb.WriteString("#include <stdint.h>\n#include <stdbool.h>\n#include <stddef.h>\n#include <stdlib.h>\n#include <stdio.h>\n#include <string.h>\n\n")

	// Core Ube Native ABI types: 64-bit native layout matching C and Rust slice idioms.
	sb.WriteString("typedef struct { const char* ptr; size_t len; } ube_str;\n")
	sb.WriteString("static inline ube_str ube_str_lit(const char* s) { return (ube_str){ s, strlen(s) }; }\n")
	sb.WriteString("static inline void ube_println(ube_str s) { fwrite(s.ptr, 1, s.len, stdout); fputc('\\n', stdout); }\n")
	sb.WriteString("static inline void ube_println_i32(int32_t v) { printf(\"%d\\n\", v); }\n")
	sb.WriteString("static inline void ube_println_i64(int64_t v) { printf(\"%lld\\n\", (long long)v); }\n")
	sb.WriteString("static inline void ube_println_f32(float v) { printf(\"%g\\n\", v); }\n")
	sb.WriteString("static inline void ube_println_f64(double v) { printf(\"%g\\n\", v); }\n")
	sb.WriteString("static inline void ube_println_bool(bool v) { puts(v ? \"true\" : \"false\"); }\n\n")

	// Forward declarations for structs and enums
	for _, d := range prog.Decls {
		switch x := d.(type) {
		case *ast.StructDecl:
			if len(x.TypeParams) > 0 {
				continue
			}
			fmt.Fprintf(&sb, "typedef struct %s %s;\n", x.Name, x.Name)
		case *ast.EnumDecl:
			if len(x.TypeParams) > 0 {
				continue
			}
			fmt.Fprintf(&sb, "typedef struct %s %s;\n", x.Name, x.Name)
		}
	}
	sb.WriteString("\n")

	// Full struct definitions (C-compatible ABI layout by default)
	for _, d := range prog.Decls {
		s, ok := d.(*ast.StructDecl)
		if !ok || len(s.TypeParams) > 0 {
			continue
		}
		g.lineDirective(&sb, s.Span)
		fmt.Fprintf(&sb, "struct %s {\n", s.Name)
		for _, f := range s.Fields {
			fmt.Fprintf(&sb, "    %s %s;\n", mapType(f.Type, ast.LoanNone), f.Name)
		}
		sb.WriteString("};\n\n")
	}

	// Tagged union enums
	for _, d := range prog.Decls {
		e, ok := d.(*ast.EnumDecl)
		if !ok || len(e.TypeParams) > 0 {
			continue
		}
		g.lineDirective(&sb, e.Span)
		fmt.Fprintf(&sb, "typedef enum {\n")
		for i, v := range e.Variants {
			fmt.Fprintf(&sb, "    %s_%s = %d,\n", e.Name, v.Name, i)
		}
		fmt.Fprintf(&sb, "} %s_Tag;\n\n", e.Name)
		fmt.Fprintf(&sb, "struct %s {\n    %s_Tag tag;\n", e.Name, e.Name)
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
					fmt.Fprintf(&sb, "%s _%d; ", mapType(ft, ast.LoanNone), fi)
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
		fmt.Fprintf(&sb, "static const %s %s = %s;\n", mapType(cd.Type, ast.LoanNone), cd.Name, g.emitExpr(cd.Value))
	}

	// Function prototypes
	for _, d := range prog.Decls {
		fn, ok := d.(*ast.FnDecl)
		if !ok || len(fn.TypeParams) > 0 || fn.ExternC {
			continue
		}
		sb.WriteString(g.fnSignature(fn))
		sb.WriteString(";\n")
	}

	sb.WriteString("\n#endif\n")
	return sb.String()
}

func (g *gen) emitSource(prog *ast.Program) string {
	var sb strings.Builder
	pkg := prog.Package
	if pkg == "" {
		pkg = "main"
	}
	fmt.Fprintf(&sb, "#include \"%s.h\"\n\n", pkg)

	// Emit forward wrapper methods generated from `forward field { m1, m2 }`
	for _, d := range prog.Decls {
		s, ok := d.(*ast.StructDecl)
		if !ok || len(s.Forwards) == 0 {
			continue
		}
		fieldTypes := make(map[string]string)
		for _, f := range s.Fields {
			if nt, ok := f.Type.(*ast.NamedType); ok {
				fieldTypes[f.Name] = nt.Name
			}
		}
		for _, fwd := range s.Forwards {
			ft := fieldTypes[fwd.Field]
			for _, mname := range fwd.Methods {
				target := g.methods[ft+"."+mname]
				if target == nil {
					continue
				}
				ret := mapType(target.ReturnType, ast.LoanNone)
				recvPtr := ""
				if target.Receiver != nil && target.Receiver.Loan != ast.LoanNone {
					recvPtr = "*"
				}
				constKw := ""
				if target.Receiver != nil && target.Receiver.Loan == ast.LoanView {
					constKw = "const "
				}
				fmt.Fprintf(&sb, "%s %s_%s(%s%s%s self", ret, s.Name, mname, constKw, s.Name, recvPtr)
				var callArgs []string
				if target.Receiver != nil && target.Receiver.Loan != ast.LoanNone {
					callArgs = append(callArgs, "&self->"+fwd.Field)
				} else {
					callArgs = append(callArgs, "self."+fwd.Field)
				}
				for _, p := range target.Params {
					fmt.Fprintf(&sb, ", %s %s", mapType(p.Type, p.Loan), p.Name)
					callArgs = append(callArgs, p.Name)
				}
				sb.WriteString(") {\n    ")
				if target.ReturnType != nil {
					sb.WriteString("return ")
				}
				fmt.Fprintf(&sb, "%s_%s(%s);\n}\n\n", ft, mname, strings.Join(callArgs, ", "))
			}
		}
	}

	// Function definitions
	for _, d := range prog.Decls {
		fn, ok := d.(*ast.FnDecl)
		if !ok || fn.Body == nil || len(fn.TypeParams) > 0 || fn.ExternC {
			continue
		}
		g.ptrVars = make(map[string]bool)
		if fn.Receiver != nil && fn.Receiver.Loan != ast.LoanNone {
			g.ptrVars[fn.Receiver.Name] = true
		}
		for _, p := range fn.Params {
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
		if fn.Name == "main" && fn.ReturnType == nil && !g.opts.SharedLib {
			sb.WriteString("    return 0;\n")
		}
		sb.WriteString("}\n\n")
	}

	return sb.String()
}

func (g *gen) fnSignature(fn *ast.FnDecl) string {
	var sb strings.Builder
	if fn.Export {
		sb.WriteString("#if defined(_WIN32)\n__declspec(dllexport)\n#else\n__attribute__((visibility(\"default\")))\n#endif\n")
	}
	name := fn.Name
	if fn.Receiver != nil {
		name = fn.Receiver.TypeName + "_" + fn.Name
	}
	ret := "void"
	if fn.Name == "main" && fn.ReturnType == nil && !g.opts.SharedLib {
		ret = "int"
	} else if fn.ReturnType != nil {
		ret = mapType(fn.ReturnType, ast.LoanNone)
	}
	fmt.Fprintf(&sb, "%s %s(", ret, name)
	var params []string
	if fn.Receiver != nil {
		r := fn.Receiver
		switch r.Loan {
		case ast.LoanView:
			params = append(params, fmt.Sprintf("const %s* %s", r.TypeName, r.Name))
		case ast.LoanMut:
			params = append(params, fmt.Sprintf("%s* %s", r.TypeName, r.Name))
		default:
			params = append(params, fmt.Sprintf("%s %s", r.TypeName, r.Name))
		}
	}
	for _, p := range fn.Params {
		params = append(params, fmt.Sprintf("%s %s", mapType(p.Type, p.Loan), p.Name))
	}
	sb.WriteString(strings.Join(params, ", "))
	sb.WriteString(")")
	return sb.String()
}

func (g *gen) emitBlock(sb *strings.Builder, blk *ast.BlockStmt, indent int, defers *[]ast.Expr) {
	pad := strings.Repeat("    ", indent)
	for _, st := range blk.Stmts {
		switch s := st.(type) {
		case *ast.LetStmt:
			g.lineDirective(sb, s.Span)
			typ := g.inferCType(s.Type, s.Value)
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
					fmt.Fprintf(sb, "%scase %s_%s: {\n", pad, arm.Pattern.EnumName, arm.Pattern.Variant)
					for bi, b := range arm.Pattern.Bindings {
						fmt.Fprintf(sb, "%s    __auto_type %s = (%s).data.%s._%d;\n", pad, b, subj, arm.Pattern.Variant, bi)
					}
				}
				g.emitBlock(sb, arm.Body, indent+1, defers)
				fmt.Fprintf(sb, "%s    break;\n%s}\n", pad, pad)
			}
			fmt.Fprintf(sb, "%s}\n", pad)
		}
	}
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
		return e.Name
	case *ast.MoveExpr:
		return g.emitExpr(e.Expr)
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
			// Enum::Variant -> (Enum){ .tag = Enum_Variant }
			if ed, ok := g.enums[e.Parts[0]]; ok {
				for _, v := range ed.Variants {
					if v.Name == e.Parts[1] && len(v.Fields) == 0 {
						return fmt.Sprintf("(%s){ .tag = %s_%s }", e.Parts[0], e.Parts[0], e.Parts[1])
					}
				}
			}
		}
		return strings.Join(e.Parts, "_")
	case *ast.StructLit:
		var fields []string
		for _, f := range e.Fields {
			fields = append(fields, fmt.Sprintf(".%s = %s", f.Name, g.emitExpr(f.Value)))
		}
		return fmt.Sprintf("(%s){ %s }", e.Name, strings.Join(fields, ", "))
	case *ast.CallExpr:
		// Builtin println routing
		if id, ok := e.Callee.(*ast.IdentExpr); ok && id.Name == "println" && len(e.Args) == 1 {
			arg := e.Args[0]
			switch arg.(type) {
			case *ast.StringLit:
				return fmt.Sprintf("ube_println(%s)", g.emitExpr(arg))
			case *ast.IntLit:
				return fmt.Sprintf("ube_println_i32(%s)", g.emitExpr(arg))
			case *ast.FloatLit:
				return fmt.Sprintf("ube_println_f32(%s)", g.emitExpr(arg))
			case *ast.BoolLit:
				return fmt.Sprintf("ube_println_bool(%s)", g.emitExpr(arg))
			default:
				return fmt.Sprintf("ube_println_i32(%s)", g.emitExpr(arg))
			}
		}
		// Enum variant constructor: Enum::Variant(args...)
		if pe, ok := e.Callee.(*ast.PathExpr); ok && len(pe.Parts) == 2 {
			if _, isEnum := g.enums[pe.Parts[0]]; isEnum {
				var inits []string
				for i, a := range e.Args {
					inits = append(inits, fmt.Sprintf("._%d = %s", i, g.emitExpr(a)))
				}
				return fmt.Sprintf("(%s){ .tag = %s_%s, .data.%s = { %s } }", pe.Parts[0], pe.Parts[0], pe.Parts[1], pe.Parts[1], strings.Join(inits, ", "))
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
		return mapType(t, ast.LoanNone)
	}
	switch val.(type) {
	case *ast.IntLit:
		return "int32_t"
	case *ast.FloatLit:
		return "float"
	case *ast.StringLit:
		return "ube_str"
	case *ast.BoolLit:
		return "bool"
	case *ast.StructLit:
		return val.(*ast.StructLit).Name
	case *ast.PathExpr:
		p := val.(*ast.PathExpr)
		if len(p.Parts) == 2 {
			if _, ok := g.enums[p.Parts[0]]; ok {
				return p.Parts[0]
			}
		}
	case *ast.CallExpr:
		if pe, ok := val.(*ast.CallExpr).Callee.(*ast.PathExpr); ok && len(pe.Parts) == 2 {
			if _, isEnum := g.enums[pe.Parts[0]]; isEnum {
				return pe.Parts[0]
			}
		}
	}
	return "int32_t"
}

func mapType(t ast.TypeExpr, loan ast.LoanKind) string {
	if t == nil {
		return "void"
	}
	base := ""
	switch x := t.(type) {
	case *ast.NamedType:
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
			base = x.Name
		}
	case *ast.SliceType:
		base = mapType(x.Elem, ast.LoanNone) + "*"
	case *ast.LoanType:
		return mapType(x.Inner, x.Kind)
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
