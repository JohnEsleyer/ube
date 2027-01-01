package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ube-lang/ube-native/pkg/ast"
	"github.com/ube-lang/ube-native/pkg/audit"
	"github.com/ube-lang/ube-native/pkg/loader"
	"github.com/ube-lang/ube-native/pkg/mapir"
	"github.com/ube-lang/ube-native/pkg/targets/nativec"
	"github.com/ube-lang/ube-native/pkg/targets/rustgen"
	"github.com/ube-lang/ube-native/pkg/targets/witgen"
	"github.com/ube-lang/ube-native/pkg/typecheck"
	"github.com/ube-lang/ube-native/pkg/ui"
)

const version = "0.0.1-alpha"

// ANSI color helpers (purple for compilation/headers, white for info, red for errors).
func colorEnabled() bool {
	return os.Getenv("NO_COLOR") == ""
}

func cPurple(s string) string {
	if !colorEnabled() {
		return s
	}
	return "\033[35m" + s + "\033[0m"
}

func cWhite(s string) string {
	if !colorEnabled() {
		return s
	}
	return "\033[97m" + s + "\033[0m"
}

func cRed(s string) string {
	if !colorEnabled() {
		return s
	}
	return "\033[31m" + s + "\033[0m"
}

func cDim(s string) string {
	if !colorEnabled() {
		return s
	}
	return "\033[2m" + s + "\033[0m"
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "version", "-v", "--version":
		fmt.Printf("ube %s\n", version)
	case "check":
		cmdCheck(args)
	case "map":
		cmdMap(args)
	case "audit":
		cmdAudit(args)
	case "story":
		cmdStory(args)
	case "search":
		cmdSearch(args)
	case "slice":
		cmdSlice(args)
	case "verify":
		cmdBuildOrRun(args, true, true)
	case "build":
		cmdBuildOrRun(args, false, false)
	case "run":
		cmdBuildOrRun(args, true, false)
	case "eject":
		cmdEject(args)
	case "emit-wit":
		cmdEmitWIT(args)
	case "ui":
		cmdUI(args)
	case "explain":
		if len(args) == 0 {
			fmt.Fprintln(os.Stderr, "usage: ube explain <CODE>")
			os.Exit(2)
		}
		if msg, ok := typecheck.ExplainError[strings.ToUpper(args[0])]; ok {
			fmt.Printf("%s: %s\n", strings.ToUpper(args[0]), msg)
		} else {
			fmt.Fprintf(os.Stderr, "unknown diagnostic code %q\n", args[0])
			os.Exit(1)
		}
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Printf(`%s %s
%s

%s
  %s <dir|file>              Parse & verify contracts, effects, and typed step DAGs
  %s <dir|file> [--json]       Print world graph and contract walls
  %s <dir|file> [unit]       Print comments-only narrative storyboard
  %s <dir|file> <query>     Search summaries, intents, steps, and #tags
  %s <dir|file> <unit>       Emit minimal contract-bounded context for AI
  %s <dir|file> [--trace]   Compile & run embedded verify tests with contract traps
  %s <dir|file> [-o out]     Compile project to native binary via C11
  %s <dir|file> [--trace]      Compile & execute project world entry
  %s <dir|file> [-o out]  Emit WASI Preview 2 .wit specification
  %s <dir|file> [-o out]     Eject project to safe Rust traits/mods
  %s <dir|file> [--addr :7777] [--headless] [--cors origin]  Launch Ube Lens explorer or headless API
  %s <E0xxx>               Explain a diagnostic code
`,
		cPurple("ube"), cWhite(version),
		cDim("Never let a codebase become a black box — keep code readable in the age of AI."),
		cWhite("Usage:"),
		cPurple("ube check"),
		cPurple("ube map"),
		cPurple("ube story"),
		cPurple("ube search"),
		cPurple("ube slice"),
		cPurple("ube verify"),
		cPurple("ube build"),
		cPurple("ube run"),
		cPurple("ube emit-wit"),
		cPurple("ube eject"),
		cPurple("ube ui"),
		cPurple("ube explain"),
	)
}

func loadAndCheck(path string) (*ast.Project, *typecheck.CheckedProject) {
	proj, err := loader.Load(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s %v\n", cRed("error:"), err)
		os.Exit(1)
	}
	cp, diags := typecheck.Check(proj)
	if len(diags) > 0 {
		for _, d := range diags {
			fmt.Fprintln(os.Stderr, cRed(d.Error()))
		}
		os.Exit(1)
	}
	return proj, cp
}

