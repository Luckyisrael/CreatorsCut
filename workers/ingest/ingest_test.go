package ingest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRunOnFixture verifies the full ingest path on the real talking-head
// fixture: probe → normalize → re-probe → facts meta. Requires ffmpeg on
// PATH (or FFMPEG_PATH/FFPROBE_PATH set).
func TestRunOnFixture(t *testing.T) {
	if os.Getenv("SKIP_FFMPEG_TESTS") == "1" {
		t.Skip("ffmpeg tests disabled")
	}
	fixture := filepath.Join("..", "..", "testdata", "test_talking_head.mp4")
	if _, err := os.Stat(fixture); err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	work := t.TempDir()
	stage := &Stage{WorkDir: work}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	out, err := stage.Run(ctx, fixture)
	if err != nil {
		t.Fatalf("ingest run: %v", err)
	}
	if out.Mezzanine == "" {
		t.Fatal("no mezzanine path")
	}
	if _, err := os.Stat(out.Mezzanine); err != nil {
		t.Fatalf("mezzanine not written: %v", err)
	}
	if out.Meta.Duration < 9.0 || out.Meta.Duration > 9.8 {
		t.Fatalf("unexpected duration %v", out.Meta.Duration)
	}
	if out.Meta.FPS != 30 {
		t.Fatalf("expected fps=30, got %v", out.Meta.FPS)
	}
	if out.Meta.Width > 1920 || out.Meta.Height > 1920 {
		t.Fatalf("mezzanine too large: %dx%d", out.Meta.Width, out.Meta.Height)
	}
	if !out.FactsMeta.HasAudio {
		t.Fatal("expected has_audio")
	}
}
