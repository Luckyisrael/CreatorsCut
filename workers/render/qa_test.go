package render

import (
	"testing"

	"creatorscut/pkg/facts"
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
	for _, r := range PerceivedEditChecks(p, nil) {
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
	results := PerceivedEditChecks(p, nil)
	if r, ok := checkByName(results, "faceless_share"); !ok || r.Pass {
		t.Errorf("faceless_share should fail: %+v", results)
	}
	if r, ok := checkByName(results, "music_present"); !ok || r.Pass {
		t.Errorf("music_present should fail when no bed: %+v", results)
	}
}

// Geometry catches what taste checks miss: a lower-third label whose
// assumed box intersects the measured face box is the reference
// video's #1 complaint, detected without any vision model.
func TestPerceivedEditChecksCollisionsAndMetrics(t *testing.T) {
	p := planWith([]ir.Scene{
		{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 6},
		{Kind: ir.SceneComposite, Component: "caption_band", Src: "x.mp4", In: 6, Out: 10, Dur: 4},
	}, "bed-01")
	p.Overlays = []ir.Overlay{{At: 1, Type: ir.OverlayLowerThird, Text: "KEY", Dur: 1.5}}
	f := &facts.Facts{
		Meta: facts.Meta{Duration: 10, FPS: 30, Width: 720, Height: 1280, HasAudio: true},
		Face: facts.FaceTrack{FPS: 2, Samples: []facts.FaceSample{
			{T: 1, BBox: facts.BBox{X: 0.3, Y: 0.70, W: 0.4, H: 0.25}, Confidence: 0.9},
		}},
	}
	got := PerceivedEditChecks(p, f)
	if r, ok := checkByName(got, "text_face_collisions"); !ok || r.Pass {
		t.Errorf("expected collision failure for clamp-limited low-face label, got %+v", got)
	}
	m := PlanMetrics(p, f)
	for _, k := range []string{"duration_s", "faceless_share", "cuts_per_min", "music_present", "collisions"} {
		if _, ok := m[k]; !ok {
			t.Errorf("PlanMetrics missing %q (keys: %v)", k, m)
		}
	}
	if m["collisions"] != 1 || m["music_present"] != 1 {
		t.Errorf("unexpected metrics: %v", m)
	}
}

func TestDeviceSimilarity(t *testing.T) {
	a := []ir.Scene{
		{Kind: ir.SceneFootage, Layout: ir.LayoutFull},
		{Kind: ir.SceneCard, Component: "list_card"},
		{Kind: ir.SceneFootage, Layout: ir.LayoutFull},
	}
	b := []ir.Scene{
		{Kind: ir.SceneFootage, Layout: ir.LayoutFull},
		{Kind: ir.SceneCard, Component: "quote_card"},
		{Kind: ir.SceneFootage, Layout: ir.LayoutFull},
	}
	if got := DeviceSimilarity(a, a); got != 1 {
		t.Fatalf("identical sequences: got %v want 1", got)
	}
	if got := DeviceSimilarity(a, b); got >= 0.5 {
		t.Fatalf("different middle device: got %v want <0.5", got)
	}
	if got := DeviceSimilarity(nil, b); got != 0 {
		t.Fatalf("empty sequence: got %v want 0", got)
	}
}

func TestDiversityCheckThreshold(t *testing.T) {
	for _, tc := range []struct {
		sim  float64
		pass bool
	}{
		{0.07, true}, // measured cross-video (Test–New)
		{0.21, true}, // measured cross-video max (New–Fresh)
		{0.33, true}, // measured same-source replan
		{DiversityWarnThreshold, true},
		{0.85, false},
		{1.0, false},
	} {
		got := DiversityCheck(tc.sim)
		if got.Name != "device_diversity" || got.Pass != tc.pass {
			t.Fatalf("DiversityCheck(%v) = %+v, want pass=%v", tc.sim, got, tc.pass)
		}
		if got.Detail == "" {
			t.Fatal("detail must explain the verdict for qa.json readers")
		}
	}
}

// Composite card text shifted by the same face geometry the renderer
// uses: clears a big close face, still counts a full-frame face.
func TestTextFaceCollisionsComposite(t *testing.T) {
	p := planWith([]ir.Scene{
		{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 6},
		{Kind: ir.SceneComposite, Component: "diagram_card", Src: "x.mp4", In: 6, Out: 12},
	}, "bed-01")
	mk := func(box facts.BBox) *facts.Facts {
		return &facts.Facts{Face: facts.FaceTrack{Samples: []facts.FaceSample{
			{T: 9, BBox: box, Confidence: 0.9},
		}}}
	}
	bigFace := facts.BBox{X: 0.25, Y: 0.12, W: 0.5, H: 0.43} // chin 0.55: text shifts below
	if got := textFaceCollisions(p, mk(bigFace)); got != 0 {
		t.Fatalf("big-face composite collisions=%d want 0 (shifted clear)", got)
	}
	fullFace := facts.BBox{X: 0.05, Y: 0.02, W: 0.9, H: 0.96} // nowhere to shift
	// Diagram composites now default to PiP (skipped); force plain
	// composite with layout=full to count the unfixable case.
	pFull := planWith([]ir.Scene{
		{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 6},
		{Kind: ir.SceneComposite, Component: "diagram_card", Layout: ir.LayoutFull, Src: "x.mp4", In: 6, Out: 12},
	}, "bed-01")
	if got := textFaceCollisions(pFull, mk(fullFace)); got != 1 {
		t.Fatalf("full-frame composite collisions=%d want 1", got)
	}
	if got := textFaceCollisions(p, mk(fullFace)); got != 0 {
		t.Fatalf("pip-default composite collisions=%d want 0 (speaker windowed)", got)
	}
}

func TestTextFaceCollisionsPiPSkipped(t *testing.T) {
	p := planWith([]ir.Scene{
		{Kind: ir.SceneComposite, Component: "diagram_card", Layout: ir.LayoutPiP, Src: "x.mp4", In: 0, Out: 6},
	}, "bed-01")
	f := &facts.Facts{Face: facts.FaceTrack{Samples: []facts.FaceSample{
		{T: 3, BBox: facts.BBox{X: 0.05, Y: 0.02, W: 0.9, H: 0.96}, Confidence: 0.9},
	}}}
	if got := textFaceCollisions(p, f); got != 0 {
		t.Fatalf("pip composite collisions=%d want 0 (speaker in window)", got)
	}
}

// S4 density: a long bare-footage plan fails both static stretch
// (12s cap) and the designed-share floor (35% over 20s+).
func TestPerceivedEditChecksDensity(t *testing.T) {
	p := planWith([]ir.Scene{{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 30}}, "bed-01")
	got := PerceivedEditChecks(p, nil)
	if r, ok := checkByName(got, "static_stretch"); !ok || r.Pass {
		t.Errorf("static_stretch should fail at 30s: %+v", r)
	}
	if r, ok := checkByName(got, "designed_share"); !ok || r.Pass {
		t.Errorf("designed_share should fail at 0%%/30s: %+v", r)
	}
}
