package composition

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"creatorscut/pkg/ir"
)

// TestStoryboardSmoke exercises BuildProject + snapshot end-to-end. Skipped
// unless CC_SMOKE=1 — it launches headless Chrome and needs ffmpeg on PATH.
func TestStoryboardSmoke(t *testing.T) {
	if os.Getenv("CC_SMOKE") != "1" {
		t.Skip("set CC_SMOKE=1 to run the browser smoke test")
	}
	src := filepath.Join("..", "..", "testdata", "test_talking_head.mp4")
	if _, err := os.Stat(src); err != nil {
		t.Skip("fixture missing:", err)
	}
	p := &ir.Plan{
		Meta: ir.Meta{Type: "talking_head_reel", Version: 2, Outputs: []ir.Output{
			{Aspect: "9:16", Width: 1080, Height: 1920},
		}},
		Scenes: []ir.Scene{
			{Kind: ir.SceneFootage, Src: "mezz", In: 0, Out: 2, Speed: 1, Layout: ir.LayoutFull},
			{Kind: ir.SceneCard, Component: "stat_card", Text: "73%", Items: []string{"drop off"}, Dur: 2},
			{Kind: ir.SceneFootage, Src: "mezz", In: 2, Out: 4, Speed: 1, Layout: ir.LayoutFull},
		},
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	frames, err := Storyboard(context.Background(), src, p,
		p.Meta.Outputs[0], filepath.Join(dir, "work"), filepath.Join(dir, "story"),
		RenderOpts{HFQuality: "draft", Timeout: 5 * time.Minute}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 3 {
		t.Fatalf("expected 3 frames, got %d", len(frames))
	}
	for _, f := range frames {
		if st, err := os.Stat(f); err != nil || st.Size() < 1000 {
			t.Fatalf("bad frame %s: %v", f, err)
		}
	}
}
