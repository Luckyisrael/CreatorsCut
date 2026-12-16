package composition

import (
	"regexp"
	"strings"
	"testing"

	"creatorscut/pkg/ir"
)

var idAttrRe = regexp.MustCompile(`id="([^"]+)"`)

func renderedIDs(body string) map[string]bool {
	ids := map[string]bool{}
	for _, m := range idAttrRe.FindAllStringSubmatch(body, -1) {
		ids[m[1]] = true
	}
	return ids
}

// Every card component in the IR catalog must render a real template —
// the silent text_card fallback once shipped cards with no ids, which
// killed every GSAP entrance. caption_band is composite-only (no card
// template by design).
func TestCardBodyRendersTemplate(t *testing.T) {
	for _, c := range ir.SceneComponents {
		if c.Canonical == "caption_band" {
			continue
		}
		s := ir.Scene{Kind: ir.SceneCard, Component: c.Canonical, Text: "Headline",
			Items: []string{"one", "two", "three", "four", "five"}}
		body := cardBody(s, 1080, 1920, DefaultBrandKit)
		if !strings.Contains(body, `id="`) {
			t.Errorf("%s: cardBody fell back to bare title (no element ids):\n%s", c.Canonical, body)
		}
	}
}

// The contract that actually broke: every selector entranceSelectors
// emits must exist as an id in the rendered body. Checks all components,
// all aliases, and unknown-name fallback.
func TestEntranceSelectorsMatchRenderedIDs(t *testing.T) {
	cases := []ir.Scene{
		{Kind: ir.SceneCard, Component: "list_card", Text: "T", Items: []string{"a", "b", "c"}},
		{Kind: ir.SceneCard, Component: "checklist", Text: "T", Items: []string{"a", "b"}}, // alias
		{Kind: ir.SceneCard, Component: "quote_card", Text: "Q", Items: []string{"attr"}},
		{Kind: ir.SceneCard, Component: "title_card", Text: "T", Items: []string{"sub"}},
		{Kind: ir.SceneCard, Component: "end_card", Text: "T", Items: []string{"sub"}},
		{Kind: ir.SceneCard, Component: "outro", Text: "T"}, // alias, no items
		{Kind: ir.SceneCard, Component: "stat_card", Text: "73%", Items: []string{"label"}},
		{Kind: ir.SceneCard, Component: "steps_card", Text: "T", Items: []string{"s1", "s2"}},
		{Kind: ir.SceneCard, Component: "pills_card", Text: "T", Items: []string{"p1", "p2"}},
		{Kind: ir.SceneCard, Component: "text_card", Text: "T", Items: []string{"i1"}},
		{Kind: ir.SceneCard, Component: "some-unknown-comp", Text: "T", Items: []string{"i1"}},
	}
	selRe := regexp.MustCompile(`^#([A-Za-z0-9_-]+)$`)
	for _, sc := range cases {
		body := cardBody(sc, 1080, 1920, DefaultBrandKit)
		ids := renderedIDs(body)
		for _, sel := range entranceSelectors(sc) {
			m := selRe.FindStringSubmatch(sel)
			if m == nil {
				continue // composite selectors aren't plain ids
			}
			if !ids[m[1]] {
				t.Errorf("%s: selector %s not in rendered ids %v\nbody: %s",
					sc.Component, sel, ids, body)
			}
		}
	}
}

// typed_card animates #ty-w-N spans via sceneJS, not entranceSelectors —
// assert its word spans render.
func TestTypedCardRendersWords(t *testing.T) {
	s := ir.Scene{Kind: ir.SceneCard, Component: "typed_card", Text: "one two three"}
	body := cardBody(s, 1080, 1920, DefaultBrandKit)
	for _, id := range []string{"ty-w-0", "ty-w-1", "ty-w-2", "ty-caret"} {
		if !renderedIDs(body)[id] {
			t.Errorf("typed_card missing %s in:\n%s", id, body)
		}
	}
}

// Every vendored registry component must load with a positive duration —
// a corrupt vendored file would silently degrade its scenes to text cards.
func TestRegistryCatalogLoads(t *testing.T) {
	m, err := registry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	if len(m) == 0 {
		t.Fatal("registry empty")
	}
	for name, c := range m {
		if c.Dur <= 0 {
			t.Errorf("registry %s: non-positive duration %v", name, c.Dur)
		}
		if c.HTML == "" {
			t.Errorf("registry %s: empty html", name)
		}
	}
}
