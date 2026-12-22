package typecheck

import (
	"fmt"

	"github.com/ube-lang/ube-native/pkg/ast"
)

// ExplainError maps Ube Native ownership diagnostics to their Rust equivalents.
var ExplainError = map[string]string{
	"E0382": "value used after move (Ube: explicit `move x` transferred ownership)",
	"E0502": "cannot borrow as mutable because it is already borrowed as `view`",
	"E0499": "cannot borrow as mutable more than once at a time",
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
	Diags   []Diagnostic
}

func Check(prog *ast.Program) (*Checker, []Diagnostic) {
	c := &Checker{
		Structs: make(map[string]*ast.StructDecl),
		Enums:   make(map[string]*ast.EnumDecl),
		Traits:  make(map[string]*ast.TraitDecl),
		Funcs:   make(map[string]*ast.FnDecl),
		Methods: make(map[string]*ast.FnDecl),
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

	// Pass 2: validate forward declarations and second-class loan rules
	for _, s := range c.Structs {
		fieldMap := make(map[string]ast.FieldDecl)
		for _, f := range s.Fields {
			fieldMap[f.Name] = f
			if _, isLoan := f.Type.(*ast.LoanType); isLoan {
				c.addDiag("E0597", f.Span, fmt.Sprintf("field %q cannot store a `view`/`mut` loan; loans are second-class in Ube Native", f.Name))
			}
		}
		for _, fwd := range s.Forwards {
			if _, ok := fieldMap[fwd.Field]; !ok {
				c.addDiag("", fwd.Span, fmt.Sprintf("forward references unknown field %q in struct %s", fwd.Field, s.Name))
			}
		}
	}

	// Pass 3: check function bodies for basic ownership & mutability rules
	for _, d := range prog.Decls {
		fn, ok := d.(*ast.FnDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if _, isLoan := fn.ReturnType.(*ast.LoanType); isLoan {
			c.addDiag("E0597", fn.Span, fmt.Sprintf("function %q cannot return a `view`/`mut` loan; return by value or use `ube eject` for Rust lifetimes", fn.Name))
		}
		scope := make(map[string]*varState)
		if fn.Receiver != nil {
			scope[fn.Receiver.Name] = &varState{
				name:    fn.Receiver.Name,
				mutable: fn.Receiver.Loan == ast.LoanMut,
				loaned:  fn.Receiver.Loan,
			}
		}
		for _, p := range fn.Params {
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
			c.checkExpr(s.Value, scope)
			scope[s.Name] = &varState{
				name:    s.Name,
				mutable: s.Mutable,
				typ:     s.Type,
			}
		case *ast.AssignStmt:
			if id, ok := s.Target.(*ast.IdentExpr); ok {
				if v, exists := scope[id.Name]; exists && !v.mutable {
					c.addDiag("", id.Span, fmt.Sprintf("cannot assign to immutable variable %q (declare with `let mut`)", id.Name))
				}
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
			inner[s.Name] = &varState{name: s.Name}
			c.checkBlock(s.Body, inner)
		case *ast.ForInStmt:
			c.checkExpr(s.Iter, scope)
			inner := make(map[string]*varState, len(scope)+1)
			for k, v := range scope {
				inner[k] = v
			}
			inner[s.Name] = &varState{name: s.Name}
			c.checkBlock(s.Body, inner)
		case *ast.MatchStmt:
			c.checkExpr(s.Subject, scope)
			for _, arm := range s.Arms {
				inner := make(map[string]*varState, len(scope)+len(arm.Pattern.Bindings))
				for k, v := range scope {
					inner[k] = v
				}
				for _, b := range arm.Pattern.Bindings {
					inner[b] = &varState{name: b}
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
	case *ast.IdentExpr:
		if v, exists := scope[e.Name]; exists && v.moved {
			c.addDiag("E0382", e.Span, fmt.Sprintf("use of moved value %q", e.Name))
		}
	case *ast.BinaryExpr:
		c.checkExpr(e.Left, scope)
		c.checkExpr(e.Right, scope)
	case *ast.UnaryExpr:
		c.checkExpr(e.Expr, scope)
	case *ast.CallExpr:
		c.checkExpr(e.Callee, scope)
		for _, a := range e.Args {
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
