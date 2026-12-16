package composition

import (
	"math"
	"sort"

	"creatorscut/pkg/ir"
)

// snapScenesToBeats returns a copy of scenes with card/composite durations
// nudged so scene boundaries land on the music's beat grid. Footage scenes
// are never touched — their duration is bound to the source trim and speech
// timing. A boundary is only moved when a beat sits within tolerance, and a
// scene's duration is clamped so snapping can't distort it.
func snapScenesToBeats(scenes []ir.Scene, beats []float64) []ir.Scene {
	if len(beats) < 4 || len(scenes) < 2 {
		return scenes
	}
	sorted := append([]float64(nil), beats...)
	sort.Float64s(sorted)

	// Tolerance: half the median beat interval, capped — at 128bpm beats are
	// ~0.47s apart, so we allow ~0.23s of drift.
	intervals := make([]float64, 0, len(sorted)-1)
	for i := 1; i < len(sorted); i++ {
		if d := sorted[i] - sorted[i-1]; d > 0.05 {
			intervals = append(intervals, d)
		}
	}
	if len(intervals) == 0 {
		return scenes
	}
	sort.Float64s(intervals)
	tol := math.Min(intervals[len(intervals)/2]/2, 0.35)

	out := append([]ir.Scene(nil), scenes...)
	t := 0.0 // output time at the start of scene i
	for i := range out {
		dur := sceneDur(out[i])
		if i == len(out)-1 {
			break // no boundary after the last scene
		}
		boundary := t + dur
		if beat, ok := nearestBeat(sorted, boundary); ok && math.Abs(beat-boundary) <= tol {
			if delta := beat - boundary; adjustable(out[i]) {
				nd := dur + delta
				if nd >= 0.8 && nd <= 15 {
					out[i].Dur = nd
					dur = nd
				}
			}
		}
		t += dur
	}
	return out
}

func adjustable(s ir.Scene) bool {
	return s.Kind == ir.SceneCard || s.Kind == ir.SceneComposite
}

func nearestBeat(beats []float64, t float64) (float64, bool) {
	i := sort.Search(len(beats), func(i int) bool { return beats[i] >= t })
	best, bd := 0.0, math.MaxFloat64
	for _, j := range []int{i - 1, i} {
		if j >= 0 && j < len(beats) {
			if d := math.Abs(beats[j] - t); d < bd {
				best, bd = beats[j], d
			}
		}
	}
	return best, bd < math.MaxFloat64
}
