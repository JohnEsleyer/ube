package mapir

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/typecheck"
)

// Map is the compiler-generated Glass-Box IR (`*.ubemap.json`) powering
// `ube map`, `ube story`, `ube search`, `ube slice`, and `ube ui`.
type Map struct {
	Version   string         `json:"version"`
	World     *WorldInfo     `json:"world,omitempty"`
	Contracts []ContractInfo `json:"contracts"`
	Units     []UnitInfo     `json:"units"`
}

type WorldInfo struct {
	Name          string        `json:"name"`
	Summary       string        `json:"summary"`
	Tags          []string      `json:"tags,omitempty"`
	File          string        `json:"file"`
	Uses          []UseInfo     `json:"uses,omitempty"`
	Exports       []ExportInfo  `json:"exports,omitempty"`
	EntryContract string        `json:"entry_contract,omitempty"`
	EntryFn       string        `json:"entry_fn,omitempty"`
	Bindings      []BindingInfo `json:"bindings"`
}

type UseInfo struct {
	Package string `json:"package"`
	Alias   string `json:"alias,omitempty"`
}

type ExportInfo struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type BindingInfo struct {
	Unit     string            `json:"unit"`
	Contract string            `json:"contract"`
	Needs    map[string]string `json:"needs,omitempty"`
}

type ContractInfo struct {
	Name      string           `json:"name"`
	Package   string           `json:"package,omitempty"`
	IsForeign bool             `json:"is_foreign,omitempty"`
	Summary   string           `json:"summary"`
	Tags      []string         `json:"tags,omitempty"`
	File      string           `json:"file"`
	Types     []string         `json:"types,omitempty"`
	Fns       []ContractFnInfo `json:"fns"`
}

type ContractFnInfo struct {
	Name       string     `json:"name"`
	Intent     string     `json:"intent"`
	Tags       []string   `json:"tags,omitempty"`
	Params     []PortInfo `json:"params,omitempty"`
	ReturnType string     `json:"return_type"`
	Uses       []string   `json:"uses,omitempty"`
	Requires   []string   `json:"requires,omitempty"`
	Ensures    []string   `json:"ensures,omitempty"`
}

type UnitInfo struct {
	Name       string       `json:"name"`
	Package    string       `json:"package,omitempty"`
	Summary    string       `json:"summary"`
	Tags       []string     `json:"tags,omitempty"`
	File       string       `json:"file"`
	Implements string       `json:"implements,omitempty"`
	Requires   []string     `json:"requires,omitempty"`
	Fns        []FnInfo     `json:"fns"`
	Verifies   []VerifyInfo `json:"verifies,omitempty"`
}

type FnInfo struct {
	Name       string     `json:"name"`
	Intent     string     `json:"intent"`
	Tags       []string   `json:"tags,omitempty"`
	Uses       []string   `json:"uses,omitempty"`
	Params     []PortInfo `json:"params,omitempty"`
	ReturnType string     `json:"return_type"`
	EntryStep  string     `json:"entry_step"`
	Line       int        `json:"line"`
	EndLine    int        `json:"end_line"`
	Steps      []StepInfo `json:"steps"`
}

type StepInfo struct {
	ID            string     `json:"id"`
	Summary       string     `json:"summary"`
	Tags          []string   `json:"tags,omitempty"`
	Inputs        []PortInfo `json:"inputs,omitempty"`
	Output        string     `json:"output,omitempty"`
	Line          int        `json:"line"`
	EndLine       int        `json:"end_line"`
	Edges         []EdgeInfo `json:"edges,omitempty"`
	ContractCalls []string   `json:"contract_calls,omitempty"`
	Repeats       []string   `json:"repeats,omitempty"`
	CanFail       bool       `json:"can_fail,omitempty"`
	CanDone       bool       `json:"can_done,omitempty"`
}

type EdgeInfo struct {
	Kind   string `json:"kind"` // next, branch-true, branch-false, route, done, fail
	Target string `json:"target"`
	Label  string `json:"label,omitempty"`
}

