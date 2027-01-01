package audit

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/ube-lang/ube-native/pkg/mapir"
)

// Severity classifies an audit finding.
type Severity string

const (
	SeverityWarn Severity = "warn"
	SeverityInfo Severity = "info"
)

// Finding represents a single narrative or trust-boundary audit issue.
type Finding struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Target   string   `json:"target"`
	File     string   `json:"file,omitempty"`
	Line     int      `json:"line,omitempty"`
	Message  string   `json:"message"`
}

// Report summarizes all audit findings for a project map.
type Report struct {
	Findings []Finding `json:"findings"`
}

// HasWarnings reports whether any warning-level findings were emitted.
func (r *Report) HasWarnings() bool {
	for _, f := range r.Findings {
		if f.Severity == SeverityWarn {
			return true
		}
	}
	return false
}

var genericPhrases = map[string]bool{
	"todo":        true,
	"tbd":         true,
	"fixme":       true,
	"placeholder": true,
	"do thing":    true,
	"do work":     true,
	"do stuff":    true,
	"step":        true,
	"return":      true,
	"done":        true,
	"helper":      true,
	"main":        true,
}

// Run inspects a Glass-Box Map for low-signal/tautological narratives
// and opaque foreign trust boundaries.
func Run(m *mapir.Map) *Report {
	r := &Report{Findings: []Finding{}}
	if m == nil {
		return r
	}

	if m.World != nil {
		checkText(r, "world "+m.World.Name, m.World.Name, m.World.File, 0, m.World.Summary)
	}

	for _, c := range m.Contracts {
		name := qualify(c.Package, c.Name)
		if c.IsForeign {
			r.Findings = append(r.Findings, Finding{
				Code:     "A0101",
				Severity: SeverityInfo,
				Target:   "contract " + name,
				File:     c.File,
				Message:  "foreign contract boundary is opaque; internal behavior cannot be statically verified by Ube",
			})
		}
		checkText(r, "contract "+name, c.Name, c.File, 0, c.Summary)
		for _, fn := range c.Fns {
			checkText(r, fmt.Sprintf("contract %s::%s", name, fn.Name), fn.Name, c.File, 0, fn.Intent)
		}
	}

	for _, u := range m.Units {
		name := qualify(u.Package, u.Name)
		checkText(r, "unit "+name, u.Name, u.File, 0, u.Summary)
		for _, fn := range u.Fns {
			checkText(r, fmt.Sprintf("unit %s::%s", name, fn.Name), fn.Name, u.File, fn.Line, fn.Intent)
			for _, st := range fn.Steps {
				checkText(r, fmt.Sprintf("step %s::%s.%s", name, fn.Name, st.ID), st.ID, u.File, st.Line, st.Summary)
			}
		}
	}

	return r
}

func qualify(pkg, name string) string {
	if pkg == "" {
		return name
	}
	return pkg + "::" + name
}

func checkText(r *Report, target, ident, file string, line int, text string) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return
	}

	lower := strings.ToLower(strings.Trim(trimmed, ".!?:;"))
	if genericPhrases[lower] {
		r.Findings = append(r.Findings, Finding{
			Code:     "A0001",
			Severity: SeverityWarn,
			Target:   target,
			File:     file,
			Line:     line,
			Message:  fmt.Sprintf("placeholder or generic narrative %q", trimmed),
		})
		return
	}

	words := strings.Fields(trimmed)
	if len(words) < 3 {
		r.Findings = append(r.Findings, Finding{
			Code:     "A0002",
			Severity: SeverityWarn,
			Target:   target,
			File:     file,
			Line:     line,
			Message:  fmt.Sprintf("very short narrative (%d word(s)): %q", len(words), trimmed),
		})
		return
	}

	if normalize(trimmed) == normalize(ident) {
		r.Findings = append(r.Findings, Finding{
			Code:     "A0003",
			Severity: SeverityWarn,
			Target:   target,
			File:     file,
			Line:     line,
			Message:  fmt.Sprintf("tautological narrative repeats identifier %q", ident),
		})
	}
}

func normalize(s string) string {
	var b strings.Builder
	for _, ch := range strings.ToLower(s) {
		if unicode.IsLetter(ch) || unicode.IsDigit(ch) {
			b.WriteRune(ch)
		}
	}
	return b.String()
}

// RenderASCII formats an audit report for terminal output.
func RenderASCII(r *Report) string {
	if len(r.Findings) == 0 {
		return "audit: no findings\n"
	}
	var sb strings.Builder
	for _, f := range r.Findings {
		loc := f.File
		if f.Line > 0 {
			loc = fmt.Sprintf("%s:%d", f.File, f.Line)
		}
		if loc != "" {
			fmt.Fprintf(&sb, "[%s %s] %s (%s): %s\n", f.Severity, f.Code, f.Target, loc, f.Message)
		} else {
			fmt.Fprintf(&sb, "[%s %s] %s: %s\n", f.Severity, f.Code, f.Target, f.Message)
		}
	}
	return sb.String()
}
