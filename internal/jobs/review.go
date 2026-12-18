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
	"creatorscut/workers/composition"
)

// ReviewSegment is one cut-list row for the approval UI: where it comes
// from, where it lands, why it was kept, and a poster frame.
type ReviewSegment struct {
	Index      int     `json:"index"`
	Kind       string  `json:"kind"` // footage|card|composite (empty = legacy segment)
	Component  string  `json:"component,omitempty"`
	Text       string  `json:"text,omitempty"`
	SrcIn      float64 `json:"src_in"`
	SrcOut     float64 `json:"src_out"`
	OutIn      float64 `json:"out_in"`
	OutOut     float64 `json:"out_out"`
	Duration   float64 `json:"duration"`
	Speed      float64 `json:"speed"`
	Reason     string  `json:"reason,omitempty"`
	Transition string  `json:"transition,omitempty"`
	ThumbURL   string  `json:"thumb_url,omitempty"`
	StoryURL   string  `json:"story_url,omitempty"` // composed-scene preview (scene plans)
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
	p, err := readPlan(j.OutDir)
	if err != nil {
		return nil, fmt.Errorf("plan not ready: %w", err)
	}
	var f facts.Facts
	if err := readArtifact(j.OutDir, "facts.json", &f); err != nil {
		return nil, fmt.Errorf("facts not ready: %w", err)
	}
	mezz, err := findMezzanine(j.WorkDir, j.SourcePath)
	if err != nil {
		return nil, err
	}
	if err := m.ensureThumbs(j, &p, mezz); err != nil {
		return nil, err
	}
	// Storyboard frames are best-effort: a missing browser/CLI must not
	// break the approval payload — rows just lack story_url.
	_ = m.ensureStoryboards(j, &p, mezz, f.Transcript.Words, f.Face.Samples)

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
	for i, row := range planRows(&p) {
		rs := ReviewSegment{
			Index: i, Kind: row.kind, Component: row.component, Text: row.text,
			SrcIn: row.srcIn, SrcOut: row.srcOut,
			OutIn: outT, OutOut: outT + row.dur, Duration: row.dur,
			Speed: row.speed, Reason: row.reason, Transition: row.transition,
		}
		if row.hasFootage {
			rs.ThumbURL = fmt.Sprintf("/jobs/%s/thumb/seg-%03d.jpg", j.ID, i)
		}
		if len(p.Scenes) > 0 {
			rs.StoryURL = fmt.Sprintf("/jobs/%s/story/scene-%03d.png", j.ID, i)
		}
		r.Segments = append(r.Segments, rs)
		outT += row.dur
	}
	r.OutputDuration = outT
	return r, nil
}

// reviewRow is one timeline row whether the plan uses scenes or segments.
type reviewRow struct {
	kind, component, text, reason, transition string
	srcIn, srcOut, dur, speed                 float64
	hasFootage                                bool
}

// planRows flattens the plan spine into review rows. Scene plans keep
// card/composite rows (no source range) so the approval UI shows the
// designed timeline, not just the footage slices.
func planRows(p *ir.Plan) []reviewRow {
	if len(p.Scenes) > 0 {
		rows := make([]reviewRow, 0, len(p.Scenes))
		for _, s := range p.Scenes {
			row := reviewRow{
				kind: s.Kind, component: s.Component, text: s.Text,
				reason: s.Reason, transition: s.Transition,
				srcIn: s.In, srcOut: s.Out, speed: s.Speed, dur: s.Duration(),
			}
			row.hasFootage = s.Kind == ir.SceneFootage || s.Kind == ir.SceneComposite
			rows = append(rows, row)
		}
		return rows
	}
	var rows []reviewRow
	for _, s := range p.Timeline.Segments {
		sp := s.Speed
		if sp == 0 {
			sp = 1
		}
		rows = append(rows, reviewRow{
			srcIn: s.In, srcOut: s.Out, speed: sp,
			dur: (s.Out - s.In) / sp, reason: s.Reason, transition: s.Transition,
			hasFootage: true,
		})
	}
	return rows
}

// ThumbPath resolves a cached poster frame for segment i.
func (m *Manager) ThumbPath(j *Job, i int) (string, error) {
	path := filepath.Join(j.OutDir, "thumbs", fmt.Sprintf("seg-%03d.jpg", i))
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("thumb not found")
	}
	return path, nil
}

// ensureStoryboards captures one composed-frame PNG per scene for scene
// plans, cached under OutDir/story/. No-op for segment plans or when the
// full set already exists.
func (m *Manager) ensureStoryboards(j *Job, p *ir.Plan, mezz string, words []facts.Word, faces []facts.FaceSample) error {
	if len(p.Scenes) == 0 {
		return nil
	}
	dir := filepath.Join(j.OutDir, "story")
	if _, err := os.Stat(filepath.Join(dir, fmt.Sprintf("scene-%03d.png", len(p.Scenes)-1))); err == nil {
		return nil // complete set already cached
	}
	if len(p.Meta.Outputs) == 0 {
		return fmt.Errorf("storyboard: plan has no outputs")
	}
	frames, err := composition.Storyboard(context.Background(), mezz, p,
		p.Meta.Outputs[0], filepath.Join(j.WorkDir, "story"), dir, composition.RenderOpts{
			HFQuality: "draft",
			Timeout:   15 * time.Minute,
			AssetsDir: filepath.Join(j.WorkDir, "assets"),
		}, words, faces)
	if err != nil {
		return err
	}
	for i, src := range frames {
		dst := filepath.Join(dir, fmt.Sprintf("scene-%03d.png", i))
		if err := os.Rename(src, dst); err != nil {
			return fmt.Errorf("storyboard rename %d: %w", i, err)
		}
	}
	return nil
}

// StoryPath resolves a cached storyboard frame for scene i.
func (m *Manager) StoryPath(j *Job, i int) (string, error) {
	path := filepath.Join(j.OutDir, "story", fmt.Sprintf("scene-%03d.png", i))
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("storyboard not found")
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
	for i, row := range planRows(p) {
		if !row.hasFootage || row.srcOut <= row.srcIn {
			continue
		}
		dst := filepath.Join(dir, fmt.Sprintf("seg-%03d.jpg", i))
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		mid := (row.srcIn + row.srcOut) / 2
		if err := media.ExtractFrame(ctx, mezz, dst, mid); err != nil {
			return fmt.Errorf("thumb %d: %w", i, err)
		}
	}
	return nil
}