type PortInfo struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Loan string `json:"loan,omitempty"`
}

type VerifyInfo struct {
	Name    string `json:"name"`
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
}

type SearchHit struct {
	Kind    string   `json:"kind"` // contract, contract-fn, unit, fn, step
	Owner   string   `json:"owner"`
	Name    string   `json:"name"`
	Summary string   `json:"summary"`
	Tags    []string `json:"tags,omitempty"`
	File    string   `json:"file"`
	Line    int      `json:"line"`
}

func Build(cp *typecheck.CheckedProject) *Map {
	m := &Map{Version: "0.0.1-alpha"}
	proj := cp.Project

	if proj.World != nil {
		w := proj.World
		wi := &WorldInfo{
			Name:          w.Name,
			Summary:       w.Summary,
			Tags:          w.Tags,
			File:          proj.WorldFile,
			EntryContract: w.EntryContract,
			EntryFn:       w.EntryFn,
		}
		for _, u := range w.Uses {
			ui := UseInfo{Package: u.Package}
			if u.Alias != u.Package {
				ui.Alias = u.Alias
			}
			wi.Uses = append(wi.Uses, ui)
		}
		for _, e := range w.Exports {
			wi.Exports = append(wi.Exports, ExportInfo{Kind: e.Kind, Name: e.Name})
		}
		for _, b := range w.Bindings {
			bi := BindingInfo{Unit: b.UnitName, Contract: b.ContractName}
			if len(b.Needs) > 0 {
				bi.Needs = make(map[string]string)
				for _, n := range b.Needs {
					if n.TargetPackage != "" {
						bi.Needs[n.Contract] = n.TargetPackage + "::" + n.TargetUnit
					} else {
						bi.Needs[n.Contract] = n.TargetUnit
					}
				}
			}
			wi.Bindings = append(wi.Bindings, bi)
		}
		m.World = wi
	}

	appendContract := func(owner *typecheck.CheckedProject, cn string, pkgAlias string) {
		c := owner.Project.Contracts[cn]
		fkey := cn
		if owner.PkgKey != "" {
			fkey = owner.PkgKey + "::" + cn
		}
		_, isForeign := owner.ForeignContracts[fkey]
		ci := ContractInfo{
			Name:      c.Name,
			Package:   pkgAlias,
			IsForeign: isForeign,
			Summary:   c.Summary,
			Tags:      c.Tags,
			File:      owner.Project.ContractPrograms[cn].File,
		}
		for _, s := range c.Structs {
			ci.Types = append(ci.Types, "struct "+s.Name)
		}
		for _, e := range c.Enums {
			ci.Types = append(ci.Types, "enum "+e.Name)
		}
		for _, cf := range c.Fns {
			uses := cf.Uses
			if len(uses) == 0 {
				uses = []string{"pure"}
			}
			cfi := ContractFnInfo{
				Name:       cf.Name,
				Intent:     cf.Intent,
				Tags:       cf.Tags,
				Params:     portsFromParams(cf.Params),
				ReturnType: typecheck.TypeString(cf.ReturnType),
				Uses:       uses,
			}
			for _, req := range cf.Requires {
				msg := req.Message
				if msg == "" {
					msg = exprHint(req.Cond)
				}
				cfi.Requires = append(cfi.Requires, msg)
			}
			for _, ens := range cf.Ensures {
				msg := ens.Message
				if msg == "" {
					msg = exprHint(ens.Cond)
				}
				cfi.Ensures = append(cfi.Ensures, msg)
			}
			ci.Fns = append(ci.Fns, cfi)
		}
		m.Contracts = append(m.Contracts, ci)
	}

	appendUnit := func(owner *typecheck.CheckedProject, un string, pkgAlias string) {
		u := owner.Project.Units[un]
		up := owner.Project.UnitPrograms[un]
		ui := UnitInfo{
			Name:       u.Name,
			Package:    pkgAlias,
			Summary:    u.Summary,
			Tags:       u.Tags,
			File:       up.File,
			Implements: u.Implements,
			Requires:   u.Requires,
		}
		for _, fn := range up.Fns {
			uses := fn.Uses
			if len(uses) == 0 {
				uses = []string{"pure"}
			}
			fi := FnInfo{
				Name:       fn.Name,
				Intent:     fn.Intent,
				Tags:       fn.Tags,
				Uses:       uses,
				Params:     portsFromParams(fn.Params),
				ReturnType: typecheck.TypeString(fn.ReturnType),
				EntryStep:  fn.EntryStep,
				Line:       fn.Span.Line,
				EndLine:    fn.Span.EndLine,
			}
			for _, st := range fn.Steps {
				si := StepInfo{
					ID:      st.ID,
					Summary: st.Summary,
					Tags:    st.Tags,
					Inputs:  portsFromParams(st.Inputs),
					Line:    st.Span.Line,
					EndLine: st.Span.EndLine,
				}
				if st.Output != nil {
					si.Output = typecheck.TypeString(st.Output)
				}
				collectStepFlow(st.Body, &si, "next")
				fi.Steps = append(fi.Steps, si)
			}
			ui.Fns = append(ui.Fns, fi)
		}
		for _, v := range up.Verifies {
			ui.Verifies = append(ui.Verifies, VerifyInfo{
				Name:    v.Name,
				Line:    v.Span.Line,
				EndLine: v.Span.EndLine,
			})
		}
		m.Units = append(m.Units, ui)
	}

	cnames := make([]string, 0, len(proj.Contracts))
	for n := range proj.Contracts {
		cnames = append(cnames, n)
	}
	sort.Strings(cnames)
	for _, n := range cnames {
		appendContract(cp, n, "")
	}

	unames := make([]string, 0, len(proj.Units))
	for n := range proj.Units {
		unames = append(unames, n)
	}
	sort.Strings(unames)
	for _, n := range unames {
		appendUnit(cp, n, "")
	}

	// Include ONLY explicitly exported contracts & units from `use`d libraries.
	// Internal helper contracts and units stay private and invisible.
	aliases := make([]string, 0, len(cp.UseAliases))
	for a := range cp.UseAliases {
		aliases = append(aliases, a)
	}
	sort.Strings(aliases)
	for _, alias := range aliases {
		depName := cp.UseAliases[alias]
		depCP := cp.Deps[depName]
		if depCP == nil {
			continue
		}
		dcNames := make([]string, 0, len(depCP.Project.Contracts))
		for cn := range depCP.Project.Contracts {
			if depCP.Project.ExportedContracts[cn] {
				dcNames = append(dcNames, cn)
			}
		}
		sort.Strings(dcNames)
		for _, cn := range dcNames {
			appendContract(depCP, cn, alias)
		}
		duNames := make([]string, 0, len(depCP.Project.Units))
		for un := range depCP.Project.Units {
			if depCP.Project.ExportedUnits[un] {
				duNames = append(duNames, un)
			}
		}
		sort.Strings(duNames)
		for _, un := range duNames {
			appendUnit(depCP, un, alias)
		}
	}

	return m
}

