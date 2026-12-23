package loader

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/parser"
)

type loadedEntry struct {
	prog   *ast.Program
	prefix string
	src    []byte
}

// Loader parses an entry .ube file and recursively resolves all `import` declarations.
type Loader struct {
	cache      map[string]*loadedEntry
	inProgress map[string]bool
	stack      []string
	usedPrefix map[string]bool
}

// Load parses path and recursively loads all imported .ube modules relative to each importer.
func Load(path string) (*ast.Program, []byte, error) {
	l := &Loader{
		cache:      make(map[string]*loadedEntry),
		inProgress: make(map[string]bool),
		usedPrefix: make(map[string]bool),
	}
	entry, err := l.loadFile(path, true)
	if err != nil {
		return nil, nil, err
	}
	return entry.prog, entry.src, nil
}

func (l *Loader) loadFile(path string, isRoot bool) (*loadedEntry, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = filepath.Clean(path)
	}
	if entry, ok := l.cache[absPath]; ok {
		return entry, nil
	}
	if l.inProgress[absPath] {
		chain := append(append([]string{}, l.stack...), absPath)
		return nil, fmt.Errorf("%s: [E0432] circular import detected: %s", path, strings.Join(chain, " -> "))
	}

	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	prog, err := parser.Parse(path, string(src))
	if err != nil {
		return nil, err
	}

	prefix := l.assignPrefix(path, prog, isRoot)
	entry := &loadedEntry{prog: prog, prefix: prefix, src: src}

	l.inProgress[absPath] = true
	l.stack = append(l.stack, absPath)
	defer func() {
		delete(l.inProgress, absPath)
		l.stack = l.stack[:len(l.stack)-1]
	}()

	dir := filepath.Dir(path)
	for _, imp := range prog.Imports {
		resolved, err := resolveImportPath(dir, imp)
		if err != nil {
			return nil, err
		}
		dep, err := l.loadFile(resolved, false)
		if err != nil {
			return nil, err
		}
		imp.Program = dep.prog
		imp.Prefix = dep.prefix
	}

	l.cache[absPath] = entry
	return entry, nil
}

func (l *Loader) assignPrefix(path string, prog *ast.Program, isRoot bool) string {
	if isRoot {
		base := "main"
		if prog.Package != "" {
			base = ast.SanitizeIdent(prog.Package)
		}
		l.usedPrefix[base] = true
		return base
	}
	base := ast.DefaultImportAlias(path)
	if prog.Package != "" && prog.Package != "main" {
		base = ast.SanitizeIdent(prog.Package)
	}
	if base == "" || base == "main" {
		base = ast.DefaultImportAlias(path)
	}
	if base == "" || base == "main" {
		base = "mod"
	}
	cand := base
	n := 2
	for l.usedPrefix[cand] {
		cand = fmt.Sprintf("%s_%d", base, n)
		n++
	}
	l.usedPrefix[cand] = true
	return cand
}

func resolveImportPath(baseDir string, imp *ast.ImportDecl) (string, error) {
	if imp.Path == "" {
		return "", fmt.Errorf("%s: [E0432] empty import path", imp.Span)
	}
	var candidates []string
	if filepath.IsAbs(imp.Path) {
		candidates = append(candidates, imp.Path)
		if !strings.HasSuffix(imp.Path, ".ube") {
			candidates = append(candidates, imp.Path+".ube")
		}
	} else {
		joined := filepath.Join(baseDir, imp.Path)
		candidates = append(candidates, joined)
		if !strings.HasSuffix(imp.Path, ".ube") {
			candidates = append(candidates, joined+".ube")
		}
	}
	for _, c := range candidates {
		info, err := os.Stat(c)
		if err == nil && !info.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("%s: [E0432] cannot resolve import %q (searched: %s)", imp.Span, imp.Path, strings.Join(candidates, ", "))
}
