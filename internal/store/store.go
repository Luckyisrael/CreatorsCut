// Package store is a minimal JSON-file persistence layer for Phase 1
// local development. Production swaps this for Postgres behind the same
// interface — handlers never see the difference.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Store persists jobs and projects as JSON files under dir.
type Store struct {
	dir string
	mu  sync.Mutex
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) path(kind, id string) string {
	return filepath.Join(s.dir, kind+"_"+id+".json")
}

// Save writes v as JSON under kind/id.
func (s *Store) Save(kind, id string, v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path(kind, id), b, 0o644)
}

// Load reads kind/id into v. Returns os.ErrNotExist when absent.
func (s *Store) Load(kind, id string, v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.path(kind, id))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// List returns all ids of a kind.
func (s *Store) List(kind string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	matches, err := filepath.Glob(filepath.Join(s.dir, kind+"_*.json"))
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(matches))
	for _, m := range matches {
		base := filepath.Base(m)
		ids = append(ids, base[len(kind)+1:len(base)-5])
	}
	return ids, nil
}

var ErrNotFound = errors.New("not found")