func portsFromParams(params []ast.Param) []PortInfo {
	out := make([]PortInfo, 0, len(params))
	for _, p := range params {
		out = append(out, PortInfo{
			Name: p.Name,
			Type: typecheck.TypeString(p.Type),
			Loan: p.Loan.String(),
		})
	}
	return out
}

func collectStepFlow(blk *ast.BlockStmt, si *StepInfo, edgeKind string) {
	if blk == nil {
		return
	}
	for _, stmt := range blk.Stmts {
		switch s := stmt.(type) {
		case *ast.LetStmt:
			collectExprFlow(s.Value, si)
		case *ast.AssignStmt:
			collectExprFlow(s.Value, si)
		case *ast.ExprStmt:
			collectExprFlow(s.Expr, si)
		case *ast.AssertStmt:
			collectExprFlow(s.Cond, si)
		case *ast.IfStmt:
			collectExprFlow(s.Cond, si)
			collectStepFlow(s.Then, si, edgeKind)
			if eb, ok := s.Else.(*ast.BlockStmt); ok {
				collectStepFlow(eb, si, edgeKind)
			}
		case *ast.NextStmt:
			si.Edges = append(si.Edges, EdgeInfo{Kind: edgeKind, Target: s.Target})
			for _, a := range s.Args {
				collectExprFlow(a, si)
			}
		case *ast.BranchStmt:
			collectExprFlow(s.Cond, si)
			collectStepFlow(s.Then, si, "branch-true")
			collectStepFlow(s.Else, si, "branch-false")
		case *ast.RouteStmt:
			collectExprFlow(s.Subject, si)
			for _, arm := range s.Arms {
				lbl := arm.Variant
				if arm.IsWildcard {
					lbl = "_"
				} else if arm.IsNone {
					lbl = "none"
				}
				collectStepFlow(arm.Body, si, "route:"+lbl)
			}
		case *ast.DoneStmt:
			si.CanDone = true
			si.Edges = append(si.Edges, EdgeInfo{Kind: "done", Target: "done"})
			collectExprFlow(s.Value, si)
		case *ast.FailStmt:
			si.CanFail = true
			si.Edges = append(si.Edges, EdgeInfo{Kind: "fail", Target: "fail"})
			collectExprFlow(s.Value, si)
		case *ast.AgainStmt:
			for _, a := range s.Args {
				collectExprFlow(a, si)
			}
		case *ast.FinishStmt:
			collectExprFlow(s.Value, si)
		}
	}
}

