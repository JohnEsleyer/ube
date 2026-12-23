package typecheck

import (
	"fmt"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
)

// ExplainError maps Ube Native ownership and module diagnostics to explanations.
var ExplainError = map[string]string{
	"E0382": "value used after move (Ube: explicit `move x` transferred ownership)",
	"E0425": "unresolved qualified name, module symbol, or enum variant (check `import` or `extern \"C\"` declarations)",
	"E0432": "unresolved or circular module `import`",
	"E0499": "cannot borrow as mutable more than once at a time",
	"E0502": "cannot borrow as mutable because it is already borrowed as `view`",
	"E0597": "borrowed value does not live long enough (`view`/`mut` loans are second-class)",
}

type Diagnostic struct {
	Code    string
	Span    ast.Span
	Message string
}

func (d Diagnostic) Error() string {
	if d.Code != "" {
		return fmt.Sprintf("%s: [%s] %s", d.Span, d.Code, d.Message)
	}
	return fmt.Sprintf("%s: %s", d.Span, d.Message)
}

type varState struct {
	name    string
	mutable bool
	moved   bool
	loaned  ast.LoanKind
	typ     ast.TypeExpr
}

type Checker struct {
	Structs map[string]*ast.StructDecl
	Enums   map[string]*ast.EnumDecl
	Traits  map[string]*ast.TraitDecl
	Funcs   map[string]*ast.FnDecl
	Methods map[string]*ast.FnDecl // "Type.method" -> *FnDecl
	Imports map[string]*ast.ImportDecl
	Diags   []Diagnostic
}

func Check(prog *ast.Program) (*Checker, []Diagnostic) {
	checked := make(map[*ast.Program]bool)
	return checkWithVisited(prog, checked)
}

func checkWithVisited(prog *ast.Program, checked map[*ast.Program]bool) (*Checker, []Diagnostic) {
	c := &Checker{
		Structs: make(map[string]*ast.StructDecl),
		Enums:   make(map[string]*ast.EnumDecl),
		Traits:  make(map[string]*ast.TraitDecl),
		Funcs:   make(map[string]*ast.FnDecl),
		Methods: make(map[string]*ast.FnDecl),
		Imports: make(map[string]*ast.ImportDecl),
	}

	checked[prog] = true
	for _, imp := range prog.Imports {
		alias := imp.EffectiveAlias()
		c.Imports[alias] = imp
		if imp.Program != nil && !checked[imp.Program] {
			_, depDiags := checkWithVisited(imp.Program, checked)
			c.Diags = append(c.Diags, depDiags...)
		}
	}

	// Pass 1: collect top-level symbols
	for _, d := range prog.Decls {
		switch decl := d.(type) {
		case *ast.StructDecl:
			c.Structs[decl.Name] = decl
		case *ast.EnumDecl:
			c.Enums[decl.Name] = decl
		case *ast.TraitDecl:
			c.Traits[decl.Name] = decl
		case *ast.FnDecl:
			if decl.Receiver != nil {
				c.Methods[decl.Receiver.TypeName+"."+decl.Name] = decl
			} else {
				c.Funcs[decl.Name] = decl
			}
		}
	}

	// Pass 2: validate forward declarations, type namespaces, and second-class loan rules
	for _, s := range c.Structs {
		fieldMap := make(map[string]ast.FieldDecl)
		for _, f := range s.Fields {
			fieldMap[f.Name] = f
			if _, isLoan := f.Type.(*ast.LoanType); isLoan {
				c.addDiag("E0597", f.Span, fmt.Sprintf("field %q cannot store a `view`/`mut` loan; loans are second-class in Ube Native", f.Name))
			}
			c.checkTypeExpr(f.Type)
		}
		for _, fwd := range s.Forwards {
			if _, ok := fieldMap[fwd.Field]; !ok {
				c.addDiag("", fwd.Span, fmt.Sprintf("forward references unknown field %q in struct %s", fwd.Field, s.Name))
			}
		}
	}

	// Pass 3: check function bodies for basic ownership, mutability, and module rules
	for _, d := range prog.Decls {
		fn, ok := d.(*ast.FnDecl)
		if !ok {
			continue
		}
		if _, isLoan := fn.ReturnType.(*ast.LoanType); isLoan {
			c.addDiag("E0597", fn.Span, fmt.Sprintf("function %q cannot return a `view`/`mut` loan; return by value or use `ube eject` for Rust lifetimes", fn.Name))
		}
		c.checkTypeExpr(fn.ReturnType)
		for _, p := range fn.Params {
			c.checkTypeExpr(p.Type)
		}
		if fn.Body == nil {
			continue
		}
		scope := make(map[string]*varState)
		if fn.Receiver != nil && fn.Receiver.Name != "_" {
			scope[fn.Receiver.Name] = &varState{
				name:    fn.Receiver.Name,
				mutable: fn.Receiver.Loan == ast.LoanMut,
				loaned:  fn.Receiver.Loan,
			}
		}
		for _, p := range fn.Params {
			if p.Name == "_" {
				continue
			}
			scope[p.Name] = &varState{
				name:    p.Name,
				mutable: p.Loan == ast.LoanMut,
				loaned:  p.Loan,
				typ:     p.Type,
			}
		}
		c.checkBlock(fn.Body, scope)
	}

	return c, c.Diags
}

