// Package upload implements chunked, resumable footage uploads. Chunks are
// stored as parts under dir; Complete assembles them into a single file the
// job pipeline can ingest. Re-sending a chunk index overwrites — uploads are
// idempotent by design.
package upload

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"creatorscut/internal/store"
)

// ChunkSizeBytes is the negotiated part size (8 MiB).
const ChunkSizeBytes = 8 << 20

// MaxUploadBytes caps a single footage upload (4 GiB).
const MaxUploadBytes = 4 << 30

// Session tracks one in-flight upload.
type Session struct {
	ID         string    `json:"id"`
	ProjectID  string    `json:"project_id"`
	Filename   string    `json:"filename"`
	Size       int64     `json:"size"`
	ChunkSize  int       `json:"chunk_size"`
	Received   []int     `json:"received"`
	Completed  bool      `json:"completed"`
	SourcePath string    `json:"source_path,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Service persists sessions via Store and parts on disk.
type Service struct {
	store *store.Store
	dir   string // root for part files + assembled videos
	mu    sync.Mutex
}

func New(st *store.Store, dir string) (*Service, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Service{store: st, dir: dir}, nil
}

func (s *Service) partsDir(id string) string {
	return filepath.Join(s.dir, id, "parts")
}

// Create registers an upload session. totalSize is the full file size in
// bytes; the client learns the chunk size and index layout from the reply.
func (s *Service) Create(projectID, filename string, totalSize int64) (*Session, error) {
	if totalSize <= 0 || totalSize > MaxUploadBytes {
		return nil, fmt.Errorf("invalid size %d", totalSize)
	}
	if filename == "" || filepath.Base(filename) != filename {
		return nil, fmt.Errorf("invalid filename %q", filename)
	}
	now := time.Now().UTC()
	sess := &Session{
		ID:        fmt.Sprintf("u_%d", now.UnixNano()),
		ProjectID: projectID,
		Filename:  filename,
		Size:      totalSize,
		ChunkSize: ChunkSizeBytes,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.store.Save("upload", sess.ID, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// Get loads a session.
func (s *Service) Get(id string) (*Session, error) {
	var sess Session
	if err := s.store.Load("upload", id, &sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

// PutChunk writes one part. idx must be within [0, totalChunks).
func (s *Service) PutChunk(id string, idx int, r io.Reader) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	if sess.Completed {
		return nil, fmt.Errorf("upload already completed")
	}
	total := sess.TotalChunks()
	if idx < 0 || idx >= total {
		return nil, fmt.Errorf("chunk index %d out of range 0..%d", idx, total-1)
	}
	if err := os.MkdirAll(s.partsDir(id), 0o755); err != nil {
		return nil, err
	}
	part := filepath.Join(s.partsDir(id), fmt.Sprintf("part-%06d", idx))
	f, err := os.Create(part)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := io.Copy(f, r); err != nil {
		return nil, fmt.Errorf("write chunk: %w", err)
	}
	seen := map[int]bool{}
	for _, r := range sess.Received {
		seen[r] = true
	}
	if !seen[idx] {
		sess.Received = append(sess.Received, idx)
	}
	sess.UpdatedAt = time.Now().UTC()
	if err := s.store.Save("upload", sess.ID, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// Complete assembles all parts into the final file and returns its path.
// Fails if any part is missing — the client re-sends gaps then retries.
func (s *Service) Complete(id string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	if sess.Completed {
		return sess, nil // idempotent: return the assembled path again
	}
	total := sess.TotalChunks()
	if len(sess.Received) != total {
		return nil, fmt.Errorf("missing chunks: have %d of %d", len(sess.Received), total)
	}
	final := filepath.Join(s.dir, id, filepath.Base(sess.Filename))
	out, err := os.Create(final)
	if err != nil {
		return nil, err
	}
	for i := 0; i < total; i++ {
		part := filepath.Join(s.partsDir(id), fmt.Sprintf("part-%06d", i))
		pf, err := os.Open(part)
		if err != nil {
			out.Close()
			return nil, fmt.Errorf("missing part %d: %w", i, err)
		}
		_, err = io.Copy(out, pf)
		pf.Close()
		if err != nil {
			out.Close()
			return nil, fmt.Errorf("assemble part %d: %w", i, err)
		}
	}
	if err := out.Close(); err != nil {
		return nil, err
	}
	// Verify assembled size — a short/long file means a corrupt part.
	fi, err := os.Stat(final)
	if err != nil {
		return nil, err
	}
	if fi.Size() != sess.Size {
		os.Remove(final)
		return nil, fmt.Errorf("assembled size %d != declared %d", fi.Size(), sess.Size)
	}
	sess.Completed = true
	sess.SourcePath = final
	sess.UpdatedAt = time.Now().UTC()
	if err := s.store.Save("upload", sess.ID, sess); err != nil {
		return nil, err
	}
	return sess, nil
}

// TotalChunks is how many parts the file splits into.
func (s *Session) TotalChunks() int {
	return int((s.Size + int64(s.ChunkSize) - 1) / int64(s.ChunkSize))
}
