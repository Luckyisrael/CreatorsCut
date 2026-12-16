package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// ResolveGrade asks `hyperframes media-use resolve --type grade` for a look
// matching intent and returns the grading payload as compact JSON suitable
// for a `data-color-grading` attribute. When the payload references a .cube
// LUT, the file is copied into projectDir/assets/ and the src rewritten to
// the project-relative path. Empty intent returns "".
func ResolveGrade(ctx context.Context, projectDir, intent string) (string, error) {
	if intent == "" {
		return "", nil
	}
	if projectDir == "" {
		return "", fmt.Errorf("grade: empty project dir")
	}
	if err := os.MkdirAll(filepath.Join(projectDir, "assets"), 0o755); err != nil {
		return "", err
	}
	bin := envOr("HYPERFRAMES_BIN", "npx")
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--yes", "hyperframes@"+HFVersion,
		"media-use", "resolve", "--type", "grade", "--intent", intent,
		"--project", projectDir, "--json")
	cmd.Dir = projectDir
	cmd.Env = CLIEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		tail := string(out)
		if len(tail) > 1200 {
			tail = tail[len(tail)-1200:]
		}
		return "", fmt.Errorf("media-use grade %q: %w\n%s", intent, err, tail)
	}
	grading, lutSrc, err := parseGradeOutput(out)
	if err != nil {
		return "", err
	}
	if lutSrc != "" {
		// The resolver writes the LUT under projectDir (e.g. .media/luts/…);
		// move it somewhere stable and point the payload at it.
		src := lutSrc
		if !filepath.IsAbs(src) {
			src = filepath.Join(projectDir, src)
		}
		dst := filepath.Join(projectDir, "assets", "grade.cube")
		data, err := os.ReadFile(src)
		if err != nil {
			return "", fmt.Errorf("grade lut read %s: %w", src, err)
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return "", fmt.Errorf("grade lut write: %w", err)
		}
		if lut, ok := grading["lut"].(map[string]any); ok {
			lut["src"] = "assets/grade.cube"
		}
	}
	b, err := json.Marshal(grading)
	if err != nil {
		return "", fmt.Errorf("grade payload: %w", err)
	}
	return string(b), nil
}

// parseGradeOutput finds the resolve JSON record and extracts the
// `grading` object plus any lut.src it references. Log lines may surround
// the JSON, so each '{' is brace-matched (string-aware) before parsing.
func parseGradeOutput(out []byte) (map[string]any, string, error) {
	text := string(out)
	var grading map[string]any
	lutSrc := ""
	for i := 0; i < len(text); i++ {
		if text[i] != '{' {
			continue
		}
		end := jsonEnd(text, i)
		if end < 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(text[i:end]), &rec); err != nil {
			continue
		}
		g, ok := rec["grading"].(map[string]any)
		if !ok {
			continue
		}
		grading = g
		lutSrc = ""
		if lut, ok := g["lut"].(map[string]any); ok {
			if s, ok := lut["src"].(string); ok {
				lutSrc = s
			}
		}
	}
	if grading == nil {
		return nil, "", fmt.Errorf("media-use grade: no grading payload in output")
	}
	return grading, lutSrc, nil
}

// jsonEnd returns the index just past the JSON object starting at start
// (which must be '{'), or -1 if unterminated.
func jsonEnd(s string, start int) int {
	depth := 0
	inStr := false
	esc := false
	for i := start; i < len(s); i++ {
		c := s[i]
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
				return i + 1
			}
		}
	}
	return -1
}
