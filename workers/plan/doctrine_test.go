package plan

import (
	"strings"
	"testing"
)

// The default bundle must carry both the talking-head rules and the
// director doctrine into every planner prompt.
func TestDoctrineDefaultBundle(t *testing.T) {
	t.Setenv("SKILL_DOCTRINE", "")
	got := DoctrineFromEnv()
	for _, want := range []string{"Talking-Head Reel", "Director Doctrine"} {
		if !strings.Contains(got, want) {
			t.Fatalf("default doctrine missing %q (len=%d)", want, len(got))
		}
	}
}

// Relative skill paths must resolve from the repo root even when the
// process cwd is the package directory (go test) — the vendor seam-craft
// file is only reachable via the repo-root fallback.
func TestDoctrineRelativePathResolvesFromPackageDir(t *testing.T) {
	t.Setenv("SKILL_DOCTRINE", "skills/vendor/seam-craft/SKILL.md")
	got := DoctrineFromEnv()
	if !strings.Contains(got, "Seam Craft") {
		t.Fatalf("relative doctrine path did not resolve (len=%d)", len(got))
	}
}
