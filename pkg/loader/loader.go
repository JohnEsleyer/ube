package loader

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/manifest"
	"github.com/ube-lang/ube-native/pkg/parser"
)

// Load discovers and parses all .ube files in a project directory (or the
// project directory containing the given .ube file), plus any path dependencies
// declared in ube.toml.
// Rule: every file declares exactly one world, one contract, or one unit.
func Load(path string) (*ast.Project, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	root := path
	if !info.IsDir() {
		root = filepath.Dir(path)
	}
	root = filepath.Clean(root)
	return loadProject(root, false, make(map[string]bool), make(map[string]*ast.Project))
}

func canonicalDir(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return filepath.Clean(dir)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

func loadProject(root string, isLibrary bool, visiting map[string]bool, cache map[string]*ast.Project) (*ast.Project, error) {
	canon := canonicalDir(root)
	if cached, ok := cache[canon]; ok {
		return cached, nil
	}
	if visiting[canon] {
		return nil, fmt.Errorf("circular dependency detected involving %s", root)
	}
	visiting[canon] = true
	defer delete(visiting, canon)

	man, err := manifest.Load(root)
	if err != nil {
		return nil, err
	}

	var files []string
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				if p != root {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if strings.HasSuffix(p, ".ube") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("no .ube files found in %s", root)
	}

	proj := &ast.Project{
		RootDir:           root,
		Contracts:         make(map[string]*ast.ContractDecl),
		Units:             make(map[string]*ast.UnitDecl),
		ContractPrograms:  make(map[string]*ast.Program),
		UnitPrograms:      make(map[string]*ast.Program),
		Manifest:          man,
		Dependencies:      make(map[string]*ast.Project),
		IsLibrary:         isLibrary,
		ExportedContracts: make(map[string]bool),
		ExportedUnits:     make(map[string]bool),
	}

	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		prog, err := parser.Parse(f, string(src))
		if err != nil {
			return nil, err
		}
		kinds := 0
		if prog.World != nil {
			kinds++
		}
		if prog.Contract != nil {
			kinds++
		}
		if prog.Unit != nil {
			kinds++
		}
		if kinds == 0 {
			return nil, fmt.Errorf("%s: file must declare one 'world', 'contract', or 'unit'", f)
		}
		if kinds > 1 {
			return nil, fmt.Errorf("%s: one file = one sealed logic unit (found multiple world/contract/unit declarations)", f)
		}
		proj.Programs = append(proj.Programs, prog)
		if prog.World != nil {
			if proj.World != nil {
				return nil, fmt.Errorf("%s: duplicate world declaration (already defined in %s)", f, proj.WorldFile)
			}
			proj.World = prog.World
			proj.WorldFile = f
		}
		if prog.Contract != nil {
			if _, dup := proj.Contracts[prog.Contract.Name]; dup {
				return nil, fmt.Errorf("%s: duplicate contract %q", f, prog.Contract.Name)
			}
			proj.Contracts[prog.Contract.Name] = prog.Contract
			proj.ContractPrograms[prog.Contract.Name] = prog
		}
		if prog.Unit != nil {
			if _, dup := proj.Units[prog.Unit.Name]; dup {
				return nil, fmt.Errorf("%s: duplicate unit %q", f, prog.Unit.Name)
			}
			proj.Units[prog.Unit.Name] = prog.Unit
			proj.UnitPrograms[prog.Unit.Name] = prog
		}
	}

	if man != nil && man.Name != "" {
		proj.PackageName = man.Name
	} else if proj.World != nil {
		proj.PackageName = proj.World.Name
	} else {
		proj.PackageName = filepath.Base(root)
	}
	if man != nil && man.Foreign.HasAny() {
		proj.IsForeign = true
	}

	// Determine public export surface.
	// - If world.ube exists, ONLY explicitly exported contracts/units are public.
	// - If there is no world.ube (contract-only or foreign contract-only library),
	//   all contracts in contracts/ are exported publicly.
	if proj.World != nil {
		for _, exp := range proj.World.Exports {
			if exp.Kind == "contract" {
				proj.ExportedContracts[exp.Name] = true
			} else if exp.Kind == "unit" {
				proj.ExportedUnits[exp.Name] = true
			}
		}
	} else {
		for cn := range proj.Contracts {
			proj.ExportedContracts[cn] = true
		}
	}

	// Resolve dependencies declared in ube.toml.
	if man != nil {
		depNames := make([]string, 0, len(man.Dependencies))
		for n := range man.Dependencies {
			depNames = append(depNames, n)
		}
		sort.Strings(depNames)
		for _, name := range depNames {
			spec := man.Dependencies[name]
			if spec.Path == "" {
				if spec.Source == "registry" || spec.Version != "" {
					return nil, fmt.Errorf("%s: dependency %q requests registry source (%s), which is not yet supported; use path = \"...\" in ube.toml", filepath.Join(root, manifest.FileName), name, spec.Version)
				}
				return nil, fmt.Errorf("%s: dependency %q must specify path = \"...\"", filepath.Join(root, manifest.FileName), name)
			}
			depDir := spec.Path
			if !filepath.IsAbs(depDir) {
				depDir = filepath.Join(root, depDir)
			}
			depDir = filepath.Clean(depDir)
			depProj, err := loadProject(depDir, true, visiting, cache)
			if err != nil {
				return nil, fmt.Errorf("loading dependency %q (%s): %w", name, depDir, err)
			}
			proj.Dependencies[name] = depProj
		}
	}

	cache[canon] = proj
	return proj, nil
}