func (c *Checker) checkTypeExpr(t ast.TypeExpr) {
	if t == nil {
		return
	}
	switch x := t.(type) {
	case *ast.NamedType:
		if x.Namespace != "" {
			imp, ok := c.Imports[x.Namespace]
			if !ok {
				c.addDiag("E0425", x.Span, fmt.Sprintf("unknown module alias %q in type %s::%s (check your `import` statements)", x.Namespace, x.Namespace, x.Name))
			} else if imp.Program != nil && !moduleHasType(imp.Program, x.Name) {
				c.addDiag("E0425", x.Span, fmt.Sprintf("module %q (imported as %q) has no type %q", imp.Path, x.Namespace, x.Name))
			}
		}
		for _, arg := range x.TypeArgs {
			c.checkTypeExpr(arg)
		}
	case *ast.SliceType:
		c.checkTypeExpr(x.Elem)
	case *ast.OptionalType:
		c.checkTypeExpr(x.Inner)
	case *ast.ResultType:
		c.checkTypeExpr(x.Ok)
		c.checkTypeExpr(x.Err)
	case *ast.LoanType:
		c.checkTypeExpr(x.Inner)
	}
}

func moduleHasDecl(prog *ast.Program, name string) bool {
	for _, d := range prog.Decls {
		switch x := d.(type) {
		case *ast.FnDecl:
			if x.Receiver == nil && x.Name == name {
				return true
			}
		case *ast.StructDecl:
			if x.Name == name {
				return true
			}
		case *ast.EnumDecl:
			if x.Name == name {
				return true
			}
		case *ast.ConstDecl:
			if x.Name == name {
				return true
			}
		}
	}
	return false
}

func moduleHasType(prog *ast.Program, name string) bool {
	for _, d := range prog.Decls {
		switch x := d.(type) {
		case *ast.StructDecl:
			if x.Name == name {
				return true
			}
		case *ast.EnumDecl:
			if x.Name == name {
				return true
			}
		}
	}
	return false
}

func enumHasVariant(ed *ast.EnumDecl, variant string) bool {
	for _, v := range ed.Variants {
		if v.Name == variant {
			return true
		}
	}
	return false
}

func findEnumInProgram(prog *ast.Program, name string) *ast.EnumDecl {
	for _, d := range prog.Decls {
		if ed, ok := d.(*ast.EnumDecl); ok && ed.Name == name {
			return ed
		}
	}
	return nil
}

func (c *Checker) addDiag(code string, sp ast.Span, msg string) {
	c.Diags = append(c.Diags, Diagnostic{Code: code, Span: sp, Message: msg})
}

