package loader

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/parser"
)

// Load discovers and parses all .ube files in a project directory (or the
// project directory containing the given .ube file).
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
		RootDir:          root,
		Contracts:        make(map[string]*ast.ContractDecl),
		Units:            make(map[string]*ast.UnitDecl),
		ContractPrograms: make(map[string]*ast.Program),
		UnitPrograms:     make(map[string]*ast.Program),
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

	return proj, nil
}
