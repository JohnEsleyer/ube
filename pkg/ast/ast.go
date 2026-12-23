package ast

import "fmt"

// Span represents a source location for diagnostics and C #line directives.
type Span struct {
	File   string
	Line   int
	Column int
}

func (s Span) String() string {
	return fmt.Sprintf("%s:%d:%d", s.File, s.Line, s.Column)
}

// Program is the root AST node for a single package or compilation unit.
type Program struct {
	Package string
	Imports []*ImportDecl
	Decls   []Decl
	Span    Span
}

type ImportDecl struct {
	Path    string
	Alias   string
	Prefix  string   // canonical C/Rust module symbol prefix (set by loader)
	Program *Program // resolved module AST (set by loader, nil if unloaded)
	Span    Span
}

// EffectiveAlias returns the explicit import alias, or a default alias derived from Path.
func (d *ImportDecl) EffectiveAlias() string {
	if d.Alias != "" {
		return d.Alias
	}
	return DefaultImportAlias(d.Path)
}

// DefaultImportAlias derives a sanitized identifier from an import path.
func DefaultImportAlias(path string) string {
	p := path
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			p = p[i+1:]
			break
		}
	}
	if len(p) > 4 && p[len(p)-4:] == ".ube" {
		p = p[:len(p)-4]
	}
	return SanitizeIdent(p)
}

