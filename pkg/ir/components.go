package ir

// SceneComponent describes one card/composite component the composition
// renderer can draw. Canonical is the name templates and selectors key on;
// Aliases are accepted on input and normalized by the renderer.
type SceneComponent struct {
	Canonical string
	Aliases   []string
	Desc      string
}

// SceneComponents is the card catalog — the vocabulary the planner may emit
// and the renderer must satisfy. Keep in sync with
// workers/composition/catalog/*.html.
var SceneComponents = []SceneComponent{
	{Canonical: "text_card", Aliases: []string{"text"},
		Desc: "big centered statement; text=headline, items=optional support lines"},
	{Canonical: "list_card", Aliases: []string{"list", "checklist"},
		Desc: "checklist rows with ticks; text=optional title, items=3-6 short lines"},
	{Canonical: "quote_card", Aliases: []string{"quote"},
		Desc: "italic quote; text=the quote, items[0]=optional attribution"},
	{Canonical: "title_card", Aliases: []string{"title"},
		Desc: "title moment; text=title, items[0]=optional subtitle"},
	{Canonical: "end_card", Aliases: []string{"end", "outro"},
		Desc: "closing card; text=title, items[0]=optional subtitle"},
	{Canonical: "stat_card", Aliases: []string{"stat", "stat_callout"},
		Desc: "giant accent number; text=the number ('73%'), items[0]=label"},
	{Canonical: "steps_card", Aliases: []string{"steps", "how_to", "process"},
		Desc: "numbered rows; text=optional title, items=the steps in order"},
	{Canonical: "pills_card", Aliases: []string{"pills", "framework", "tags"},
		Desc: "uppercase pill badges; text=optional label, items=short tags/beats"},
	{Canonical: "typed_card", Aliases: []string{"typed", "typed_sentence", "kinetic"},
		Desc: "sentence types itself out word by word; text=the sentence, items[0]=optional sub"},
	{Canonical: "caption_band", Aliases: []string{"caption", "lower_third_band"},
		Desc: "composite only: footage + text strip near bottom; text=the line"},
	{Canonical: "diagram_card", Aliases: []string{"diagram"},
		Desc: "animated SVG diagram; params.icon=lamp_person|scissors|waveform|hourglass|chart|phone|check|person; text=title, items=labels"},
	{Canonical: "chat_card", Aliases: []string{"chat", "chat_sim"},
		Desc: "simulated chat bubbles; items prefixed u:/b: alternate sides; text=optional title"},
	{Canonical: "kinetic_slam", Aliases: []string{"slam", "kinetic"},
		Desc: "big words slam in one by one; text=the phrase"},
	{Canonical: "compare_card", Aliases: []string{"compare", "comparison"},
		Desc: "two footage panels side by side; params a_in/a_out/b_in/b_out/a_label/b_label"},
	{Canonical: "mockup_card", Aliases: []string{"mockup", "ui_mock", "form_card"},
		Desc: "phone-frame mock UI rows; params.highlight=row index to ring; text=title, items=rows"},
}

// RegistryComponents are vendored HyperFrames registry blocks mounted by
// the composition renderer (workers/composition/registry/). They ship
// with demo content, so a scene using one MUST carry Params with real
// content — the validator enforces it (see Scene.validate). Keep in sync
// with workers/composition/registry/ directory names.
var RegistryComponents = []string{
	"chart-story", "decline-chart", "grid-card-assemble", "notes-typing",
	"pan-stations", "social-proof-card", "state-chip-rail",
	"testimonial-card", "tilt-card", "titlecard-calm",
}

// infoCompositeComponents are informational graphic blocks: as plain
// composites they render a tall text block over full-bleed footage,
// which lands on the speaker's face on close framing. Kinetic slams
// (bottom-justified words), caption bands (bottom strip), and compare
// panels (visual-first) are exempt — they have safe placements.
var infoCompositeComponents = map[string]bool{
	"text_card": true, "list_card": true, "quote_card": true,
	"title_card": true, "end_card": true, "stat_card": true,
	"steps_card": true, "pills_card": true, "typed_card": true,
	"diagram_card": true, "chat_card": true, "mockup_card": true,
}

// EffectivePiP reports whether this scene renders in the PiP grammar
// (graphic on the designed canvas, speaker in a window): explicit
// layout="pip", or an informational composite without an explicit
// layout choice. layout="full" is the deliberate opt-out back to
// graphic-over-footage (face-safe shifted placement still applies).
func (s Scene) EffectivePiP() bool {
	if s.Kind != SceneComposite {
		return false
	}
	if s.Layout == LayoutPiP {
		return true
	}
	if s.Layout == LayoutFull {
		return false
	}
	return infoCompositeComponents[CanonicalComponent(s.Component)]
}

func IsRegistryComponent(name string) bool {
	for _, n := range RegistryComponents {
		if name == n {
			return true
		}
	}
	return false
}

// CanonicalComponent maps any accepted component name (canonical or alias)
// to its canonical form. Unknown names pass through unchanged so callers can
// apply their own fallback.
func CanonicalComponent(name string) string {
	for _, c := range SceneComponents {
		if name == c.Canonical {
			return name
		}
		for _, a := range c.Aliases {
			if name == a {
				return c.Canonical
			}
		}
	}
	return name
}

// ComponentCatalogText renders the catalog as prompt lines for the planner.
func ComponentCatalogText() string {
	out := ""
	for _, c := range SceneComponents {
		out += "- " + c.Canonical + ": " + c.Desc + "\n"
	}
	return out
}
