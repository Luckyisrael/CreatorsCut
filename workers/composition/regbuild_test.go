package composition

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"creatorscut/pkg/ir"
)

// TestRegistryProjectSmoke builds a project whose card scenes are vendored
// HyperFrames registry components and checks the mounts, variable payloads
// and duration normalization. Set CC_REG_TEST=1 to also keep the project
// on disk for manual inspection.
func TestRegistryProjectSmoke(t *testing.T) {
	dir := t.TempDir()
	if os.Getenv("CC_REG_TEST") != "" {
		dir = "/tmp/regproj"
		os.RemoveAll(dir)
	}
	p := &ir.Plan{
		Meta: ir.Meta{Type: "test", Version: 2, Outputs: []ir.Output{{Aspect: "9:16", Width: 1080, Height: 1920}}},
		Scenes: []ir.Scene{
			{Kind: ir.SceneCard, Component: "testimonial-card", Dur: 4,
				Params: map[string]any{"quote": "This changed how we ship.", "author": "Ken Tanaka", "handle": "@ken", "rating": 5}},
			{Kind: ir.SceneCard, Component: "titlecard-calm", Dur: 4,
				Params: map[string]any{"headline": "THE THESIS", "kicker": "EPISODE 01"}},
		},
	}
	proj, err := BuildProject(filepath.Join(dir, "proj"), p, "", ir.Output{Aspect: "9:16", Width: 1080, Height: 1920}, "", "", DefaultBrandKit, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(proj.SceneDur) != 2 || proj.TotalDur <= 0 {
		t.Fatalf("bad scene durs: %v", proj.SceneDur)
	}
	idx, err := os.ReadFile(filepath.Join(proj.Dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"reg-testimonial-card.html", "reg-titlecard-calm.html", "data-variable-values"} {
		if !strings.Contains(string(idx), want) {
			t.Fatalf("index.html missing %q", want)
		}
	}
	for _, f := range []string{"compositions/reg-testimonial-card.html", "compositions/reg-titlecard-calm.html"} {
		if _, err := os.Stat(filepath.Join(proj.Dir, f)); err != nil {
			t.Fatalf("missing %s: %v", f, err)
		}
	}
}
