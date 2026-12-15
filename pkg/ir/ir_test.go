package ir

import (
	"encoding/json"
	"testing"
)

func validPlan() Plan {
	return Plan{
		Meta: Meta{
			Type:    "talking_head_reel",
			Version: 1,
			Outputs: []Output{
				{Aspect: "9:16", Width: 1080, Height: 1920},
				{Aspect: "1:1", Width: 1080, Height: 1080},
			},
		},
		Timeline: Timeline{Segments: []Segment{
			{Src: "talk.mp4", In: 0.8, Out: 3.2, Speed: 1.0, Reason: "hook"},
			{Src: "talk.mp4", In: 5.0, Out: 9.4, Speed: 1.0},
		}},
		Captions: &Captions{Style: "terminal", Mode: "word_by_word"},
		Overlays: []Overlay{
			{At: 6.78, Type: OverlayHeroText, Text: "PRICE MATTERS", Style: "terminal.decode"},
		},
		Audio: &Audio{VoiceCleanup: true, Music: "upbeat_01", DuckDB: -12},
		QA:    []string{"av_sync", "safe_area"},
	}
}

func TestValidPlanPasses(t *testing.T) {
	p := validPlan()
	if err := p.Validate(); err != nil {
		t.Fatalf("expected valid plan, got %v", err)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	p := validPlan()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var back Plan
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if err := back.Validate(); err != nil {
		t.Fatalf("round-tripped plan invalid: %v", err)
	}
}

func TestRejectsBadPlans(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Plan)
	}{
		{"empty type", func(p *Plan) { p.Meta.Type = "" }},
		{"unknown type", func(p *Plan) { p.Meta.Type = "vlog" }},
		{"no outputs", func(p *Plan) { p.Meta.Outputs = nil }},
		{"bad aspect", func(p *Plan) { p.Meta.Outputs[0].Aspect = "3:2" }},
		{"empty segments", func(p *Plan) { p.Timeline.Segments = nil }},
		{"inverted range", func(p *Plan) { p.Timeline.Segments[0].In, p.Timeline.Segments[0].Out = 9, 1 }},
		{"negative speed", func(p *Plan) { p.Timeline.Segments[0].Speed = -1 }},
		{"unknown overlay", func(p *Plan) { p.Overlays[0].Type = "sparkle" }},
		{"text required", func(p *Plan) { p.Overlays[0].Text = "" }},
		{"negative at", func(p *Plan) { p.Overlays[0].At = -0.5 }},
		{"bad caption mode", func(p *Plan) { p.Captions.Mode = "karaoke" }},
		{"duck too hot", func(p *Plan) { p.Audio.DuckDB = 5 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := validPlan()
			tc.mutate(&p)
			if err := p.Validate(); err == nil {
				t.Fatal("expected validation error, got nil")
			}
		})
	}
}