func cmdCheck(args []string) {
	target := "."
	if len(args) > 0 {
		target = args[0]
	}
	proj, cp := loadAndCheck(target)
	info := fmt.Sprintf("%d contract(s), %d unit(s)", len(cp.Contracts), len(proj.Units))
	if len(proj.Dependencies) > 0 {
		info += fmt.Sprintf(", %d dep(s)", len(proj.Dependencies))
	}
	if len(cp.ForeignContracts) > 0 {
		info += fmt.Sprintf(", %d foreign", len(cp.ForeignContracts))
	}
	if proj.World != nil {
		info += fmt.Sprintf(", world %s", proj.World.Name)
	}
	fmt.Printf("%s %s\n", cPurple("checked"), cWhite(info))
}

func cmdMap(args []string) {
	fs := flag.NewFlagSet("map", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "output *.ubemap.json")
	_ = fs.Parse(args)
	target := "."
	if fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	_, cp := loadAndCheck(target)
	m := mapir.Build(cp)
	if *asJSON {
		b, _ := mapir.ToJSON(m)
		fmt.Println(string(b))
		return
	}
	fmt.Print(mapir.RenderMapASCII(m))
}

func cmdAudit(args []string) {
	fs := flag.NewFlagSet("audit", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "output audit report as JSON")
	strict := fs.Bool("strict", false, "exit non-zero if warnings are found")
	base := fs.String("base", "", "git ref to check narrative staleness against (e.g. HEAD~1, main)")
	_ = fs.Parse(args)
	target := "."
	if fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	_, cp := loadAndCheck(target)
	m := mapir.Build(cp)
	report := audit.Run(m)
	if *base != "" {
		if err := audit.CheckStaleness(report, target, *base); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	}
	if *asJSON {
		b, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(b))
	} else {
		fmt.Print(audit.RenderASCII(report))
	}
	if *strict && report.HasWarnings() {
		os.Exit(1)
	}
}

func cmdStory(args []string) {
	fs := flag.NewFlagSet("story", flag.ExitOnError)
	withContracts := fs.Bool("with-contracts", true, "include contract require/ensure walls")
	_ = fs.Parse(args)
	target := "."
	unitFilter := ""
	if fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	if fs.NArg() > 1 {
		unitFilter = fs.Arg(1)
	}
	_, cp := loadAndCheck(target)
	m := mapir.Build(cp)
	fmt.Print(mapir.RenderStoryASCII(m, unitFilter, "", *withContracts))
}

func cmdSearch(args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: ube search <dir|file> <query>")
		os.Exit(2)
	}
	_, cp := loadAndCheck(args[0])
	m := mapir.Build(cp)
	hits := mapir.Search(m, args[1])
	for _, h := range hits {
		fmt.Printf("[%s] %s :: %s — %s (%s:%d)\n", h.Kind, h.Owner, h.Name, h.Summary, h.File, h.Line)
	}
	if len(hits) == 0 {
		fmt.Println("no matches")
	}
}

func cmdSlice(args []string) {
	fs := flag.NewFlagSet("slice", flag.ExitOnError)
	step := fs.String("step", "", "focus step id")
	depth := fs.Int("depth", 1, "context depth (1 = contract walls only, 2+ = include dependency units)")
	_ = fs.Parse(args)
	if fs.NArg() < 2 {
		fmt.Fprintln(os.Stderr, "usage: ube slice <dir|file> <unit> [--step id] [--depth N]")
		os.Exit(2)
	}
	proj, cp := loadAndCheck(fs.Arg(0))
	m := mapir.Build(cp)
	out, err := mapir.SliceForAIWithDepth(proj, m, fs.Arg(1), *step, *depth)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	fmt.Print(out)
}

