package plan

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
)

func testFacts() *facts.Facts {
	return &facts.Facts{
		Meta: facts.Meta{Duration: 10, FPS: 30, Width: 720, Height: 1280, HasAudio: true},
		Transcript: facts.Transcript{Words: []facts.Word{
			{Text: "hello", Start: 0.5, End: 0.9},
			{Text: "world", Start: 0.9, End: 1.4},
		}},
		Voice: []facts.Interval{{Start: 0.4, End: 9.5}},
	}
}

func testParams() Params {
	return Params{SrcKey: "mezz.mp4", Aspect: "9:16", CaptionSt: "clean", CaptionOn: true}
}

func goodPlanJSON() string {
	return `{"meta":{"type":"talking_head_reel","version":1,"outputs":[{"aspect":"9:16","width":1080,"height":1920}]},"timeline":{"segments":[{"src":"mezz.mp4","in":0.4,"out":9.5,"speed":1.0,"reason":"voice"}]},"captions":{"style":"clean","mode":"word_by_word"},"audio":{"voice_cleanup":true}}`
}

func anthropicServer(t *testing.T, replies ...string) *httptest.Server {
	t.Helper()
	i := 0
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if i < len(replies) {
			text := replies[i]
			i++
			json.NewEncoder(w).Encode(map[string]any{
				"content": []map[string]string{{"text": text}},
			})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"content": []map[string]string{{"text": goodPlanJSON()}},
		})
	}))
}

func TestLLMGenerateAnthropic(t *testing.T) {
	srv := anthropicServer(t)
	defer srv.Close()
	cfg := &LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m", Style: "anthropic"}
	p, err := cfg.Generate(context.Background(), testFacts(), testParams(), "doctrine")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("plan invalid: %v", err)
	}
	if len(p.Timeline.Segments) != 1 {
		t.Fatalf("expected 1 segment, got %d", len(p.Timeline.Segments))
	}
}

func TestLLMRetriesOnBadJSON(t *testing.T) {
	srv := anthropicServer(t, "not json at all", "```json\n"+goodPlanJSON()+"\n```")
	defer srv.Close()
	cfg := &LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m", Style: "anthropic"}
	p, err := cfg.Generate(context.Background(), testFacts(), testParams(), "")
	if err != nil {
		t.Fatalf("generate after retry: %v", err)
	}
	if p.Meta.Type != "talking_head_reel" {
		t.Fatalf("bad plan type %q", p.Meta.Type)
	}
}

func TestLLMOpenAIStyle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": goodPlanJSON()}},
			},
		})
	}))
	defer srv.Close()
	cfg := &LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m", Style: "openai"}
	p, err := cfg.Generate(context.Background(), testFacts(), testParams(), "")
	if err != nil {
		t.Fatalf("openai generate: %v", err)
	}
	if p.Captions == nil {
		t.Fatal("expected captions in plan")
	}
}

func TestParsePlanStripsFences(t *testing.T) {
	p, err := parsePlan("Here is the plan:\n```json\n" + goodPlanJSON() + "\n```\nDone.")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p.Meta.Version != 1 {
		t.Fatalf("bad parse: %+v", p.Meta)
	}
}

func TestBaselineStillWorks(t *testing.T) {
	f := testFacts()
	f.Voice = []facts.Interval{{Start: 0.4, End: 9.5}}
	f.Audio.Envelope = []float64{0.1, 0.5, 0.9}
	p, err := Baseline(f, testParams())
	if err != nil {
		t.Fatalf("baseline: %v", err)
	}
	if p.Meta.Type != "talking_head_reel" {
		t.Fatal("baseline type wrong")
	}
	_ = ir.Plan{} // keep ir import if unused elsewhere
}

func TestScenePromptRequiresPhraseListItems(t *testing.T) {
	prompt := buildScenePrompt([]byte("{}"), testParams(), "")
	if !strings.Contains(prompt, "complete phrases") {
		t.Fatal("scene prompt missing phrase-items rule")
	}
	if !strings.Contains(prompt, "Never invent facts") {
		t.Fatal("scene prompt missing anti-fabrication rule")
	}
	pp := testParams()
	pp.Promo = true
	pp.Script = "test script"
	promo := buildPromoPrompt([]byte("{}"), pp, "")
	if !strings.Contains(promo, "Never invent facts") {
		t.Fatal("promo prompt missing anti-fabrication rule")
	}
}

