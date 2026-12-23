package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/loader"
	"github.com/ube-lang/ube-native/pkg/modcache"
	"github.com/ube-lang/ube-native/pkg/monomorphize"
	"github.com/ube-lang/ube-native/pkg/targets/nativec"
	"github.com/ube-lang/ube-native/pkg/targets/rustgen"
	"github.com/ube-lang/ube-native/pkg/typecheck"
)

const version = "0.1.0-native"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "check":
		err = cmdCheck(args)
	case "build":
		err = cmdBuild(args, false)
	case "run":
		err = cmdBuild(args, true)
	case "eject":
		err = cmdEject(args)
	case "explain":
		err = cmdExplain(args)
	case "version", "--version", "-v":
		fmt.Printf("ube-native %s\n", version)
	case "help", "--help", "-h":
		usage()
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`ube-native - fast native C99/C11 & Rust-ejecting compiler

Usage:
  ube check <file.ube>
  ube build <file.ube> [-o out] [--dev|--prod|--release] [--lib] [--cc <compiler>] [--emit-c]
  ube run   <file.ube> [--dev|--prod|--release] [--cc <compiler>]
  ube eject <file.ube> [-o out.rs] [--safe-exports] [--prelude <path>] [--prod] [--engine <name>]
  ube explain <code>
  ube version

Eject modes:
  default        Standalone Rust preserving #[no_mangle] pub extern "C" exports and structs.
  --safe-exports Emit regular pub fn exports instead of C-ABI exports.
  --prelude <p>  Emit 'use <p>;' and omit opaque extern "C" struct definitions.
  --prod         Fold is_dev() to false for dead-code elimination.`)
}

func loadAndCheck(path string) (*ast.Program, []byte, error) {
	prog, src, err := loader.Load(path)
	if err != nil {
		return nil, nil, err
	}
	_, diags := typecheck.Check(prog)
	if len(diags) > 0 {
		var msgs []string
		for _, d := range diags {
			msgs = append(msgs, d.Error())
		}
		return nil, nil, fmt.Errorf("%s", strings.Join(msgs, "\n"))
	}
	return prog, src, nil
}

func cmdCheck(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ube check <file.ube>")
	}
	if _, _, err := loadAndCheck(args[0]); err != nil {
		return err
	}
	fmt.Printf("ok: %s\n", args[0])
	return nil
}

func cmdExplain(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: ube explain <code>")
	}
	code := strings.ToUpper(args[0])
	msg, ok := typecheck.ExplainError[code]
	if !ok {
		return fmt.Errorf("unknown diagnostic code %q", code)
	}
	fmt.Printf("%s: %s\n", code, msg)
	return nil
}

func cmdEject(args []string) error {
	var file, out, engine, prelude string
	safeExports := false
	forceProd := false
	for i := 0; i < len(args); i++ {
		if args[i] == "-o" && i+1 < len(args) {
			out = args[i+1]
			i++
		} else if args[i] == "--engine" && i+1 < len(args) {
			engine = args[i+1]
			i++
		} else if args[i] == "--prelude" && i+1 < len(args) {
			prelude = args[i+1]
			i++
		} else if args[i] == "--safe-exports" {
			safeExports = true
		} else if args[i] == "--prod" {
			forceProd = true
		} else if file == "" {
			file = args[i]
		}
	}
	if file == "" {
		return fmt.Errorf("usage: ube eject <file.ube> [-o out.rs] [--safe-exports] [--prelude <path>] [--prod] [--engine <name>]")
	}
	prog, _, err := loadAndCheck(file)
	if err != nil {
		return err
	}
	opts := rustgen.Options{
		EnginePrelude: prelude,
		SafeExports:   safeExports,
		ForceProd:     forceProd,
	}
	switch engine {
	case "":
	case "monster":
		opts.EnginePrelude = "monster_prod::prelude::*"
		opts.SafeExports = true
		opts.ForceProd = true
	default:
		return fmt.Errorf("unknown eject engine %q (available: monster)", engine)
	}
	// Rust graduation emits directly from the pre-monomorphization typed AST.
	rs := rustgen.EmitWithOptions(prog, opts)
	if out == "" {
		fmt.Print(rs)
		return nil
	}
	if err := os.WriteFile(out, []byte(rs), 0644); err != nil {
		return err
	}
	fmt.Printf("ejected: %s -> %s\n", file, out)
	return nil
}

