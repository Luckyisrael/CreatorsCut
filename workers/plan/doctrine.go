package plan

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// defaultDoctrine is the skill-pack bundle injected into planner prompts:
// talking-head rules plus the distilled director doctrine (seam law,
// performance routes, caption model). The full vendor skills stay pinned
// in skills/vendor/ as reference; this lean bundle is what fits a free-tier
// planner's token budget alongside the facts.
const defaultDoctrine = "skills/ours/talking-head-reel/SKILL.md," +
	"skills/ours/director/SKILL.md"

// DoctrineFromEnv loads skill-pack doctrine for planner prompts.
// SKILL_DOCTRINE overrides the default bundle (comma-separated paths).
// Missing files are skipped; all-missing → empty doctrine.
func DoctrineFromEnv() string {
	paths := os.Getenv("SKILL_DOCTRINE")
	if paths == "" {
		paths = defaultDoctrine
	}
	var parts []string
	for _, p := range strings.Split(paths, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if b, err := os.ReadFile(resolvePath(p)); err == nil {
			parts = append(parts, string(b))
		}
	}
	return strings.Join(parts, "\n\n---\n\n")
}

// resolvePath maps a repo-relative skill path to a real file regardless of
// the process cwd (go test runs in the package dir; servers may start
// anywhere). Absolute paths and existing relative paths pass through.
func resolvePath(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if root := repoRoot(); root != "" {
		if cand := filepath.Join(root, p); fileExists(cand) {
			return cand
		}
	}
	return p
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// repoRoot walks up from this source file to the directory holding go.mod.
func repoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return ""
	}
	dir := filepath.Dir(file)
	for {
		if fileExists(filepath.Join(dir, "go.mod")) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// DoctrineForPass loads the runtime doctrine bundle for one planner
// pass: "brief" (pass 1: intent + beat outline) or "scenes" (pass 2:
// talking-head rules + scene-writing doctrine). Unknown passes fall
// back to the default bundle.
func DoctrineForPass(pass string) string {
	var paths string
	switch pass {
	case "brief":
		paths = "skills/ours/director-brief/SKILL.md"
	case "scenes":
		paths = "skills/ours/talking-head-reel/SKILL.md,skills/ours/director-scenes/SKILL.md"
	default:
		return DoctrineFromEnv()
	}
	var parts []string
	for _, p := range strings.Split(paths, ",") {
		p = strings.TrimSpace(p)
		if b, err := os.ReadFile(resolvePath(p)); err == nil {
			parts = append(parts, string(b))
		}
	}
	return strings.Join(parts, "\n\n---\n\n")
}