func (c *Checker) checkBlock(blk *ast.BlockStmt, parent map[string]*varState) {
	scope := make(map[string]*varState, len(parent))
	for k, v := range parent {
		scope[k] = v
	}
	for _, st := range blk.Stmts {
		switch s := st.(type) {
		case *ast.LetStmt:
			c.checkTypeExpr(s.Type)
			c.checkExpr(s.Value, scope)
			if s.Name != "_" {
				scope[s.Name] = &varState{
					name:    s.Name,
					mutable: s.Mutable,
					typ:     s.Type,
				}
			}
		case *ast.AssignStmt:
			if id, ok := s.Target.(*ast.IdentExpr); ok {
				if v, exists := scope[id.Name]; exists && !v.mutable {
					c.addDiag("", id.Span, fmt.Sprintf("cannot assign to immutable variable %q (declare with `let mut`)", id.Name))
				}
			} else if fe, ok := s.Target.(*ast.FieldExpr); ok {
				if root := rootIdent(fe.Object); root != nil {
					if v, exists := scope[root.Name]; exists && v.loaned == ast.LoanView {
						c.addDiag("E0502", fe.Span, fmt.Sprintf("cannot mutate field %q through `view` loan %q", fe.Field, root.Name))
					} else if exists && !v.mutable {
						c.addDiag("", fe.Span, fmt.Sprintf("cannot assign through immutable variable %q (declare with `let mut`)", root.Name))
					}
				}
			} else {
				c.checkExpr(s.Target, scope)
			}
			c.checkExpr(s.Value, scope)
		case *ast.ReturnStmt:
			if s.Value != nil {
				c.checkExpr(s.Value, scope)
			}
		case *ast.DeferStmt:
			c.checkExpr(s.Expr, scope)
		case *ast.ExprStmt:
			c.checkExpr(s.Expr, scope)
		case *ast.IfStmt:
			c.checkExpr(s.Cond, scope)
			c.checkBlock(s.Then, scope)
			if s.Else != nil {
				if b, ok := s.Else.(*ast.BlockStmt); ok {
					c.checkBlock(b, scope)
				} else if ei, ok := s.Else.(*ast.IfStmt); ok {
					c.checkBlock(&ast.BlockStmt{Stmts: []ast.Stmt{ei}}, scope)
				}
			}
		case *ast.WhileStmt:
			c.checkExpr(s.Cond, scope)
			c.checkBlock(s.Body, scope)
		case *ast.WhileLetStmt:
			c.checkExpr(s.Value, scope)
			inner := make(map[string]*varState, len(scope)+1)
			for k, v := range scope {
				inner[k] = v
			}
			if s.Name != "_" {
				inner[s.Name] = &varState{name: s.Name}
			}
			c.checkBlock(s.Body, inner)
		case *ast.ForInStmt:
			c.checkExpr(s.Iter, scope)
			inner := make(map[string]*varState, len(scope)+1)
			for k, v := range scope {
				inner[k] = v
			}
			if s.Name != "_" {
				inner[s.Name] = &varState{name: s.Name}
			}
			c.checkBlock(s.Body, inner)
		case *ast.MatchStmt:
			c.checkExpr(s.Subject, scope)
			for _, arm := range s.Arms {
				if arm.Pattern.EnumName != "" {
					if strings.Contains(arm.Pattern.EnumName, "::") {
						parts := strings.SplitN(arm.Pattern.EnumName, "::", 2)
						imp, ok := c.Imports[parts[0]]
						if !ok {
							c.addDiag("E0425", arm.Pattern.Span, fmt.Sprintf("unknown module alias %q in match pattern %s::%s", parts[0], arm.Pattern.EnumName, arm.Pattern.Variant))
						} else if imp.Program != nil {
							ed := findEnumInProgram(imp.Program, parts[1])
							if ed == nil {
								c.addDiag("E0425", arm.Pattern.Span, fmt.Sprintf("module %q (imported as %q) has no enum %q", imp.Path, parts[0], parts[1]))
							} else if !enumHasVariant(ed, arm.Pattern.Variant) {
								c.addDiag("E0425", arm.Pattern.Span, fmt.Sprintf("enum %s::%s has no variant %q", parts[0], parts[1], arm.Pattern.Variant))
							}
						}
					} else if ed, ok := c.Enums[arm.Pattern.EnumName]; ok {
						if !enumHasVariant(ed, arm.Pattern.Variant) {
							c.addDiag("E0425", arm.Pattern.Span, fmt.Sprintf("enum %s has no variant %q", arm.Pattern.EnumName, arm.Pattern.Variant))
						}
					}
				}
				inner := make(map[string]*varState, len(scope)+len(arm.Pattern.Bindings))
				for k, v := range scope {
					inner[k] = v
				}
				for _, b := range arm.Pattern.Bindings {
					if b != "_" {
						inner[b] = &varState{name: b}
					}
				}
				c.checkBlock(arm.Body, inner)
			}
		}
	}
}