func collectExprFlow(expr ast.Expr, si *StepInfo) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.CallExpr:
		if e.IsContractCall {
			ref := e.Contract + "::" + e.Method
			if !containsStr(si.ContractCalls, ref) {
				si.ContractCalls = append(si.ContractCalls, ref)
			}
		}
		for _, a := range e.Args {
			collectExprFlow(a, si)
		}
	case *ast.RepeatExpr:
		si.Repeats = append(si.Repeats, fmt.Sprintf("%s: %s", e.Label, e.Summary))
		for _, st := range e.States {
			collectExprFlow(st.Init, si)
		}
		collectStepFlow(e.Body, si, "repeat")
	case *ast.BinaryExpr:
		collectExprFlow(e.Left, si)
		collectExprFlow(e.Right, si)
	case *ast.UnaryExpr:
		collectExprFlow(e.Expr, si)
	case *ast.CastExpr:
		collectExprFlow(e.Expr, si)
	case *ast.TryExpr:
		si.CanFail = true
		collectExprFlow(e.Expr, si)
	case *ast.OrElseExpr:
		collectExprFlow(e.Expr, si)
		collectExprFlow(e.Fallback, si)
	case *ast.FieldExpr:
		collectExprFlow(e.Object, si)
	case *ast.IndexExpr:
		collectExprFlow(e.Object, si)
		collectExprFlow(e.Index, si)
	case *ast.StructLit:
		for _, f := range e.Fields {
			collectExprFlow(f.Value, si)
		}
	case *ast.SliceLit:
		for _, el := range e.Elems {
			collectExprFlow(el, si)
		}
	}
}

func exprHint(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.BinaryExpr:
		return exprHint(e.Left) + " " + e.Op + " " + exprHint(e.Right)
	case *ast.IdentExpr:
		return e.Name
	case *ast.FieldExpr:
		return exprHint(e.Object) + "." + e.Field
	case *ast.IntLit:
		return e.Raw
	case *ast.FloatLit:
		return e.Raw
	case *ast.BoolLit:
		if e.Value {
			return "true"
		}
		return "false"
	case *ast.CallExpr:
		if id, ok := e.Callee.(*ast.IdentExpr); ok {
			return id.Name + "(...)"
		}
		return "call(...)"
	default:
		return "condition"
	}
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func ToJSON(m *Map) ([]byte, error) {
	return json.MarshalIndent(m, "", "  ")
}

