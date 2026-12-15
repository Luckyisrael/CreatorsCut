package jobs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
)

// ReviewSegment is one cut-list row for the approval UI: where it comes
// from, where it lands, why it was kept, and a poster frame.
type ReviewSegment struct {
	Index      int     `json:"index"`
	SrcIn      float64 `json:"src_in"`
	SrcOut     float64 `json:"src_out"`
	OutIn      float64 `json:"out_in"`
	OutOut     float64 `json:"out_out"`
	Duration   float64 `json:"duration"`
	Speed      float64 `json:"speed"`
	Reason     string  `json:"reason,omitempty"`
	Transition string  `json:"transition,omitempty"`
	ThumbURL   string  `json:"thumb_url"`
}

// Review is the plan-review payload the approval screen consumes.
type Review struct {
	JobID          string          `json:"job_id"`
	Status         string          `json:"status"`
	SourceDuration float64         `json:"source_duration"`
	OutputDuration float64         `json:"output_duration"`
	CaptionStyle   string          `json:"caption_style,omitempty"`
	CaptionOn      bool            `json:"captions"`
	Aspects        []string        `json:"aspects"`
	Segments       []ReviewSegment `json:"segments"`
	Overlays       []ir.Overlay    `json:"overlays,omitempty"`
	FactsSummary   FactsSummary    `json:"facts_summary"`
}

// FactsSummary is the "eyes" panel: what analysis found, compactly.
type FactsSummary struct {
	Words     int     `json:"words"`
	Silences  int     `json:"silences"`
	Scenes    int     `json:"scenes"`
	LUFS      float64 `json:"lufs"`
	FaceCover float64 `json:"face_coverage"`
}

// Review builds the approval payload for a job whose plan exists.
// Generates per-segment poster frames on first call, cached afterwards.
func (m *Manager) Review(j *Job) (*Review, error) {
	var p ir.Plan
	var f facts.Facts
	if err := readArtifact(j.OutDir, "plan.json", &p); err != nil {
		return nil, fmt.Errorf("plan not ready: %w", err)
	}
	if err := readArtifact(j.OutDir, "facts.json", &f); err != nil {
		return nil, fmt.Errorf("facts not ready: %w", err)
	}
	mezz, err := findMezzanine(j.WorkDir)
	if err != nil {
		return nil, err
	}
	if err := m.ensureThumbs(j, &p, mezz); err != nil {
		return nil, err
	}

	r := &Review{
		JobID: j.ID, Status: j.Status,
		SourceDuration: f.Meta.Duration,
		CaptionOn:      p.Captions != nil,
		Overlays:       p.Overlays,
		FactsSummary: FactsSummary{
			Words:    len(f.Transcript.Words),
			Silences: len(f.Silences),
			Scenes:   len(f.Scenes),
			LUFS:     f.Audio.LUFS,
		},
	}
	if p.Captions != nil {
		r.CaptionStyle = p.Captions.Style
	}
	for _, o := range p.Meta.Outputs {
		r.Aspects = append(r.Aspects, o.Aspect)
	}
	outT := 0.0
	for i, s := range p.FootageSegments() {
		sp := s.Speed
		if sp == 0 {
			sp = 1
		}
		dur := (s.Out - s.In) / sp
		r.Segments = append(r.Segments, ReviewSegment{
			Index:      i,
			SrcIn:      s.In,
			SrcOut:     s.Out,
			OutIn:      outT,
			OutOut:     outT + dur,
			Duration:   dur,
			Speed:      sp,
			Reason:     s.Reason,
			Transition: s.Transition,
			ThumbURL:   fmt.Sprintf("/jobs/%s/thumb/seg-%03d.jpg", j.ID, i),
		})
		outT += dur
	}
	r.OutputDuration = outT
	return r, nil
}

// ThumbPath resolves a cached poster frame for segment i.
func (m *Manager) ThumbPath(j *Job, i int) (string, error) {
	path := filepath.Join(j.OutDir, "thumbs", fmt.Sprintf("seg-%03d.jpg", i))
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("thumb not found")
	}
	return path, nil
}

// ensureThumbs extracts one poster frame per segment (source midpoint),
// skipping frames already on disk.
func (m *Manager) ensureThumbs(j *Job, p *ir.Plan, mezz string) error {
	dir := filepath.Join(j.OutDir, "thumbs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	for i, s := range p.FootageSegments() {
		dst := filepath.Join(dir, fmt.Sprintf("seg-%03d.jpg", i))
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		mid := (s.In + s.Out) / 2
		if err := media.ExtractFrame(ctx, mezz, dst, mid); err != nil {
			return fmt.Errorf("thumb %d: %w", i, err)
		}
	}
	return nil
}
