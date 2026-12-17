package render

import (
	"testing"

	"creatorscut/pkg/ir"
)

func planWith(scenes []ir.Scene, music string) *ir.Plan {
	return &ir.Plan{
		Meta:   ir.Meta{Type: "talking_head_reel", Version: 2},
		Scenes: scenes,
		Audio:  &ir.Audio{VoiceCleanup: true, Music: music},
	}
}

func checkByName(results []CheckResult, name string) (CheckResult, bool) {
	for _, r := range results {
		if r.Name == name {
			return r, true
		}
	}
	return CheckResult{}, false
}

func TestPerceivedEditChecksGoodMix(t *testing.T) {
	p := planWith([]ir.Scene{
		{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 4},
		{Kind: ir.SceneComposite, Component: "caption_band", Src: "x.mp4", In: 4, Out: 7, Dur: 3},
		{Kind: ir.SceneCard, Component: "text_card", Text: "T", Dur: 2},
		{Kind: ir.SceneFootage, Src: "x.mp4", In: 7, Out: 11},
	}, "bed-01")
	for _, r := range PerceivedEditChecks(p) {
		if !r.Pass {
			t.Errorf("%s: expected pass, got %q", r.Name, r.Detail)
		}
	}
}

func TestPerceivedEditChecksFacelessAndSilent(t *testing.T) {
	p := planWith([]ir.Scene{
		{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 4},
		{Kind: ir.SceneCard, Component: "text_card", Text: "T", Dur: 10},
	}, "")
	results := PerceivedEditChecks(p)
	if r, ok := checkByName(results, "faceless_share"); !ok || r.Pass {
		t.Errorf("faceless_share should fail: %+v", results)
	}
	if r, ok := checkByName(results, "music_present"); !ok || r.Pass {
		t.Errorf("music_present should fail when no bed: %+v", results)
	}
}
