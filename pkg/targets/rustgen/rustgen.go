package rustgen

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/typecheck"
)

// Emit ejects an Ube 0.0.1-alpha project into idiomatic, safe Rust:
//   - contract -> pub trait
//   - unit     -> pub mod + struct implementing the trait
//   - summary/intent -> /// doc comments
//   - require/ensure -> debug_assert!
//   - step DAG -> enum _Step + loop { match _step { ... } }
func Emit(cp *typecheck.CheckedProject) string {
	var sb strings.Builder
	sb.WriteString("// Ejected from Ube 0.0.1-alpha (Glass-Box Component Language)\n\n")

	// Emit contracts as Rust traits + shared data types.
	cnames := make([]string, 0, len(cp.Contracts))
	for n := range cp.Contracts {
		cnames = append(cnames, n)
	}
	sort.Strings(cnames)
	for _, cn := range cnames {
		c := cp.Contracts[cn]
		fmt.Fprintf(&sb, "/// %s\n", c.Summary)
		for _, s := range c.Structs {
			emitRustStruct(&sb, s)
		}
		for _, e := range c.Enums {
			emitRustEnum(&sb, e)
		}
		fmt.Fprintf(&sb, "pub trait %s {\n", c.Name)
		for _, cf := range c.Fns {
			fmt.Fprintf(&sb, "    /// %s\n", cf.Intent)
			for _, req := range cf.Requires {
				if req.Message != "" {
					fmt.Fprintf(&sb, "    /// Require: %s\n", req.Message)
				}
			}
			for _, ens := range cf.Ensures {
				if ens.Message != "" {
					fmt.Fprintf(&sb, "    /// Ensure: %s\n", ens.Message)
				}
			}
			fmt.Fprintf(&sb, "    fn %s(&self%s)%s;\n", cf.Name, rustParams(cf.Params), rustRet(cf.ReturnType))
		}
		sb.WriteString("}\n\n")
	}

	// Emit units as Rust modules with impl blocks.
	unames := make([]string, 0, len(cp.Project.Units))
	for n := range cp.Project.Units {
		unames = append(unames, n)
	}
	sort.Strings(unames)
	for _, un := range unames {
		u := cp.Project.Units[un]
		up := cp.Project.UnitPrograms[un]
		fmt.Fprintf(&sb, "/// %s\npub mod %s {\n    use super::*;\n", u.Summary, strings.ToLower(u.Name))
		for _, s := range up.Structs {
			emitRustStruct(&sb, s)
		}
		for _, e := range up.Enums {
			emitRustEnum(&sb, e)
		}
		if len(u.Requires) == 0 {
			fmt.Fprintf(&sb, "    pub struct %s;\n", u.Name)
		} else {
			var gparams, fields []string
			for i, req := range u.Requires {
				gp := fmt.Sprintf("T%d: %s", i, req)
				gparams = append(gparams, gp)
				fields = append(fields, fmt.Sprintf("pub %s: T%d", strings.ToLower(req), i))
			}
			fmt.Fprintf(&sb, "    pub struct %s<%s> { %s }\n", u.Name, strings.Join(gparams, ", "), strings.Join(fields, ", "))
		}
		if u.Implements != "" {
			if len(u.Requires) == 0 {
				fmt.Fprintf(&sb, "    impl %s for %s {\n", u.Implements, u.Name)
			} else {
				var gparams, gnames []string
				for i, req := range u.Requires {
					gparams = append(gparams, fmt.Sprintf("T%d: %s", i, req))
					gnames = append(gnames, fmt.Sprintf("T%d", i))
				}
				fmt.Fprintf(&sb, "    impl<%s> %s for %s<%s> {\n", strings.Join(gparams, ", "), u.Implements, u.Name, strings.Join(gnames, ", "))
			}
			for _, fn := range up.Fns {
				emitRustFn(&sb, cp, u, fn, "        ")
			}
			sb.WriteString("    }\n")
		}
		sb.WriteString("}\n\n")
	}

	return sb.String()
}

func emitRustStruct(sb *strings.Builder, s *ast.StructDecl) {
	if s.Summary != "" {
		fmt.Fprintf(sb, "/// %s\n", s.Summary)
	}
	sb.WriteString("#[derive(Debug, Clone, PartialEq)]\n")
	fmt.Fprintf(sb, "pub struct %s {\n", s.Name)
	for _, f := range s.Fields {
		fmt.Fprintf(sb, "    pub %s: %s,\n", f.Name, rustType(f.Type, ast.LoanNone))
	}
	sb.WriteString("}\n\n")
}

