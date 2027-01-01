package typecheck

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
)

// ExplainError maps Ube 0.0.1-alpha diagnostics to plain explanations.
var ExplainError = map[string]string{
	"E0308": "type mismatch (check step input/output ports, branch/done/fail types, or contract signatures)",
	"E0382": "value used after explicit `move x`",
	"E0425": "unresolved contract, unit, function, step, type, or enum variant",
	"E0499": "cannot borrow as `mut` more than once in the same call",
	"E0502": "cannot borrow as `mut` while already borrowed as `view` (or mutate through `view`)",
	"E0597": "borrowed value does not live long enough (`view`/`mut` loans are second-class)",
	"E0601": "missing required narrative (`summary`, `intent`, or `step` description) — Ube refuses black-box code; every declaration must stay readable to humans",
	"E0602": "contract wall violation (missing method, signature mismatch, or undeclared `requires`)",
	"E0603": "world wiring error (missing or mismatched `needs` binding in world.ube)",
	"E0701": "unreachable `step` (never reached from function `entry`)",
	"E0702": "backward or cyclic `next` edge (steps must form a forward DAG; use `repeat` for loops)",
	"E0703": "unclosed execution path (every path must end in `next`, `done`, `fail`, `again`, or `finish`)",
	"E0704": "effect/capability violation (`uses pure` cannot call a contract with side effects)",
	"E0705": "undeclared cross-step variable access (declare it in the step's input ports and pass it via `next`)",
	"E0706": "duplicate `step` id inside the same function",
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

// BindingTarget records the resolved implementation behind a world `needs` entry.
type BindingTarget struct {
	PkgKey    string // "" for root, manifest pkg name for dependency
	Alias     string // world `use` alias ("" for root)
	UnitName  string // Ube unit name (empty for foreign contract wrappers)
	Contract  string // contract name
	IsForeign bool
}

// CheckedProject holds resolved contract/unit tables and verified types.
type CheckedProject struct {
	Project           *ast.Project
	PkgKey            string                     // "" for root project, manifest/dir key for dependencies
	Deps              map[string]*CheckedProject // dep manifest name -> checked dependency
	UseAliases        map[string]string          // world alias -> dep manifest name
	Structs           map[string]*ast.StructDecl
	Enums             map[string]*ast.EnumDecl
	Contracts         map[string]*ast.ContractDecl
	ContractFns       map[string]*ast.ContractFnDecl     // "Contract.fn" (local + visible imported)
	UnitFns           map[string]*ast.FnDecl             // "Unit.fn"
	UnitOfContract    map[string]string                  // contract -> wired unit name (from world)
	UnitBindings      map[string]ast.WorldBinding        // unit -> binding
	UnitBindingKeys   map[string]BindingTarget           // "UnitName.ContractName" -> resolved target
	ContractDefPkg    map[string]string                  // contract name -> defining PkgKey
	ContractDeclOwner map[string]*CheckedProject         // contract name -> defining CheckedProject
	ForeignContracts  map[string]ast.ForeignContractInfo // "PkgKey::Contract" -> foreign contract info
	Diags             []Diagnostic
}

type varState struct {
	name     string
	typ      ast.TypeExpr
	loan     ast.LoanKind
	mutable  bool
	moved    bool
	fromStep string
}

type flowContext struct {
	unit           *ast.UnitDecl
	unitProg       *ast.Program
	fn             *ast.FnDecl
	allowedUses    map[string]bool
	stepIndex      map[string]int
	stepMap        map[string]*ast.StepDecl
	reachable      map[string]bool
	definedInStep  map[string]string // varName -> stepID (for E0705 hints)
	curStepID      string
	inRepeat       *ast.RepeatExpr
	canFailWith    ast.TypeExpr
	enclosingOkRet ast.TypeExpr
}

func Check(proj *ast.Project) (*CheckedProject, []Diagnostic) {
	checked := make(map[*ast.Project]*CheckedProject)
	cp := checkProject(proj, "", checked)
	return cp, cp.Diags
}

func checkProject(proj *ast.Project, pkgKey string, cache map[*ast.Project]*CheckedProject) *CheckedProject {
	if existing, ok := cache[proj]; ok {
		return existing
	}

	cp := &CheckedProject{
		Project:           proj,
		PkgKey:            pkgKey,
		Deps:              make(map[string]*CheckedProject),
		UseAliases:        make(map[string]string),
		Structs:           make(map[string]*ast.StructDecl),
		Enums:             make(map[string]*ast.EnumDecl),
		Contracts:         make(map[string]*ast.ContractDecl),
		ContractFns:       make(map[string]*ast.ContractFnDecl),
		UnitFns:           make(map[string]*ast.FnDecl),
		UnitOfContract:    make(map[string]string),
		UnitBindings:      make(map[string]ast.WorldBinding),
		UnitBindingKeys:   make(map[string]BindingTarget),
		ContractDefPkg:    make(map[string]string),
		ContractDeclOwner: make(map[string]*CheckedProject),
		ForeignContracts:  make(map[string]ast.ForeignContractInfo),
	}
	cache[proj] = cp

	// Pass 0: Check dependencies first in their own sealed scopes.
	depNames := make([]string, 0, len(proj.Dependencies))
	for n := range proj.Dependencies {
		depNames = append(depNames, n)
	}
	sort.Strings(depNames)
	for _, dn := range depNames {
		depProj := proj.Dependencies[dn]
		depKey := depProj.PackageName
		if depKey == "" {
			depKey = dn
		}
		depCP := checkProject(depProj, depKey, cache)
		cp.Deps[dn] = depCP
		cp.Diags = append(cp.Diags, depCP.Diags...)
	}

	// Pass 1: Register local contracts, structs, enums, and units.
	for name, c := range proj.Contracts {
		cp.Contracts[name] = c
		cp.ContractDefPkg[name] = pkgKey
		cp.ContractDeclOwner[name] = cp
		if strings.TrimSpace(c.Summary) == "" {
			cp.addDiag("E0601", c.Span, fmt.Sprintf("contract %q is missing required `summary \"...\"`", name))
		}
		for _, s := range c.Structs {
			cp.Structs[s.Name] = s
			cp.checkStructLoans(s)
		}
		for _, e := range c.Enums {
			cp.Enums[e.Name] = e
		}
		for _, cf := range c.Fns {
			cp.ContractFns[name+"."+cf.Name] = cf
			if strings.TrimSpace(cf.Intent) == "" {
				cp.addDiag("E0601", cf.Span, fmt.Sprintf("contract fn %s::%s is missing required `intent \"...\"`", name, cf.Name))
			}
			if _, isLoan := cf.ReturnType.(*ast.LoanType); isLoan {
				cp.addDiag("E0597", cf.Span, fmt.Sprintf("contract fn %s::%s cannot return a `view`/`mut` loan", name, cf.Name))
			}
		}
		// Mark contracts inside a foreign library that have no local Ube unit implementing them.
		if proj.IsForeign && !hasLocalUnitImplementing(proj, name) {
			fkey := qualifyKey(pkgKey, name)
			cp.ForeignContracts[fkey] = ast.ForeignContractInfo{
				PkgKey:   pkgKey,
				Contract: name,
				Config:   proj.Manifest.Foreign,
				RootDir:  proj.RootDir,
			}
		}
	}

	for _, prog := range proj.Programs {
		if prog.Unit == nil {
			continue
		}
		u := prog.Unit
		if strings.TrimSpace(u.Summary) == "" {
			cp.addDiag("E0601", u.Span, fmt.Sprintf("unit %q is missing required `summary \"...\"`", u.Name))
		}
		for _, s := range prog.Structs {
			cp.Structs[s.Name] = s
			cp.checkStructLoans(s)
		}
		for _, e := range prog.Enums {
			cp.Enums[e.Name] = e
		}
		for _, fn := range prog.Fns {
			cp.UnitFns[u.Name+"."+fn.Name] = fn
		}
	}

	// Pass 1.5: Validate world `use` and `export` clauses, and bring ONLY exported
	// contracts (plus their public structs/enums) into the contract resolution surface.
	privateContracts := make(map[string]string) // contractName -> alias
	if proj.World != nil {
		w := proj.World
		for _, exp := range w.Exports {
			if exp.Kind == "contract" {
				if _, ok := proj.Contracts[exp.Name]; !ok {
					cp.addDiag("E0603", exp.Span, fmt.Sprintf("export references unknown contract %q", exp.Name))
				}
			} else if exp.Kind == "unit" {
				if _, ok := proj.Units[exp.Name]; !ok {
					cp.addDiag("E0603", exp.Span, fmt.Sprintf("export references unknown unit %q", exp.Name))
				}
			}
		}
		for _, u := range w.Uses {
			depCP, ok := cp.Deps[u.Package]
			if !ok {
				cp.addDiag("E0603", u.Span, fmt.Sprintf("world uses unknown dependency %q (declare it under [dependencies] in ube.toml)", u.Package))
				continue
			}
			if prev, dup := cp.UseAliases[u.Alias]; dup {
				cp.addDiag("E0603", u.Span, fmt.Sprintf("duplicate world alias %q (already bound to %q)", u.Alias, prev))
				continue
			}
			cp.UseAliases[u.Alias] = u.Package

			// Expose ONLY exported contracts (never internal/private contracts).
			ecNames := make([]string, 0, len(depCP.Project.Contracts))
			for cn := range depCP.Project.Contracts {
				ecNames = append(ecNames, cn)
			}
			sort.Strings(ecNames)
			for _, cn := range ecNames {
				if !depCP.Project.ExportedContracts[cn] {
					privateContracts[cn] = u.Alias
					continue
				}
				c := depCP.Project.Contracts[cn]
				if _, exists := cp.Contracts[cn]; !exists {
					cp.Contracts[cn] = c
					cp.ContractDefPkg[cn] = depCP.PkgKey
					cp.ContractDeclOwner[cn] = depCP
					for _, s := range c.Structs {
						cp.Structs[s.Name] = s
					}
					for _, e := range c.Enums {
						cp.Enums[e.Name] = e
					}
					for _, cf := range c.Fns {
						cp.ContractFns[cn+"."+cf.Name] = cf
					}
				}
				fkey := qualifyKey(depCP.PkgKey, cn)
				if fi, isForeign := depCP.ForeignContracts[fkey]; isForeign {
					fi.Alias = u.Alias
					cp.ForeignContracts[fkey] = fi
				}
			}
		}
	}

	// Pass 2: Validate local contract require/ensure clauses (with `result` bound in ensure).
	for _, c := range proj.Contracts {
		for _, cf := range c.Fns {
			scope := make(map[string]*varState)
			for _, p := range cf.Params {
				scope[p.Name] = &varState{name: p.Name, typ: p.Type, loan: p.Loan}
			}
			for _, req := range cf.Requires {
				cp.checkExprSimple(req.Cond, scope)
			}
			ensureScope := make(map[string]*varState, len(scope)+1)
			for k, v := range scope {
				ensureScope[k] = v
			}
			if cf.ReturnType != nil {
				ensureScope["result"] = &varState{name: "result", typ: okType(cf.ReturnType)}
			}
			for _, ens := range cf.Ensures {
				cp.checkExprSimple(ens.Cond, ensureScope)
			}
		}
	}

	// Pass 3: Validate world wiring.
	if proj.World != nil {
		w := proj.World
		if strings.TrimSpace(w.Summary) == "" {
			cp.addDiag("E0601", w.Span, fmt.Sprintf("world %q is missing required `summary \"...\"`", w.Name))
		}
		for _, b := range w.Bindings {
			cp.UnitBindings[b.UnitName] = b
			u, uok := proj.Units[b.UnitName]
			if !uok {
				cp.addDiag("E0603", b.Span, fmt.Sprintf("world references unknown unit %q", b.UnitName))
				continue
			}
			if _, cok := cp.Contracts[b.ContractName]; !cok {
				if alias, isPriv := privateContracts[b.ContractName]; isPriv {
					cp.addDiag("E0603", b.Span, fmt.Sprintf("contract %q is private to package %q (add 'export contract %s' to its world.ube)", b.ContractName, alias, b.ContractName))
				} else {
					cp.addDiag("E0603", b.Span, fmt.Sprintf("world binding for %q references unknown contract %q", b.UnitName, b.ContractName))
				}
				continue
			}
			if u.Implements != b.ContractName {
				cp.addDiag("E0603", b.Span, fmt.Sprintf("unit %q implements %q, not %q", u.Name, u.Implements, b.ContractName))
			}
			cp.UnitOfContract[b.ContractName] = b.UnitName
			needMap := make(map[string]BindingTarget)
			for _, n := range b.Needs {
				if n.TargetPackage == "" {
					// Local unit binding (or local foreign contract binding)
					tu, ok := proj.Units[n.TargetUnit]
					if ok {
						if tu.Implements != n.Contract {
							cp.addDiag("E0603", n.Span, fmt.Sprintf("unit %q implements %q, cannot satisfy %s", tu.Name, tu.Implements, n.Contract))
							continue
						}
						bt := BindingTarget{PkgKey: pkgKey, UnitName: tu.Name, Contract: n.Contract}
						needMap[n.Contract] = bt
						cp.UnitBindingKeys[b.UnitName+"."+n.Contract] = bt
						continue
					}
					if _, isForeign := cp.ForeignContracts[qualifyKey(pkgKey, n.TargetUnit)]; isForeign && n.TargetUnit == n.Contract {
						bt := BindingTarget{PkgKey: pkgKey, Contract: n.Contract, IsForeign: true}
						needMap[n.Contract] = bt
						cp.UnitBindingKeys[b.UnitName+"."+n.Contract] = bt
						continue
					}
					cp.addDiag("E0603", n.Span, fmt.Sprintf("need binding %s:%s references unknown unit %q", n.Contract, n.TargetUnit, n.TargetUnit))
					continue
				}

				// Qualified dependency binding: `Contract: alias::Target`
				depName, hasAlias := cp.UseAliases[n.TargetPackage]
				if !hasAlias {
					cp.addDiag("E0603", n.Span, fmt.Sprintf("need binding %s:%s::%s references unknown world alias %q (add 'use %s' in world.ube)", n.Contract, n.TargetPackage, n.TargetUnit, n.TargetPackage, n.TargetPackage))
					continue
				}
				depCP := cp.Deps[depName]
				if tu, isUnit := depCP.Project.Units[n.TargetUnit]; isUnit {
					if !depCP.Project.ExportedUnits[n.TargetUnit] {
						cp.addDiag("E0603", n.Span, fmt.Sprintf("unit %q is private to package %q (add 'export unit %s' to its world.ube)", n.TargetUnit, n.TargetPackage, n.TargetUnit))
						continue
					}
					if tu.Implements != n.Contract {
						cp.addDiag("E0603", n.Span, fmt.Sprintf("unit %s::%s implements %q, cannot satisfy %s", n.TargetPackage, tu.Name, tu.Implements, n.Contract))
						continue
					}
					bt := BindingTarget{PkgKey: depCP.PkgKey, Alias: n.TargetPackage, UnitName: tu.Name, Contract: n.Contract}
					needMap[n.Contract] = bt
					cp.UnitBindingKeys[b.UnitName+"."+n.Contract] = bt
					continue
				}
				if _, isContract := depCP.Project.Contracts[n.TargetUnit]; isContract {
					if !depCP.Project.ExportedContracts[n.TargetUnit] {
						cp.addDiag("E0603", n.Span, fmt.Sprintf("contract %q is private to package %q (add 'export contract %s' to its world.ube)", n.TargetUnit, n.TargetPackage, n.TargetUnit))
						continue
					}
					fkey := qualifyKey(depCP.PkgKey, n.TargetUnit)
					if _, isForeign := depCP.ForeignContracts[fkey]; isForeign {
						if n.TargetUnit != n.Contract {
							cp.addDiag("E0603", n.Span, fmt.Sprintf("foreign contract %s::%s cannot satisfy %s", n.TargetPackage, n.TargetUnit, n.Contract))
							continue
						}
						bt := BindingTarget{PkgKey: depCP.PkgKey, Alias: n.TargetPackage, Contract: n.Contract, IsForeign: true}
						needMap[n.Contract] = bt
						cp.UnitBindingKeys[b.UnitName+"."+n.Contract] = bt
						continue
					}
					cp.addDiag("E0603", n.Span, fmt.Sprintf("%s::%s is a contract with no foreign backend adapter; bind an exported unit implementing it", n.TargetPackage, n.TargetUnit))
					continue
				}
				cp.addDiag("E0603", n.Span, fmt.Sprintf("need binding %s:%s::%s not found in package %q", n.Contract, n.TargetPackage, n.TargetUnit, n.TargetPackage))
			}
			for _, req := range u.Requires {
				if _, ok := needMap[req]; !ok {
					cp.addDiag("E0603", b.Span, fmt.Sprintf("unit %q requires contract %q, missing from world `needs { ... }`", u.Name, req))
				}
			}
		}
		if w.EntryContract != "" {
			if _, isUnit := proj.Units[w.EntryContract]; isUnit {
				if _, ok := cp.UnitFns[w.EntryContract+"."+w.EntryFn]; !ok {
					cp.addDiag("E0603", w.Span, fmt.Sprintf("world entry %s::%s not found", w.EntryContract, w.EntryFn))
				}
			} else if _, isContract := cp.Contracts[w.EntryContract]; isContract {
				if _, ok := cp.ContractFns[w.EntryContract+"."+w.EntryFn]; !ok {
					cp.addDiag("E0603", w.Span, fmt.Sprintf("world entry %s::%s not found", w.EntryContract, w.EntryFn))
				}
			} else {
				cp.addDiag("E0603", w.Span, fmt.Sprintf("world entry target %q is neither a unit nor a contract", w.EntryContract))
			}
		}
	}

	// Pass 4: Validate each unit against its contract wall and check typed execution flows.
	unitNames := make([]string, 0, len(proj.Units))
	for name := range proj.Units {
		unitNames = append(unitNames, name)
	}
	sort.Strings(unitNames)

	for _, uname := range unitNames {
		u := proj.Units[uname]
		uprog := proj.UnitPrograms[uname]
		if u.Implements != "" {
			c, ok := cp.Contracts[u.Implements]
			if !ok {
				if alias, isPriv := privateContracts[u.Implements]; isPriv {
					cp.addDiag("E0602", u.Span, fmt.Sprintf("unit %q implements private contract %q from package %q", u.Name, u.Implements, alias))
				} else {
					cp.addDiag("E0602", u.Span, fmt.Sprintf("unit %q implements unknown contract %q", u.Name, u.Implements))
				}
			} else {
				cp.checkUnitImplementsContract(u, uprog, c)
			}
		}
		for _, req := range u.Requires {
			if _, ok := cp.Contracts[req]; !ok {
				if alias, isPriv := privateContracts[req]; isPriv {
					cp.addDiag("E0602", u.Span, fmt.Sprintf("unit %q requires private contract %q from package %q (add 'export contract %s' to its world.ube)", u.Name, req, alias, req))
				} else {
					cp.addDiag("E0602", u.Span, fmt.Sprintf("unit %q requires unknown contract %q", u.Name, req))
				}
			}
		}
		for _, fn := range uprog.Fns {
			cp.checkFn(u, uprog, fn)
		}
		for _, v := range uprog.Verifies {
			cp.checkVerify(u, uprog, v)
		}
	}

	return cp
}

func hasLocalUnitImplementing(proj *ast.Project, contractName string) bool {
	for _, u := range proj.Units {
		if u.Implements == contractName {
			return true
		}
	}
	return false
}

func qualifyKey(pkgKey, name string) string {
	if pkgKey == "" {
		return name
	}
	return pkgKey + "::" + name
}

func (cp *CheckedProject) addDiag(code string, sp ast.Span, msg string) {
	cp.Diags = append(cp.Diags, Diagnostic{Code: code, Span: sp, Message: msg})
}

func (cp *CheckedProject) checkStructLoans(s *ast.StructDecl) {
	for _, f := range s.Fields {
		if _, isLoan := f.Type.(*ast.LoanType); isLoan {
			cp.addDiag("E0597", f.Span, fmt.Sprintf("struct field %s.%s cannot store a `view`/`mut` loan", s.Name, f.Name))
		}
	}
}

func (cp *CheckedProject) checkUnitImplementsContract(u *ast.UnitDecl, uprog *ast.Program, c *ast.ContractDecl) {
	fnMap := make(map[string]*ast.FnDecl)
	for _, fn := range uprog.Fns {
		fnMap[fn.Name] = fn
	}
	for _, cf := range c.Fns {
		fn, ok := fnMap[cf.Name]
		if !ok {
			cp.addDiag("E0602", u.Span, fmt.Sprintf("unit %q implements contract %q but is missing fn %q", u.Name, c.Name, cf.Name))
			continue
		}
		if len(fn.Params) != len(cf.Params) {
			cp.addDiag("E0602", fn.Span, fmt.Sprintf("fn %s.%s has %d params, contract %s::%s requires %d", u.Name, fn.Name, len(fn.Params), c.Name, cf.Name, len(cf.Params)))
			continue
		}
		for i := range cf.Params {
			if !typesEqual(fn.Params[i].Type, cf.Params[i].Type) || fn.Params[i].Loan != cf.Params[i].Loan {
				cp.addDiag("E0602", fn.Params[i].Span, fmt.Sprintf("param %q of %s.%s does not match contract %s::%s (got %s, want %s)", fn.Params[i].Name, u.Name, fn.Name, c.Name, cf.Name, paramTypeStr(fn.Params[i]), paramTypeStr(cf.Params[i])))
			}
		}
		if !typesEqual(fn.ReturnType, cf.ReturnType) {
			cp.addDiag("E0602", fn.Span, fmt.Sprintf("return type of %s.%s does not match contract %s::%s (got %s, want %s)", u.Name, fn.Name, c.Name, cf.Name, TypeString(fn.ReturnType), TypeString(cf.ReturnType)))
		}
		contractUses := makeUsesSet(cf.Uses)
		for _, eff := range fn.Uses {
			if eff == "pure" {
				continue
			}
			if !contractUses[eff] {
				cp.addDiag("E0704", fn.Span, fmt.Sprintf("fn %s.%s declares `uses %s` which is forbidden by contract %s::%s", u.Name, fn.Name, eff, c.Name, cf.Name))
			}
		}
	}
}

func makeUsesSet(uses []string) map[string]bool {
	m := make(map[string]bool)
	for _, u := range uses {
		if u != "pure" {
			m[u] = true
		}
	}
	return m
}

func (cp *CheckedProject) checkFn(u *ast.UnitDecl, uprog *ast.Program, fn *ast.FnDecl) {
	if strings.TrimSpace(fn.Intent) == "" {
		cp.addDiag("E0601", fn.Span, fmt.Sprintf("fn %s.%s is missing required `intent \"...\"`", u.Name, fn.Name))
	}
	if _, isLoan := fn.ReturnType.(*ast.LoanType); isLoan {
		cp.addDiag("E0597", fn.Span, fmt.Sprintf("fn %s.%s cannot return a `view`/`mut` loan", u.Name, fn.Name))
	}
	if len(fn.Steps) == 0 {
		cp.addDiag("E0703", fn.Span, fmt.Sprintf("fn %s.%s must define at least one typed `step`", u.Name, fn.Name))
		return
	}
	if fn.EntryStep == "" {
		cp.addDiag("E0701", fn.Span, fmt.Sprintf("fn %s.%s is missing `entry <step_id>`", u.Name, fn.Name))
		return
	}

	fc := &flowContext{
		unit:           u,
		unitProg:       uprog,
		fn:             fn,
		allowedUses:    makeUsesSet(fn.Uses),
		stepIndex:      make(map[string]int),
		stepMap:        make(map[string]*ast.StepDecl),
		reachable:      make(map[string]bool),
		definedInStep:  make(map[string]string),
		enclosingOkRet: okType(fn.ReturnType),
	}
	if rt, ok := fn.ReturnType.(*ast.ResultType); ok {
		fc.canFailWith = rt.Err
	}

	for i, st := range fn.Steps {
		if strings.TrimSpace(st.Summary) == "" {
			cp.addDiag("E0601", st.Span, fmt.Sprintf("step %q in %s.%s is missing required narrative summary", st.ID, u.Name, fn.Name))
		}
		if _, dup := fc.stepMap[st.ID]; dup {
			cp.addDiag("E0706", st.Span, fmt.Sprintf("duplicate step id %q in %s.%s", st.ID, u.Name, fn.Name))
			continue
		}
		fc.stepIndex[st.ID] = i
		fc.stepMap[st.ID] = st
	}

	if _, ok := fc.stepMap[fn.EntryStep]; !ok {
		cp.addDiag("E0425", fn.Span, fmt.Sprintf("entry step %q does not exist in %s.%s", fn.EntryStep, u.Name, fn.Name))
		return
	}
	fc.reachable[fn.EntryStep] = true

	// Check each step strictly with its own isolated input scope (enforces E0705).
	for _, st := range fn.Steps {
		fc.curStepID = st.ID
		scope := make(map[string]*varState)
		for _, in := range st.Inputs {
			scope[in.Name] = &varState{
				name:    in.Name,
				typ:     in.Type,
				loan:    in.Loan,
				mutable: in.Loan == ast.LoanMut,
			}
		}
		if st.ID == fn.EntryStep && len(st.Inputs) > 0 {
			if len(st.Inputs) != len(fn.Params) {
				cp.addDiag("E0308", st.Span, fmt.Sprintf("entry step %q has %d inputs, fn %q has %d params", st.ID, len(st.Inputs), fn.Name, len(fn.Params)))
			} else {
				for i := range st.Inputs {
					if !typesEqual(st.Inputs[i].Type, fn.Params[i].Type) {
						cp.addDiag("E0308", st.Inputs[i].Span, fmt.Sprintf("entry step input %q has type %s, expected %s from fn param %q", st.Inputs[i].Name, TypeString(st.Inputs[i].Type), TypeString(fn.Params[i].Type), fn.Params[i].Name))
					}
				}
			}
		}

		terminated := cp.checkFlowBlock(st.Body, scope, fc)
		if !terminated {
			cp.addDiag("E0703", st.Span, fmt.Sprintf("step %q in %s.%s has an unclosed path (must end in `next`, `done`, or `fail`)", st.ID, u.Name, fn.Name))
		}
	}

	// Report unreachable steps (E0701).
	for _, st := range fn.Steps {
		if !fc.reachable[st.ID] {
			cp.addDiag("E0701", st.Span, fmt.Sprintf("step %q in %s.%s is unreachable from entry %q", st.ID, u.Name, fn.Name, fn.EntryStep))
		}
	}
}

func (cp *CheckedProject) checkVerify(u *ast.UnitDecl, uprog *ast.Program, v *ast.VerifyDecl) {
	fc := &flowContext{
		unit:          u,
		unitProg:      uprog,
		allowedUses:   map[string]bool{"io": true, "state": true, "clock": true, "fs": true, "net": true},
		stepIndex:     make(map[string]int),
		stepMap:       make(map[string]*ast.StepDecl),
		reachable:     make(map[string]bool),
		definedInStep: make(map[string]string),
	}
	scope := make(map[string]*varState)
	cp.checkFlowBlock(v.Body, scope, fc)
}

func (cp *CheckedProject) checkFlowBlock(blk *ast.BlockStmt, parent map[string]*varState, fc *flowContext) bool {
	if blk == nil {
		return false
	}
	scope := cloneScope(parent)
	terminated := false
	for _, stmt := range blk.Stmts {
		switch s := stmt.(type) {
		case *ast.LetStmt:
			valType := cp.checkExprFlow(s.Value, scope, fc)
			if s.Type != nil && valType != nil && !typesCompatible(valType, s.Type) {
				cp.addDiag("E0308", s.Span, fmt.Sprintf("let %q has type %s, value has type %s", s.Name, TypeString(s.Type), TypeString(valType)))
			}
			finalType := s.Type
			if finalType == nil {
				finalType = valType
			}
			if s.Name != "_" {
				scope[s.Name] = &varState{
					name:    s.Name,
					typ:     finalType,
					mutable: s.Mutable,
				}
				if fc.curStepID != "" {
					fc.definedInStep[s.Name] = fc.curStepID
				}
			}
		case *ast.AssignStmt:
			if id, ok := s.Target.(*ast.IdentExpr); ok {
				if v, exists := scope[id.Name]; exists && !v.mutable {
					cp.addDiag("", id.Span, fmt.Sprintf("cannot assign to immutable variable %q (use `let mut`)", id.Name))
				}
			} else if fe, ok := s.Target.(*ast.FieldExpr); ok {
				if root := rootIdent(fe.Object); root != nil {
					if v, exists := scope[root.Name]; exists && v.loan == ast.LoanView {
						cp.addDiag("E0502", fe.Span, fmt.Sprintf("cannot mutate field %q through `view` loan %q", fe.Field, root.Name))
					} else if exists && !v.mutable {
						cp.addDiag("", fe.Span, fmt.Sprintf("cannot mutate through immutable variable %q", root.Name))
					}
				}
			}
			cp.checkExprFlow(s.Value, scope, fc)
		case *ast.AssertStmt:
			cp.checkExprFlow(s.Cond, scope, fc)
		case *ast.ExprStmt:
			cp.checkExprFlow(s.Expr, scope, fc)
		case *ast.IfStmt:
			cp.checkExprFlow(s.Cond, scope, fc)
			cp.checkFlowBlock(s.Then, scope, fc)
			if eb, ok := s.Else.(*ast.BlockStmt); ok {
				cp.checkFlowBlock(eb, scope, fc)
			}
		case *ast.NextStmt:
			terminated = true
			if fc.inRepeat != nil {
				cp.addDiag("E0702", s.Span, "cannot use `next` inside a `repeat` body (use `again`, `finish`, or `fail`)")
				continue
			}
			target, ok := fc.stepMap[s.Target]
			if !ok {
				cp.addDiag("E0425", s.Span, fmt.Sprintf("unknown target step %q", s.Target))
				continue
			}
			curIdx := fc.stepIndex[fc.curStepID]
			tgtIdx := fc.stepIndex[s.Target]
			if tgtIdx <= curIdx {
				cp.addDiag("E0702", s.Span, fmt.Sprintf("backward/cyclic transition `next %s` from step %q is forbidden (use `repeat` for loops)", s.Target, fc.curStepID))
			}
			fc.reachable[s.Target] = true
			if len(s.Args) != len(target.Inputs) {
				cp.addDiag("E0308", s.Span, fmt.Sprintf("`next %s` passes %d args, step expects %d inputs", s.Target, len(s.Args), len(target.Inputs)))
			}
			for i, a := range s.Args {
				at := cp.checkExprFlow(a, scope, fc)
				if i < len(target.Inputs) && at != nil && !typesCompatible(at, target.Inputs[i].Type) {
					cp.addDiag("E0308", a.GetSpan(), fmt.Sprintf("`next %s` arg %d has type %s, expected %s", s.Target, i+1, TypeString(at), TypeString(target.Inputs[i].Type)))
				}
			}
		case *ast.BranchStmt:
			ct := cp.checkExprFlow(s.Cond, scope, fc)
			if ct != nil && !isBoolType(ct) {
				cp.addDiag("E0308", s.Cond.GetSpan(), fmt.Sprintf("branch condition must be bool, got %s", TypeString(ct)))
			}
			thenTerm := cp.checkFlowBlock(s.Then, scope, fc)
			elseTerm := cp.checkFlowBlock(s.Else, scope, fc)
			if thenTerm && elseTerm {
				terminated = true
			}
		case *ast.RouteStmt:
			cp.checkExprFlow(s.Subject, scope, fc)
			allTerm := len(s.Arms) > 0
			for _, arm := range s.Arms {
				armScope := cloneScope(scope)
				if arm.EnumName != "" {
					if ed, ok := cp.Enums[arm.EnumName]; ok {
						for _, v := range ed.Variants {
							if v.Name == arm.Variant {
								for bi, b := range arm.Bindings {
									if b != "_" && bi < len(v.Fields) {
										armScope[b] = &varState{name: b, typ: v.Fields[bi]}
									}
								}
							}
						}
					}
				}
				if !cp.checkFlowBlock(arm.Body, armScope, fc) {
					allTerm = false
				}
			}
			if allTerm {
				terminated = true
			}
		case *ast.AgainStmt:
			terminated = true
			if fc.inRepeat == nil {
				cp.addDiag("E0702", s.Span, "`again` is only valid inside a `repeat` block")
				continue
			}
			if len(s.Args) != len(fc.inRepeat.States) {
				cp.addDiag("E0308", s.Span, fmt.Sprintf("`again` passes %d args, repeat %q has %d state vars", len(s.Args), fc.inRepeat.Label, len(fc.inRepeat.States)))
			}
			for i, a := range s.Args {
				at := cp.checkExprFlow(a, scope, fc)
				if i < len(fc.inRepeat.States) && at != nil && !typesCompatible(at, fc.inRepeat.States[i].Type) {
					cp.addDiag("E0308", a.GetSpan(), fmt.Sprintf("`again` arg %d has type %s, expected %s", i+1, TypeString(at), TypeString(fc.inRepeat.States[i].Type)))
				}
			}
		case *ast.FinishStmt:
			terminated = true
			if fc.inRepeat == nil {
				cp.addDiag("E0702", s.Span, "`finish` is only valid inside a `repeat` block")
				continue
			}
			vt := cp.checkExprFlow(s.Value, scope, fc)
			want := okType(fc.inRepeat.ReturnType)
			if vt != nil && want != nil && !typesCompatible(vt, want) {
				cp.addDiag("E0308", s.Span, fmt.Sprintf("`finish` value has type %s, repeat %q expects %s", TypeString(vt), fc.inRepeat.Label, TypeString(want)))
			}
		case *ast.DoneStmt:
			terminated = true
			if fc.fn == nil {
				continue
			}
			if s.Value == nil {
				if fc.fn.ReturnType != nil {
					cp.addDiag("E0308", s.Span, fmt.Sprintf("`done` requires value of type %s", TypeString(okType(fc.fn.ReturnType))))
				}
			} else {
				vt := cp.checkExprFlow(s.Value, scope, fc)
				want := okType(fc.fn.ReturnType)
				if vt != nil && want != nil && !typesCompatible(vt, want) {
					cp.addDiag("E0308", s.Span, fmt.Sprintf("`done` value has type %s, fn %q expects %s", TypeString(vt), fc.fn.Name, TypeString(want)))
				}
			}
		case *ast.FailStmt:
			terminated = true
			vt := cp.checkExprFlow(s.Value, scope, fc)
			if fc.canFailWith == nil {
				cp.addDiag("E0308", s.Span, "`fail` used in a function or repeat that does not return a Result (`T ! E`)")
			} else if vt != nil && !typesCompatible(vt, fc.canFailWith) {
				cp.addDiag("E0308", s.Span, fmt.Sprintf("`fail` value has type %s, expected error type %s", TypeString(vt), TypeString(fc.canFailWith)))
			}
		}
	}
	return terminated
}

func (cp *CheckedProject) checkExprSimple(expr ast.Expr, scope map[string]*varState) ast.TypeExpr {
	fc := &flowContext{allowedUses: map[string]bool{}}
	return cp.checkExprFlow(expr, scope, fc)
}

func (cp *CheckedProject) checkExprFlow(expr ast.Expr, scope map[string]*varState, fc *flowContext) ast.TypeExpr {
	if expr == nil {
		return nil
	}
	switch e := expr.(type) {
	case *ast.IntLit:
		return &ast.NamedType{Name: "$int", Span: e.Span}
	case *ast.FloatLit:
		return &ast.NamedType{Name: "$float", Span: e.Span}
	case *ast.StringLit:
		return &ast.NamedType{Name: "string", Span: e.Span}
	case *ast.BoolLit:
		return &ast.NamedType{Name: "bool", Span: e.Span}
	case *ast.NoneLit:
		return &ast.OptionalType{Inner: &ast.NamedType{Name: "$any"}}
	case *ast.IdentExpr:
		v, exists := scope[e.Name]
		if !exists {
			if fc.curStepID != "" {
				if srcStep, ok := fc.definedInStep[e.Name]; ok && srcStep != fc.curStepID {
					cp.addDiag("E0705", e.Span, fmt.Sprintf("step %q references %q from step %q without declaring it in step input ports", fc.curStepID, e.Name, srcStep))
					return nil
				}
			}
			return nil
		}
		if v.moved {
			cp.addDiag("E0382", e.Span, fmt.Sprintf("use of moved value %q", e.Name))
		}
		return v.typ
	case *ast.MoveExpr:
		if id, ok := e.Expr.(*ast.IdentExpr); ok {
			if v, exists := scope[id.Name]; exists {
				if v.moved {
					cp.addDiag("E0382", id.Span, fmt.Sprintf("use of moved value %q", id.Name))
				}
				v.moved = true
				return v.typ
			}
		}
		return cp.checkExprFlow(e.Expr, scope, fc)
	case *ast.LoanExpr:
		if id, ok := e.Expr.(*ast.IdentExpr); ok {
			if v, exists := scope[id.Name]; exists {
				if v.moved {
					cp.addDiag("E0382", id.Span, fmt.Sprintf("cannot borrow moved value %q", id.Name))
				}
				if e.Kind == ast.LoanMut && !v.mutable {
					cp.addDiag("", id.Span, fmt.Sprintf("cannot take `mut` loan of immutable variable %q", id.Name))
				}
				return v.typ
			}
		}
		return cp.checkExprFlow(e.Expr, scope, fc)
	case *ast.CastExpr:
		cp.checkExprFlow(e.Expr, scope, fc)
		return e.Type
	case *ast.UnaryExpr:
		t := cp.checkExprFlow(e.Expr, scope, fc)
		if e.Op == "!" {
			return &ast.NamedType{Name: "bool"}
		}
		return t
	case *ast.BinaryExpr:
		lt := cp.checkExprFlow(e.Left, scope, fc)
		rt := cp.checkExprFlow(e.Right, scope, fc)
		switch e.Op {
		case "==", "!=", "<", "<=", ">", ">=", "&&", "||":
			return &ast.NamedType{Name: "bool"}
		}
		return pickConcrete(lt, rt)
	case *ast.FieldExpr:
		ot := cp.checkExprFlow(e.Object, scope, fc)
		if nt, ok := ot.(*ast.NamedType); ok {
			if sd, ok := cp.Structs[nt.Name]; ok {
				for _, f := range sd.Fields {
					if f.Name == e.Field {
						return f.Type
					}
				}
			}
		}
		return nil
	case *ast.IndexExpr:
		ot := cp.checkExprFlow(e.Object, scope, fc)
		cp.checkExprFlow(e.Index, scope, fc)
		if st, ok := ot.(*ast.SliceType); ok {
			return st.Elem
		}
		return nil
	case *ast.StructLit:
		for _, f := range e.Fields {
			cp.checkExprFlow(f.Value, scope, fc)
		}
		return &ast.NamedType{Name: e.Name, Span: e.Span}
	case *ast.SliceLit:
		var elem ast.TypeExpr
		for _, el := range e.Elems {
			t := cp.checkExprFlow(el, scope, fc)
			if elem == nil {
				elem = t
			}
		}
		if elem == nil {
			elem = &ast.NamedType{Name: "$any"}
		}
		return &ast.SliceType{Elem: elem, Span: e.Span}
	case *ast.PathExpr:
		if len(e.Parts) == 2 {
			if _, isEnum := cp.Enums[e.Parts[0]]; isEnum {
				return &ast.NamedType{Name: e.Parts[0], Span: e.Span}
			}
		}
		return nil
	case *ast.TryExpr:
		inner := cp.checkExprFlow(e.Expr, scope, fc)
		if rt, ok := inner.(*ast.ResultType); ok {
			if fc.canFailWith == nil && fc.fn != nil {
				cp.addDiag("E0308", e.Span, "`?` used on Result inside a function that cannot fail")
			}
			return rt.Ok
		}
		if ot, ok := inner.(*ast.OptionalType); ok {
			return ot.Inner
		}
		return inner
	case *ast.OrElseExpr:
		et := cp.checkExprFlow(e.Expr, scope, fc)
		ft := cp.checkExprFlow(e.Fallback, scope, fc)
		if rt, ok := et.(*ast.ResultType); ok {
			return rt.Ok
		}
		if ot, ok := et.(*ast.OptionalType); ok {
			return ot.Inner
		}
		return pickConcrete(et, ft)
	case *ast.RepeatExpr:
		for _, st := range e.States {
			it := cp.checkExprFlow(st.Init, scope, fc)
			if it != nil && !typesCompatible(it, st.Type) {
				cp.addDiag("E0308", st.Span, fmt.Sprintf("repeat state %q init has type %s, expected %s", st.Name, TypeString(it), TypeString(st.Type)))
			}
		}
		repScope := cloneScope(scope)
		for _, st := range e.States {
			repScope[st.Name] = &varState{name: st.Name, typ: st.Type}
		}
		prevRep := fc.inRepeat
		prevFail := fc.canFailWith
		fc.inRepeat = e
		if rt, ok := e.ReturnType.(*ast.ResultType); ok {
			fc.canFailWith = rt.Err
		}
		term := cp.checkFlowBlock(e.Body, repScope, fc)
		fc.inRepeat = prevRep
		fc.canFailWith = prevFail
		if !term {
			cp.addDiag("E0703", e.Span, fmt.Sprintf("repeat %q has an unclosed path (must end in `again`, `finish`, or `fail`)", e.Label))
		}
		return e.ReturnType
	case *ast.CallExpr:
		viewed := make(map[string]bool)
		mutBorrowed := make(map[string]bool)
		for _, a := range e.Args {
			if loan, ok := a.(*ast.LoanExpr); ok {
				if id := rootIdent(loan.Expr); id != nil {
					switch loan.Kind {
					case ast.LoanMut:
						if mutBorrowed[id.Name] {
							cp.addDiag("E0499", loan.Span, fmt.Sprintf("cannot borrow %q as `mut` more than once in the same call", id.Name))
						} else if viewed[id.Name] {
							cp.addDiag("E0502", loan.Span, fmt.Sprintf("cannot borrow %q as `mut` while also borrowed as `view`", id.Name))
						}
						mutBorrowed[id.Name] = true
					case ast.LoanView:
						if mutBorrowed[id.Name] {
							cp.addDiag("E0502", loan.Span, fmt.Sprintf("cannot borrow %q as `view` while also borrowed as `mut`", id.Name))
						}
						viewed[id.Name] = true
					}
				}
			}
			cp.checkExprFlow(a, scope, fc)
		}
		if e.IsContractCall {
			if fc.unit != nil {
				found := false
				for _, r := range fc.unit.Requires {
					if r == e.Contract {
						found = true
						break
					}
				}
				if !found && fc.unit.Implements != e.Contract {
					cp.addDiag("E0602", e.Span, fmt.Sprintf("unit %q calls contract %q without declaring `requires %s`", fc.unit.Name, e.Contract, e.Contract))
				}
			}
			cf, ok := cp.ContractFns[e.Contract+"."+e.Method]
			if !ok {
				cp.addDiag("E0425", e.Span, fmt.Sprintf("unknown contract function %s::%s", e.Contract, e.Method))
				return nil
			}
			if fc.fn != nil {
				for _, eff := range cf.Uses {
					if eff == "pure" {
						continue
					}
					if !fc.allowedUses[eff] {
						cp.addDiag("E0704", e.Span, fmt.Sprintf("fn %q cannot call %s::%s (requires capability `uses %s`)", fc.fn.Name, e.Contract, e.Method, eff))
					}
				}
			}
			if len(e.Args) != len(cf.Params) {
				cp.addDiag("E0308", e.Span, fmt.Sprintf("call %s::%s passes %d args, expected %d", e.Contract, e.Method, len(e.Args), len(cf.Params)))
			}
			return cf.ReturnType
		}
		if id, ok := e.Callee.(*ast.IdentExpr); ok {
			if id.Name == "len" {
				return &ast.NamedType{Name: "usize"}
			}
			if id.Name == "println" {
				return nil
			}
			if fc.unit != nil {
				if fn, ok := cp.UnitFns[fc.unit.Name+"."+id.Name]; ok {
					return fn.ReturnType
				}
			}
		}
		if pe, ok := e.Callee.(*ast.PathExpr); ok && len(pe.Parts) == 2 {
			if _, isEnum := cp.Enums[pe.Parts[0]]; isEnum {
				return &ast.NamedType{Name: pe.Parts[0]}
			}
		}
	}
	return nil
}

func cloneScope(parent map[string]*varState) map[string]*varState {
	s := make(map[string]*varState, len(parent))
	for k, v := range parent {
		cp := *v
		s[k] = &cp
	}
	return s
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

func okType(t ast.TypeExpr) ast.TypeExpr {
	if rt, ok := t.(*ast.ResultType); ok {
		return rt.Ok
	}
	return t
}

func isIntName(s string) bool {
	switch s {
	case "$int", "i8", "i16", "i32", "i64", "isize", "u8", "u16", "u32", "u64", "usize":
		return true
	}
	return false
}

func isBoolType(t ast.TypeExpr) bool {
	nt, ok := t.(*ast.NamedType)
	return ok && nt.Name == "bool"
}

func pickConcrete(a, b ast.TypeExpr) ast.TypeExpr {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	na, oka := a.(*ast.NamedType)
	nb, okb := b.(*ast.NamedType)
	if oka && okb {
		if na.Name == "$int" {
			return b
		}
		if nb.Name == "$int" {
			return a
		}
		if na.Name == "$float" {
			return b
		}
		if nb.Name == "$float" {
			return a
		}
	}
	return a
}

func typesEqual(a, b ast.TypeExpr) bool {
	return TypeString(a) == TypeString(b)
}

func typesCompatible(actual, expected ast.TypeExpr) bool {
	if actual == nil || expected == nil {
		return true
	}
	if an, ok := actual.(*ast.NamedType); ok {
		if an.Name == "$any" {
			return true
		}
		if en, ok := expected.(*ast.NamedType); ok {
			if en.Name == "$any" {
				return true
			}
			if an.Name == "$int" && isIntName(en.Name) {
				return true
			}
			if an.Name == "$float" && (en.Name == "$float" || en.Name == "f32" || en.Name == "f64") {
				return true
			}
			return an.Name == en.Name && an.Namespace == en.Namespace
		}
	}
	if as, ok := actual.(*ast.SliceType); ok {
		if es, ok := expected.(*ast.SliceType); ok {
			return typesCompatible(as.Elem, es.Elem)
		}
		return false
	}
	if ao, ok := actual.(*ast.OptionalType); ok {
		if eo, ok := expected.(*ast.OptionalType); ok {
			return typesCompatible(ao.Inner, eo.Inner)
		}
		return false
	}
	if ar, ok := actual.(*ast.ResultType); ok {
		if er, ok := expected.(*ast.ResultType); ok {
			return typesCompatible(ar.Ok, er.Ok) && typesCompatible(ar.Err, er.Err)
		}
		return false
	}
	return typesEqual(actual, expected)
}

func paramTypeStr(p ast.Param) string {
	if p.Loan != ast.LoanNone {
		return p.Loan.String() + " " + TypeString(p.Type)
	}
	return TypeString(p.Type)
}

func TypeString(t ast.TypeExpr) string {
	if t == nil {
		return "void"
	}
	switch x := t.(type) {
	case *ast.NamedType:
		if x.Namespace != "" {
			return x.Namespace + "::" + x.Name
		}
		return x.Name
	case *ast.SliceType:
		return "[]" + TypeString(x.Elem)
	case *ast.OptionalType:
		return TypeString(x.Inner) + "?"
	case *ast.ResultType:
		return TypeString(x.Ok) + " ! " + TypeString(x.Err)
	case *ast.LoanType:
		return x.Kind.String() + " " + TypeString(x.Inner)
	default:
		return "unknown"
	}
}
