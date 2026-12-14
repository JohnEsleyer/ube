// File: cmd/ube/check.go
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/JohnEsleyer/ube/pkg/compiler"
	"github.com/JohnEsleyer/ube/pkg/targets"
)

var errLocPattern = regexp.MustCompile(`^\[([^\[\]]+):(\d+):(\d+)\]\s*(.*)$`)

const (
	diagContextLines = 2
	diagTabWidth     = 4
	diagMaxLineRunes = 160
)

// formatDiagnostic rewrites `[file:line:col] message` diagnostics into a
// source frame: two lines of context above and below the offending line, with
// carets under the primary span. Lines that do not carry a source location are
// passed through unchanged. Columns are interpreted as 1-based byte offsets
// (as produced by the lexer) and rendered as code-point columns after tab
// expansion. CRLF input and files without a trailing newline are handled.
func formatDiagnostic(rawErr error) string {
	if rawErr == nil {
		return ""
	}
	var formatted []string
	for _, l := range strings.Split(rawErr.Error(), "\n") {
		l = strings.TrimSuffix(l, "\r")
		m := errLocPattern.FindStringSubmatch(strings.TrimSpace(l))
		if len(m) != 5 {
			formatted = append(formatted, l)
			continue
		}
		frame, ok := renderDiagnosticFrame(m[1], m[2], m[3], m[4])
		if !ok {
			formatted = append(formatted, l)
			continue
		}
		formatted = append(formatted, frame)
	}
	return strings.Join(formatted, "\n")
}

func renderDiagnosticFrame(file, lineStr, colStr, msg string) (string, bool) {
	lineNum, err := strconv.Atoi(lineStr)
	if err != nil {
		return "", false
	}
	byteCol, err := strconv.Atoi(colStr)
	if err != nil || byteCol < 1 {
		byteCol = 1
	}
	content, readErr := os.ReadFile(file)
	if readErr != nil {
		return "", false
	}
	fileLines := strings.Split(string(content), "\n")
	if len(fileLines) > 0 && fileLines[len(fileLines)-1] == "" {
		// Drop the empty element produced by a trailing newline.
		fileLines = fileLines[:len(fileLines)-1]
	}
	if lineNum < 1 || lineNum > len(fileLines) {
		return "", false
	}

	startLine := lineNum - diagContextLines
	if startLine < 1 {
		startLine = 1
	}
	endLine := lineNum + diagContextLines
	if endLine > len(fileLines) {
		endLine = len(fileLines)
	}

	gutter := len(strconv.Itoa(endLine))
	bar := strings.Repeat(" ", gutter) + " |"

	var b strings.Builder
	errColor := "\x1b[38;5;196m"
	fmt.Fprintf(&b, "%s: %s\n", paintStderr("Error", errColor), msg)
	fmt.Fprintf(&b, "  --> %s:%d:%d\n", file, lineNum, byteCol)
	b.WriteString(bar)
	b.WriteByte('\n')

	for n := startLine; n <= endLine; n++ {
		raw := strings.TrimSuffix(fileLines[n-1], "\r")
		if n == lineNum {
			display, caretCol, caretLen := buildCaretLine(raw, byteCol)
			fmt.Fprintf(&b, "%*d | %s\n", gutter, n, display)
			pointer := strings.Repeat(" ", caretCol-1) + strings.Repeat("^", caretLen)
			fmt.Fprintf(&b, "%s | %s\n", strings.Repeat(" ", gutter), paintStderr(pointer, errColor))
			continue
		}
		// Context lines are clipped to keep frames readable.
		display, _, _ := clipLine(expandTabs(raw), 0, 1)
		fmt.Fprintf(&b, "%*d | %s\n", gutter, n, display)
	}

	if hint := diagnosticHint(msg); hint != "" {
		fmt.Fprintf(&b, "%s = help: %s", strings.Repeat(" ", gutter), hint)
	}
	return strings.TrimRight(b.String(), "\n"), true
}

// buildCaretLine expands tabs, clips overly long lines, and reports the
// 1-based display column and length of the primary span.
func buildCaretLine(raw string, byteCol int) (display string, caretCol, caretLen int) {
	expanded := expandTabs(raw)
	col := displayColumn(raw, byteCol)
	length := tokenLenAtRunes(expanded, col)
	display, caretCol, caretLen = clipLine(expanded, col-1, length)
	return display, caretCol + 1, caretLen
}