// The deterministic floor now speaks scenes: alternating footage and
// caption-band composites, so a fallback plan still looks directed.
func TestBaselineEmitsScenes(t *testing.T) {
	f := testFacts()
	f.Voice = []facts.Interval{{Start: 0.4, End: 4.5}, {Start: 6.0, End: 9.5}}
	f.Transcript.Words = append(f.Transcript.Words,
		facts.Word{Text: "again", Start: 6.0, End: 6.4},
		facts.Word{Text: "now", Start: 6.4, End: 6.8})
	p, err := Baseline(f, testParams())
	if err != nil {
		t.Fatalf("baseline: %v", err)
	}
	if len(p.Scenes) == 0 {
		t.Fatal("baseline emitted no scenes")
	}
	hasComposite := false
	for _, s := range p.Scenes {
		if s.Kind == ir.SceneComposite && s.Component == "caption_band" {
			hasComposite = true
		}
	}
	if !hasComposite {
		t.Fatalf("baseline scenes missing caption_band composite: %+v", p.Scenes)
	}
}

// The baseline floor cuts filler intervals out of kept ranges.
func TestBaselineCutsFillers(t *testing.T) {
	f := testFacts()
	f.Voice = []facts.Interval{{Start: 0, End: 6}}
	f.Fillers = []facts.Interval{{Start: 2.0, End: 2.4}}
	f.Transcript.Words = []facts.Word{
		{Text: "hello", Start: 0.2, End: 0.6},
		{Text: "um", Start: 2.0, End: 2.4},
		{Text: "world", Start: 2.5, End: 3.0},
	}
	p, err := Baseline(f, testParams())
	if err != nil {
		t.Fatalf("baseline: %v", err)
	}
	for _, s := range p.FootageSegments() {
		if s.In < 2.4 && s.Out > 2.0 {
			t.Fatalf("segment %v-%v overlaps filler interval", s.In, s.Out)
		}
	}
}

// The Groq preset is the Qwen vision-capable model at temp 0.6 unless
// env overrides say otherwise.
func TestFromEnvGroqQwenDefaults(t *testing.T) {
	t.Setenv("LLM_PROFILE", "groq")
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("GROQ_API_KEY", "test-key")
	t.Setenv("LLM_MODEL", "")
	t.Setenv("LLM_BASE_URL", "")
	t.Setenv("LLM_STYLE", "")
	t.Setenv("LLM_TEMPERATURE", "")
	cfg := FromEnv()
	if cfg == nil {
		t.Fatal("expected config for groq profile with key set")
	}
	if cfg.Model != "qwen/qwen3.8-27b" {
		t.Fatalf("model = %q, want qwen/qwen3.8-27b", cfg.Model)
	}
	if cfg.Temperature != 0.6 {
		t.Fatalf("temperature = %v, want 0.6 default", cfg.Temperature)
	}
	if cfg.MaxTokens != 16384 {
		t.Fatalf("maxTokens = %d, want 16384 (qwen cap)", cfg.MaxTokens)
	}
}

// Provenance hashes must be stable for identical inputs and change when
// the facts change — that is what makes a stored plan reproducible.
func TestComputeProvenanceStable(t *testing.T) {
	f := testFacts()
	pp := testParams()
	pp.Scenes = true
	a := ComputeProvenance(f, pp, "doctrine", "m", 0.6, "llm")
	b := ComputeProvenance(f, pp, "doctrine", "m", 0.6, "llm")
	if a.PromptSHA256 != b.PromptSHA256 || a.FactsSHA256 != b.FactsSHA256 {
		t.Fatalf("hashesunstable:\n%+v\n%+v", a, b)
	}
	f.Transcript.Words[0].Text = "changed"
	c := ComputeProvenance(f, pp, "doctrine", "m", 0.6, "llm")
	if c.FactsSHA256 == a.FactsSHA256 {
		t.Fatal("facts hash did not change when facts changed")
	}
}

