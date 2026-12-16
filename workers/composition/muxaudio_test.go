package composition

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
)

// TestMuxAudioSmoke exercises the full audio conform — voice concat, music
// duck, SFX placement — without the HF render. Skipped unless CC_SMOKE=1.
func TestMuxAudioSmoke(t *testing.T) {
	if os.Getenv("CC_SMOKE") != "1" {
		t.Skip("set CC_SMOKE=1")
	}
	src := filepath.Join("..", "..", "testdata", "test_talking_head.mp4")
	if _, err := os.Stat(src); err != nil {
		t.Skip("fixture missing:", err)
	}
	// Any mp4 works as the "rendered" video input — stream-copied.
	video := filepath.Join(t.TempDir(), "video.mp4")
	if err := copyFile(video, src); err != nil {
		t.Fatal(err)
	}
	proj := &Project{
		SceneDur:  []float64{2, 1.5, 2},
		SceneKind: []string{ir.SceneFootage, ir.SceneCard, ir.SceneFootage},
		Scenes: []ir.Scene{
			{Kind: ir.SceneFootage, In: 0, Out: 2, Speed: 1},
			{Kind: ir.SceneCard, Dur: 1.5},
			{Kind: ir.SceneFootage, In: 2, Out: 4, Speed: 1},
		},
	}
	music := ""
	if f := os.Getenv("CC_TEST_MUSIC"); f != "" {
		music = f
	}
	sfx := []sfxClip{{path: "/tmp/sfx/blip.wav", at: 3.0}}
	if os.Getenv("CC_TEST_SFX") == "" {
		sfx = nil
	}
	var spans []facts.Interval
	if os.Getenv("CC_TEST_SPANS") != "" {
		spans = []facts.Interval{{Start: 0.5, End: 3.5}}
	}
	dst := filepath.Join(t.TempDir(), "out.mp4")
	if err := muxAudio(context.Background(), src, proj, video, dst, music, sfx, "", spans); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(dst); err != nil || st.Size() < 10000 {
		t.Fatalf("bad output: %v", err)
	}
	t.Log("muxAudio ok →", dst)
}

func copyFile(dst, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	buf := make([]byte, 1<<20)
	for {
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
		}
		if rerr != nil {
			break
		}
	}
	return nil
}
