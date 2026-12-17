package facts

import (
	"errors"
	"fmt"
)

var sceneTypes = map[string]bool{
	"face_cam": true, "screen_rec": true, "motion_gfx": true,
	"broll": true, "mixed": true,
}

// Validate checks structural invariants of the facts document. Workers must
// emit facts that pass this before the plan stage consumes them.
func (f *Facts) Validate() error {
	if f.Meta.Duration <= 0 {
		return errors.New("meta.duration must be > 0")
	}
	if f.Meta.FPS <= 0 || f.Meta.Width <= 0 || f.Meta.Height <= 0 {
		return errors.New("meta fps/width/height must be > 0")
	}
	for i, w := range f.Transcript.Words {
		if w.Start < 0 || w.End <= w.Start {
			return fmt.Errorf("transcript.words[%d]: invalid times %v-%v", i, w.Start, w.End)
		}
		if w.End > f.Meta.Duration+0.5 {
			return fmt.Errorf("transcript.words[%d]: end beyond duration", i)
		}
	}
	if err := checkIntervals("voice", f.Voice, f.Meta.Duration); err != nil {
		return err
	}
	if err := checkIntervals("silences", f.Silences, f.Meta.Duration); err != nil {
		return err
	}
	if err := checkIntervals("fillers", f.Fillers, f.Meta.Duration); err != nil {
		return err
	}
	for i, t := range f.Takes {
		if t.Start < 0 || t.End <= t.Start {
			return fmt.Errorf("takes[%d]: invalid range", i)
		}
	}
	for i, s := range f.Face.Samples {
		if s.T < 0 || s.T > f.Meta.Duration {
			return fmt.Errorf("face.samples[%d]: t out of range", i)
		}
		if s.Confidence < 0 || s.Confidence > 1 {
			return fmt.Errorf("face.samples[%d]: confidence out of [0,1]", i)
		}
	}
	for i, s := range f.Scenes {
		if !sceneTypes[s.Type] {
			return fmt.Errorf("scenes[%d]: unknown type %q", i, s.Type)
		}
		if s.Start < 0 || s.End <= s.Start {
			return fmt.Errorf("scenes[%d]: invalid range", i)
		}
	}
	return nil
}

func checkIntervals(name string, iv []Interval, dur float64) error {
	for i, x := range iv {
		if x.Start < 0 || x.End <= x.Start || x.End > dur+0.5 {
			return fmt.Errorf("%s[%d]: invalid interval %v-%v (dur %v)", name, i, x.Start, x.End, dur)
		}
	}
	return nil
}
