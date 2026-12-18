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
		{"registry scene without params", func(p *Plan) {
			p.Scenes = []Scene{{Kind: SceneCard, Component: "social-proof-card", Dur: 2}}
		}},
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

func TestScenePlans(t *testing.T) {
	p := validPlan()
	p.Timeline = Timeline{}
	p.Scenes = []Scene{
		{Kind: SceneFootage, Src: "m.mp4", In: 0, Out: 4, Speed: 1, Layout: LayoutPiP},
		{Kind: SceneCard, Component: "typed_sentence", Text: "PRICE MATTERS", Dur: 3},
		{Kind: SceneComposite, Component: "checklist", Src: "m.mp4", In: 4, Out: 6, Items: []string{"a", "b"}, Dur: 2.5, Audio: AudioVoicePiP},
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("valid scene plan rejected: %v", err)
	}
	if got := p.FootageSegments(); len(got) != 2 {
		t.Fatalf("expected 2 footage segments (footage+composite), got %d", len(got))
	}

	bad := []struct {
		name string
		sc   Scene
	}{
		{"bad kind", Scene{Kind: "hologram", Dur: 1}},
		{"footage no src", Scene{Kind: SceneFootage, In: 0, Out: 1}},
		{"footage bad range", Scene{Kind: SceneFootage, Src: "m", In: 5, Out: 2}},
		{"footage bad layout", Scene{Kind: SceneFootage, Src: "m", In: 0, Out: 1, Layout: "holo"}},
		{"card no component", Scene{Kind: SceneCard, Dur: 1}},
		{"card no dur", Scene{Kind: SceneCard, Component: "quote"}},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			q := validPlan()
			q.Timeline = Timeline{}
			q.Scenes = []Scene{tc.sc}
			if err := q.Validate(); err == nil {
				t.Fatal("expected validation error, got nil")
			}
		})
	}
}

func TestRegistrySceneWithParamsPasses(t *testing.T) {
	q := validPlan()
	q.Timeline = Timeline{}
	q.Scenes = []Scene{
		{Kind: SceneFootage, Src: "x.mp4", In: 0, Out: 6},
		{Kind: SceneCard, Component: "social-proof-card", Dur: 2,
			Params: map[string]any{"title": "Real content"}},
	}
	if err := q.Validate(); err != nil {
		t.Fatalf("expected registry scene with params to pass, got %v", err)
	}
}

// Perceived-edit guardrails: faceless share/stretch and static stretches
// are the objective extremes a directed plan must never ship.
func TestPerceivedEditGuardrails(t *testing.T) {
	mk := func(scenes []Scene) Plan {
		p := validPlan()
		p.Timeline = Timeline{}
		p.Scenes = scenes
		return p
	}
	footage := func(in, out float64) Scene {
		return Scene{Kind: SceneFootage, Src: "x.mp4", In: in, Out: out}
	}
	card := func(dur float64) Scene {
		return Scene{Kind: SceneCard, Component: "text_card", Text: "T", Dur: dur}
	}
	cases := []struct {
		name    string
		plan    Plan
		wantErr bool
	}{
		{"faceless share", mk([]Scene{footage(0, 10), card(10)}), true},
		{"faceless stretch", mk([]Scene{footage(0, 30), card(9), footage(39, 45)}), true},
		{"static stretch", mk([]Scene{footage(0, 30)}), true},
		{"valid mix", mk([]Scene{footage(0, 4), card(3), footage(7, 11)}), false},
		{"zoom breaks static", mk([]Scene{{Kind: SceneFootage, Src: "x.mp4", In: 0, Out: 20, Zoom: 1.4}}), false},
		{"too many full cards", mk([]Scene{
			footage(0, 4), card(2), footage(6, 10), card(2),
			footage(12, 16), card(2), footage(18, 22), card(2),
			footage(24, 28), card(2), footage(30, 34), card(2),
		}), true},
		{"zoom out of range", mk([]Scene{{Kind: SceneFootage, Src: "x.mp4", In: 0, Out: 4, Zoom: 0.5}}), true},
		{"static 13s (S4 tightened cap)", mk([]Scene{footage(0, 13)}), true},
		{"designed floor (S4)", mk([]Scene{
			{Kind: SceneFootage, Src: "x.mp4", In: 0, Out: 10, Zoom: 1.3},
			{Kind: SceneFootage, Src: "x.mp4", In: 10, Out: 20, Zoom: 1.3},
			card(2),
		}), true},
		{"valid long designed mix (S4)", mk([]Scene{
			{Kind: SceneFootage, Src: "x.mp4", In: 0, Out: 6, Zoom: 1.3},
			{Kind: SceneComposite, Component: "caption_band", Src: "x.mp4", In: 6, Out: 12, Dur: 6, Text: "X"},
			card(3),
			{Kind: SceneFootage, Src: "x.mp4", In: 15, Out: 21, Zoom: 1.3},
		}), false},
	}
	for _, tc := range cases {
		p := tc.plan
		err := p.Validate()
		if tc.wantErr && err == nil {
			t.Errorf("%s: expected validation error, got nil", tc.name)
		}
		if !tc.wantErr && err != nil {
			t.Errorf("%s: unexpected error: %v", tc.name, err)
		}
	}
}

// Stored v1 plans (segments only) migrate to the scenes spine on load.
func TestMigrateV1ToV2(t *testing.T) {
	p := validPlan()
	p.Meta.Version = 1
	p.Scenes = nil
	p.Timeline = Timeline{Segments: []Segment{
		{Src: "x.mp4", In: 1, Out: 4, Speed: 1.0, Reason: "voice"},
	}}
	if err := p.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if p.Meta.Version != PlanVersion {
		t.Fatalf("version = %d, want %d", p.Meta.Version, PlanVersion)
	}
	if len(p.Scenes) != 1 || p.Scenes[0].Kind != SceneFootage || p.Scenes[0].In != 1 || p.Scenes[0].Out != 4 {
		t.Fatalf("migrated scenes wrong: %+v", p.Scenes)
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("migrated plan invalid: %v", err)
	}
}

func TestMigrateV2NoopAndFutureRejected(t *testing.T) {
	p := validPlan()
	p.Meta.Version = PlanVersion
	before := len(p.Timeline.Segments)
	if err := p.Migrate(); err != nil {
		t.Fatalf("v2 migrate: %v", err)
	}
	if len(p.Timeline.Segments) != before {
		t.Fatal("v2 plan was mutated")
	}
	p.Meta.Version = 99
	if err := p.Migrate(); err == nil {
		t.Fatal("future version should be rejected")
	}
}
