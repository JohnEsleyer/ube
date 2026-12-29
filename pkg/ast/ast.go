package ast

import "fmt"

// Span represents a source location for diagnostics, maps, and C #line directives.
type Span struct {
	File    string
	Line    int
	Column  int
	EndLine int
}

func (s Span) String() string {
	return fmt.Sprintf("%s:%d:%d", s.File, s.Line, s.Column)
}

// LoanKind identifies keyword borrow modes (never raw '&').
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

// Project represents a loaded Ube 0.0.1-alpha project (app or library).
type Project struct {
	RootDir           string
	WorldFile         string
	World             *WorldDecl
	Contracts         map[string]*ContractDecl
	Units             map[string]*UnitDecl
	Programs          []*Program
	ContractPrograms  map[string]*Program
	UnitPrograms      map[string]*Program
	Manifest          *PackageManifest
	PackageName       string
	Dependencies      map[string]*Project // keyed by manifest dependency name
	IsLibrary         bool
	IsForeign         bool
	ExportedContracts map[string]bool
	ExportedUnits     map[string]bool
}

// PackageManifest represents a parsed ube.toml package manifest.
type PackageManifest struct {
	Name         string
	Version      string
	Dependencies map[string]DependencySpec
	Foreign      ForeignConfig
}

// DependencySpec describes a single entry under [dependencies] in ube.toml.
type DependencySpec struct {
	Name    string
	Path    string
	Version string
	Source  string
}

// ForeignConfig declares target-specific backend adapters for a capability/foreign library.
type ForeignConfig struct {
	NativeC NativeCShim
	Rust    RustShim
	WIT     WitShim
}

func (f ForeignConfig) HasAny() bool {
	return len(f.NativeC.Sources) > 0 || f.NativeC.Header != "" ||
		f.Rust.Crate != "" || f.Rust.Path != "" || f.Rust.Module != "" ||
		f.WIT.Package != "" || f.WIT.Import
}

// NativeCShim configures C11 shim compilation/linking for the nativec backend.
type NativeCShim struct {
	Sources []string
	CFlags  []string
	LDFlags []string
	Header  string
}

// RustShim configures Rust crate/module delegation for the rustgen backend.
type RustShim struct {
	Crate  string
	Path   string
	Module string
}

// WitShim configures WASI Preview 2 import generation for the witgen backend.
type WitShim struct {
	Package string
	Import  bool
}

// ForeignContractInfo tracks a contract backed by a target-specific foreign adapter.
type ForeignContractInfo struct {
	PkgKey   string // dependency package key ("" for root)
	Alias    string // world alias ("" for root)
	Contract string
	Config   ForeignConfig
	RootDir  string
}

// Program is the AST of a single .ube file.
// By design, every file declares exactly one world, one contract, or one unit.
type Program struct {
	File     string
	World    *WorldDecl
	Contract *ContractDecl
	Unit     *UnitDecl
	Structs  []*StructDecl
	Enums    []*EnumDecl
	Fns      []*FnDecl
	Verifies []*VerifyDecl
	Span     Span
}

// ---- Interfaces ----

type Decl interface {
	declNode()
	GetSpan() Span
}

type TypeExpr interface {
	typeExprNode()
	GetSpan() Span
}

type Stmt interface {
	stmtNode()
	GetSpan() Span
}

type Expr interface {
	exprNode()
	GetSpan() Span
}

// ---- Top-Level Architectural Declarations ----

// WorldDecl wires sealed units together solely through their contract walls.
type WorldDecl struct {
	Name          string
	Summary       string
	Tags          []string
	Uses          []WorldUse
	Exports       []WorldExport
	Bindings      []WorldBinding
	EntryContract string
	EntryFn       string
	Span          Span
}

func (*WorldDecl) declNode()       {}
func (d *WorldDecl) GetSpan() Span { return d.Span }

// WorldUse pulls an external library package into the world file (never into units).
type WorldUse struct {
	Package string
	Alias   string
	Span    Span
}

// WorldExport exposes a contract or unit across a library's public wall.
type WorldExport struct {
	Kind string // "contract" or "unit"
	Name string
	Span Span
}

type WorldBinding struct {
	UnitName     string
	ContractName string
	Needs        []NeedBinding
	Span         Span
}

type NeedBinding struct {
	Contract      string
	TargetPackage string // optional alias from `pkg::Unit`
	TargetUnit    string
	Span          Span
}

// ContractDecl defines a formal, sealed boundary between units.
type ContractDecl struct {
	Name    string
	Summary string
	Tags    []string
	Structs []*StructDecl
	Enums   []*EnumDecl
	Fns     []*ContractFnDecl
	Span    Span
}

func (*ContractDecl) declNode()       {}
func (d *ContractDecl) GetSpan() Span { return d.Span }

type ContractFnDecl struct {
	Name       string
	Intent     string
	Tags       []string
	Params     []Param
	ReturnType TypeExpr
	Requires   []Clause
	Ensures    []Clause
	Uses       []string
	Span       Span
}

type Clause struct {
	Cond    Expr
	Message string
	Span    Span
}

// UnitDecl identifies the single self-contained logic unit in a file.
type UnitDecl struct {
	Name       string
	Summary    string
	Tags       []string
	Implements string
	Requires   []string
	Span       Span
}

func (*UnitDecl) declNode()       {}
func (d *UnitDecl) GetSpan() Span { return d.Span }

// ---- Data Declarations ----

