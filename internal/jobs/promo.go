package jobs

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
	"creatorscut/workers/analyze"
	"creatorscut/workers/composition"
	"creatorscut/workers/ingest"
	"creatorscut/workers/plan"
)

// Promo job fields ride on Job: Mode=="promo" selects runPromo instead of
// the footage pipeline. Script is the narration text (or a .txt path);
// Assets are local files copied into the job's asset dir for image scenes;
// Voice overrides the TTS voice id (env PROMO_VOICE, default af_heart).

// aspectDims maps the job aspect to the slate resolution. The promo source
// is a generated voiceover slate — never seen, but footage-scene fallback
// would show it, so it gets the real output dims and brand ground color.
func aspectDims(aspect string) (int, int) {
	switch aspect {
	case "1:1":
		return 1080, 1080
	case "16:9":
		return 1920, 1080
	case "4:5":
		return 1080, 1350
	default:
		return 1080, 1920
	}
}

// scriptText resolves j.Script: literal narration text, or a readable .txt
// path (API clients shouldn't have to inline long scripts).
func scriptText(script string) (string, error) {
	if script == "" {
		return "", fmt.Errorf("promo: script is required")
	}
	if st, err := os.Stat(script); err == nil && !st.IsDir() &&
		strings.HasSuffix(strings.ToLower(script), ".txt") {
		b, err := os.ReadFile(script)
		if err != nil {
			return "", fmt.Errorf("promo: read script file: %w", err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	return script, nil
}

// runPromo executes the ad pipeline: script → TTS voiceover → generated
// slate source → ingest+analyze (transcript words come free) → promo plan
// → approval gate. Render reuses the footage path with VoiceOver+AssetsDir.
func (m *Manager) runPromo(ctx context.Context, j *Job) {
	defer func() {
		if r := recover(); r != nil {
			m.fail(j, fmt.Errorf("panic: %v", r))
		}
	}()
	if err := os.MkdirAll(j.WorkDir, 0o755); err != nil {
		m.fail(j, err)
		return
	}
	if err := os.MkdirAll(j.OutDir, 0o755); err != nil {
		m.fail(j, err)
		return
	}
	script, err := scriptText(j.Script)
	if err != nil {
		m.fail(j, err)
		return
	}

	// Product/brand assets → job asset dir (image scenes resolve basenames).
	assetDir := filepath.Join(j.WorkDir, "assets")
	for _, a := range j.Assets {
		if !m.sourceAllowed(a) {
			m.fail(j, fmt.Errorf("promo asset outside data dir: %s (set CREATORSCUT_ALLOW_ANY_SOURCE=1 for dev fixtures)", a))
			return
		}
	}
	for _, a := range j.Assets {
		if err := copyAsset(a, assetDir); err != nil {
			m.fail(j, fmt.Errorf("promo asset %s: %w", a, err))
			return
		}
	}

	m.setStatus(j, StatusIngesting, "voice")
	voice := j.Voice
	if voice == "" {
		voice = os.Getenv("PROMO_VOICE")
	}
	speed := os.Getenv("PROMO_VOICE_SPEED")
	if speed == "" {
		speed = "1.0"
	}
	voPath := filepath.Join(j.WorkDir, "voice", "vo.wav")
	if err := media.Speak(ctx, script, voice, speed, voPath); err != nil {
		m.fail(j, fmt.Errorf("promo voice: %w", err))
		return
	}

	// Slate source: brand-ground video carrying the voiceover. ingest and
	// analyze run unchanged — Parakeet transcribes the TTS audio into word
	// timestamps for ducking and review.
	m.setStatus(j, StatusIngesting, "source")
	w, h := aspectDims(m.Aspect)
	srcPath := filepath.Join(j.WorkDir, "source.mp4")
	if err := media.RunFFmpeg(ctx,
		"-y", "-f", "lavfi", "-i",
		fmt.Sprintf("color=c=0x101014:s=%dx%d:r=30", w, h),
		"-i", voPath,
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k", "-shortest", "-movflags", "+faststart",
		srcPath); err != nil {
		m.fail(j, fmt.Errorf("promo slate: %w", err))
		return
	}

	m.setStatus(j, StatusIngesting, "ingest")
	ing := &ingest.Stage{WorkDir: j.WorkDir}
	io, err := ing.Run(ctx, srcPath)
	if err != nil {
		m.fail(j, fmt.Errorf("ingest: %w", err))
		return
	}

	m.setStatus(j, StatusAnalyzing, "analyze")
	an := &analyze.Stage{WorkDir: j.WorkDir}
	f, err := an.Run(ctx, io.Mezzanine)
	if err != nil {
		m.fail(j, fmt.Errorf("analyze: %w", err))
		return
	}
	writeArtifact(j.OutDir, "facts.json", f)

	m.setStatus(j, StatusAnalyzing, "plan")
	pp := plan.Params{
		SrcKey: io.Mezzanine, Aspect: m.Aspect,
		CaptionSt: m.CapStyle, CaptionOn: false, Scenes: true,
		Promo:            true,
		Script:           script,
		AssetsManifest:   plan.AssetManifest(os.Getenv("MUSIC_DIR"), os.Getenv("SFX_DIR")),
		MusicTrack:       plan.FirstMusicTrack(os.Getenv("MUSIC_DIR")),
		ImageManifest:    plan.ImageManifest(assetDir),
		RegistryManifest: composition.RegistryCatalogText(),
		BrandKitManifest: composition.BrandKitCatalogText(),
	}
	doctrine := plan.DoctrineFromEnv()
	plannerName, provModel, provTemp := "baseline", "", 0.0
	var p *ir.Plan
	if cfg := plan.FromEnv(); cfg != nil {
		if lp, err := cfg.Generate(ctx, f, pp, doctrine); err == nil {
			p = lp
			plannerName, provModel, provTemp = "llm", cfg.Model, cfg.Temperature
		} else {
			log.Printf("[jobs] promo planner llm failed (%v) — baseline", err)
		}
	}
	if p == nil {
		p, err = plan.BaselinePromo(f, pp, plan.ImageNames(assetDir), script)
		if err != nil {
			m.fail(j, fmt.Errorf("plan: %w", err))
			return
		}
	}
	if plan.EnsureMusic(p, plan.FirstMusicTrack(os.Getenv("MUSIC_DIR"))) {
		fmt.Fprintf(os.Stderr, "[jobs] %s music defaulted from local library\n", j.ID)
	}
	writeArtifact(j.OutDir, "plan.json", p)
	writeArtifact(j.OutDir, "plan-meta.json", plan.ComputeProvenance(f, pp, doctrine, provModel, provTemp, plannerName))

	m.setStatus(j, StatusAwaitingApproval, "awaiting_approval")
}

// copyAsset copies one file (or every file in a dir, non-recursive) into
// dstDir under its basename. Missing sources are fatal — the caller asked
// for these assets explicitly.
func copyAsset(src, dstDir string) error {
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	if !st.IsDir() {
		return copyFile(src, filepath.Join(dstDir, filepath.Base(src)))
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if err := copyFile(filepath.Join(src, e.Name()), filepath.Join(dstDir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
