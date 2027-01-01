package audit

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// CheckStaleness runs `git diff --unified=0 <baseRef> -- '*.ube'` and appends
// A0201 warnings to r for any .ube file whose code lines changed without any
// narrative (`summary` or `intent`) line changing in the same diff.
func CheckStaleness(r *Report, repoDir, baseRef string) error {
	if baseRef == "" {
		return nil
	}
	cmd := exec.Command("git", "diff", "--unified=0", baseRef, "--", "*.ube")
	if repoDir != "" {
		cmd.Dir = repoDir
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git diff %s: %w (%s)", baseRef, err, strings.TrimSpace(stderr.String()))
	}
	for _, f := range AnalyzeDiff(stdout.String()) {
		r.Findings = append(r.Findings, f)
	}
	return nil
}

// AnalyzeDiff parses a unified=0 git diff string and returns A0201 warnings
// for files with code changes but no summary/intent updates.
func AnalyzeDiff(diff string) []Finding {
	type fileStats struct {
		codeChanged      bool
		narrativeChanged bool
	}
	stats := make(map[string]*fileStats)
	var order []string
	curFile := ""

	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++ b/") {
			curFile = strings.TrimPrefix(line, "+++ b/")
			if _, ok := stats[curFile]; !ok {
				stats[curFile] = &fileStats{}
				order = append(order, curFile)
			}
			continue
		}
		if curFile == "" {
			continue
		}
		if (strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++")) ||
			(strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---")) {
			body := strings.TrimSpace(line[1:])
			if body == "" || strings.HasPrefix(body, "//") {
				continue
			}
			st := stats[curFile]
			if strings.HasPrefix(body, "summary ") || strings.HasPrefix(body, "intent ") {
				st.narrativeChanged = true
			} else {
				st.codeChanged = true
			}
		}
	}

	var findings []Finding
	for _, file := range order {
		st := stats[file]
		if st.codeChanged && !st.narrativeChanged {
			findings = append(findings, Finding{
				Code:     "A0201",
				Severity: SeverityWarn,
				Target:   file,
				File:     file,
				Message:  "code changed without updating summary or intent narrative",
			})
		}
	}
	return findings
}
