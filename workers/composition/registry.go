package composition

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"sync"
)

//go:embed registry
var registryFS embed.FS

// registryComp is one vendored HyperFrames registry component: a complete
// sub-composition mounted per scene via data-composition-src, parameterized
// by the scene's params (data-variable-values).
type registryComp struct {
	Name string
	HTML string
	Dur  float64
	Vars []registryVar
}

type registryVar struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Label string `json:"label"`
	Def   any    `json:"default"`
	Desc  string `json:"description"`
}

var (
	registryOnce sync.Once
	registryMap  map[string]*registryComp
	registryErr  error
)

// registry returns the vendored component catalog, parsed once.
func registry() (map[string]*registryComp, error) {
	registryOnce.Do(func() {
		registryMap = map[string]*registryComp{}
		entries, err := registryFS.ReadDir("registry")
		if err != nil {
			registryErr = err
			return
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			c, err := loadRegistryComp(e.Name())
			if err != nil {
				registryErr = fmt.Errorf("registry %s: %w", e.Name(), err)
				log.Printf("[composition] %v — registry scenes will degrade to cards", registryErr)
				return
			}
			registryMap[c.Name] = c
		}
	})
	return registryMap, registryErr
}

// lookupRegistry returns the component for a scene component id, or nil
// when the name isn't a vendored registry component.
func lookupRegistry(name string) *registryComp {
	m, err := registry()
	if err != nil {
		return nil
	}
	return m[name]
}

func loadRegistryComp(name string) (*registryComp, error) {
	htmlBytes, err := registryFS.ReadFile("registry/" + name + "/" + name + ".html")
	if err != nil {
		return nil, err
	}
	itemBytes, err := registryFS.ReadFile("registry/" + name + "/registry-item.json")
	if err != nil {
		return nil, err
	}
	var item struct {
		Description string        `json:"description"`
		Variables   []registryVar `json:"variables"`
	}
	if err := json.Unmarshal(itemBytes, &item); err != nil {
		return nil, fmt.Errorf("registry-item.json: %w", err)
	}
	return &registryComp{
		Name: name,
		HTML: string(htmlBytes),
		Dur:  compDuration(string(htmlBytes)),
		Vars: item.Variables,
	}, nil
}

var (
	reDataDur = regexp.MustCompile(`data-duration="([0-9.]+)"`)
	reCompDur = regexp.MustCompile(`data-composition-duration="([0-9.]+)"`)
)

// compDuration extracts the component's declared duration: data-duration on
// the composition root wins, then data-composition-duration on <html>.
func compDuration(html string) float64 {
	if m := reDataDur.FindStringSubmatch(html); m != nil {
		if d, err := strconv.ParseFloat(m[1], 64); err == nil && d > 0 {
			return d
		}
	}
	if m := reCompDur.FindStringSubmatch(html); m != nil {
		if d, err := strconv.ParseFloat(m[1], 64); err == nil && d > 0 {
			return d
		}
	}
	return 4 // registry comps are scene-length; 4s is the common default
}

// RegistryCatalogText renders the vendored components for the planner
// prompt: name, duration, variable ids with defaults.
func RegistryCatalogText() string {
	m, err := registry()
	if err != nil || len(m) == 0 {
		return ""
	}
	out := "\nRegistry components (production HyperFrames scenes — content goes in \"params\" keyed by variable id; dur is fixed by the component, still emit a reasonable dur):\n"
	for _, c := range m {
		out += fmt.Sprintf("- %s (~%.1fs): ", c.Name, c.Dur)
		for i, v := range c.Vars {
			if i > 0 {
				out += ", "
			}
			out += fmt.Sprintf("%s=%v", v.ID, v.Def)
		}
		out += "\n"
	}
	return out
}