func emitRustEnum(sb *strings.Builder, e *ast.EnumDecl) {
	if e.Summary != "" {
		fmt.Fprintf(sb, "/// %s\n", e.Summary)
	}
	sb.WriteString("#[derive(Debug, Clone, PartialEq)]\n")
	fmt.Fprintf(sb, "pub enum %s {\n", e.Name)
	for _, v := range e.Variants {
		if len(v.Fields) == 0 {
			fmt.Fprintf(sb, "    %s,\n", v.Name)
		} else {
			var fs []string
			for _, ft := range v.Fields {
				fs = append(fs, rustType(ft, ast.LoanNone))
			}
			fmt.Fprintf(sb, "    %s(%s),\n", v.Name, strings.Join(fs, ", "))
		}
	}
	sb.WriteString("}\n\n")
}

func emitRustFn(sb *strings.Builder, cp *typecheck.CheckedProject, u *ast.UnitDecl, fn *ast.FnDecl, pad string) {
	fmt.Fprintf(sb, "%s/// %s\n", pad, fn.Intent)
	fmt.Fprintf(sb, "%sfn %s(&self%s)%s {\n", pad, fn.Name, rustParams(fn.Params), rustRet(fn.ReturnType))
	if cf := cp.ContractFns[u.Implements+"."+fn.Name]; cf != nil {
		for _, req := range cf.Requires {
			fmt.Fprintf(sb, "%s    debug_assert!(%s, %q);\n", pad, rustExpr(req.Cond, u), req.Message)
		}
	}
	fmt.Fprintf(sb, "%s    enum _Step {\n", pad)
	for _, st := range fn.Steps {
		if len(st.Inputs) == 0 {
			fmt.Fprintf(sb, "%s        %s,\n", pad, st.ID)
		} else {
			var ts []string
			for _, in := range st.Inputs {
				ts = append(ts, rustType(in.Type, in.Loan))
			}
			fmt.Fprintf(sb, "%s        %s(%s),\n", pad, st.ID, strings.Join(ts, ", "))
		}
	}
	fmt.Fprintf(sb, "%s    }\n", pad)
	var entryArgs []string
	for _, p := range fn.Params {
		entryArgs = append(entryArgs, p.Name)
	}
	if len(entryArgs) > 0 {
		fmt.Fprintf(sb, "%s    let mut _step = _Step::%s(%s);\n", pad, fn.EntryStep, strings.Join(entryArgs, ", "))
	} else {
		fmt.Fprintf(sb, "%s    let mut _step = _Step::%s;\n", pad, fn.EntryStep)
	}
	fmt.Fprintf(sb, "%s    loop {\n%s        match _step {\n", pad, pad)
	for _, st := range fn.Steps {
		fmt.Fprintf(sb, "%s            // step %s: %s\n", pad, st.ID, st.Summary)
		if len(st.Inputs) == 0 {
			fmt.Fprintf(sb, "%s            _Step::%s => {\n", pad, st.ID)
		} else {
			var names []string
			for _, in := range st.Inputs {
				names = append(names, in.Name)
			}
			fmt.Fprintf(sb, "%s            _Step::%s(%s) => {\n", pad, st.ID, strings.Join(names, ", "))
		}
		emitRustBlock(sb, st.Body, u, fn, pad+"                ")
		fmt.Fprintf(sb, "%s            }\n", pad)
	}
	fmt.Fprintf(sb, "%s        }\n%s    }\n%s}\n", pad, pad, pad)
}

func emitRustBlock(sb *strings.Builder, blk *ast.BlockStmt, u *ast.UnitDecl, fn *ast.FnDecl, pad string) {
	if blk == nil {
		return
	}
	for _, stmt := range blk.Stmts {
		switch s := stmt.(type) {
		case *ast.LetStmt:
			mut := ""
			if s.Mutable {
				mut = "mut "
			}
			fmt.Fprintf(sb, "%slet %s%s = %s;\n", pad, mut, s.Name, rustExpr(s.Value, u))
		case *ast.NextStmt:
			var args []string
			for _, a := range s.Args {
				args = append(args, rustExpr(a, u))
			}
			if len(args) > 0 {
				fmt.Fprintf(sb, "%s_step = _Step::%s(%s);\n", pad, s.Target, strings.Join(args, ", "))
			} else {
				fmt.Fprintf(sb, "%s_step = _Step::%s;\n", pad, s.Target)
			}
		case *ast.DoneStmt:
			if _, isRes := fn.ReturnType.(*ast.ResultType); isRes {
				fmt.Fprintf(sb, "%sreturn Ok(%s);\n", pad, rustExpr(s.Value, u))
			} else if s.Value != nil {
				fmt.Fprintf(sb, "%sreturn %s;\n", pad, rustExpr(s.Value, u))
			} else {
				fmt.Fprintf(sb, "%sreturn;\n", pad)
			}
		case *ast.FailStmt:
			fmt.Fprintf(sb, "%sreturn Err((%s).into());\n", pad, rustExpr(s.Value, u))
		case *ast.BranchStmt:
			fmt.Fprintf(sb, "%sif %s {\n", pad, rustExpr(s.Cond, u))
			emitRustBlock(sb, s.Then, u, fn, pad+"    ")
			fmt.Fprintf(sb, "%s} else {\n", pad)
			emitRustBlock(sb, s.Else, u, fn, pad+"    ")
			fmt.Fprintf(sb, "%s}\n", pad)
		case *ast.ExprStmt:
			fmt.Fprintf(sb, "%s%s;\n", pad, rustExpr(s.Expr, u))
		}
	}
}