type StructDecl struct {
	Name    string
	Summary string
	Tags    []string
	Fields  []FieldDecl
	Span    Span
}

func (*StructDecl) declNode()       {}
func (d *StructDecl) GetSpan() Span { return d.Span }

type FieldDecl struct {
	Name string
	Type TypeExpr
	Span Span
}

type EnumDecl struct {
	Name     string
	Summary  string
	Tags     []string
	Variants []EnumVariant
	Span     Span
}

func (*EnumDecl) declNode()       {}
func (d *EnumDecl) GetSpan() Span { return d.Span }

type EnumVariant struct {
	Name   string
	Fields []TypeExpr
	Span   Span
}

type Param struct {
	Name string
	Type TypeExpr
	Loan LoanKind
	Span Span
}

// ---- Functions with Statically Typed Execution Flow ----

type FnDecl struct {
	Name       string
	Intent     string
	Tags       []string
	Uses       []string
	Params     []Param
	ReturnType TypeExpr
	EntryStep  string
	Steps      []*StepDecl
	Span       Span
}

func (*FnDecl) declNode()       {}
func (d *FnDecl) GetSpan() Span { return d.Span }

// StepDecl is a typed node in a function's explicit forward execution DAG.
type StepDecl struct {
	ID      string
	Summary string
	Tags    []string
	Inputs  []Param
	Output  TypeExpr // declared exit type summary (optional)
	Body    *BlockStmt
	Span    Span
}

// VerifyDecl is an embedded unit test exercising the contract wall.
type VerifyDecl struct {
	Name string
	Body *BlockStmt
	Span Span
}

func (*VerifyDecl) declNode()       {}
func (d *VerifyDecl) GetSpan() Span { return d.Span }

// ---- Type Expressions ----

type NamedType struct {
	Namespace string
	Name      string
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
	Type    TypeExpr
	Value   Expr
	Span    Span
}

func (*LetStmt) stmtNode()       {}
func (s *LetStmt) GetSpan() Span { return s.Span }

type AssignStmt struct {
	Target Expr
	Op     string
	Value  Expr
	Span   Span
}

func (*AssignStmt) stmtNode()       {}
func (s *AssignStmt) GetSpan() Span { return s.Span }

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

type AssertStmt struct {
	Cond    Expr
	Message string
	Span    Span
}

func (*AssertStmt) stmtNode()       {}
func (s *AssertStmt) GetSpan() Span { return s.Span }

// ---- Statically Typed Flow Transition Statements ----

type NextStmt struct {
	Target string
	Args   []Expr
	Span   Span
}

func (*NextStmt) stmtNode()       {}
func (s *NextStmt) GetSpan() Span { return s.Span }

type BranchStmt struct {
	Cond Expr
	Then *BlockStmt
	Else *BlockStmt
	Span Span
}

func (*BranchStmt) stmtNode()       {}
func (s *BranchStmt) GetSpan() Span { return s.Span }

type RouteStmt struct {
	Subject Expr
	Arms    []RouteArm
	Span    Span
}

func (*RouteStmt) stmtNode()       {}
func (s *RouteStmt) GetSpan() Span { return s.Span }

type RouteArm struct {
	IsWildcard bool
	IsNone     bool
	EnumName   string
	Variant    string
	Bindings   []string
	Literal    Expr
	Body       *BlockStmt
	Span       Span
}

type AgainStmt struct {
	Args []Expr
	Span Span
}

func (*AgainStmt) stmtNode()       {}
func (s *AgainStmt) GetSpan() Span { return s.Span }

type FinishStmt struct {
	Value Expr
	Span  Span
}

func (*FinishStmt) stmtNode()       {}
func (s *FinishStmt) GetSpan() Span { return s.Span }

type DoneStmt struct {
	Value Expr
	Span  Span
}

func (*DoneStmt) stmtNode()       {}
func (s *DoneStmt) GetSpan() Span { return s.Span }

type FailStmt struct {
	Value Expr
	Span  Span
}

func (*FailStmt) stmtNode()       {}
func (s *FailStmt) GetSpan() Span { return s.Span }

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

type NoneLit struct {
	Span Span
}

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

type LoanExpr struct {
	Kind LoanKind
	Expr Expr
	Span Span
}

func (*LoanExpr) exprNode()       {}
func (e *LoanExpr) GetSpan() Span { return e.Span }

type CastExpr struct {
	Expr Expr
	Type TypeExpr
	Span Span
}

func (*CastExpr) exprNode()       {}
func (e *CastExpr) GetSpan() Span { return e.Span }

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
	IsContractCall bool
	Contract       string
	Method         string
	Callee         Expr
	Args           []Expr
	Span           Span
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
	Name   string
	Fields []StructLitField
	Span   Span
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

// RepeatExpr is an explicit, state-typed loop node inside a step.
type RepeatExpr struct {
	Label      string
	Summary    string
	States     []RepeatState
	ReturnType TypeExpr
	Body       *BlockStmt
	Span       Span
}

type RepeatState struct {
	Name string
	Type TypeExpr
	Init Expr
	Span Span
}

func (*RepeatExpr) exprNode()       {}
func (e *RepeatExpr) GetSpan() Span { return e.Span }

// SanitizeIdent converts a name into a C/Rust-safe identifier segment.
func SanitizeIdent(s string) string {
	if s == "" {
		return "ube"
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			out = append(out, c)
		} else {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "ube"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = append([]byte{'_'}, out...)
	}
	return string(out)
}