// RenderMapASCII prints the world graph and contract walls to the terminal.
func RenderMapASCII(m *Map) string {
	var sb strings.Builder
	if m.World != nil {
		fmt.Fprintf(&sb, "WORLD %s — %s\n", m.World.Name, m.World.Summary)
		for _, u := range m.World.Uses {
			if u.Alias != "" {
				fmt.Fprintf(&sb, "  use: %s as %s\n", u.Package, u.Alias)
			} else {
				fmt.Fprintf(&sb, "  use: %s\n", u.Package)
			}
		}
		for _, e := range m.World.Exports {
			fmt.Fprintf(&sb, "  export: %s %s\n", e.Kind, e.Name)
		}
		if m.World.EntryContract != "" {
			fmt.Fprintf(&sb, "  entry: %s::%s\n", m.World.EntryContract, m.World.EntryFn)
		}
		sb.WriteString("\n")
	}
	sb.WriteString("CONTRACTS (sealed walls)\n")
	for _, c := range m.Contracts {
		tags := ""
		if len(c.Tags) > 0 {
			tags = " " + strings.Join(c.Tags, " ")
		}
		displayName := c.Name
		if c.Package != "" {
			displayName = c.Package + "::" + c.Name
		}
		kind := "[contract]"
		if c.IsForeign {
			kind = "[foreign contract · opaque]"
		}
		fmt.Fprintf(&sb, "  %s %s%s — %s\n", kind, displayName, tags, c.Summary)
		for _, fn := range c.Fns {
			fmt.Fprintf(&sb, "      fn %s -> %s  [uses: %s]\n", fn.Name, fn.ReturnType, strings.Join(fn.Uses, ", "))
		}
	}
	sb.WriteString("\nUNITS (one file = one logic unit)\n")
	for _, u := range m.Units {
		displayName := u.Name
		if u.Package != "" {
			displayName = u.Package + "::" + u.Name
		}
		fmt.Fprintf(&sb, "  [unit] %s  implements %s", displayName, u.Implements)
		if len(u.Requires) > 0 {
			fmt.Fprintf(&sb, "  requires [%s]", strings.Join(u.Requires, ", "))
		}
		sb.WriteString("\n")
		fmt.Fprintf(&sb, "      %s\n", u.Summary)
		if len(u.Verifies) > 0 {
			fmt.Fprintf(&sb, "      verify: %d embedded test(s)\n", len(u.Verifies))
		}
	}
	return sb.String()
}

