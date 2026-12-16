package composition

import (
	"fmt"
	"strings"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
)

// SpeechSpans merges word timestamps into speech intervals (gaps under
// mergeGap seconds bridge). This is the HF audio-duck doctrine: duck the
// music bed exactly under narration, full volume in the gaps — the
// "spectrogram floor never drops" rule.
func SpeechSpans(words []facts.Word, mergeGap float64) []facts.Interval {
	var spans []facts.Interval
	for _, w := range words {
		if w.End <= w.Start {
			continue
		}
		if len(spans) > 0 && w.Start-spans[len(spans)-1].End <= mergeGap {
			if w.End > spans[len(spans)-1].End {
				spans[len(spans)-1].End = w.End
			}
			continue
		}
		spans = append(spans, facts.Interval{Start: w.Start, End: w.End})
	}
	return spans
}

// outputSpans maps source-time speech spans onto the output timeline through
// the project's scenes (footage/composite carry source in/out; cards are
// skipped — no voice under them anyway).
func outputSpans(src []facts.Interval, proj *Project) []facts.Interval {
	var out []facts.Interval
	cum := 0.0
	for i, sc := range proj.Scenes {
		d := proj.SceneDur[i]
		if (sc.Kind == ir.SceneFootage || sc.Kind == ir.SceneComposite) && sc.Out > sc.In {
			sp := sceneSpeed(sc)
			for _, s := range src {
				ovS := maxf(s.Start, sc.In)
				ovE := minf(s.End, sc.Out)
				if ovE <= ovS {
					continue
				}
				out = append(out, facts.Interval{
					Start: cum + (ovS-sc.In)/sp,
					End:   cum + (ovE-sc.In)/sp,
				})
			}
		}
		cum += d
	}
	// Re-merge: spans clipped by scene boundaries can abut.
	var merged []facts.Interval
	for _, s := range out {
		if len(merged) > 0 && s.Start <= merged[len(merged)-1].End+0.05 {
			if s.End > merged[len(merged)-1].End {
				merged[len(merged)-1].End = s.End
			}
			continue
		}
		merged = append(merged, s)
	}
	return merged
}

// duckExpr builds the ffmpeg volume expression: 0.25× inside speech spans
// (extended 0.25s for the release tail), 1.0 in gaps. eval=frame evaluates
// per audio frame. Returns "" when there are too many spans — callers fall
// back to sidechain compression.
func duckExpr(spans []facts.Interval, maxSpans int) string {
	if len(spans) == 0 || len(spans) > maxSpans {
		return ""
	}
	var terms []string
	for _, s := range spans {
		terms = append(terms, fmt.Sprintf("between(t,%.2f,%.2f)", s.Start, s.End+0.25))
	}
	return "if(" + strings.Join(terms, "+") + ",0.25,1)"
}

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
