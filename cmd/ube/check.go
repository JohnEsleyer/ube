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

	"github.com/JohnEsleyer/ube/pkg/compiler"
)

var errLocPattern = regexp.MustCompile(`^\[([^\[\]]+):(\d+):(\d+)\]\s*(.*)$`)

// formatDiagnostic rewrites `[file:line:col] message` diagnostics into a
// source snippet with a caret pointing at the offending column. Any line that
// does not carry a source location is passed through unchanged.
func formatDiagnostic(rawErr error) string {
	if rawErr == nil {
		return ""
	}
	var formatted []string
	for _, l := range strings.Split(rawErr.Error(), "\n") {
		m := errLocPattern.FindStringSubmatch(strings.TrimSpace(l))
		if len(m) != 5 {
			formatted = append(formatted, l)
			continue
		}
		file, lineStr, colStr, msg := m[1], m[2], m[3], m[4]
		lineNum, _ := strconv.Atoi(lineStr)
		colNum, _ := strconv.Atoi(colStr)
		content, readErr := os.ReadFile(file)
		if readErr != nil {
			formatted = append(formatted, l)
			continue
		}
		fileLines := strings.Split(string(content), "\n")
		if lineNum < 1 || lineNum > len(fileLines) {
			formatted = append(formatted, l)
			continue
		}
		sourceLine := fileLines[lineNum-1]
		caretLen := tokenLenAt(sourceLine, colNum)
		pointer := strings.Repeat(" ", maxInt(colNum-1, 0)) + strings.Repeat("^", caretLen)
		formatted = append(formatted, fmt.Sprintf(
			"%s: %s\n  --> %s:%d:%d\n   |\n%4d | %s\n   | %s",
			paintStderr("Error", "\x1b[38;5;196m"),
			msg,
			file, lineNum, colNum,
			lineNum, sourceLine,
			paintStderr(pointer, "\x1b[38;5;196m"),
		))
	}
	return strings.Join(formatted, "\n")
}

func tokenLenAt(line string, col int) int {
	if col < 1 {
		col = 1
	}
	if col > len(line) {
		return 1
	}
	start := col - 1
	if line[start] == '"' {
		for i := start + 1; i < len(line); i++ {
			if line[i] == '\\' {
				i++
				continue
			}
			if line[i] == '"' {
				return i - start + 1
			}
		}
		return len(line) - start
	}
	end := start
	for end < len(line) {
		switch line[end] {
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

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func paintStderr(text, color string) string {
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
	formatJSON, strict, file := false, false, "."
	targetSet := false
	for _, arg := range args {
		switch arg {
		case "--format=json":
			formatJSON = true
		case "--strict":
			strict = true
		case "--ai":
			// AI-friendly diagnostic output flag
		default:
			if strings.HasPrefix(arg, "-") {
				return fmt.Errorf("unknown check option %s", arg)
			}
			if targetSet {
				return fmt.Errorf("check accepts one package directory or source file")
			}
			file = arg
			targetSet = true
		}
	}
	start := time.Now()
	_, report, err := loadAndCheck(file)
	if err != nil {
		if formatJSON {
			printSafetyJSON(reportJSON(file, report, false, policyName(strict), err.Error()))
			return err
		}
		return err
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
