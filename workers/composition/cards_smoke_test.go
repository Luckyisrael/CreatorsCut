package composition

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"creatorscut/pkg/ir"
)

// TestCardCatalogSmoke builds a project exercising every card component and
// writes it to $CC_CARD_DIR for manual `hyperframes lint` inspection.
// Skipped unless CC_SMOKE=1.
func TestCardCatalogSmoke(t *testing.T) {
	if os.Getenv("CC_SMOKE") != "1" {
		t.Skip("set CC_SMOKE=1")
	}
	dir := os.Getenv("CC_CARD_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	var p ir.Plan
	raw, err := os.ReadFile("/tmp/cards-plan.json")
	if err != nil {
		t.Skip("fixture plan missing:", err)
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	proj, err := BuildProject(filepath.Join(dir, "proj"), &p, "", ir.Output{Aspect: "9:16", Width: 1080, Height: 1920}, "", "", DefaultBrandKit, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("project at", proj.Dir)
}
