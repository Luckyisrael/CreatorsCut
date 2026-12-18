package facts

import "testing"

func face(y, h float64) *FaceSample {
	return &FaceSample{T: 1, BBox: BBox{X: 0.3, Y: y, W: 0.4, H: h}, Confidence: 0.9}
}

func TestSampleNear(t *testing.T) {
	samples := []FaceSample{
		{T: 0, BBox: BBox{Y: 0.1, H: 0.3}, Confidence: 0.9},
		{T: 5, BBox: BBox{Y: 0.4, H: 0.3}, Confidence: 0.9},
		{T: 9, BBox: BBox{Y: 0.8, H: 0.1}, Confidence: 0.3}, // low confidence: ignored
	}
	if got := SampleNear(samples, 4.6); got == nil || got.T != 5 {
		t.Fatalf("nearest to 4.6 = %+v, want t=5", got)
	}
	if got := SampleNear(samples, 9.5); got == nil || got.T != 5 {
		t.Fatalf("low-confidence sample must be skipped, got %+v", got)
	}
	if got := SampleNear(nil, 0); got != nil {
		t.Fatalf("empty track = %+v, want nil", got)
	}
}

func TestCompositeShiftPct(t *testing.T) {
	if got := CompositeShiftPct(nil, 0.10); got != 0 {
		t.Fatalf("nil face shift=%v want 0", got)
	}
	// Big close face (FreshTest-style): chin at 0.55 → text below.
	if got := CompositeShiftPct(face(0.12, 0.43), 0.10); got < 15 || got > 21 {
		t.Fatalf("big-face shift=%v want ~+18 (below chin)", got)
	}
	// Typical seated face: chin 0.42 → small downward shift.
	if got := CompositeShiftPct(face(0.18, 0.24), 0.10); got < 3 || got > 8 {
		t.Fatalf("seated-face shift=%v want ~+5", got)
	}
	// Low face: chin 0.75 → text goes above the forehead.
	if got := CompositeShiftPct(face(0.45, 0.30), 0.10); got > -10 {
		t.Fatalf("low-face shift=%v want negative (above)", got)
	}
	// Full-frame face: clamped either way, best effort.
	if got := CompositeShiftPct(face(0.02, 0.96), 0.10); got != 34 && got != -34 {
		t.Fatalf("full-frame shift=%v want clamp ±34", got)
	}
	// Tall block (diagram card, half=0.19) with a low-hanging face
	// (top .39, chin .72 — FreshTest at the diagram beat): above wins
	// with almost no overflow; below would overlap the chin.
	if got := CompositeShiftPct(face(0.39, 0.33), 0.19); got < -34 || got > -28 {
		t.Fatalf("tall-block low-face shift=%v want ~-33 (above)", got)
	}
}

func TestLabelAndHeroPcts(t *testing.T) {
	if LabelBottomPct(nil) != 36 || HeroTopPct(nil) != 56 {
		t.Fatal("defaults must match CSS (36/56)")
	}
	low := face(0.55, 0.25) // chin 0.80
	if got := LabelBottomPct(low); got < 12.9 || got > 13.1 {
		t.Fatalf("label bottom for chin .80 = %v want ~13", got)
	}
	if got := HeroTopPct(low); got != 74 {
		t.Fatalf("hero top for chin .80 = %v want clamp 74", got)
	}
	high := face(0.05, 0.25) // chin 0.30
	if got := LabelBottomPct(high); got != 38 {
		t.Fatalf("label bottom for chin .30 = %v want cap 38", got)
	}
	if got := HeroTopPct(high); got != 56 {
		t.Fatalf("hero top for chin .30 = %v want floor 56", got)
	}
}