func cmdEmitWIT(args []string) {
	fs := flag.NewFlagSet("emit-wit", flag.ExitOnError)
	outPath := fs.String("o", "", "output .wit file path")
	_ = fs.Parse(args)
	target := "."
	if fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	_, cp := loadAndCheck(target)
	wit := witgen.Emit(cp)
	if *outPath != "" {
		if err := os.WriteFile(*outPath, []byte(wit), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("wrote %s\n", *outPath)
		return
	}
	fmt.Print(wit)
}

func cmdEject(args []string) {
	fs := flag.NewFlagSet("eject", flag.ExitOnError)
	outPath := fs.String("o", "", "output .rs file path")
	_ = fs.Parse(args)
	target := "."
	if fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	_, cp := loadAndCheck(target)
	rs := rustgen.Emit(cp)
	if *outPath != "" {
		if err := os.WriteFile(*outPath, []byte(rs), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("wrote %s\n", *outPath)
		return
	}
	fmt.Print(rs)
}

func cmdUI(args []string) {
	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	addr := fs.String("addr", "127.0.0.1:7777", "listen address")
	headless := fs.Bool("headless", false, "run API-only headless server without the built-in web UI")
	cors := fs.String("cors", "", "Access-Control-Allow-Origin header (defaults to '*' in --headless mode; 'none' disables)")
	reordered := reorderFlags(args, map[string]bool{"addr": true, "cors": true})
	_ = fs.Parse(reordered)
	target := "."
	if fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	proj, cp := loadAndCheck(target)
	m := mapir.Build(cp)
	if err := ui.ServeWithOptions(proj, m, ui.Options{
		Addr:     *addr,
		Headless: *headless,
		CORS:     *cors,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func reorderFlags(args []string, valueFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

func cmdBuildOrRun(args []string, execute bool, verify bool) {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	outPath := fs.String("o", "", "output binary path")
	release := fs.Bool("release", false, "disable runtime require/ensure checks")
	trace := fs.Bool("trace", false, "emit JSONL step execution trace")
	_ = fs.Parse(args)
	target := "."
	if fs.NArg() > 0 {
		target = fs.Arg(0)
	}
	proj, cp := loadAndCheck(target)
	m := mapir.Build(cp)

	cOut := nativec.Emit(cp, nativec.Options{
		Release: *release,
		Trace:   *trace,
		Verify:  verify,
	})

	tmpDir, err := os.MkdirTemp("", "ube-build-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	cFile := filepath.Join(tmpDir, cOut.SourceName)
	if err := os.WriteFile(cFile, []byte(cOut.SourceCode), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if len(cOut.ForeignCDeps) > 0 && cOut.TypesHeader != "" {
		typesFile := filepath.Join(tmpDir, "ube_types.h")
		if err := os.WriteFile(typesFile, []byte(cOut.TypesHeader), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	}
	bin := *outPath
	if bin == "" {
		if execute {
			bin = filepath.Join(tmpDir, "ube_bin")
		} else {
			bin = "ube_out"
		}
	}

	cc := findCC()
	fmt.Printf("%s %s %s\n", cPurple("compiling"), cWhite(target), cDim("("+cc+")"))
	ccArgs := []string{"-std=c11", "-I" + tmpDir, "-o", bin, cFile}
	var ldFlags []string
	for _, fd := range cOut.ForeignCDeps {
		ccArgs = append(ccArgs, fd.Shim.CFlags...)
		for _, src := range fd.Shim.Sources {
			p := src
			if !filepath.IsAbs(p) {
				p = filepath.Join(fd.RootDir, p)
			}
			ccArgs = append(ccArgs, p)
		}
		ldFlags = append(ldFlags, fd.Shim.LDFlags...)
	}
	ccArgs = append(ccArgs, ldFlags...)
	if *release {
		ccArgs = append([]string{"-O2"}, ccArgs...)
	}
	cmd := exec.Command(cc, ccArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "%s C compile failed (%s): %v\n", cRed("error:"), cc, err)
		os.Exit(1)
	}

	// Write *.ubemap.json alongside project when building (not temp verify/run).
	if !execute {
		if b, err := json.MarshalIndent(m, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(proj.RootDir, "project.ubemap.json"), b, 0o644)
		}
		fmt.Printf("%s %s\n", cPurple("built"), cWhite(bin))
		return
	}

	run := exec.Command(bin)
	run.Stdout = os.Stdout
	run.Stderr = os.Stderr
	if err := run.Run(); err != nil {
		os.Exit(1)
	}
}

func findCC() string {
	for _, cc := range []string{"cc", "gcc", "clang", "tcc"} {
		if p, err := exec.LookPath(cc); err == nil {
			return p
		}
	}
	return "cc"
}
