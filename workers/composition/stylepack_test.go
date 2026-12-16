package composition

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"creatorscut/pkg/ir"
)

func TestLoadBrandKitDefaults(t *testing.T) {
	if kit := LoadBrandKit("", ""); kit != DefaultBrandKit {
		t.Fatalf("empty id: got %+v want default %+v", kit, DefaultBrandKit)
	}
	if kit := LoadBrandKit("no-such-kit", ""); kit != DefaultBrandKit {
		t.Fatalf("unknown id: got %+v want default %+v", kit, DefaultBrandKit)
	}
}

func TestLoadBrandKitCreamGold(t *testing.T) {
	kit := LoadBrandKit("cream-gold", "")
	if kit.Ground != "#f6f1e7" || kit.Ink != "#171410" || kit.Accent != "#d99100" {
		t.Fatalf("cream-gold kit wrong: %+v", kit)
	}
}

func TestBuildProjectAppliesKit(t *testing.T) {
	dir := t.TempDir()
	kit := BrandKit{ID: "test", Ground: "#f6f1e7", Ink: "#171410", Accent: "#d99100"}
	p := &ir.Plan{
		Meta: ir.Meta{Type: "talking_head_reel", Version: 2,
			Outputs: []ir.Output{{Aspect: "9:16", Width: 1080, Height: 1920}}},
		Scenes: []ir.Scene{
			{Kind: ir.SceneCard, Component: "stat_card", Text: "42", Items: []string{"percent"}, Dur: 2},
		},
	}
	if _, err := BuildProject(filepath.Join(dir, "proj"), p, "footage.mp4",
		ir.Output{Aspect: "9:16", Width: 1080, Height: 1920}, "", "", kit); err != nil {
		t.Fatalf("build: %v", err)
	}
	html, err := os.ReadFile(filepath.Join(dir, "proj", "compositions", "scene-00.html"))
	if err != nil {
		t.Fatalf("read scene: %v", err)
	}
	s := string(html)
	for _, want := range []string{"#f6f1e7", "#171410", "#d99100"} {
		if !strings.Contains(s, want) {
			t.Fatalf("scene HTML missing kit color %s\n---\n%s", want, s[:min(len(s), 800)])
		}
	}
	for _, bad := range []string{"#101014", "#e5487f"} {
		if strings.Contains(s, bad) {
			t.Fatalf("scene HTML still contains default color %s", bad)
		}
	}
}

// Full-layout footage must crop-cover the frame: without the .footage
// object-fit rule the video pillarboxes with black bars (caught by
// frame inspection on a real render, not by any test).
func TestFootageVideoCoversFrame(t *testing.T) {
	s := ir.Scene{Kind: ir.SceneFootage, Src: "assets/footage.mp4", In: 0, Out: 5, Layout: ir.LayoutFull}
	out := sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit)
	if !strings.Contains(out, `class="clip footage"`) {
		t.Fatalf("footage video missing cover class:\n%s", out[:min(len(out), 800)])
	}
}
