package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/modcache"
	"github.com/ube-lang/ube-native/pkg/monomorphize"
	"github.com/ube-lang/ube-native/pkg/parser"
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
  ube build <file.ube> [-o out] [--release] [--lib] [--cc <compiler>] [--emit-c]
  ube run   <file.ube> [--release] [--cc <compiler>]
  ube eject <file.ube> [-o out.rs]
  ube explain <code>
  ube version`)
}

func loadAndCheck(path string) (*ast.Program, []byte, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	prog, err := parser.Parse(path, string(src))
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
	var file, out string
	for i := 0; i < len(args); i++ {
		if args[i] == "-o" && i+1 < len(args) {
			out = args[i+1]
			i++
		} else if file == "" {
			file = args[i]
		}
	}
	if file == "" {
		return fmt.Errorf("usage: ube eject <file.ube> [-o out.rs]")
	}
	prog, _, err := loadAndCheck(file)
	if err != nil {
		return err
	}
	// Rust graduation emits directly from the pre-monomorphization typed AST.
	rs := rustgen.Emit(prog)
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
	sharedLib := false
	emitCOnly := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "-o":
			if i+1 >= len(args) {
				return fmt.Errorf("-o requires a path")
			}
			out = args[i+1]
			i++
		case "--cc":
			if i+1 >= len(args) {
				return fmt.Errorf("--cc requires a compiler name")
			}
			ccFlag = args[i+1]
			i++
		case "--release":
			release = true
		case "--lib":
			sharedLib = true
		case "--emit-c":
			emitCOnly = true
		default:
			if file == "" {
				file = args[i]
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
	})

	if emitCOnly {
		dir := filepath.Dir(file)
		if out != "" {
			dir = out
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, cOut.HeaderName), []byte(cOut.HeaderCode), 0644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, cOut.SourceName), []byte(cOut.SourceCode), 0644); err != nil {
			return err
		}
		fmt.Printf("emitted %s and %s in %s\n", cOut.HeaderName, cOut.SourceName, dir)
		return nil
	}

	tmpDir, err := os.MkdirTemp("", "ube-native-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	hPath := filepath.Join(tmpDir, cOut.HeaderName)
	cPath := filepath.Join(tmpDir, cOut.SourceName)
	if err := os.WriteFile(hPath, []byte(cOut.HeaderCode), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(cPath, []byte(cOut.SourceCode), 0644); err != nil {
		return err
	}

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
	ccArgs = append(ccArgs, "-std=c11", cPath, "-o", out)
	if release {
		ccArgs = append(ccArgs, "-O3")
	} else {
		ccArgs = append(ccArgs, "-O0", "-g")
	}
	if sharedLib {
		ccArgs = append(ccArgs, "-shared", "-fPIC")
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
