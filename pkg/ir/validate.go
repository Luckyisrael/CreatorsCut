package ir

import (
	"errors"
	"fmt"
)

// Video types a plan may declare. Extend as recipes land (PLAN.md §4).
var planTypes = map[string]bool{
	"talking_head_reel": true,
	"tutorial":          true,
	"explainer":         true,
	"product_promo":     true,
	"fun_meme":          true,
	"podcast_clip":      true,
}

var aspects = map[string]bool{
	"9:16": true, "1:1": true, "16:9": true, "4:5": true,
}

var captionModes = map[string]bool{
	"word_by_word": true, "phrase": true, "none": true,
}

// Validate checks the envelope-level invariants every plan must satisfy.
// Type-specific param validation lives with the renderer that consumes it.
func (p *Plan) Validate() error {
	if p.Meta.Type == "" {
		return errors.New("meta.type is required")
	}
	if !planTypes[p.Meta.Type] {
		return fmt.Errorf("unknown plan type %q", p.Meta.Type)
	}
	if len(p.Meta.Outputs) == 0 {
		return errors.New("meta.outputs must not be empty")
	}
	for i, o := range p.Meta.Outputs {
		if !aspects[o.Aspect] {
			return fmt.Errorf("outputs[%d]: unknown aspect %q", i, o.Aspect)
		}
		if o.Width <= 0 || o.Height <= 0 {
			return fmt.Errorf("outputs[%d]: invalid dimensions %dx%d", i, o.Width, o.Height)
		}
	}
	// Spine: scenes (v2) or timeline.segments (v1 footage-only). At least
	// one must carry content.
	if len(p.Scenes) == 0 {
		if err := p.Timeline.validate(); err != nil {
			return err
		}
	} else {
		for i := range p.Scenes {
			if err := p.Scenes[i].validate(i); err != nil {
				return err
			}
		}
		if err := p.perceivedEditGuardrails(); err != nil {
			return err
		}
	}
	if p.Captions != nil {
		if p.Captions.Style == "" {
			return errors.New("captions.style is required when captions present")
		}
		if !captionModes[p.Captions.Mode] {
			return fmt.Errorf("unknown captions.mode %q", p.Captions.Mode)
		}
	}
	for i, ov := range p.Overlays {
		if err := ov.validate(i); err != nil {
			return err
		}
	}
	if p.Audio != nil && (p.Audio.DuckDB > 0 || p.Audio.DuckDB < -60) {
		return fmt.Errorf("audio.duck_db %v out of range [-60,0]", p.Audio.DuckDB)
	}
	return nil
}

func (t *Timeline) validate() error {
	if len(t.Segments) == 0 {
		return errors.New("plan has neither scenes nor timeline.segments")
	}
	for i, s := range t.Segments {
		if s.Src == "" {
			return fmt.Errorf("segments[%d]: src is required", i)
		}
		if s.In < 0 || s.Out <= s.In {
			return fmt.Errorf("segments[%d]: invalid range in=%v out=%v", i, s.In, s.Out)
		}
		if s.Speed != 0 && s.Speed <= 0 {
			return fmt.Errorf("segments[%d]: speed must be > 0", i)
		}
	}
	return nil
}

func (o *Overlay) validate(i int) error {
	if o.At < 0 {
		return fmt.Errorf("overlays[%d]: at must be >= 0", i)
	}
	if !overlayTypes[o.Type] {
		return fmt.Errorf("overlays[%d]: unknown type %q", i, o.Type)
	}
	if textRequired[o.Type] && o.Text == "" {
		return fmt.Errorf("overlays[%d]: type %q requires text", i, o.Type)
	}
	if o.Dur < 0 {
		return fmt.Errorf("overlays[%d]: dur must be >= 0", i)
	}
	return nil
}
