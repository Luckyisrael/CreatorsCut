// Package notify fans out job lifecycle events to device tokens. The
// Notifier interface is the seam: LogNotifier is the dev implementation;
// an FCM/APNs sender replaces it without touching jobs.
package notify

import (
	"context"
	"log"
)

// Notifier delivers a job status event. msg is human-safe.
type Notifier interface {
	Notify(ctx context.Context, jobID, status, msg string)
}

// LogNotifier prints events — the default until push credentials exist.
type LogNotifier struct{}

func (LogNotifier) Notify(_ context.Context, jobID, status, msg string) {
	log.Printf("notify job=%s status=%s %s", jobID, status, msg)
}

// Nop discards events.
type Nop struct{}

func (Nop) Notify(context.Context, string, string, string) {}

// Device is a registered push target.
type Device struct {
	Token     string `json:"token"`
	Platform  string `json:"platform"` // ios|android|web
	ProjectID string `json:"project_id,omitempty"`
}
