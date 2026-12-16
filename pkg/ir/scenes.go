package ir

import "fmt"

// Scene kinds — the composition spine (PLAN.md §5 Composition IR).
const (
	SceneFootage   = "footage"   // slice of source media
	SceneCard      = "card"      // designed graphic scene, no footage
	SceneComposite = "composite" // footage + designed layers
	SceneImage     = "image"     // still asset (product shot, logo, b-roll) + optional caption
)

// Footage layouts — where the speaker sits inside the frame.
const (
	LayoutFull  = "full"  // edge-to-edge footage
	LayoutPiP   = "pip"   // footage inset over a designed background
	LayoutSplit = "split" // footage beside a designed panel
	LayoutPanel = "panel" // footage as a panel inside a card composition
)

var sceneKinds = map[string]bool{
	SceneFootage: true, SceneCard: true, SceneComposite: true, SceneImage: true,
}

var footageLayouts = map[string]bool{
	LayoutFull: true, LayoutPiP: true, LayoutSplit: true, LayoutPanel: true,
}

// Scene is one unit of the output timeline. Footage scenes carry source
// in/out/speed; card/composite scenes carry Component + Dur + content
// fields. Audio selects the voice treatment for the scene's span.
const (
	AudioVoiceFull = "voice_full" // uninterrupted voice
	AudioVoicePiP  = "voice_pip"  // voice continues under graphics
	AudioMute      = "mute"
)

type Scene struct {
	Kind       string         `json:"kind"`
	Src        string         `json:"src,omitempty"` // footage/composite base media
	In         float64        `json:"in,omitempty"`  // source seconds
	Out        float64        `json:"out,omitempty"`
	Speed      float64        `json:"speed,omitempty"`
	Layout     string         `json:"layout,omitempty"`    // footage layouts above
	Component  string         `json:"component,omitempty"` // card/composite component id
	Text       string         `json:"text,omitempty"`
	Items      []string       `json:"items,omitempty"`
	Params     map[string]any `json:"params,omitempty"`
	Dur        float64        `json:"dur,omitempty"`   // card/composite duration (output seconds)
	Audio      string         `json:"audio,omitempty"` // voice treatment
	Transition string         `json:"transition,omitempty"`
	Reason     string         `json:"reason,omitempty"`
}

func (s *Scene) validate(i int) error {
	if !sceneKinds[s.Kind] {
		return fmt.Errorf("scenes[%d]: unknown kind %q", i, s.Kind)
	}
	switch s.Kind {
	case SceneFootage:
		if s.Src == "" {
			return fmt.Errorf("scenes[%d]: footage requires src", i)
		}
		if s.In < 0 || s.Out <= s.In {
			return fmt.Errorf("scenes[%d]: invalid range in=%v out=%v", i, s.In, s.Out)
		}
		if s.Speed < 0 {
			return fmt.Errorf("scenes[%d]: speed must be >= 0", i)
		}
		if s.Layout != "" && !footageLayouts[s.Layout] {
			return fmt.Errorf("scenes[%d]: unknown layout %q", i, s.Layout)
		}
	case SceneCard:
		if s.Component == "" {
			return fmt.Errorf("scenes[%d]: %s requires component", i, s.Kind)
		}
		if s.Dur <= 0 {
			return fmt.Errorf("scenes[%d]: %s requires dur > 0", i, s.Kind)
		}
		if IsRegistryComponent(s.Component) && len(s.Params) == 0 {
			return fmt.Errorf("scenes[%d]: registry component %q requires params with real content (demo content must never render)", i, s.Component)
		}
	case SceneImage:
		if s.Src == "" {
			return fmt.Errorf("scenes[%d]: image requires src (asset filename)", i)
		}
		if s.Dur <= 0 {
			return fmt.Errorf("scenes[%d]: %s requires dur > 0", i, s.Kind)
		}
	case SceneComposite:
		if s.Component == "" {
			return fmt.Errorf("scenes[%d]: %s requires component", i, s.Kind)
		}
		if s.Dur <= 0 {
			return fmt.Errorf("scenes[%d]: %s requires dur > 0", i, s.Kind)
		}
		if IsRegistryComponent(s.Component) && len(s.Params) == 0 {
			return fmt.Errorf("scenes[%d]: registry component %q requires params with real content (demo content must never render)", i, s.Component)
		}
		if s.In < 0 || s.Out <= s.In {
			return fmt.Errorf("scenes[%d]: composite requires valid footage range in=%v out=%v", i, s.In, s.Out)
		}
	}
	return nil
}

// FootageSegments flattens footage scenes into Segment form for the
// ffmpeg footage path. Card/composite scenes are skipped — the composition
// renderer owns those. Layout is ignored here; the footage path is the
// preview/fallback tier.
func (p *Plan) FootageSegments() []Segment {
	if len(p.Scenes) == 0 {
		return p.Timeline.Segments
	}
	var segs []Segment
	for _, s := range p.Scenes {
		if s.Kind == SceneFootage {
			segs = append(segs, Segment{
				Src: s.Src, In: s.In, Out: s.Out, Speed: s.Speed,
				Transition: s.Transition, Reason: s.Reason,
			})
		}
	}
	return segs
}

// Duration is the scene's span on the output timeline.
func (s *Scene) Duration() float64 {
	switch s.Kind {
	case SceneCard, SceneComposite, SceneImage:
		return s.Dur
	default:
		sp := s.Speed
		if sp == 0 {
			sp = 1
		}
		return (s.Out - s.In) / sp
	}
}

// Duration is the plan's total output length: scene spans when the scenes
// spine is present, otherwise the sum of segment spans.
func (p *Plan) Duration() float64 {
	if len(p.Scenes) > 0 {
		var d float64
		for _, s := range p.Scenes {
			d += s.Duration()
		}
		return d
	}
	var d float64
	for _, s := range p.Timeline.Segments {
		sp := s.Speed
		if sp == 0 {
			sp = 1
		}
		d += (s.Out - s.In) / sp
	}
	return d
}
