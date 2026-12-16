package plan

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// audioExts are the file types the renderers can mix.
var audioExts = map[string]bool{
	".mp3": true, ".wav": true, ".m4a": true, ".aac": true, ".ogg": true, ".flac": true,
}

// AssetManifest scans the music/SFX dirs and renders a short list of
// available asset names (file stems) for the planner prompt, so the LLM
// picks real assets instead of inventing them. Unknown names still work —
// the renderer falls back to media-use search — but listed names resolve
// locally and deterministically.
func AssetManifest(musicDir, sfxDir string) string {
	music := assetNames(musicDir)
	sfx := assetNames(sfxDir)
	if len(music) == 0 && len(sfx) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nAvailable audio assets (prefer these exact names):\n")
	if len(music) > 0 {
		b.WriteString("- music beds: " + strings.Join(music, ", ") + "\n")
	}
	if len(sfx) > 0 {
		b.WriteString("- sound effects: " + strings.Join(sfx, ", ") + "\n")
	}
	b.WriteString("Set audio.music to a bed name (or a mood like \"upbeat cinematic\" to search the catalog) and audio.sfx to [{\"at\":<output seconds>,\"name\":<sfx name>}] for hits/wooshes on key moments.\n")
	return b.String()
}

func assetNames(dir string) []string {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if !audioExts[ext] {
			continue
		}
		names = append(names, strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
	}
	sort.Strings(names)
	if len(names) > 40 {
		names = names[:40]
	}
	return names
}
