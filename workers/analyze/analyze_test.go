package analyze

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"creatorscut/pkg/facts"
)

// TestRunOnFixture runs the ffmpeg analyzers on the talking-head fixture
// and validates the resulting Facts doc. Requires ffmpeg/ffprobe.
func TestRunOnFixture(t *testing.T) {
	if os.Getenv("SKIP_FFMPEG_TESTS") == "1" {
		t.Skip("ffmpeg tests disabled")
	}
	fixture := filepath.Join("..", "..", "testdata", "test_talking_head.mp4")
	if _, err := os.Stat(fixture); err != nil {
		t.Skipf("fixture missing: %v", err)
	}
	stage := &Stage{WorkDir: t.TempDir()}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	f, err := stage.Run(ctx, fixture)
	if err != nil {
		t.Fatalf("analyze run: %v", err)
	}
	if err := f.Validate(); err != nil {
		t.Fatalf("facts invalid: %v", err)
	}
	if f.Meta.Duration < 9.0 || f.Meta.Duration > 9.8 {
		t.Fatalf("bad duration %v", f.Meta.Duration)
	}
	if len(f.Silences) == 0 {
		t.Fatal("expected silence intervals on fixture")
	}
	if f.Audio.LUFS == 0 {
		t.Fatal("expected non-zero LUFS")
	}
	if len(f.Audio.Envelope) < 10 {
		t.Fatalf("expected ~19 envelope windows, got %d", len(f.Audio.Envelope))
	}
	if len(f.Scenes) == 0 {
		t.Fatal("expected scene segments")
	}

	// Facts must round-trip as JSON — it's the inter-stage contract.
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("facts.json size: %d bytes, scenes=%d silences=%d voice=%d",
		len(b), len(f.Scenes), len(f.Silences), len(f.Voice))
}

func TestParseSilenceLog(t *testing.T) {
	log := `ffmpeg version
[silencedetect @ 0x1] silence_start: 1.5
[silencedetect @ 0x1] silence_end: 2.3 | silence_duration: 0.8
[silencedetect @ 0x1] silence_start: 5.0
[silencedetect @ 0x1] silence_end: 6.1 | silence_duration: 1.1`
	got := parseSilenceLog(log)
	if len(got) != 2 {
		t.Fatalf("expected 2 intervals, got %d", len(got))
	}
	if got[0].Start != 1.5 || got[0].End != 2.3 {
		t.Fatalf("bad first interval %+v", got[0])
	}
	if got[1].End != 6.1 {
		t.Fatalf("bad second interval %+v", got[1])
	}
}

func TestComplement(t *testing.T) {
	// silences [0,1) and [3,5) leave voice [1,3) and [5,6).
	voice := complement([]facts.Interval{{Start: 0, End: 1}, {Start: 3, End: 5}}, 6)
	if len(voice) != 2 || voice[0].Start != 1 || voice[0].End != 3 || voice[1].Start != 5 || voice[1].End != 6 {
		t.Fatalf("bad complement %+v", voice)
	}
}

// Digital silence reads RMS -inf; encoding/json refuses ±Inf, so the
// envelope parser must floor non-finite values (found by the b-roll /
// screen fixtures, which contain true-silence segments).
func TestParseRMSLogFloorsNonFinite(t *testing.T) {
	log := "RMS_level=-23.5\nRMS_level=-inf\nRMS_level=nan\nRMS_level=-40.0\n"
	got := parseRMSLog([]byte(log))
	want := []float64{-23.5, -120, -120, -40.0}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] got %v want %v (all: %v)", i, got[i], want[i], got)
		}
	}
}
