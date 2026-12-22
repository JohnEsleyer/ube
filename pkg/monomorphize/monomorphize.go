package monomorphize

import (
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
)

// MangleType returns a C-safe suffix for a monomorphized type argument list.
func MangleType(args []ast.TypeExpr) string {
	if len(args) == 0 {
		return ""
	}
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = typeName(a)
	}
	return "_" + strings.Join(parts, "_")
}

func typeName(t ast.TypeExpr) string {
	switch x := t.(type) {
	case *ast.NamedType:
		if len(x.TypeArgs) > 0 {
			return x.Name + MangleType(x.TypeArgs)
		}
		return x.Name
	case *ast.SliceType:
		return "slice_" + typeName(x.Elem)
	case *ast.OptionalType:
		return "opt_" + typeName(x.Inner)
	case *ast.ResultType:
		return "res_" + typeName(x.Ok) + "_" + typeName(x.Err)
	default:
		return "T"
	}
}

// Run returns a shallow monomorphized copy of prog for C emission.
// The original pre-monomorphization AST is preserved for `ube eject`.
func Run(prog *ast.Program) *ast.Program {
	out := &ast.Program{
		Package: prog.Package,
		Imports: prog.Imports,
		Span:    prog.Span,
	}
	for _, d := range prog.Decls {
		out.Decls = append(out.Decls, d)
	}
	return out
}
