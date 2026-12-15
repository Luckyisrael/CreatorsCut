package ir

// Overlay is a timed graphic event. Type selects the renderer; Params carries
// type-specific options. Text-bearing types require Text.
type Overlay struct {
	// At is output-timeline seconds (post-cut), not source time.
	At     float64        `json:"at"`
	Type   string         `json:"type"`
	Text   string         `json:"text,omitempty"`
	Style  string         `json:"style,omitempty"`
	Dur    float64        `json:"dur,omitempty"`
	Track  int            `json:"track,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

// Known overlay types. Add new types here AND in the renderer registry —
// validators reject unknown types so plans fail fast, not at render time.
const (
	OverlayHeroText   = "hero_text"
	OverlayLowerThird = "lower_third"
	OverlayCallout    = "callout"
	OverlayTitleCard  = "title_card"
	OverlayMemeInsert = "meme_insert"
	OverlayPiP        = "pip"
	OverlayBroll      = "broll"
	OverlayEndCard    = "end_card"
)

var overlayTypes = map[string]bool{
	OverlayHeroText:   true,
	OverlayLowerThird: true,
	OverlayCallout:    true,
	OverlayTitleCard:  true,
	OverlayMemeInsert: true,
	OverlayPiP:        true,
	OverlayBroll:      true,
	OverlayEndCard:    true,
}

// textRequired lists overlay types that must carry Text.
var textRequired = map[string]bool{
	OverlayHeroText:   true,
	OverlayLowerThird: true,
	OverlayCallout:    true,
	OverlayTitleCard:  true,
	OverlayEndCard:    true,
}

type SFXEvent struct {
	At   float64 `json:"at"`
	Name string  `json:"name"`
}

type Audio struct {
	VoiceCleanup bool       `json:"voice_cleanup"`
	Music        string     `json:"music,omitempty"`
	DuckDB       float64    `json:"duck_db,omitempty"`
	SFX          []SFXEvent `json:"sfx,omitempty"`
}
