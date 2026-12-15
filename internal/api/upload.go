package api

import (
	"net/http"
	"strconv"

	"creatorscut/internal/upload"
)

// createUpload starts a chunked upload session.
func (s *Server) createUpload(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Filename string `json:"filename"`
		Size     int64  `json:"size"`
	}
	if err := decode(r, &body); err != nil {
		fail(w, 400, "invalid request body")
		return
	}
	sess, err := s.Uploads.Create(r.PathValue("id"), body.Filename, body.Size)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	respond(w, 201, sess, "upload created")
}

// getUpload returns session state — the client's resume check.
func (s *Server) getUpload(w http.ResponseWriter, r *http.Request) {
	sess, err := s.Uploads.Get(r.PathValue("uid"))
	if err != nil {
		fail(w, 404, "upload not found")
		return
	}
	respond(w, 200, sess, "")
}

// putChunk stores one raw-body chunk at the given index.
func (s *Server) putChunk(w http.ResponseWriter, r *http.Request) {
	idx, err := strconv.Atoi(r.PathValue("idx"))
	if err != nil {
		fail(w, 400, "invalid chunk index")
		return
	}
	// Bound the body: a chunk may not exceed the negotiated size.
	r.Body = http.MaxBytesReader(w, r.Body, upload.ChunkSizeBytes+4096)
	sess, err := s.Uploads.PutChunk(r.PathValue("uid"), idx, r.Body)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	respond(w, 200, map[string]any{
		"received":     sess.Received,
		"completed":    sess.Completed,
		"total_chunks": sess.TotalChunks(),
	}, "chunk stored")
}

// completeUpload assembles parts into the final source file.
func (s *Server) completeUpload(w http.ResponseWriter, r *http.Request) {
	sess, err := s.Uploads.Complete(r.PathValue("uid"))
	if err != nil {
		fail(w, 409, err.Error())
		return
	}
	respond(w, 200, map[string]string{
		"source_path": sess.SourcePath,
		"filename":    sess.Filename,
	}, "upload complete")
}