func (c *Checker) checkExpr(expr ast.Expr, scope map[string]*varState) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.MoveExpr:
		if id, ok := e.Expr.(*ast.IdentExpr); ok {
			if v, exists := scope[id.Name]; exists {
				if v.moved {
					c.addDiag("E0382", id.Span, fmt.Sprintf("use of moved value %q", id.Name))
				}
				v.moved = true
			}
		} else {
			c.checkExpr(e.Expr, scope)
		}
	case *ast.LoanExpr:
		if id, ok := e.Expr.(*ast.IdentExpr); ok {
			if v, exists := scope[id.Name]; exists {
				if v.moved {
					c.addDiag("E0382", id.Span, fmt.Sprintf("cannot borrow moved value %q", id.Name))
				}
				if e.Kind == ast.LoanMut && !v.mutable {
					c.addDiag("", id.Span, fmt.Sprintf("cannot take `mut` loan of immutable variable %q (declare with `let mut`)", id.Name))
				}
			}
		} else {
			c.checkExpr(e.Expr, scope)
		}
	case *ast.IdentExpr:
		if v, exists := scope[e.Name]; exists && v.moved {
			c.addDiag("E0382", e.Span, fmt.Sprintf("use of moved value %q", e.Name))
		}
	case *ast.PathExpr:
		c.checkPathExpr(e)
	case *ast.BinaryExpr:
		c.checkExpr(e.Left, scope)
		c.checkExpr(e.Right, scope)
	case *ast.UnaryExpr:
		c.checkExpr(e.Expr, scope)
	case *ast.CallExpr:
		c.checkExpr(e.Callee, scope)
		viewed := make(map[string]bool)
		mutBorrowed := make(map[string]bool)
		for _, a := range e.Args {
			if loan, ok := a.(*ast.LoanExpr); ok {
				if id := rootIdent(loan.Expr); id != nil {
					switch loan.Kind {
					case ast.LoanMut:
						if mutBorrowed[id.Name] {
							c.addDiag("E0499", loan.Span, fmt.Sprintf("cannot borrow %q as `mut` more than once in the same call", id.Name))
						} else if viewed[id.Name] {
							c.addDiag("E0502", loan.Span, fmt.Sprintf("cannot borrow %q as `mut` because it is already borrowed as `view`", id.Name))
						}
						mutBorrowed[id.Name] = true
					case ast.LoanView:
						if mutBorrowed[id.Name] {
							c.addDiag("E0502", loan.Span, fmt.Sprintf("cannot borrow %q as `view` because it is already borrowed as `mut`", id.Name))
						}
						viewed[id.Name] = true
					}
				}
			}
			c.checkExpr(a, scope)
		}
	case *ast.FieldExpr:
		c.checkExpr(e.Object, scope)
	case *ast.IndexExpr:
		c.checkExpr(e.Object, scope)
		c.checkExpr(e.Index, scope)
	case *ast.StructLit:
		for _, f := range e.Fields {
			c.checkExpr(f.Value, scope)
		}
	case *ast.SliceLit:
		for _, el := range e.Elems {
			c.checkExpr(el, scope)
		}
	case *ast.TryExpr:
		c.checkExpr(e.Expr, scope)
	case *ast.OrElseExpr:
		c.checkExpr(e.Expr, scope)
		c.checkExpr(e.Fallback, scope)
	case *ast.ErrorExpr:
		c.checkExpr(e.Value, scope)
	}
}

func (c *Checker) checkPathExpr(e *ast.PathExpr) {
	if len(e.Parts) < 2 {
		return
	}
	head := e.Parts[0]
	full := strings.Join(e.Parts, "::")
	if imp, isMod := c.Imports[head]; isMod {
		if imp.Program == nil {
			return
		}
		sym := e.Parts[1]
		if !moduleHasDecl(imp.Program, sym) {
			c.addDiag("E0425", e.Span, fmt.Sprintf("module %q (imported as %q) has no declaration %q", imp.Path, head, sym))
			return
		}
		if len(e.Parts) >= 3 {
			ed := findEnumInProgram(imp.Program, sym)
			if ed == nil {
				c.addDiag("E0425", e.Span, fmt.Sprintf("in %q: %s::%s is not an enum", full, head, sym))
			} else if !enumHasVariant(ed, e.Parts[2]) {
				c.addDiag("E0425", e.Span, fmt.Sprintf("enum %s::%s has no variant %q", head, sym, e.Parts[2]))
			}
		}
		return
	}
	if ed, isEnum := c.Enums[head]; isEnum {
		if len(e.Parts) == 2 && !enumHasVariant(ed, e.Parts[1]) {
			c.addDiag("E0425", e.Span, fmt.Sprintf("enum %s has no variant %q", head, e.Parts[1]))
		}
		return
	}
	flat := strings.Join(e.Parts, "_")
	if _, isFn := c.Funcs[flat]; isFn {
		return
	}
	c.addDiag("E0425", e.Span, fmt.Sprintf("unresolved qualified name %q: no imported module %q and no extern \"C\" declaration %q (add an `import` or `extern \"C\" fn %s(...)`)", full, head, flat, flat))
}

func rootIdent(expr ast.Expr) *ast.IdentExpr {
	switch e := expr.(type) {
	case *ast.IdentExpr:
		return e
	case *ast.FieldExpr:
		return rootIdent(e.Object)
	case *ast.LoanExpr:
		return rootIdent(e.Expr)
	default:
		return nil
	}
}