// SanitizeIdent converts a string into a C/Rust-safe identifier segment.
func SanitizeIdent(s string) string {
	if s == "" {
		return "mod"
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if isAlpha || isDigit {
			out = append(out, c)
		} else {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "mod"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = append([]byte{'_'}, out...)
	}
	return string(out)
}

// Decl is implemented by all top-level declarations.
type Decl interface {
	declNode()
	GetSpan() Span
	GetName() string
}

// TypeExpr is implemented by all syntactic type annotations.
type TypeExpr interface {
	typeExprNode()
	GetSpan() Span
}

// Stmt is implemented by all statements.
type Stmt interface {
	stmtNode()
	GetSpan() Span
}

// Expr is implemented by all expressions.
type Expr interface {
	exprNode()
	GetSpan() Span
}

// ---- Declarations ----

type StructDecl struct {
	Export     bool
	ExternC    bool
	Name       string
	TypeParams []string
	Fields     []FieldDecl
	Forwards   []ForwardDecl
	Span       Span
}

func (*StructDecl) declNode()       {}
func (d *StructDecl) GetSpan() Span { return d.Span }
func (d *StructDecl) GetName() string {
	return d.Name
}

type FieldDecl struct {
	Name string
	Type TypeExpr
	Span Span
}

// ForwardDecl implements: forward transform { translate, distance_to }
// Replaces Go-style anonymous struct embedding with explicit method forwarding.
type ForwardDecl struct {
	Field   string
	Methods []string
	Span    Span
}

type EnumDecl struct {
	Export     bool
	Name       string
	TypeParams []string
	Variants   []EnumVariant
	Span       Span
}

func (*EnumDecl) declNode()       {}
func (d *EnumDecl) GetSpan() Span { return d.Span }
func (d *EnumDecl) GetName() string {
	return d.Name
}

type EnumVariant struct {
	Name   string
	Fields []TypeExpr // positional payload types (empty for unit variants)
	Span   Span
}

type TraitDecl struct {
	Export  bool
	Name    string
	Methods []*FnDecl
	Span    Span
}

func (*TraitDecl) declNode()       {}
func (d *TraitDecl) GetSpan() Span { return d.Span }
func (d *TraitDecl) GetName() string {
	return d.Name
}

type Receiver struct {
	Name     string
	TypeName string
	Loan     LoanKind // LoanNone (by value), LoanView, LoanMut
	Span     Span
}

type LoanKind int

const (
	LoanNone LoanKind = iota
	LoanView
	LoanMut
)

func (l LoanKind) String() string {
	switch l {
	case LoanView:
		return "view"
	case LoanMut:
		return "mut"
	default:
		return ""
	}
}

type Param struct {
	Name string
	Type TypeExpr
	Loan LoanKind
	Span Span
}

type FnDecl struct {
	Export     bool
	ExternC    bool
	Name       string
	TypeParams []string
	Receiver   *Receiver // non-nil for methods: fn (view s S) foo()
	ImplTrait  string    // optional trait name
	Params     []Param
	ReturnType TypeExpr // nil means void / ()
	Body       *BlockStmt
	Span       Span
}

func (*FnDecl) declNode()       {}
func (d *FnDecl) GetSpan() Span { return d.Span }
func (d *FnDecl) GetName() string {
	return d.Name
}

type ConstDecl struct {
	Export bool
	Name   string
	Type   TypeExpr
	Value  Expr
	Span   Span
}

func (*ConstDecl) declNode()       {}
func (d *ConstDecl) GetSpan() Span { return d.Span }
func (d *ConstDecl) GetName() string {
	return d.Name
}

// ---- Type Expressions ----

type NamedType struct {
	Namespace string // optional package prefix
	Name      string
	TypeArgs  []TypeExpr
	Span      Span
}

func (*NamedType) typeExprNode()   {}
func (t *NamedType) GetSpan() Span { return t.Span }

type SliceType struct {
	Elem TypeExpr
	Span Span
}

func (*SliceType) typeExprNode()   {}
func (t *SliceType) GetSpan() Span { return t.Span }

type OptionalType struct {
	Inner TypeExpr
	Span  Span
}

func (*OptionalType) typeExprNode()   {}
func (t *OptionalType) GetSpan() Span { return t.Span }

type ResultType struct {
	Ok   TypeExpr
	Err  TypeExpr
	Span Span
}

func (*ResultType) typeExprNode()   {}
func (t *ResultType) GetSpan() Span { return t.Span }

type LoanType struct {
	Kind  LoanKind
	Inner TypeExpr
	Span  Span
}

func (*LoanType) typeExprNode()   {}
func (t *LoanType) GetSpan() Span { return t.Span }

// ---- Statements ----

type BlockStmt struct {
	Stmts []Stmt
	Span  Span
}

func (*BlockStmt) stmtNode()       {}
func (s *BlockStmt) GetSpan() Span { return s.Span }

type LetStmt struct {
	Mutable bool
	Name    string
	Type    TypeExpr // optional
	Value   Expr
	Span    Span
}

func (*LetStmt) stmtNode()       {}
func (s *LetStmt) GetSpan() Span { return s.Span }

type AssignStmt struct {
	Target Expr
	Op     string // "=", "+=", "-=", "*=", "/="
	Value  Expr
	Span   Span
}

func (*AssignStmt) stmtNode()       {}
func (s *AssignStmt) GetSpan() Span { return s.Span }

type ReturnStmt struct {
	Value Expr // optional
	Span  Span
}

func (*ReturnStmt) stmtNode()       {}
func (s *ReturnStmt) GetSpan() Span { return s.Span }

type DeferStmt struct {
	Expr Expr
	Span Span
}

func (*DeferStmt) stmtNode()       {}
func (s *DeferStmt) GetSpan() Span { return s.Span }

type ExprStmt struct {
	Expr Expr
	Span Span
}

func (*ExprStmt) stmtNode()       {}
func (s *ExprStmt) GetSpan() Span { return s.Span }

type IfStmt struct {
	Cond Expr
	Then *BlockStmt
	Else Stmt // *BlockStmt or *IfStmt or nil
	Span Span
}

func (*IfStmt) stmtNode()       {}
func (s *IfStmt) GetSpan() Span { return s.Span }

type WhileStmt struct {
	Cond Expr
	Body *BlockStmt
	Span Span
}

func (*WhileStmt) stmtNode()       {}
func (s *WhileStmt) GetSpan() Span { return s.Span }

type WhileLetStmt struct {
	Name  string
	Value Expr
	Body  *BlockStmt
	Span  Span
}

func (*WhileLetStmt) stmtNode()       {}
func (s *WhileLetStmt) GetSpan() Span { return s.Span }

type ForInStmt struct {
	Name string
	Iter Expr
	Body *BlockStmt
	Span Span
}

func (*ForInStmt) stmtNode()       {}
func (s *ForInStmt) GetSpan() Span { return s.Span }

type BreakStmt struct{ Span Span }
type ContinueStmt struct{ Span Span }

func (*BreakStmt) stmtNode()          {}
func (s *BreakStmt) GetSpan() Span    { return s.Span }
func (*ContinueStmt) stmtNode()       {}
func (s *ContinueStmt) GetSpan() Span { return s.Span }

type MatchStmt struct {
	Subject Expr
	Arms    []MatchArm
	Span    Span
}

func (*MatchStmt) stmtNode()       {}
func (s *MatchStmt) GetSpan() Span { return s.Span }

type MatchArm struct {
	Pattern Pattern
	Body    *BlockStmt
	Span    Span
}

type Pattern struct {
	IsWildcard bool
	IsNone     bool
	EnumName   string
	Variant    string
	Bindings   []string
	Literal    Expr
	Span       Span
}

// ---- Expressions ----

type IntLit struct {
	Value int64
	Raw   string
	Span  Span
}

func (*IntLit) exprNode()       {}
func (e *IntLit) GetSpan() Span { return e.Span }

type FloatLit struct {
	Value float64
	Raw   string
	Span  Span
}

func (*FloatLit) exprNode()       {}
func (e *FloatLit) GetSpan() Span { return e.Span }

type StringLit struct {
	Value string
	Span  Span
}

func (*StringLit) exprNode()       {}
func (e *StringLit) GetSpan() Span { return e.Span }

type BoolLit struct {
	Value bool
	Span  Span
}

func (*BoolLit) exprNode()       {}
func (e *BoolLit) GetSpan() Span { return e.Span }

type NoneLit struct{ Span Span }

func (*NoneLit) exprNode()       {}
func (e *NoneLit) GetSpan() Span { return e.Span }

type IdentExpr struct {
	Name string
	Span Span
}

func (*IdentExpr) exprNode()       {}
func (e *IdentExpr) GetSpan() Span { return e.Span }

type MoveExpr struct {
	Expr Expr
	Span Span
}

func (*MoveExpr) exprNode()       {}
func (e *MoveExpr) GetSpan() Span { return e.Span }

// LoanExpr represents a call-site/explicit loan: `view x` or `mut x`.
type LoanExpr struct {
	Kind LoanKind
	Expr Expr
	Span Span
}

func (*LoanExpr) exprNode()       {}
func (e *LoanExpr) GetSpan() Span { return e.Span }

type UnaryExpr struct {
	Op   string
	Expr Expr
	Span Span
}

func (*UnaryExpr) exprNode()       {}
func (e *UnaryExpr) GetSpan() Span { return e.Span }

type BinaryExpr struct {
	Op    string
	Left  Expr
	Right Expr
	Span  Span
}

func (*BinaryExpr) exprNode()       {}
func (e *BinaryExpr) GetSpan() Span { return e.Span }

type CallExpr struct {
	Callee   Expr
	TypeArgs []TypeExpr
	Args     []Expr
	Span     Span
}

func (*CallExpr) exprNode()       {}
func (e *CallExpr) GetSpan() Span { return e.Span }

type FieldExpr struct {
	Object Expr
	Field  string
	Span   Span
}

func (*FieldExpr) exprNode()       {}
func (e *FieldExpr) GetSpan() Span { return e.Span }

// PathExpr represents Enum::Variant or pkg::Symbol.
type PathExpr struct {
	Parts []string
	Span  Span
}

func (*PathExpr) exprNode()       {}
func (e *PathExpr) GetSpan() Span { return e.Span }

type IndexExpr struct {
	Object Expr
	Index  Expr
	Span   Span
}

func (*IndexExpr) exprNode()       {}
func (e *IndexExpr) GetSpan() Span { return e.Span }

type StructLit struct {
	Name     string
	TypeArgs []TypeExpr
	Fields   []StructLitField
	Span     Span
}

type StructLitField struct {
	Name  string
	Value Expr
	Span  Span
}

func (*StructLit) exprNode()       {}
func (e *StructLit) GetSpan() Span { return e.Span }

type SliceLit struct {
	Elems []Expr
	Span  Span
}

func (*SliceLit) exprNode()       {}
func (e *SliceLit) GetSpan() Span { return e.Span }

type TryExpr struct {
	Expr Expr
	Span Span
}

func (*TryExpr) exprNode()       {}
func (e *TryExpr) GetSpan() Span { return e.Span }

type OrElseExpr struct {
	Expr     Expr
	Fallback Expr
	Span     Span
}

func (*OrElseExpr) exprNode()       {}
func (e *OrElseExpr) GetSpan() Span { return e.Span }

type ErrorExpr struct {
	Value Expr
	Span  Span
}

func (*ErrorExpr) exprNode()       {}
func (e *ErrorExpr) GetSpan() Span { return e.Span }
