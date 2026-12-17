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
