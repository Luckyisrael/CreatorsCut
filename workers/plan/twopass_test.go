package plan

import "testing"

// Overlapping/unsorted beats from the brief model must be repaired,
// not fatal: live failure on New.mp4 discarded the two-pass plan.
func TestSanitizeOutlineRepairsBeats(t *testing.T) {
	o := &briefOutline{Brief: "b", Beats: []beatOutline{
		{ID: 7, Start: 10, End: 14, Intent: "c"},
		{ID: 3, Start: 0, End: 6, Intent: "a"},
		{ID: 4, Start: 5, End: 9, Intent: "b"},
		{ID: 9, Start: 20, End: 19, Intent: "inverted"},
	}}
	sanitizeOutline(o)
	if err := validateOutline(o); err != nil {
		t.Fatalf("sanitized outline invalid: %v", err)
	}
	if len(o.Beats) != 3 {
		t.Fatalf("beats=%d want 3 (inverted dropped)", len(o.Beats))
	}
	for i, b := range o.Beats {
		if b.ID != i {
			t.Fatalf("beat %d id=%d want sequential", i, b.ID)
		}
	}
	if o.Beats[1].Start != 6 {
		t.Fatalf("overlapping beat start=%v want clamped to 6", o.Beats[1].Start)
	}
}
