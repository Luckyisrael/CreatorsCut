package plan

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"creatorscut/pkg/ir"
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

// imageExts are the still formats image scenes can render.
var imageExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true,
}

// ImageNames lists still-image filenames in dir (sorted, capped at 30).
func ImageNames(dir string) []string {
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && imageExts[strings.ToLower(filepath.Ext(e.Name()))] {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) > 30 {
		names = names[:30]
	}
	return names
}

// ImageManifest scans dir for still images and renders the filename list
// for the promo prompt — image scenes must use these exact basenames as
// src or the asset won't resolve at render time.
func ImageManifest(dir string) string {
	names := ImageNames(dir)
	if len(names) == 0 {
		return ""
	}
	return "\nAvailable product/brand images (image scenes MUST use these exact filenames as src):\n- " +
		strings.Join(names, "\n- ") + "\n"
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

// FirstMusicTrack returns the first available music bed stem in dir, or
// "" when the library is empty. The baseline planner uses it so the
// fallback path still ships a music bed when one exists locally.
func FirstMusicTrack(dir string) string {
	names := assetNames(dir)
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// MusicDir resolves the music library: MUSIC_DIR env override, else
// the vendored in-repo beds (assets/music), else "". A fresh deploy
// with no env must still ship a bed — silent renders are a defect.
func MusicDir() string {
	if d := os.Getenv("MUSIC_DIR"); d != "" {
		return d
	}
	if root := repoRoot(); root != "" {
		d := filepath.Join(root, "assets", "music")
		if _, err := os.Stat(d); err == nil {
			return d
		}
	}
	return ""
}

// EnsureMusic fills audio.music from the local library when the planner
// left it empty. Returns true when it changed the plan. Music is a
// default finish, not an optional garnish — a silent bed is a choice
// the director must make explicitly, and the prompt already asks.
func EnsureMusic(p *ir.Plan, track string) bool {
	if p == nil || track == "" {
		return false
	}
	if p.Audio == nil {
		p.Audio = &ir.Audio{VoiceCleanup: true}
	}
	if p.Audio.Music != "" {
		return false
	}
	p.Audio.Music = track
	return true
}
