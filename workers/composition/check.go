package composition

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"

	"creatorscut/pkg/media"
)

// checkFinding is one lint/runtime/layout finding.
type checkFinding struct {
	Code     string  `json:"code"`
	Severity string  `json:"severity"`
	Message  string  `json:"message"`
	File     string  `json:"sourceFile"`
	Time     float64 `json:"time"`
}

// checkSection is one verifier inside `hyperframes check` output.
type checkSection struct {
	OK           bool           `json:"ok"`
	ErrorCount   int            `json:"errorCount"`
	WarningCount int            `json:"warningCount"`
	Findings     []checkFinding `json:"findings"`
}

// checkReport is the subset of `hyperframes check --json` we gate on.
type checkReport struct {
	OK       bool         `json:"ok"`
	Lint     checkSection `json:"lint"`
	Runtime  checkSection `json:"runtime"`
	Layout   checkSection `json:"layout"`
	Motion   checkSection `json:"motion"`
	Contrast checkSection `json:"contrast"`
	Craft    checkSection `json:"craft"`
	Audio    checkSection `json:"audio"`
}

// checkErrors counts error-severity findings across all sections.
func (r *checkReport) errors() int {
	return r.Lint.ErrorCount + r.Runtime.ErrorCount + r.Layout.ErrorCount +
		r.Motion.ErrorCount + r.Contrast.ErrorCount + r.Craft.ErrorCount + r.Audio.ErrorCount
}

// checkWarnings counts warning-severity findings across all sections.
func (r *checkReport) warnings() int {
	return r.Lint.WarningCount + r.Runtime.WarningCount + r.Layout.WarningCount +
		r.Motion.WarningCount + r.Contrast.WarningCount + r.Craft.WarningCount + r.Audio.WarningCount
}

// RunCheck gates a built project through `hyperframes check` — lint,
// runtime, layout, motion and WCAG contrast in one browser session.
// Errors fail the render; warnings are returned for logging. Disable with
// CC_HF_CHECK=0.
func RunCheck(ctx context.Context, projectDir string, opts RenderOpts) (*checkReport, error) {
	if os.Getenv("CC_HF_CHECK") == "0" {
		return nil, nil
	}
	bin := os.Getenv("HYPERFRAMES_BIN")
	if bin == "" {
		bin = "npx"
	}
	args := []string{"--yes", "hyperframes@" + media.HFVersion, "check", "--json"}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = projectDir
	cmd.Env = hfEnv(opts)
	var buf bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stderr, &buf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("hyperframes check: %w", err)
	}
	report, err := parseCheckJSON(buf.Bytes())
	if err != nil {
		return nil, err
	}
	return report, nil
}

// parseCheckJSON extracts the JSON report from check's mixed log+JSON
// stdout: logs precede and follow the pretty-printed object.
func parseCheckJSON(out []byte) (*checkReport, error) {
	start := bytes.Index(out, []byte("\n{\n  \"ok\""))
	if start < 0 {
		start = bytes.Index(out, []byte("{\n  \"ok\""))
		if start < 0 {
			return nil, fmt.Errorf("hyperframes check: no JSON report in output")
		}
	} else {
		start++
	}
	// Brace-match from start to find the object's end.
	depth := 0
	inStr := false
	esc := false
	end := -1
	for i := start; i < len(out); i++ {
		c := out[i]
		if inStr {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = i + 1
			}
		}
		if end > 0 {
			break
		}
	}
	if end < 0 {
		return nil, fmt.Errorf("hyperframes check: unterminated JSON report")
	}
	var r checkReport
	if err := json.Unmarshal(out[start:end], &r); err != nil {
		return nil, fmt.Errorf("hyperframes check: parse report: %w", err)
	}
	return &r, nil
}

// gateCheck runs the check and enforces the error policy, logging warnings.
func gateCheck(ctx context.Context, projectDir string, opts RenderOpts) error {
	report, err := RunCheck(ctx, projectDir, opts)
	if err != nil || report == nil {
		return err
	}
	for _, f := range report.topFindings(10) {
		fmt.Fprintf(os.Stderr, "[composition] check %s %s: %s (%s @%.1fs)\n", f.Severity, f.Code, f.Message, f.File, f.Time)
	}
	if w := report.warnings(); w > 0 {
		fmt.Fprintf(os.Stderr, "[composition] hyperframes check: %d warnings total — full report in .hyperframes/artifacts/checks/\n", w)
	}
	if e := report.errors(); e > 0 {
		return fmt.Errorf("hyperframes check: %d error-severity findings — see .hyperframes/artifacts/checks/ report", e)
	}
	return nil
}

// topFindings returns up to n warning/error findings across all sections,
// so job logs show what the gate actually saw instead of bare counts.
func (r *checkReport) topFindings(n int) []checkFinding {
	var out []checkFinding
	for _, s := range []*checkSection{&r.Lint, &r.Runtime, &r.Layout, &r.Motion, &r.Contrast, &r.Craft, &r.Audio} {
		for _, f := range s.Findings {
			if f.Severity == "warning" || f.Severity == "error" {
				out = append(out, f)
				if len(out) >= n {
					return out
				}
			}
		}
	}
	return out
}