func pickCC(explicit string) (string, error) {
	if explicit != "" {
		return exec.LookPath(explicit)
	}
	// Prefer tcc for blazingly fast dev builds, then clang, gcc, cc.
	for _, cand := range []string{"tcc", "zig", "clang", "gcc", "cc"} {
		if p, err := exec.LookPath(cand); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("no C compiler found (install tcc, clang, gcc, or zig)")
}

func cmdBuild(args []string, runAfter bool) error {
	var file, out, ccFlag string
	release := false
	devFlag := false
	sharedLib := false
	emitCOnly := false
	var includeDirs, libDirs, libs, defines, forceIncludes, isystems []string

	nextArg := func(i *int, flag string) (string, error) {
		if *i+1 >= len(args) {
			return "", fmt.Errorf("%s requires an argument", flag)
		}
		*i++
		return args[*i], nil
	}

	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-o":
			v, err := nextArg(&i, "-o")
			if err != nil {
				return err
			}
			out = v
		case a == "--cc":
			v, err := nextArg(&i, "--cc")
			if err != nil {
				return err
			}
			ccFlag = v
		case a == "--release":
			release = true
		case a == "--prod":
			release = true
			devFlag = false
		case a == "--dev":
			devFlag = true
			release = false
		case a == "--lib":
			sharedLib = true
		case a == "--emit-c":
			emitCOnly = true
		case a == "-I":
			v, err := nextArg(&i, "-I")
			if err != nil {
				return err
			}
			includeDirs = append(includeDirs, v)
		case a == "-L":
			v, err := nextArg(&i, "-L")
			if err != nil {
				return err
			}
			libDirs = append(libDirs, v)
		case a == "-l":
			v, err := nextArg(&i, "-l")
			if err != nil {
				return err
			}
			libs = append(libs, v)
		case a == "-D":
			v, err := nextArg(&i, "-D")
			if err != nil {
				return err
			}
			defines = append(defines, v)
		case a == "-include":
			v, err := nextArg(&i, "-include")
			if err != nil {
				return err
			}
			forceIncludes = append(forceIncludes, v)
		case a == "-isystem":
			v, err := nextArg(&i, "-isystem")
			if err != nil {
				return err
			}
			isystems = append(isystems, v)
		case strings.HasPrefix(a, "-D") && len(a) > 2:
			defines = append(defines, a[2:])
		case strings.HasPrefix(a, "-I") && len(a) > 2:
			includeDirs = append(includeDirs, a[2:])
		case strings.HasPrefix(a, "-L") && len(a) > 2:
			libDirs = append(libDirs, a[2:])
		case strings.HasPrefix(a, "-l") && len(a) > 2:
			libs = append(libs, a[2:])
		default:
			if file == "" {
				file = a
			}
		}
	}
	if file == "" {
		return fmt.Errorf("missing input .ube file")
	}

	prog, src, err := loadAndCheck(file)
	if err != nil {
		return err
	}

	mono := monomorphize.Run(prog)
	cOut := nativec.Emit(mono, nativec.Options{
		EmitLineDirectives: !release,
		SharedLib:          sharedLib,
		Release:            release,
		IsDev:              devFlag || !release,
	})

	if emitCOnly {
		dir := filepath.Dir(file)
		if out != "" {
			dir = out
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		var names []string
		for _, ef := range cOut.ExtraFiles {
			if err := os.WriteFile(filepath.Join(dir, ef.Name), []byte(ef.Code), 0644); err != nil {
				return err
			}
			names = append(names, ef.Name)
		}
		if err := os.WriteFile(filepath.Join(dir, cOut.HeaderName), []byte(cOut.HeaderCode), 0644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, cOut.SourceName), []byte(cOut.SourceCode), 0644); err != nil {
			return err
		}
		names = append(names, cOut.HeaderName, cOut.SourceName)
		fmt.Printf("emitted %s in %s\n", strings.Join(names, ", "), dir)
		return nil
	}

	tmpDir, err := os.MkdirTemp("", "ube-native-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	var cPaths []string
	for _, ef := range cOut.ExtraFiles {
		efPath := filepath.Join(tmpDir, ef.Name)
		if err := os.WriteFile(efPath, []byte(ef.Code), 0644); err != nil {
			return err
		}
		if strings.HasSuffix(ef.Name, ".c") {
			cPaths = append(cPaths, efPath)
		}
	}
	hPath := filepath.Join(tmpDir, cOut.HeaderName)
	cPath := filepath.Join(tmpDir, cOut.SourceName)
	if err := os.WriteFile(hPath, []byte(cOut.HeaderCode), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(cPath, []byte(cOut.SourceCode), 0644); err != nil {
		return err
	}
	cPaths = append(cPaths, cPath)

	ccPath, err := pickCC(ccFlag)
	if err != nil {
		return err
	}

	if out == "" {
		base := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		if sharedLib {
			out = "lib" + base + ".so"
		} else if runAfter {
			out = filepath.Join(tmpDir, base)
		} else {
			out = base
		}
	}

	flags := "-std=c11 -O0"
	if release {
		flags = "-std=c11 -O3"
	}
	if sharedLib {
		flags += " -shared -fPIC"
	}
	_ = modcache.PackageCacheKey(version, flags, src)

	var ccArgs []string
	if filepath.Base(ccPath) == "zig" {
		ccArgs = append(ccArgs, "cc")
	}
	ccArgs = append(ccArgs, "-std=c11")
	ccArgs = append(ccArgs, cPaths...)
	ccArgs = append(ccArgs, "-o", out)
	for _, d := range includeDirs {
		ccArgs = append(ccArgs, "-I", d)
	}
	for _, d := range isystems {
		ccArgs = append(ccArgs, "-isystem", d)
	}
	for _, f := range forceIncludes {
		ccArgs = append(ccArgs, "-include", f)
	}
	if release {
		ccArgs = append(ccArgs, "-O3", "-DNDEBUG")
	} else {
		ccArgs = append(ccArgs, "-O0", "-g")
	}
	for _, d := range defines {
		ccArgs = append(ccArgs, "-D"+d)
	}
	if sharedLib {
		ccArgs = append(ccArgs, "-shared", "-fPIC")
	}
	for _, d := range libDirs {
		ccArgs = append(ccArgs, "-L", d)
	}
	for _, l := range libs {
		ccArgs = append(ccArgs, "-l"+l)
	}

	cmd := exec.Command(ccPath, ccArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("C compiler failed: %w", err)
	}

	if runAfter {
		rcmd := exec.Command(out)
		rcmd.Stdout = os.Stdout
		rcmd.Stderr = os.Stderr
		rcmd.Stdin = os.Stdin
		return rcmd.Run()
	}

	fmt.Printf("built: %s\n", out)
	return nil
}
