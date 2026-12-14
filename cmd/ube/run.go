package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/JohnEsleyer/ube/pkg/compiler"
	"github.com/JohnEsleyer/ube/pkg/targets"
)

func run(args []string) error {
	target := "."
	var programArgs []string
	memTrace := false
	explainArenas := false
	ai := false
	runTarget := "wasi2"

	runOptLevel := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--mem-trace" || arg == "-mem-trace" {
			memTrace = true
		} else if arg == "--explain-arenas" || arg == "--emit-arena-plan" {
			explainArenas = true
		} else if arg == "--wasi2" || arg == "--target=wasi2" || arg == "--target=wasi0.2" || arg == "--target=component" {
			runTarget = "wasi2"
		} else if arg == "--wasi1" || arg == "--target=wasi1" || arg == "--target=wasi" {
			runTarget = "wasi1"
		} else if arg == "--target" || arg == "-t" {
			if i+1 < len(args) {
				t := args[i+1]
				if t == "wasi2" || t == "wasi0.2" || t == "component" {
					runTarget = "wasi2"
				} else {
					runTarget = "wasi1"
				}
				i++
			}
		} else if arg == "--ai" {
			ai = true
		} else if arg == "--release" {
			runOptLevel = "-O3"
		} else if arg == "-O" || arg == "-O0" || arg == "-O1" || arg == "-O2" || arg == "-O3" || arg == "-Os" || arg == "-Oz" {
			if arg == "-O" {
				runOptLevel = "-O3"
			} else {
				runOptLevel = arg
			}
		} else if target == "." && !strings.HasPrefix(arg, "-") {
			target = arg
		} else {
			programArgs = append(programArgs, arg)
		}
	}

	fileName := targetLabel(target)
	stopAnim := startSpinner("compiling " + fileName + "...")
	start := time.Now()

	if memTrace {
		runTarget = "wasi1"
	}
	backend := activateBackend(runTarget)

	ast, _, err := loadAndCheck(target)
	if err != nil {
		stopAnim()
		if ai {
			return fmt.Errorf("%s", formatDiagnosticAI(err))
		}
		return err
	}
	if err := requireExecutablePackage(ast); err != nil {
		stopAnim()
		return err
	}

	base := filepath.Join(os.TempDir(), fmt.Sprintf("ube-run-%d", time.Now().UnixNano()))
	wasmPath := base + ".wasm"
	defer os.Remove(wasmPath)

	var tracker *MemoryTracker
	if memTrace {
		tracker = newMemoryTracker()
	}

	wasmBytes, err := backend.Compile(ast, targets.TargetConfig{MemTrace: memTrace})
	if err != nil {
		stopAnim()
		enriched := enrichWITError(ast, err)
		if ai {
			return fmt.Errorf("%s", formatDiagnosticAI(enriched))
		}
		if strings.HasPrefix(enriched.Error(), "[") || strings.HasPrefix(enriched.Error(), "error[UBE-") {
			return enriched
		}
		return fmt.Errorf("failed to compile to WebAssembly: %w", enriched)
	}

	if writeErr := os.WriteFile(wasmPath, wasmBytes, 0755); writeErr != nil {
		stopAnim()
		return fmt.Errorf("failed to write wasm module to temp file: %w", writeErr)
	}

	if runOptLevel != "" {
		_, _ = optimizeWasmFile(wasmPath, runOptLevel)
	}

	elapsed := time.Since(start).Round(time.Millisecond)
	stopAnim()

	if explainArenas && ast != nil {
		if len(ast.ArenaNotes) == 0 {
			fmt.Fprintln(os.Stderr, "  (no implicit arenas inserted)")
		} else {
			for _, note := range ast.ArenaNotes {
				fmt.Fprintf(os.Stderr, "  arena: %s\n", note)
			}
		}
	}

	fmt.Printf("%s %s %s\n", paint("◆", colorPurpleBold), paint("Compiled", colorPurple), paint(fmt.Sprintf("%s (%s)", fileName, elapsed), colorDim))

	if memTrace {
		for _, sc := range compiler.LastTraceScopes {
			tracker.Scopes[sc.ID] = ScopeMeta{
				ID:       sc.ID,
				Name:     sc.Name,
				File:     sc.File,
				Line:     sc.Line,
				Kind:     ScopeKind(sc.Kind),
				ParentID: sc.ParentID,
			}
		}
		runErr := runWasmtimeInProcessWithTracker(wasmPath, programArgs, tracker)
		if tracker != nil {
			tracker.PrintReport(ai)
		}
		return runErr
	}

	// Execute via wasmtime runtime with native component-model support
	cmd, cmdErr := wasmRuntimeCommand(wasmPath, programArgs)
	if cmdErr != nil {
		if runTarget == "wasi1" {
			runErr := runWasmtimeInProcessWithTracker(wasmPath, programArgs, tracker)
			if tracker != nil {
				tracker.PrintReport(ai)
			}
			return runErr
		}
		return fmt.Errorf("wasmtime runtime required for WASI 0.2: %w\nInstall it via: curl https://wasmtime.dev/install.sh -sSf | bash", cmdErr)
	}

	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if execErr := cmd.Run(); execErr != nil {
		if e, ok := execErr.(*exec.ExitError); ok {
			return exitCodeError{e.ExitCode()}
		}
		return execErr
	}
	return nil
}