// RenderStoryASCII renders the entire codebase (or one unit/fn) as comments-only narrative.
func RenderStoryASCII(m *Map, unitFilter, fnFilter string, withContracts bool) string {
	var sb strings.Builder
	for _, u := range m.Units {
		if unitFilter != "" && !strings.EqualFold(u.Name, unitFilter) {
			continue
		}
		fmt.Fprintf(&sb, "UNIT %s — %s\n", u.Name, u.Summary)
		if withContracts && u.Implements != "" {
			for _, c := range m.Contracts {
				if c.Name != u.Implements {
					continue
				}
				fmt.Fprintf(&sb, "  ╔═ wall: contract %s — %s\n", c.Name, c.Summary)
				for _, cf := range c.Fns {
					for _, r := range cf.Requires {
						fmt.Fprintf(&sb, "  ║  require (%s): %s\n", cf.Name, r)
					}
					for _, e := range cf.Ensures {
						fmt.Fprintf(&sb, "  ║  ensure  (%s): %s\n", cf.Name, e)
					}
				}
				sb.WriteString("  ╚════════════════════════════════════\n")
			}
		}
		for _, fn := range u.Fns {
			if fnFilter != "" && !strings.EqualFold(fn.Name, fnFilter) {
				continue
			}
			fmt.Fprintf(&sb, "  fn %s -> %s  [uses: %s]\n", fn.Name, fn.ReturnType, strings.Join(fn.Uses, ", "))
			fmt.Fprintf(&sb, "    intent: %s\n", fn.Intent)
			for i, st := range fn.Steps {
				branch := "├─"
				if i == len(fn.Steps)-1 {
					branch = "└─"
				}
				meta := ""
				if len(st.ContractCalls) > 0 {
					meta += " [call: " + strings.Join(st.ContractCalls, ", ") + "]"
				}
				if len(st.Tags) > 0 {
					meta += " " + strings.Join(st.Tags, " ")
				}
				if st.CanFail {
					meta += " [may fail]"
				}
				fmt.Fprintf(&sb, "    %s (%s) %s%s\n", branch, st.ID, st.Summary, meta)
				for _, rep := range st.Repeats {
					fmt.Fprintf(&sb, "    │   ↻ repeat %s\n", rep)
				}
				for _, edge := range st.Edges {
					if edge.Kind == "done" {
						fmt.Fprintf(&sb, "    │   ──▶ done\n")
					} else if edge.Kind == "fail" {
						fmt.Fprintf(&sb, "    │   ──▶ fail\n")
					} else {
						fmt.Fprintf(&sb, "    │   ──(%s)──▶ %s\n", edge.Kind, edge.Target)
					}
				}
			}
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// Search matches across summaries, intents, step narratives, contract/unit names, and #tags.
func Search(m *Map, query string) []SearchHit {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var hits []SearchHit
	match := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(strings.ToLower(p), q) {
				return true
			}
		}
		return false
	}
	for _, c := range m.Contracts {
		if match(c.Name, c.Summary, strings.Join(c.Tags, " ")) {
			hits = append(hits, SearchHit{Kind: "contract", Owner: c.Name, Name: c.Name, Summary: c.Summary, Tags: c.Tags, File: c.File, Line: 1})
		}
		for _, fn := range c.Fns {
			if match(fn.Name, fn.Intent, strings.Join(fn.Tags, " ")) {
				hits = append(hits, SearchHit{Kind: "contract-fn", Owner: c.Name, Name: c.Name + "::" + fn.Name, Summary: fn.Intent, Tags: fn.Tags, File: c.File, Line: 1})
			}
		}
	}
	for _, u := range m.Units {
		if match(u.Name, u.Summary, strings.Join(u.Tags, " ")) {
			hits = append(hits, SearchHit{Kind: "unit", Owner: u.Name, Name: u.Name, Summary: u.Summary, Tags: u.Tags, File: u.File, Line: 1})
		}
		for _, fn := range u.Fns {
			if match(fn.Name, fn.Intent, strings.Join(fn.Tags, " ")) {
				hits = append(hits, SearchHit{Kind: "fn", Owner: u.Name, Name: fn.Name, Summary: fn.Intent, Tags: fn.Tags, File: u.File, Line: fn.Line})
			}
			for _, st := range fn.Steps {
				if match(st.ID, st.Summary, strings.Join(st.Tags, " "), strings.Join(st.ContractCalls, " "), strings.Join(st.Repeats, " ")) {
					hits = append(hits, SearchHit{Kind: "step", Owner: u.Name + "::" + fn.Name, Name: st.ID, Summary: st.Summary, Tags: st.Tags, File: u.File, Line: st.Line})
				}
			}
		}
	}
	return hits
}

// SliceForAI returns the minimal contract-bounded context for an LLM:
// ONLY the target unit + the contracts it implements/requires (never other units' source).
// SliceForAI returns minimal contract-bounded context (depth 1) for a unit.
func SliceForAI(proj *ast.Project, m *Map, unitName, stepFilter string) (string, error) {
	return SliceForAIWithDepth(proj, m, unitName, stepFilter, 1)
}

// SliceForAIWithDepth returns contract-bounded context for a unit.
// At depth <= 1, only the target unit and its direct contract walls are emitted.
// At depth >= 2, units wired to satisfy required contracts (and their contracts)
// are progressively included via BFS.
func SliceForAIWithDepth(proj *ast.Project, m *Map, unitName, stepFilter string, depth int) (string, error) {
	u, ok := proj.Units[unitName]
	if !ok {
		return "", fmt.Errorf("unknown unit %q", unitName)
	}
	if depth < 1 {
		depth = 1
	}

	type queueItem struct {
		unitName string
		level    int
	}
	visitedUnits := map[string]bool{unitName: true}
	depUnits := []string{}
	neededContracts := make(map[string]bool)

	addUnitContracts := func(unit *ast.UnitDecl) {
		if unit.Implements != "" {
			neededContracts[unit.Implements] = true
		}
		for _, r := range unit.Requires {
			neededContracts[r] = true
		}
	}

	q := []queueItem{{unitName: unitName, level: 1}}
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		cu, exists := proj.Units[cur.unitName]
		if !exists {
			continue
		}
		addUnitContracts(cu)
		if cur.level >= depth {
			continue
		}
		// Expand to local units implementing any required contract of cur.
		reqSet := make(map[string]bool, len(cu.Requires))
		for _, r := range cu.Requires {
			reqSet[r] = true
		}
		var nextNames []string
		for name, cand := range proj.Units {
			if visitedUnits[name] {
				continue
			}
			if reqSet[cand.Implements] {
				nextNames = append(nextNames, name)
			}
		}
		sort.Strings(nextNames)
		for _, name := range nextNames {
			visitedUnits[name] = true
			depUnits = append(depUnits, name)
			q = append(q, queueItem{unitName: name, level: cur.level + 1})
		}
	}

	up := proj.UnitPrograms[unitName]
	var sb strings.Builder
	fmt.Fprintf(&sb, "# AI Slice for Unit: %s (depth %d)\n", u.Name, depth)
	if depth <= 1 {
		sb.WriteString("# Contract-bounded context: dependency implementations are intentionally omitted.\n\n")
	} else {
		sb.WriteString("# Progressive context: includes dependency units implementing required contracts up to depth.\n\n")
	}

	cnames := make([]string, 0, len(neededContracts))
	for n := range neededContracts {
		cnames = append(cnames, n)
	}
	sort.Strings(cnames)
	for _, cn := range cnames {
		cprog, exists := proj.ContractPrograms[cn]
		label := cn
		if !exists {
			// Fall back ONLY to explicitly exported contracts from `use`d libraries.
			for _, ci := range m.Contracts {
				if ci.Name == cn && ci.Package != "" {
					cprog = &ast.Program{File: ci.File}
					label = ci.Package + "::" + cn
					exists = true
					break
				}
			}
		}
		if !exists {
			continue
		}
		raw, err := os.ReadFile(cprog.File)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&sb, "## CONTRACT %s (%s)\n```ube\n%s\n```\n\n", label, cprog.File, strings.TrimSpace(string(raw)))
	}

	rawUnit, err := os.ReadFile(up.File)
	if err != nil {
		return "", err
	}
	if stepFilter != "" {
		fmt.Fprintf(&sb, "## FOCUS STEP: %s\n", stepFilter)
	}
	fmt.Fprintf(&sb, "## TARGET UNIT %s (%s)\n```ube\n%s\n```\n", u.Name, up.File, strings.TrimSpace(string(rawUnit)))

	for _, dn := range depUnits {
		dup := proj.UnitPrograms[dn]
		if dup == nil {
			continue
		}
		rawDep, err := os.ReadFile(dup.File)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&sb, "\n## DEPENDENCY UNIT %s (%s)\n```ube\n%s\n```\n", dn, dup.File, strings.TrimSpace(string(rawDep)))
	}
	return sb.String(), nil
}
