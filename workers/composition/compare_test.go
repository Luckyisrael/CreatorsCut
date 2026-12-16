package composition

import (
	"context"
	"os"
	"testing"
	"time"

	"creatorscut/pkg/ir"
)

func TestCompareVariantsSmoke(t *testing.T) {
	if os.Getenv("CC_CMP_TEST") == "" {
		t.Skip("set CC_CMP_TEST=1")
	}
	p := &ir.Plan{
		Meta: ir.Meta{Type: "test", Version: 2, Outputs: []ir.Output{{Aspect: "9:16", Width: 1080, Height: 1920}}},
		Scenes: []ir.Scene{
			{Kind: ir.SceneCard, Component: "titlecard-calm", Dur: 4,
				Params: map[string]any{"headline": "COMPARE ME", "kicker": "VARIANTS"}},
			{Kind: ir.SceneCard, Component: "testimonial-card", Dur: 4,
				Params: map[string]any{"quote": "Pick the better look.", "author": "Test", "handle": "@t", "rating": 5}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	dst := "/tmp/compare-sheet.png"
	sheet, err := CompareVariants(ctx, "", p, p.Meta.Outputs[0], "/tmp/cmpwork",
		[]string{"", "warm cinematic"}, p.Duration()/2, dst, RenderOpts{WorkDir: "/tmp/cmpwork", HFQuality: "draft"})
	if err != nil {
		t.Fatal(err)
	}
	if sheet != dst {
		t.Fatalf("sheet=%q", sheet)
	}
	if st, err := os.Stat(dst); err != nil || st.Size() == 0 {
		t.Fatalf("sheet missing/empty: %v", err)
	}
}