// Two-pass flow: brief outline (2 beats -> 2 chapters by the 30s span
// rule) then one fragment per chapter; overlays get output offsets
// applied during assembly.
func TestGenerateTwoPass(t *testing.T) {
	outline := `{"brief":"warm teaching reel; open on claim; signature device: typed cards","signature_device":"typed","grade":"bright natural","brand_kit":"default","music":"bed-01","beats":[{"id":1,"start":0,"end":20,"intent":"hook","device":"footage"},{"id":2,"start":20,"end":40,"intent":"list","device":"card"}]}`
	frag1 := `{"scenes":[{"kind":"footage","src":"x","in":0,"out":10,"speed":1,"layout":"full","audio":"voice_full","reason":"hook"}],"overlays":[{"at":1,"type":"lower_third","text":"HOOK","dur":1.5}]}`
	frag2 := `{"scenes":[{"kind":"card","component":"list_card","text":"KEY","items":["one two"],"dur":3,"reason":"steps"}],"overlays":[{"at":0.5,"type":"lower_third","text":"LIST","dur":1.5}]}`
	srv := anthropicServer(t, outline, frag1, frag2)
	defer srv.Close()
	cfg := &LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m", Style: "anthropic"}
	pp := testParams()
	pp.Scenes = true
	pp.TwoPass = true
	p, err := cfg.GenerateTwoPass(context.Background(), testFacts(), pp, "brief doctrine", "scenes doctrine")
	if err != nil {
		t.Fatalf("two-pass: %v", err)
	}
	if p.Meta.Brief == "" {
		t.Fatal("brief missing from assembled plan")
	}
	if len(p.Scenes) != 2 {
		t.Fatalf("expected 2 assembled scenes, got %d (%+v)", len(p.Scenes), p.Scenes)
	}
	if len(p.Overlays) != 2 || p.Overlays[1].At != 10.5 {
		t.Fatalf("overlay offset wrong: %+v", p.Overlays)
	}
	if p.Audio == nil || p.Audio.Music != "bed-01" {
		t.Fatalf("music not carried from outline: %+v", p.Audio)
	}
}

// The vision critic sends frames as image_url parts and parses
// structured scene-keyed issues.
func TestCritiqueParsesVisionIssues(t *testing.T) {
	var sawImage bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sawImage = strings.Contains(string(body), "image_url")
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"issues\":[{\"scene_id\":2,\"code\":\"face_covered\",\"message\":\"caption over mouth\"}]}"}}]}`))
	}))
	defer srv.Close()
	cfg := &LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m", Style: "openai", Temperature: 0.6, MaxTokens: 16384}
	img := filepath.Join(t.TempDir(), "frame.png")
	if err := os.WriteFile(img, []byte("fake-png-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	issues, err := cfg.Critique(context.Background(), "test brief", []string{img})
	if err != nil {
		t.Fatalf("critique: %v", err)
	}
	if !sawImage {
		t.Fatal("request did not contain image_url parts")
	}
	if len(issues) != 1 || issues[0].SceneID != 2 || issues[0].Code != "face_covered" {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

// When every chapter fails range validation, GenerateTwoPass must fall
// back to single-pass Generate — not error out to the baseline planner.
func TestTwoPassFallsBackToSinglePass(t *testing.T) {
	outline := `{"brief":"warm teaching reel","signature_device":"typed","beats":[{"id":0,"start":0,"end":20,"intent":"hook","device":"footage"}]}`
	badChapter := `{"scenes":[{"kind":"footage","src":"x","in":500,"out":510,"speed":1,"layout":"full","audio":"voice_full","reason":"bad range"}]}`
	var sawChapter bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		content := goodPlanJSON()
		switch {
		case strings.Contains(string(body), "directing chapter"):
			sawChapter = true
			content = badChapter
		case strings.Contains(string(body), "brief doctrine"):
			content = outline
		}
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
		w.Write(b)
	}))
	defer srv.Close()
	cfg := &LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m", Style: "openai", Temperature: 0.6, MaxTokens: 16384}
	pp := testParams()
	pp.Scenes = true
	pp.TwoPass = true
	p, err := cfg.GenerateTwoPass(context.Background(), testFacts(), pp, "brief doctrine", "scenes doctrine")
	if err != nil {
		t.Fatalf("two-pass fallback: %v", err)
	}
	if !sawChapter {
		t.Fatal("chapter pass never attempted")
	}
	if len(p.Scenes) == 0 {
		t.Fatal("fallback plan has no scenes")
	}
}