func rustParams(params []ast.Param) string {
	var out []string
	for _, p := range params {
		out = append(out, fmt.Sprintf("%s: %s", p.Name, rustType(p.Type, p.Loan)))
	}
	if len(out) == 0 {
		return ""
	}
	return ", " + strings.Join(out, ", ")
}

func rustRet(t ast.TypeExpr) string {
	if t == nil {
		return ""
	}
	return " -> " + rustType(t, ast.LoanNone)
}

func rustType(t ast.TypeExpr, loan ast.LoanKind) string {
	if t == nil {
		return "()"
	}
	switch x := t.(type) {
	case *ast.LoanType:
		return rustType(x.Inner, x.Kind)
	case *ast.SliceType:
		return "&[" + rustType(x.Elem, ast.LoanNone) + "]"
	case *ast.OptionalType:
		return "Option<" + rustType(x.Inner, ast.LoanNone) + ">"
	case *ast.ResultType:
		return fmt.Sprintf("Result<%s, %s>", rustType(x.Ok, ast.LoanNone), rustType(x.Err, ast.LoanNone))
	case *ast.NamedType:
		base := x.Name
		if base == "string" {
			base = "String"
		}
		if loan == ast.LoanView {
			return "&" + base
		}
		if loan == ast.LoanMut {
			return "&mut " + base
		}
		return base
	default:
		return "()"
	}
}

func rustExpr(expr ast.Expr, u *ast.UnitDecl) string {
	if expr == nil {
		return "()"
	}
	switch e := expr.(type) {
	case *ast.IntLit:
		return e.Raw
	case *ast.FloatLit:
		return e.Raw
	case *ast.StringLit:
		return fmt.Sprintf("%q.to_string()", e.Value)
	case *ast.BoolLit:
		if e.Value {
			return "true"
		}
		return "false"
	case *ast.IdentExpr:
		return e.Name
	case *ast.LoanExpr:
		return rustExpr(e.Expr, u)
	case *ast.MoveExpr:
		return rustExpr(e.Expr, u)
	case *ast.CastExpr:
		return fmt.Sprintf("(%s as %s)", rustExpr(e.Expr, u), rustType(e.Type, ast.LoanNone))
	case *ast.BinaryExpr:
		return fmt.Sprintf("(%s %s %s)", rustExpr(e.Left, u), e.Op, rustExpr(e.Right, u))
	case *ast.FieldExpr:
		return fmt.Sprintf("%s.%s", rustExpr(e.Object, u), e.Field)
	case *ast.IndexExpr:
		return fmt.Sprintf("%s[%s]", rustExpr(e.Object, u), rustExpr(e.Index, u))
	case *ast.TryExpr:
		return rustExpr(e.Expr, u) + "?"
	case *ast.StructLit:
		var fs []string
		for _, f := range e.Fields {
			fs = append(fs, fmt.Sprintf("%s: %s", f.Name, rustExpr(f.Value, u)))
		}
		return fmt.Sprintf("%s { %s }", e.Name, strings.Join(fs, ", "))
	case *ast.CallExpr:
		var args []string
		for _, a := range e.Args {
			args = append(args, rustExpr(a, u))
		}
		if e.IsContractCall {
			return fmt.Sprintf("self.%s.%s(%s)", strings.ToLower(e.Contract), e.Method, strings.Join(args, ", "))
		}
		if id, ok := e.Callee.(*ast.IdentExpr); ok && id.Name == "len" && len(args) == 1 {
			return fmt.Sprintf("%s.len()", args[0])
		}
		return fmt.Sprintf("%s(%s)", rustExpr(e.Callee, u), strings.Join(args, ", "))
	case *ast.RepeatExpr:
		return "/* repeat " + e.Label + " */ Default::default()"
	default:
		return "()"
	}
}
