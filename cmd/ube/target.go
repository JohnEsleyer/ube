package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/JohnEsleyer/ube/pkg/compiler"
	"github.com/JohnEsleyer/ube/pkg/targets"
	"github.com/JohnEsleyer/ube/pkg/targets/wasi1"
	"github.com/JohnEsleyer/ube/pkg/targets/wasi2"
)

const (
	TargetWasiPreview1 = "wasi1"
	TargetWasi02       = "wasi2"
)

// getBackend routes a --target identifier to its backend implementation.
// The empty string and unrecognized values default to WASI 0.2 component model.
func getBackend(target string) targets.Backend {
	switch target {
	case targets.TargetWasiPreview1:
		return wasi1.NewBackend()
	case "", targets.TargetWasi02:
		return wasi2.NewBackend()
	default:
		return wasi2.NewBackend()
	}
}

// applyStdlibOverlay installs the backend's standard library routing so
// target-sensitive packages (std/wasi, std/fs, std/io) resolve from the
// active target's tree before any package is loaded.
func applyStdlibOverlay(backend targets.Backend) {
	if overlay := backend.StdlibOverlay(); len(overlay) > 0 {
		compiler.SetStdlibRoutes(overlay)
	}
}

// activateBackend resolves the target, installs its stdlib overlay, and
// registers the host/ABI layers used by lowering. check and build share this
// so `ube check` cannot certify code that `ube build` rejects.
func activateBackend(target string) targets.Backend {
	backend := getBackend(target)
	applyStdlibOverlay(backend)
	if target == "wasi2" {
		compiler.RegisterHostLayer(wasi2.NewHostLayer())
		compiler.RegisterAbiLayer(wasi2.NewAbiLayer())
	} else {
		compiler.RegisterHostLayer(wasi1.NewHostLayer())
	}
	return backend
}

// enrichWITError turns late "missing component import mapping" failures into a
// source-located UBE-WIT-002 diagnostic naming the extern declaration.
func enrichWITError(prog *compiler.Program, err error) error {
	if err == nil || prog == nil {
		return err
	}
	const marker = "missing component import mapping for "
	msg := err.Error()
	idx := strings.Index(msg, marker)
	if idx < 0 {
		return err
	}
	key := strings.TrimSpace(msg[idx+len(marker):])
	if line := strings.IndexByte(key, '\n'); line >= 0 {
		key = strings.TrimSpace(key[:line])
	}
	for _, decl := range prog.Decls {
		ext, ok := decl.(*compiler.ExternFnDecl)
		if !ok {
			continue
		}
		module := ext.Module
		if module == "" {
			module = "env"
		}
		importName := ext.ImportName
		if importName == "" {
			importName = ext.Name
		}
		if module+"#"+importName != key {
			continue
		}
		return fmt.Errorf("[%s] error[UBE-WIT-002] component import has no host mapping: %s\n  = note: extern import '%s' from '%s' is not provided by the selected target\n  = help: add a component import mapping in the manifest, or avoid this module", ext.At, key, importName, module)
	}
	return fmt.Errorf("error[UBE-WIT-002] component import has no host mapping: %s\n  = help: add a component import mapping in the manifest, or avoid this module", key)
}

// targetLabel returns a short, human-readable name for a build/check target.
func targetLabel(target string) string {
	abs, err := filepath.Abs(target)
	if err != nil {
		abs = target
	}
	abs = filepath.Clean(abs)
	if base := filepath.Base(abs); base != "" && base != "." && base != string(filepath.Separator) {
		return base
	}
	return target
}

// defaultWasmOutput picks a Go-style output name: directory targets use the
// directory name, file targets use the file stem.
func defaultWasmOutput(target string) string {
	abs, err := filepath.Abs(target)
	if err != nil {
		abs = target
	}
	abs = filepath.Clean(abs)

	if info, statErr := os.Stat(abs); statErr == nil && info.IsDir() {
		return filepath.Base(abs) + ".wasm"
	}

	base := filepath.Base(abs)
	if ext := filepath.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "main.wasm"
	}
	return base + ".wasm"
}

// requireExecutablePackage enforces the package-main contract for `ube build`
// and `ube run`.
func requireExecutablePackage(prog *compiler.Program) error {
	if prog == nil {
		return fmt.Errorf("no program loaded")
	}
	if prog.Package != "main" {
		return fmt.Errorf("package %q is not executable: executable packages must declare 'package main'", prog.Package)
	}
	for _, decl := range prog.Decls {
		if fn, ok := decl.(*compiler.FnDecl); ok && fn.Name == "main" {
			return nil
		}
	}
	return fmt.Errorf("package main must define 'fn main()'")
}
