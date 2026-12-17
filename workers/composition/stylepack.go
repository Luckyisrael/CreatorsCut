package composition

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// BrandKit is a style pack: the token set every scene is painted with.
// Packs are data files under styles/brand-kits/ (selected by
// plan.meta.brand_kit); the same plan re-renders in a different look by
// changing the pack id — no re-planning.
type BrandKit struct {
	ID     string `json:"id"`
	Ground string `json:"ground"` // card/stage background
	Ink    string `json:"ink"`    // primary text on ground
	Accent string `json:"accent"` // highlights, ticks, rules, caret
}

// DefaultBrandKit matches the historical look, so plans without a
// brand_kit render exactly as before.
var DefaultBrandKit = BrandKit{
	ID:     "default",
	Ground: "#101014",
	Ink:    "#f5f2ea",
	Accent: "#e5487f",
}

// LoadBrandKit reads styles/brand-kits/<id>.json from dir (empty dir →
// BRAND_KITS_DIR env or the repo's styles/brand-kits). Unknown or
// malformed packs degrade to DefaultBrandKit with a log line — a bad
// brand id must never fail a render. Empty fields inherit defaults.
func LoadBrandKit(id, dir string) BrandKit {
	if id == "" {
		id = "default"
	}
	id = strings.TrimSuffix(filepath.Base(id), ".json")
	if dir == "" {
		dir = brandKitsDir()
	}
	b, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "[composition] brand kit %q unresolved, using default: %v\n", id, err)
		return DefaultBrandKit
	}
	var kit BrandKit
	if err := json.Unmarshal(b, &kit); err != nil {
		fmt.Fprintf(os.Stderr, "[composition] brand kit %q invalid, using default: %v\n", id, err)
		return DefaultBrandKit
	}
	kit.ID = id
	if kit.Ground == "" {
		kit.Ground = DefaultBrandKit.Ground
	}
	if kit.Ink == "" {
		kit.Ink = DefaultBrandKit.Ink
	}
	if kit.Accent == "" {
		kit.Accent = DefaultBrandKit.Accent
	}
	return kit
}

// kitCSS substitutes the __GROUND__/__INK__/__ACCENT__ tokens in scene CSS.
func kitCSS(css string, kit BrandKit) string {
	return strings.NewReplacer(
		"__GROUND__", kit.Ground,
		"__INK__", kit.Ink,
		"__ACCENT__", kit.Accent,
	).Replace(css)
}

// BrandKitCatalogText lists the available packs for the planner prompt so
// the LLM can pick meta.brand_kit by id instead of guessing.
func BrandKitCatalogText() string {
	entries, err := os.ReadDir(brandKitsDir())
	if err != nil {
		return ""
	}
	var lines []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		kit := LoadBrandKit(id, brandKitsDir())
		lines = append(lines, fmt.Sprintf("- %s (ground %s, ink %s, accent %s)", id, kit.Ground, kit.Ink, kit.Accent))
	}
	if len(lines) == 0 {
		return ""
	}
	return "\nBrand kits (set meta.brand_kit to one of these ids, or omit for default):\n" + strings.Join(lines, "\n") + "\n"
}

func brandKitsDir() string {
	if v := os.Getenv("BRAND_KITS_DIR"); v != "" {
		return v
	}
	if st, err := os.Stat("styles/brand-kits"); err == nil && st.IsDir() {
		return "styles/brand-kits"
	}
	if root := repoRoot(); root != "" {
		return filepath.Join(root, "styles", "brand-kits")
	}
	return "styles/brand-kits"
}

// repoRoot walks up from this source file to the directory holding go.mod.
func repoRoot() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return ""
	}
	dir := filepath.Dir(file)
	for {
		if st, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !st.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
