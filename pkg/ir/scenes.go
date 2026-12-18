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
	Zoom       float64        `json:"zoom,omitempty"`      // punch-in scale, 1 = none (footage/composite)
	Focus      []float64      `json:"focus,omitempty"`     // [x,y] fractions 0..1 the zoom centers on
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
		if err := s.validateZoom(i); err != nil {
			return err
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
		if err := s.validateZoom(i); err != nil {
			return err
		}
		if s.In < 0 || s.Out <= s.In {
			return fmt.Errorf("scenes[%d]: composite requires valid footage range in=%v out=%v", i, s.In, s.Out)
		}
	}
	return nil
}

// FootageSegments flattens footage and composite scenes into Segment
// form for the ffmpeg footage path (composite band text is dropped
// there; durations are preserved). Card/image scenes are skipped — the
// composition renderer owns those. Layout/zoom are ignored here; the
// footage path is the preview/fallback tier.
func (p *Plan) FootageSegments() []Segment {
	if len(p.Scenes) == 0 {
		return p.Timeline.Segments
	}
	var segs []Segment
	for _, s := range p.Scenes {
		if s.Kind == SceneFootage || s.Kind == SceneComposite {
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

func (s *Scene) validateZoom(i int) error {
	if s.Zoom == 0 {
		if len(s.Focus) != 0 {
			return fmt.Errorf("scenes[%d]: focus requires zoom", i)
		}
		return nil
	}
	if s.Zoom < 1 || s.Zoom > 3 {
		return fmt.Errorf("scenes[%d]: zoom %v out of range [1,3]", i, s.Zoom)
	}
	if len(s.Focus) != 0 && (len(s.Focus) != 2 || s.Focus[0] < 0 || s.Focus[0] > 1 || s.Focus[1] < 0 || s.Focus[1] > 1) {
		return fmt.Errorf("scenes[%d]: focus must be [x,y] fractions in [0,1]", i)
	}
	return nil
}

// perceivedEditGuardrails are the objective extremes a directed plan must
// never ship (they are guardrails, not quotas — inside them the director
// is free): the speaker faceless too much or too long, or footage left
// visually static for too long.
func (p *Plan) perceivedEditGuardrails() error {
	const (
		maxFacelessShare   = 0.40
		maxFacelessStretch = 8.0
		maxStaticStretch   = 12.0
		// Designed-share floor (S4, quality sprint): over 20s+ a plan
		// that is mostly bare footage failed, however clean the cuts.
		// Lab evidence: directed plans measured 56–65% designed.
		minDesignedShare = 0.35
	)
	var total, faceless, longestFaceless, facelessRun, staticRun, longestStatic, designed float64
	for _, s := range p.Scenes {
		d := s.Duration()
		total += d
		if s.Kind == SceneCard || s.Kind == SceneImage {
			faceless += d
			facelessRun += d
			if facelessRun > longestFaceless {
				longestFaceless = facelessRun
			}
		} else {
			facelessRun = 0
		}
		if s.Kind == SceneCard || s.Kind == SceneComposite || s.Kind == SceneImage {
			designed += d
		}
		if s.Kind == SceneFootage && (s.Layout == "" || s.Layout == LayoutFull) && s.Zoom <= 1 {
			staticRun += d
			if staticRun > longestStatic {
				longestStatic = staticRun
			}
		} else {
			staticRun = 0
		}
	}
	if total <= 0 {
		return nil
	}
	if faceless/total > maxFacelessShare {
		return fmt.Errorf("plan: faceless scenes are %.0f%% of runtime (max 40%%) — keep the speaker present via composite/pip", 100*faceless/total)
	}
	if longestFaceless > maxFacelessStretch {
		return fmt.Errorf("plan: faceless stretch %.1fs exceeds %.0fs — bring the speaker back sooner", longestFaceless, maxFacelessStretch)
	}
	if longestStatic > maxStaticStretch {
		return fmt.Errorf("plan: visually static footage stretch %.1fs exceeds %.0fs — add a device (zoom, layout change, composite, card)", longestStatic, maxStaticStretch)
	}
	if total > 20 && designed/total < minDesignedShare {
		return fmt.Errorf("plan: designed scenes are %.0f%% of runtime (min %.0f%% over 20s+) — convert bare footage stretches to composite/pip/card beats", 100*designed/total, 100*minDesignedShare)
	}
	// Full-screen cards hide the speaker entirely; they are climax tools,
	// not the default designed beat. More than five per plan means the
	// planner is avoiding composites — reject so the retry converts some
	// to composite/pip (speaker stays present).
	cards := 0
	for _, s := range p.Scenes {
		if s.Kind == SceneCard {
			cards++
		}
	}
	if cards > 5 {
		return fmt.Errorf("plan: %d full-screen card scenes (max 5) — convert supporting beats to composite/pip so the speaker stays present", cards)
	}
	return nil
}
