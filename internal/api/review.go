package api

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"

	"creatorscut/internal/notify"
)

// getReview serves the plan-review payload for the approval UI.
func (s *Server) getReview(w http.ResponseWriter, r *http.Request) {
	j, err := s.Jobs.GetJob(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "job not found")
		return
	}
	rev, err := s.Jobs.Review(j)
	if err != nil {
		fail(w, 404, err.Error())
		return
	}
	respond(w, 200, rev, "")
}

var thumbName = regexp.MustCompile(`^seg-\d{3}\.jpg$`)

// getThumb serves a cached segment poster frame.
func (s *Server) getThumb(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !thumbName.MatchString(name) {
		fail(w, 400, "invalid thumb name")
		return
	}
	j, err := s.Jobs.GetJob(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "job not found")
		return
	}
	path, err := s.Jobs.ThumbPath(j, thumbIndex(name))
	if err != nil {
		fail(w, 404, "thumb not found")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeFile(w, r, path)
}

func thumbIndex(name string) int {
	var n int
	_, _ = fmt.Sscanf(name, "seg-%d.jpg", &n)
	return n
}

var storyName = regexp.MustCompile(`^scene-\d{3}\.png$`)

// getStory serves a cached storyboard frame (scene plans).
func (s *Server) getStory(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !storyName.MatchString(name) {
		fail(w, 400, "invalid story name")
		return
	}
	j, err := s.Jobs.GetJob(r.PathValue("id"))
	if err != nil {
		fail(w, 404, "job not found")
		return
	}
	var n int
	_, _ = fmt.Sscanf(name, "scene-%d.png", &n)
	path, err := s.Jobs.StoryPath(j, n)
	if err != nil {
		fail(w, 404, "storyboard not found")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	http.ServeFile(w, r, path)
}

// rejectJob marks an awaiting_approval job rejected — terminal.
func (s *Server) rejectJob(w http.ResponseWriter, r *http.Request) {
	j, err := s.Jobs.Reject(r.PathValue("id"))
	if err != nil {
		fail(w, 409, err.Error())
		return
	}
	respond(w, 200, j, "rejected")
}

// registerDevice stores a push token for later notification delivery.
func (s *Server) registerDevice(w http.ResponseWriter, r *http.Request) {
	var d notify.Device
	if err := decode(r, &d); err != nil || d.Token == "" {
		fail(w, 400, "token is required")
		return
	}
	if d.Platform != "ios" && d.Platform != "android" && d.Platform != "web" {
		fail(w, 400, "platform must be ios|android|web")
		return
	}
	sum := sha256.Sum256([]byte(d.Token))
	id := "d_" + hex.EncodeToString(sum[:])[:16]
	if err := s.Jobs.Store.Save("device", id, d); err != nil {
		fail(w, 500, "could not register device")
		return
	}
	respond(w, 201, map[string]string{"id": id}, "device registered")
}
