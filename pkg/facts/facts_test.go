package facts

import (
	"encoding/json"
	"testing"
)

func validFacts() Facts {
	return Facts{
		Meta: Meta{Duration: 9.4, FPS: 30, Width: 720, Height: 1280, HasAudio: true},
		Transcript: Transcript{
			Language: "en",
			Text:     "Lisk is the ecosystem",
			Words: []Word{
				{Text: "Lisk", Start: 0.78, End: 1.56},
				{Text: "is", Start: 1.56, End: 1.70},
			},
		},
		Voice:    []Interval{{Start: 0.7, End: 9.1}},
		Silences: []Interval{{Start: 9.1, End: 9.4}},
		Takes: []Take{
			{ID: "t1", Start: 0.78, End: 3.66, Score: 0.9},
			{ID: "t2", Start: 0.78, End: 3.66, Score: 0.4, Flags: []string{"retake"}},
		},
		Face: FaceTrack{
			FPS: 5,
			Samples: []FaceSample{
				{T: 1.0, BBox: BBox{X: 0.3, Y: 0.1, W: 0.4, H: 0.3}, Confidence: 0.95},
			},
		},
		Scenes: []SceneSeg{
			{Interval: Interval{Start: 0, End: 9.4}, Type: "face_cam", MotionScore: 22.5},
		},
		Audio: AudioFacts{LUFS: -16.2, MeanVolume: -22.0, Envelope: []float64{0.4, 0.6}},
	}
}

func TestValidFactsPasses(t *testing.T) {
	f := validFacts()
	if err := f.Validate(); err != nil {
		t.Fatalf("expected valid facts, got %v", err)
	}
}

func TestJSONRoundTrip(t *testing.T) {
	f := validFacts()
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var back Facts
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if err := back.Validate(); err != nil {
		t.Fatalf("round-tripped facts invalid: %v", err)
	}
}

func TestRejectsBadFacts(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Facts)
	}{
		{"zero duration", func(f *Facts) { f.Meta.Duration = 0 }},
		{"word past end", func(f *Facts) { f.Transcript.Words[0].End = 99 }},
		{"inverted word", func(f *Facts) { f.Transcript.Words[0].Start, f.Transcript.Words[0].End = 2, 1 }},
		{"bad voice interval", func(f *Facts) { f.Voice[0].End = f.Voice[0].Start }},
		{"face conf >1", func(f *Facts) { f.Face.Samples[0].Confidence = 1.5 }},
		{"face t out", func(f *Facts) { f.Face.Samples[0].T = 50 }},
		{"unknown scene", func(f *Facts) { f.Scenes[0].Type = "underwater" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := validFacts()
			tc.mutate(&f)
			if err := f.Validate(); err == nil {
				t.Fatal("expected validation error, got nil")
			}
		})
	}
}
