package analyze

import (
	"context"
	"log"
	"os"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/media"
)

// measureHF augments facts with HyperFrames' measurement suite: frame-accurate
// shot cuts (jump cuts, punch-ins), look metrics (luma/contrast/warmth —
// feeds grade selection), and audio onset times (SFX placement, cut sync).
// Best-effort: any failure leaves the ffmpeg-derived fields authoritative.
// Disable with HF_MEASURE=0.
func (s *Stage) measureHF(ctx context.Context, src string, f *facts.Facts) {
	if os.Getenv("HF_MEASURE") == "0" {
		return
	}
	if shots, cuts, err := media.MeasureCuts(ctx, src); err == nil {
		f.Shots = shots
		f.Cuts = cuts
	} else {
		log.Printf("[analyze] hf measure cuts failed (%v) — ffmpeg scene-detect stays authoritative", err)
	}
	if look, err := media.MeasureLook(ctx, src); err == nil {
		f.Look = look
	} else {
		log.Printf("[analyze] hf measure look failed: %v", err)
	}
	if onsets, err := media.OnsetTimes(ctx, src, 300); err == nil && len(onsets) > 0 {
		f.Onsets = onsets
	} else if err != nil {
		log.Printf("[analyze] hf audio onsets failed: %v", err)
	}
}
