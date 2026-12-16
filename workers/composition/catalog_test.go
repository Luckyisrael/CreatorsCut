package composition

import (
	"strings"
	"testing"

	"creatorscut/pkg/ir"
)

// cardBody must render the real template — a silent fallback once shipped
// cards with no ids, which killed every GSAP entrance (check gate caught it).
func TestCardBodyRendersTemplate(t *testing.T) {
	cases := []struct {
		component string
		want      []string
	}{
		{"list_card", []string{`id="lc-title"`, `id="lc-item-0"`}},
		{"quote_card", []string{`id="qc-quote"`}},
		{"title_card", []string{`id="tc-title"`}},
		{"end_card", []string{`id="tc-title"`}},
		{"stat_card", []string{`id="st-num"`}},
		{"steps_card", []string{`id="sp-row-0"`}},
		{"pills_card", []string{`id="pp-pill-0"`}},
		{"typed_card", []string{`id="ty-w-0"`}},
		{"text_card", []string{`class="card-title"`}},
	}
	for _, c := range cases {
		s := ir.Scene{Kind: "card", Component: c.component, Text: "Headline",
			Items: []string{"one", "two"}}
		got := cardBody(s, 1080, 1920)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: cardBody missing %q in:\n%s", c.component, w, got)
			}
		}
	}
}
