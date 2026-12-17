package jobs

import (
	"os"
	"path/filepath"
	"testing"

	"creatorscut/internal/store"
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
