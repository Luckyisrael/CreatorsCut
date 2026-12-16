// Package api exposes the CreatorsCut control plane over HTTP/JSON.
// Every response uses the {success,data,message} envelope (AGENTS.md).
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"creatorscut/internal/jobs"
	"creatorscut/internal/upload"
)

// envelope is the universal response shape.
type envelope struct {
	Success bool   `json:"success"`
	Data    any    `json:"data"`
	Message string `json:"message,omitempty"`
}

// Server holds dependencies for handlers.
type Server struct {
	Jobs    *jobs.Manager
	Uploads *upload.Service
	Mux     *http.ServeMux
}

func NewServer(m *jobs.Manager, up *upload.Service) *Server {
	s := &Server{Jobs: m, Uploads: up, Mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) routes() {
	s.Mux.HandleFunc("GET /health", s.health)
	s.Mux.HandleFunc("POST /projects", s.createProject)
	s.Mux.HandleFunc("GET /projects/{id}/jobs", s.listJobs)
	s.Mux.HandleFunc("POST /projects/{id}/jobs", s.createJob)
	s.Mux.HandleFunc("POST /projects/{id}/promo", s.createPromo)
	s.Mux.HandleFunc("GET /jobs/{id}", s.getJob)
	s.Mux.HandleFunc("GET /jobs/{id}/plan", s.getPlan)
	s.Mux.HandleFunc("GET /jobs/{id}/facts", s.getFacts)
	s.Mux.HandleFunc("POST /jobs/{id}/approve", s.approveJob)
	s.Mux.HandleFunc("POST /jobs/{id}/reject", s.rejectJob)
	s.Mux.HandleFunc("GET /jobs/{id}/review", s.getReview)
	s.Mux.HandleFunc("GET /jobs/{id}/thumb/{name}", s.getThumb)
	s.Mux.HandleFunc("GET /jobs/{id}/story/{name}", s.getStory)
	s.Mux.HandleFunc("GET /jobs/{id}/video", s.getVideo)
	s.Mux.HandleFunc("GET /jobs/{id}/videos", s.listVideos)
	s.Mux.HandleFunc("POST /projects/{id}/uploads", s.createUpload)
	s.Mux.HandleFunc("GET /projects/{id}/uploads/{uid}", s.getUpload)
	s.Mux.HandleFunc("PUT /projects/{id}/uploads/{uid}/chunks/{idx}", s.putChunk)
	s.Mux.HandleFunc("POST /projects/{id}/uploads/{uid}/complete", s.completeUpload)
	s.Mux.HandleFunc("POST /devices", s.registerDevice)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Mux.ServeHTTP(w, r)
}

func respond(w http.ResponseWriter, status int, data any, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{Success: status < 400, Data: data, Message: msg})
}

func fail(w http.ResponseWriter, status int, msg string) {
	respond(w, status, nil, msg)
}

func decode(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]string{"status": "ok"}, "")
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decode(r, &body); err != nil || body.Name == "" {
		fail(w, 400, "name is required")
		return
	}
	p, err := s.Jobs.CreateProject(body.Name)
	if err != nil {
		fail(w, 500, "could not create project")
		return
	}
	respond(w, 201, p, "project created")
}

func (s *Server) createJob(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	var body struct {
		SourcePath string `json:"source_path"`
	}
	if err := decode(r, &body); err != nil || body.SourcePath == "" {
		fail(w, 400, "source_path is required")
		return
	}
	j, err := s.Jobs.CreateJob(projectID, body.SourcePath)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	go s.Jobs.Run(context.Background(), j)
	respond(w, 202, j, "job queued")
}

// createPromo registers an ad/promo job: script narration + optional
// product assets (server-local paths or dirs), no source footage.
func (s *Server) createPromo(w http.ResponseWriter, r *http.Request) {
	projectID := r.PathValue("id")
	var body struct {
		Script string   `json:"script"`
		Voice  string   `json:"voice"`
		Assets []string `json:"assets"`
	}
	if err := decode(r, &body); err != nil || body.Script == "" {
		fail(w, 400, "script is required")
		return
	}
	j, err := s.Jobs.CreatePromo(projectID, body.Script, body.Voice, body.Assets)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	go s.Jobs.Run(context.Background(), j)
	respond(w, 202, j, "promo job queued")
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	ids, err := s.Jobs.Store.List("job")
	if err != nil {
		fail(w, 500, "could not list jobs")
		return
	}
	projectID := r.PathValue("id")
	var items []*jobs.Job
	for _, id := range ids {
		j, err := s.Jobs.GetJob(id)
		if err == nil && j.ProjectID == projectID {
			items = append(items, j)
		}
	}
	respond(w, 200, map[string]any{"items": items}, "")
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	j, err := s.Jobs.GetJob(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "job not found")
		return
	}
	respond(w, 200, j, "")
}

func (s *Server) getPlan(w http.ResponseWriter, r *http.Request) {
	s.artifact(w, r, "plan.json")
}

func (s *Server) getFacts(w http.ResponseWriter, r *http.Request) {
	s.artifact(w, r, "facts.json")
}

// artifact serves a JSON artifact produced by the pipeline.
func (s *Server) artifact(w http.ResponseWriter, r *http.Request, name string) {
	j, err := s.Jobs.GetJob(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "job not found")
		return
	}
	path := filepath.Join(j.OutDir, name)
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fail(w, 404, name+" not ready yet")
			return
		}
		fail(w, 500, "could not read artifact")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	_, _ = w.Write(b)
}

func (s *Server) approveJob(w http.ResponseWriter, r *http.Request) {
	// Detached context: render outlives the HTTP request.
	j, err := s.Jobs.Approve(context.Background(), r.PathValue("id"))
	if err != nil {
		fail(w, 409, err.Error())
		return
	}
	respond(w, 200, j, "approved — rendering")
}

func (s *Server) getVideo(w http.ResponseWriter, r *http.Request) {
	j, err := s.Jobs.GetJob(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "job not found")
		return
	}
	// Explicit file or aspect pick, else preview.mp4, else first render.
	name := r.URL.Query().Get("file")
	if name == "" {
		if a := r.URL.Query().Get("aspect"); a != "" {
			name = "render-" + strings.ReplaceAll(a, ":", "x") + ".mp4"
		} else {
			name = "preview.mp4"
		}
	}
	name = filepath.Base(name) // no traversal
	path := filepath.Join(j.OutDir, name)
	if _, err := os.Stat(path); err != nil {
		matches, _ := filepath.Glob(filepath.Join(j.OutDir, "render-*.mp4"))
		if len(matches) == 0 {
			fail(w, 404, "video not ready")
			return
		}
		path = matches[0]
	}
	w.Header().Set("Content-Type", "video/mp4")
	http.ServeFile(w, r, path)
}

// listVideos returns every rendered output for a job.
func (s *Server) listVideos(w http.ResponseWriter, r *http.Request) {
	j, err := s.Jobs.GetJob(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "job not found")
		return
	}
	matches, _ := filepath.Glob(filepath.Join(j.OutDir, "*.mp4"))
	var items []string
	for _, m := range matches {
		items = append(items, "/jobs/"+j.ID+"/video?file="+filepath.Base(m))
	}
	respond(w, 200, map[string]any{"items": items}, "")
}
