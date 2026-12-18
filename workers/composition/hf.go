// Package composition renders scene-based plans (ir.Plan.Scenes) through
// HyperFrames: the Go side compiles scenes into an HTML project, headless
// Chrome captures frames, and ffmpeg conforms the audio track.
package composition

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/media"
)

// hfVersion is pinned via pkg/media.HFVersion — one source for every
// hyperframes CLI call in the repo.

// RenderOpts controls one composition render.
type RenderOpts struct {
	// WorkDir receives the generated HyperFrames project (kept for debug).
	WorkDir string
	// HFQuality maps to hyperframes --quality: draft|looks|delivery.
	HFQuality string
	// BrowserPath overrides HYPERFRAMES_BROWSER_PATH (chrome/chromium).
	BrowserPath string
	// BrandKitsDir resolves plan.Meta.BrandKit style packs (empty →
	// BRAND_KITS_DIR env or the repo's styles/brand-kits).
	BrandKitsDir string
	// Words is the transcript (word timings) for rail captions on
	// footage/composite scenes. Empty → no captions.
	Words []facts.Word
	// Faces is the measured face track for caption/label placement.
	Faces []facts.FaceSample
	// Timeout bounds the whole render; 0 means no extra bound (ctx rules).
	Timeout time.Duration
	// MusicDir resolves plan.Audio.Music ids to audio files, same contract
	// as workers/render Stage.MusicDir. Empty disables the music bed.
	MusicDir string
	// SfxDir resolves plan.Audio.SFX event names to audio files (name or
	// name.* under the dir). Empty disables sound effects.
	SfxDir string
	// VoiceSpans are merged speech intervals in SOURCE seconds
	// (SpeechSpans(f.Transcript.Words, 0.6)). When present, the music bed
	// ducks deterministically under narration instead of sidechain
	// compression. Empty falls back to the compressor.
	VoiceSpans []facts.Interval
	// AssetsDir holds loose files referenced by image scenes (scene.Src is
	// a basename resolved under it). Empty disables image assets.
	AssetsDir string
	// VoiceOver is a continuous narration track (promo mode: TTS voiceover).
	// When set it replaces the per-scene footage audio bus entirely — the
	// voice plays under every scene, cards and images included.
	VoiceOver string
	// SceneCacheDir holds per-scene rendered clips (empty →
	// WorkDir/scene-cache). Jobs pass a shared dir under the data root
	// so identical scenes reuse across jobs.
	SceneCacheDir string
	// NoLock sets HYPERFRAMES_RENDER_LOCK=off for this render. Used by
	// parallel per-scene renders, which would otherwise queue behind
	// the per-account render lock and never actually overlap.
	NoLock bool
}

// RunHyperFrames executes the pinned CLI inside projectDir.
func RunHyperFrames(ctx context.Context, projectDir, outPath string, opts RenderOpts) error {
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	bin := os.Getenv("HYPERFRAMES_BIN")
	if bin == "" {
		bin = "npx"
	}
	args := []string{"--yes", "hyperframes@" + media.HFVersion, "render",
		"--quality", hfQuality(opts.HFQuality), "-o", outPath}
	// benchmark on i5-8350U: 4 workers ~15% faster than the 2-worker default.
	w := os.Getenv("HYPERFRAMES_WORKERS")
	if w == "" {
		w = "4"
	}
	args = append(args, "--workers", w)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = projectDir
	cmd.Env = hfEnv(opts)
	var buf bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stderr, &buf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
	err := cmd.Run()
	if err != nil {
		tail := buf.String()
		if len(tail) > 2000 {
			tail = tail[len(tail)-2000:]
		}
		return fmt.Errorf("hyperframes render: %w\n%s", err, tail)
	}
	if _, err := os.Stat(outPath); err != nil {
		return fmt.Errorf("hyperframes render: output missing: %w", err)
	}
	return nil
}

func hfQuality(q string) string {
	switch q {
	case "delivery":
		return "delivery"
	case "looks":
		return "looks"
	default:
		return "draft"
	}
}

// hfEnv gives the CLI what it needs: ffmpeg/ffprobe on PATH (it encases and
// probes media itself) and a Chrome binary instead of its downloader.
func hfEnv(opts RenderOpts) []string {
	env := os.Environ()
	if dir := filepath.Dir(ffmpegFromEnv()); dir != "" && dir != "." {
		merged := dir + string(os.PathListSeparator) + os.Getenv("PATH")
		env = replaceEnv(env, "PATH", merged)
	}
	browser := opts.BrowserPath
	if browser == "" {
		browser = os.Getenv("HYPERFRAMES_BROWSER_PATH")
	}
	if browser == "" {
		for _, cand := range []string{"/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser"} {
			if _, err := os.Stat(cand); err == nil {
				browser = cand
				break
			}
		}
	}
	if browser != "" {
		env = replaceEnv(env, "HYPERFRAMES_BROWSER_PATH", browser)
	}
	if opts.NoLock {
		env = replaceEnv(env, "HYPERFRAMES_RENDER_LOCK", "off")
	}
	return env
}

// replaceEnv sets key=value in env, replacing any existing entry so the
// child never sees duplicates (last-wins semantics differ across platforms).
func replaceEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := env[:0]
	for _, e := range env {
		if !strings.HasPrefix(e, prefix) {
			out = append(out, e)
		}
	}
	return append(out, prefix+value)
}

func ffmpegFromEnv() string {
	if v := os.Getenv("FFMPEG_PATH"); v != "" {
		return v
	}
	return "ffmpeg"
}

func fnum(f float64) string {
	return strconv.FormatFloat(f, 'f', 3, 64)
}

// writeFile ensures parent dirs exist then writes content.
func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// relNoExt trims a leading ./ for tidy generated markup.
func relNoExt(p string) string { return strings.TrimPrefix(p, "./") }