// expandTabs replaces tabs with spaces using a fixed tab width so that the
// caret aligns with the rendered source regardless of the reader's editor.
func expandTabs(line string) string {
	if !strings.ContainsRune(line, '\t') {
		return line
	}
	var b strings.Builder
	col := 0
	for _, r := range line {
		if r == '\t' {
			n := diagTabWidth - col%diagTabWidth
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

// displayColumn converts a 1-based byte column into a 1-based code-point
// column on the tab-expanded line.
func displayColumn(raw string, byteCol int) int {
	if byteCol < 1 {
		byteCol = 1
	}
	if byteCol > len(raw)+1 {
		byteCol = len(raw) + 1
	}
	prefix := raw[:byteCol-1]
	// If the column lands mid-rune, rewind to the rune boundary.
	for len(prefix) > 0 && !utf8.ValidString(prefix) {
		prefix = prefix[:len(prefix)-1]
	}
	col := 0
	for _, r := range prefix {
		if r == '\t' {
			col += diagTabWidth - col%diagTabWidth
		} else {
			col++
		}
	}
	return col + 1
}

// tokenLenAtRunes returns the length in code points of the token that starts
// at the given 1-based code-point column.
func tokenLenAtRunes(line string, col int) int {
	runes := []rune(line)
	if col < 1 {
		col = 1
	}
	if col > len(runes) {
		return 1
	}
	start := col - 1
	if runes[start] == '"' {
		for i := start + 1; i < len(runes); i++ {
			if runes[i] == '\\' {
				i++
				continue
			}
			if runes[i] == '"' {
				return i - start + 1
			}
		}
		return len(runes) - start
	}
	end := start
	for end < len(runes) {
		switch runes[end] {
		case ' ', '\t', '\n', '\r', ',', ';', ':', ')', ']', '}':
			goto done
		}
		end++
	}
done:
	if end == start {
		return 1
	}
	return end - start
}

// clipLine truncates a very long line around the given 0-based caret offset,
// returning the visible text plus adjusted 0-based caret offset and length.
// An explicit ellipsis marks clipped ends.
func clipLine(line string, caretOffset, caretLen int) (string, int, int) {
	runes := []rune(line)
	if len(runes) <= diagMaxLineRunes {
		if caretLen < 1 {
			caretLen = 1
		}
		if caretOffset+caretLen > len(runes) {
			caretLen = len(runes) - caretOffset
			if caretLen < 1 {
				caretLen = 1
			}
		}
		return line, caretOffset, caretLen
	}
	start := caretOffset - diagMaxLineRunes/2
	if start < 0 {
		start = 0
	}
	end := start + diagMaxLineRunes
	if end > len(runes) {
		end = len(runes)
		start = end - diagMaxLineRunes
		if start < 0 {
			start = 0
		}
	}
	prefix := ""
	if start > 0 {
		prefix = "… "
	}
	suffix := ""
	if end < len(runes) {
		suffix = " …"
	}
	visible := prefix + string(runes[start:end]) + suffix
	adjusted := caretOffset - start + len([]rune(prefix))
	if caretLen < 1 {
		caretLen = 1
	}
	if caretLen > end-caretOffset {
		caretLen = end - caretOffset
	}
	if caretLen < 1 {
		caretLen = 1
	}
	return visible, adjusted, caretLen
}

// diagnosticHint returns a short actionable suggestion for a diagnostic
// message, or "" when no specific hint applies.
func diagnosticHint(msg string) string {
	class, _ := classifyMessage(msg)
	switch class {
	case "move_required":
		return "the value is consumed here; clone it (e.g. with f\"{value}\") or restructure so it is moved only once"
	case "use_after_move":
		return "clone the value before the first move if both uses need it"
	case "move_from_view":
		return "view parameters are borrowed; copy the value instead of moving out of it"
	case "invalid_move":
		return "call the function with a borrowed value; 'move' is not allowed for view parameters"
	case "arena_escape":
		return "call promote() to move the value out of the loop arena, or allocate it outside the loop"
	case "arena_mut_escape":
		return "move the mutation out of the allocating loop or wrap the body in an explicit arena"
	case "escape_error", "second_class_violation":
		return "bind the borrowed data to an owner that outlives this use"
	case "undefined_symbol":
		return "check the spelling, or import/declare the symbol before use"
	case "cycle":
		return "break the import cycle by moving shared declarations into a separate module"
	case "type_mismatch":
		return "check the expected type at this position; add a conversion or adjust the expression"
	}
	return ""
}

func paintStderr(text, color string) string {
	if _, disabled := os.LookupEnv("NO_COLOR"); disabled {
		return text
	}
	info, err := os.Stderr.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return text
	}
	return color + text + colorReset
}

type purityReport struct {
	externs []string
}

type safetyJSON struct {
	File             string   `json:"file"`
	OK               bool     `json:"ok"`
	Policy           string   `json:"policy"`
	HasUnsafe        bool     `json:"has_unsafe"`
	ForeignFunctions []string `json:"foreign_functions"`
	Error            string   `json:"error,omitempty"`
}

func loadAndCheck(file string) (*compiler.Program, purityReport, error) {
	ast, err := compiler.NewModuleLoader().Load(file)
	if err != nil {
		return nil, purityReport{}, err
	}
	checker := compiler.NewTypechecker()
	report := purityReport{}
	for _, decl := range ast.Decls {
		if foreign, ok := decl.(*compiler.ExternFnDecl); ok {
			report.externs = append(report.externs, foreign.Name)
		}
	}
	if err = checker.Check(ast); err != nil {
		return ast, report, err
	}
	return ast, report, nil
}

func check(args []string) error {
	formatJSON, strict, file, ai := false, false, ".", false
	explainArenas := false
	validate := true
	target := "wasi2"
	targetSet := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--format=json" || arg == "--json":
			formatJSON = true
		case arg == "--strict":
			strict = true
		case arg == "--ai":
			ai = true
		case arg == "--explain-arenas" || arg == "--emit-arena-plan":
			explainArenas = true
		case arg == "--validate":
			validate = true
		case arg == "--no-validate":
			validate = false
		case arg == "--wasm" || arg == "--wasi1" || arg == "--target=wasi1" || arg == "--target=wasi":
			target = "wasi1"
		case arg == "--wasi2" || arg == "--target=wasi2" || arg == "--target=wasi0.2" || arg == "--target=component":
			target = "wasi2"
		case strings.HasPrefix(arg, "--target="):
			t := strings.TrimPrefix(arg, "--target=")
			if t == "wasi1" || t == "wasi" {
				target = "wasi1"
			} else if t == "wasi2" || t == "wasi0.2" || t == "component" {
				target = "wasi2"
			} else {
				return fmt.Errorf("unsupported target %q (valid targets: wasi1, wasi2)", t)
			}
		case arg == "--target" || arg == "-t":
			if i+1 >= len(args) {
				return fmt.Errorf("%s requires a target (wasi1 or wasi2)", arg)
			}
			t := args[i+1]
			if t == "wasi1" || t == "wasi" {
				target = "wasi1"
			} else if t == "wasi2" || t == "wasi0.2" || t == "component" {
				target = "wasi2"
			} else {
				return fmt.Errorf("unsupported target %q (valid targets: wasi1, wasi2)", t)
			}
			i++
		case strings.HasPrefix(arg, "-"):
			return fmt.Errorf("unknown check option %s", arg)
		default:
			if targetSet {
				return fmt.Errorf("check accepts one package directory or source file")
			}
			file = arg
			targetSet = true
		}
	}
	start := time.Now()
	backend := activateBackend(target)
	prog, report, err := loadAndCheck(file)
	if err == nil && validate && prog != nil {
		// check/build parity: lower and validate the module produced by the
		// selected backend. A package without `fn main` cannot be fully
		// linked, so only the frontend runs for libraries.
		if requireExecutablePackage(prog) == nil {
			if _, cerr := backend.Compile(prog, targets.TargetConfig{}); cerr != nil {
				err = enrichWITError(prog, cerr)
			}
		}
	}
	if err != nil {
		if ai {
			return fmt.Errorf("%s", formatDiagnosticAI(err))
		}
		if formatJSON {
			printSafetyJSON(reportJSON(file, report, false, policyName(strict), err.Error()))
			return err
		}
		return err
	}
	if explainArenas && prog != nil {
		if len(prog.ArenaNotes) == 0 {
			fmt.Fprintln(os.Stderr, "  (no implicit arenas inserted)")
		} else {
			for _, note := range prog.ArenaNotes {
				fmt.Fprintf(os.Stderr, "  arena: %s\n", note)
			}
		}
	}
	if formatJSON {
		printSafetyJSON(reportJSON(file, report, true, policyName(strict), ""))
		return nil
	}
	fmt.Printf("%s %s (%s)\n", paint("✓ Checked", colorGreen), targetLabel(file), paint(time.Since(start).Round(time.Millisecond).String(), colorDim))
	printPurity(report)
	return nil
}

func printPurity(report purityReport) {
	if len(report.externs) == 0 {
		fmt.Fprintf(os.Stderr, "  %s  Capabilities: Pure Computation (Zero Host/Foreign Imports)\n", paint("✓", colorGreen))
		return
	}
	fmt.Fprintf(os.Stderr, "  %s  Capabilities: Explicit Host Imports (%d declared capability)\n", paint("•", colorPurple), len(report.externs))
	for _, ext := range report.externs {
		fmt.Fprintf(os.Stderr, "     - %s\n", ext)
	}
}

func policyName(strict bool) string {
	if strict {
		return "strict"
	}
	return "informational"
}

func reportJSON(file string, report purityReport, ok bool, policy, message string) safetyJSON {
	return safetyJSON{File: file, OK: ok, Policy: policy, HasUnsafe: false, ForeignFunctions: report.externs, Error: message}
}

func printSafetyJSON(value safetyJSON) {
	if value.ForeignFunctions == nil {
		value.ForeignFunctions = []string{}
	}
	_ = json.NewEncoder(os.Stdout).Encode(value)
}
