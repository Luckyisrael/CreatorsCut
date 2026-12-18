package plan

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"creatorscut/pkg/ir"
)

func reviseBasePlan() *ir.Plan {
	return &ir.Plan{
		Meta: ir.Meta{Type: "talking_head_reel", Version: ir.PlanVersion,
			Outputs: []ir.Output{{Aspect: "9:16", Width: 1080, Height: 1920}}},
		Scenes: []ir.Scene{
			{Kind: ir.SceneFootage, Src: "mezz.mp4", In: 0, Out: 10, Speed: 1, Layout: ir.LayoutFull, Audio: ir.AudioVoiceFull, Reason: "hook"},
			{Kind: ir.SceneCard, Component: "list_card", Text: "OLD TITLE", Items: []string{"one two"}, Dur: 3, Reason: "steps"},
			{Kind: ir.SceneFootage, Src: "mezz.mp4", In: 10, Out: 20, Speed: 1, Layout: ir.LayoutFull, Audio: ir.AudioVoiceFull, Reason: "close"},
		},
	}
}

func reviseServer(t *testing.T, content string, sawPrompt *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if sawPrompt != nil {
			*sawPrompt = string(body)
		}
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
		w.Write(b)
	}))
}

func TestReviseScenesSurgical(t *testing.T) {
	base := reviseBasePlan()
	if err := base.Validate(); err != nil {
		t.Fatalf("base plan invalid: %v", err)
	}
	var prompt string
	content := `{"replacements":{"1":[{"kind":"card","component":"list_card","text":"NEW TITLE","items":["one two"],"dur":3,"reason":"fixed"}]}}`
	srv := reviseServer(t, content, &prompt)
	defer srv.Close()
	cfg := &LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m", Style: "openai", Temperature: 0.6, MaxTokens: 16384}
	out, err := cfg.ReviseScenes(context.Background(), testFacts(), testParams(), "doctrine", base,
		[]CritiqueIssue{{SceneID: 1, Code: "text_overflow", Message: "title too long"}})
	if err != nil {
		t.Fatalf("revise: %v", err)
	}
	if !strings.Contains(prompt, "OLD TITLE") || !strings.Contains(prompt, "title too long") {
		t.Fatalf("prompt missing scene/issue context")
	}
	if len(out.Scenes) != 3 {
		t.Fatalf("scenes=%d want 3", len(out.Scenes))
	}
	if out.Scenes[1].Text != "NEW TITLE" {
		t.Fatalf("scene1 not replaced: %+v", out.Scenes[1])
	}
	if !reflect.DeepEqual(out.Scenes[0], base.Scenes[0]) || !reflect.DeepEqual(out.Scenes[2], base.Scenes[2]) {
		t.Fatal("untouched scenes must be preserved verbatim")
	}
}

func TestReviseScenesCarriesFootageSrc(t *testing.T) {
	base := reviseBasePlan()
	content := `{"replacements":{"0":[{"kind":"footage","in":0,"out":10,"speed":1,"layout":"full","audio":"voice_full","reason":"fixed"}]}}`
	srv := reviseServer(t, content, nil)
	defer srv.Close()
	cfg := &LLMConfig{BaseURL: srv.URL, APIKey: "k", Model: "m", Style: "openai", Temperature: 0.6, MaxTokens: 16384}
	out, err := cfg.ReviseScenes(context.Background(), testFacts(), testParams(), "doctrine", base,
		[]CritiqueIssue{{SceneID: 0, Code: "dead_frame", Message: "boring"}})
	if err != nil {
		t.Fatalf("revise: %v", err)
	}
	if out.Scenes[0].Src != "mezz.mp4" {
		t.Fatalf("replacement footage src=%q want carried from original", out.Scenes[0].Src)
	}
}
