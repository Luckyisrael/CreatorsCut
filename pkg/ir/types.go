package ir

// Plan is the Edit Plan IR — the semantic contract between the LLM planner
// and the deterministic render workers. See PLAN.md §5.
type Plan struct {
	Meta     Meta      `json:"meta"`
	Timeline Timeline  `json:"timeline,omitempty"` // footage-only spine (v1)
	Scenes   []Scene   `json:"scenes,omitempty"`   // composition spine (v2)
	Captions *Captions `json:"captions,omitempty"`
	Overlays []Overlay `json:"overlays,omitempty"`
	Audio    *Audio    `json:"audio,omitempty"`
	QA       []string  `json:"qa,omitempty"`
}

type Meta struct {
	Type     string `json:"type"`
	BrandKit string `json:"brand_kit,omitempty"`
	Title    string `json:"title,omitempty"`
	// Grade is an optional color-grade intent for footage ("warm cinematic",
	// "teal-orange-blockbuster", …) resolved via media-use into a
	// data-color-grading payload. Empty = no grade.
	Grade string `json:"grade,omitempty"`
	// Brief is the director's one-line creative intent for THIS video
	// (mood + opening strategy + signature device). Required by the
	// scene prompt; validators don't score it — reviewers do.
	Brief   string   `json:"brief,omitempty"`
	Version int      `json:"version"`
	Outputs []Output `json:"outputs"`
}

type Output struct {
	Aspect string `json:"aspect"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type Timeline struct {
	Segments []Segment `json:"segments"`
}

// Segment is one clip range on the output timeline. Src is an artifact key
// in object storage, In/Out are source seconds, Speed defaults to 1.0.
type Segment struct {
	Src        string  `json:"src"`
	In         float64 `json:"in"`
	Out        float64 `json:"out"`
	Speed      float64 `json:"speed"`
	Transition string  `json:"transition,omitempty"`
	Reason     string  `json:"reason,omitempty"`
}

type Captions struct {
	Style string `json:"style"`
	Mode  string `json:"mode"`
}
