package render

import (
	"strings"
	"testing"

	"creatorscut/pkg/ir"
)

// Hard concat cuts click; micro-fades at segment edges prevent it
// without duration drift (acrossfade would shorten the timeline).
func TestBuildGraphMicrofades(t *testing.T) {
	p := &ir.Plan{
		Meta: ir.Meta{Type: "talking_head_reel", Version: 2,
			Outputs: []ir.Output{{Aspect: "9:16", Width: 1080, Height: 1920}}},
		Timeline: ir.Timeline{Segments: []ir.Segment{
			{Src: "x.mp4", In: 0, Out: 4, Speed: 1},
			{Src: "x.mp4", In: 5, Out: 9, Speed: 1},
		}},
	}
	_, af := buildGraph(p, p.Meta.Outputs[0], "/tmp/x.ass", false, nil)
	if !strings.Contains(af, "afade=t=in") || !strings.Contains(af, "afade=t=out") {
		t.Fatalf("audio graph missing microfades:\n%s", af)
	}
	if got := microFade(ir.Segment{In: 0, Out: 0.05, Speed: 1}); got != "" {
		t.Fatalf("short segment should have no fade, got %q", got)
	}
}
