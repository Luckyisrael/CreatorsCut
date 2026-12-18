package jobs

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"creatorscut/internal/store"
	"creatorscut/workers/render"
)

// API jobs must only touch footage inside the data dir — an arbitrary
// server path from a client is a traversal hole the moment auth lands.
func TestCreateJobRejectsOutsideSource(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := store.New(filepath.Join(dataDir, "store"))
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(st, dataDir)

	outside := filepath.Join(root, "outside.mp4")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.CreateJob("p1", outside); err == nil {
		t.Fatal("expected rejection of source outside data dir")
	}

	inside := filepath.Join(dataDir, "clip.mp4")
	if err := os.WriteFile(inside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := m.CreateJob("p1", inside); err != nil {
		t.Fatalf("source inside data dir rejected: %v", err)
	}
}

// Cache keys must be stable for identical inputs and change when the
// plan changes — that is what makes a re-render hit provably safe.
func TestRenderCacheKeyStable(t *testing.T) {
	src := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(src, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	k1 := renderCacheKey([]byte("plan-a"), src, "draft", "")
	k2 := renderCacheKey([]byte("plan-a"), src, "draft", "")
	if k1 != k2 {
		t.Fatalf("unstable key: %s vs %s", k1, k2)
	}
	if k3 := renderCacheKey([]byte("plan-b"), src, "draft", ""); k3 == k1 {
		t.Fatal("key did not change when plan changed")
	}
	if k4 := renderCacheKey([]byte("plan-a"), src, "delivery", ""); k4 == k1 {
		t.Fatal("key did not change when quality changed")
	}
}

// Live wiring proof for the diversity QA check: a rendered job whose
// predecessor had scenes must carry device_diversity in qa.json and
// diversity_similarity_prev in plan-metrics.json. The LLM planner is
// disabled (baseline plan) so this needs no API quota; the previous
// job is seeded with a scenes plan. Gated: CREATORSCUT_LIVE=1 (needs
// ffmpeg + analyze sidecars on PATH/env, runs ingest/analyze/render).
func TestLiveDiversityCheckInQA(t *testing.T) {
	if os.Getenv("CREATORSCUT_LIVE") != "1" {
		t.Skip("set CREATORSCUT_LIVE=1 to run the live jobs pipeline test")
	}
	t.Setenv("LLM_PROFILE", "")
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("GROQ_API_KEY", "")

	root := t.TempDir()
	st, err := store.New(filepath.Join(root, "store"))
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(st, root)
	srcBytes, err := os.ReadFile(filepath.Join("..", "..", "testdata", "vertical_short.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "clip.mp4")
	if err := os.WriteFile(src, srcBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	proj, err := m.CreateProject("live-diversity")
	if err != nil {
		t.Fatal(err)
	}

	// Seed a previous done job carrying a scenes plan.
	prev, err := m.CreateJob(proj.ID, src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(prev.OutDir, 0o755); err != nil {
		t.Fatal(err)
	}
	seedPlan := `{"meta":{"type":"talking_head_reel","version":2,"outputs":[{"aspect":"9:16","width":1080,"height":1920}]},"scenes":[{"kind":"footage","src":"clip.mp4","in":0,"out":4,"speed":1,"layout":"full","audio":"voice_full"},{"kind":"card","component":"list_card","text":"KEY","items":["one"],"dur":2},{"kind":"footage","src":"clip.mp4","in":4,"out":8,"speed":1,"layout":"full","audio":"voice_full"}]}`
	if err := os.WriteFile(filepath.Join(prev.OutDir, "plan.json"), []byte(seedPlan), 0o644); err != nil {
		t.Fatal(err)
	}
	prev.Status = StatusDone
	if err := m.Store.Save("job", prev.ID, prev); err != nil {
		t.Fatal(err)
	}

	j, err := m.CreateJob(proj.ID, src)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	m.Run(ctx, j)
	if _, err := m.Approve(ctx, j.ID); err != nil {
		t.Fatalf("approve: %v (status after run may not be awaiting_approval)", err)
	}
	deadline := time.Now().Add(6 * time.Minute)
	for {
		got, err := m.GetJob(j.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status == StatusDone {
			break
		}
		if got.Status == StatusFailed {
			t.Fatalf("job failed: %s", got.Error)
		}
		if time.Now().After(deadline) {
			t.Fatalf("job stuck at status %s", got.Status)
		}
		time.Sleep(2 * time.Second)
	}

	qaBytes, err := os.ReadFile(filepath.Join(j.OutDir, "qa.json"))
	if err != nil {
		t.Fatal(err)
	}
	var qa map[string][]render.CheckResult
	if err := json.Unmarshal(qaBytes, &qa); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range qa["_plan"] {
		if c.Name == "device_diversity" {
			found = true
		}
	}
	if !found {
		t.Fatalf("qa.json _plan checks missing device_diversity: %+v", qa["_plan"])
	}
	metricsBytes, err := os.ReadFile(filepath.Join(j.OutDir, "plan-metrics.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(metricsBytes), "diversity_similarity_prev") {
		t.Fatalf("plan-metrics.json missing diversity_similarity_prev: %s", metricsBytes)
	}
}
