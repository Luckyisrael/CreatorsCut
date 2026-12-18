package facts

// Face-aware text placement, shared by the composition renderer (where
// text actually lands) and the plan QA metric (which predicts it).
// One implementation of the geometry in both places is what keeps the
// metric honest: it counts collisions of the *rendered* boxes.

// SampleNear returns the highest-confidence-window sample nearest t
// (confidence > 0.5), or nil when the track has none.
func SampleNear(samples []FaceSample, t float64) *FaceSample {
	var best *FaceSample
	bestD := 1e18
	for i := range samples {
		s := &samples[i]
		if s.Confidence <= 0.5 {
			continue
		}
		if d := absf(s.T - t); d < bestD {
			best, bestD = s, d
		}
	}
	return best
}

// TextBlockHalfHeight is the assumed half-height (fraction of frame
// height) of a component's rendered text block, measured from the
// catalog templates (diagram = icon + title + subs ≈ 38% of frame).
// The QA collision metric uses the same table as the renderer.
func TextBlockHalfHeight(component string) float64 {
	switch component {
	case "diagram_card":
		return 0.19
	case "chat_card":
		return 0.24
	case "mockup_card":
		return 0.20
	case "list_card":
		return 0.16
	case "steps_card":
		return 0.17
	case "typed_card", "quote_card":
		return 0.13
	case "kinetic_slam":
		return 0.09
	default:
		return 0.12
	}
}

// CompositeShiftPct is the vertical translateY (%) for a composite
// card layer so its text block (half-height `half`, fraction of frame)
// clears the face. Both sides (below chin / above forehead) are scored
// after clamping by overlap-with-face plus out-of-frame overflow; the
// least-bad side wins. Kinetic slams and compare panels skip this
// (their own layout already justifies low / is visual-first).
func CompositeShiftPct(face *FaceSample, half float64) float64 {
	if face == nil {
		return 0
	}
	top := face.BBox.Y
	bottom := top + face.BBox.H
	score := func(center float64) float64 {
		shift := (center - 0.5) * 100
		if shift > 34 {
			shift = 34
		}
		if shift < -34 {
			shift = -34
		}
		c := 0.5 + shift/100
		lo, hi := c-half, c+half
		overlap := 0.0
		if lo < bottom && hi > top {
			overlap = minf(hi, bottom) - maxf(lo, top)
		}
		out := 0.0
		if lo < 0 {
			out += -lo
		}
		if hi > 1 {
			out += hi - 1
		}
		return overlap + out
	}
	below := bottom + 0.03 + half
	above := top - 0.03 - half
	center := below
	if score(above) <= score(below) { // ties go above: forehead < mouth
		center = above
	}
	shift := (center - 0.5) * 100
	if shift > 34 {
		shift = 34
	}
	if shift < -34 {
		shift = -34
	}
	return shift
}

func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// LabelBottomPct is the CSS bottom% for a lower-third label: just
// below the chin, clamped to the phone-safe band (36 = CSS default).
func LabelBottomPct(face *FaceSample) float64 {
	if face == nil {
		return 36
	}
	fb := face.BBox.Y + face.BBox.H
	v := (1-fb)*100 - 7
	if v < 12 {
		v = 12
	}
	if v > 38 {
		v = 38
	}
	return v
}

// HeroTopPct is the CSS top% for hero overlay text: below the chin
// when the face hangs low, never above the CSS default.
func HeroTopPct(face *FaceSample) float64 {
	if face == nil {
		return 56
	}
	fb := face.BBox.Y + face.BBox.H
	v := (fb + 0.04) * 100
	if v < 56 {
		v = 56
	}
	if v > 74 {
		v = 74
	}
	return v
}

func absf(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
