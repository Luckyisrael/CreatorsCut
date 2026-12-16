// Command pipeline runs the full local engine: ingest → analyze → plan →
// render on a single footage file. This is the Phase 1 vertical slice —
// the same stages later run as distributed workers.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"creatorscut/internal/config"
	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
	"creatorscut/workers/analyze"
	"creatorscut/workers/composition"
	"creatorscut/workers/ingest"
	"creatorscut/workers/plan"
	"creatorscut/workers/render"
)

func main() {
	config.LoadDotEnv(".env")
	var (
		in       = flag.String("in", "", "input video path (required)")
		work     = flag.String("work", "", "work directory for intermediates (required)")
		outDir   = flag.String("out", "", "output directory (default: <work>/out)")
		aspect   = flag.String("aspect", "9:16", "output aspect: 9:16|1:1|16:9|4:5")
		aspects  = flag.String("aspects", "", "comma-separated multi-output aspects (overrides -aspect)")
		captions = flag.Bool("captions", true, "burn captions when transcript exists")
		capStyle = flag.String("capstyle", "clean", "caption style id")
		quality  = flag.String("quality", "preview", "render quality: preview|master")
		renderer = flag.String("renderer", "auto", "renderer: auto|ffmpeg|composition (auto: scenes→composition)")
		planMode = flag.String("planmode", "scenes", "planner output: scenes|segments (scenes needs LLM; baseline stays segments)")
		factsIn  = flag.String("facts", "", "existing facts.json — skip ingest+analyze (assumes -in is final media)")
		planOnly = flag.Bool("planonly", false, "stop after plan.json — skip render+QA")
		variants = flag.String("variants", "", "comma-separated grade intents — render a style-compare sheet to <out>/compare.png instead of videos")
		planIn   = flag.String("plan", "", "existing plan.json — skip plan stage")
		timeout  = flag.Duration("timeout", 2*time.Hour, "overall pipeline timeout")
	)
	flag.Parse()
	if *in == "" || *work == "" {
		fmt.Fprintln(os.Stderr, "usage: pipeline -in video.mp4 -work dir [-out dir] [-aspect 9:16]")
		os.Exit(2)
	}
	out := *outDir
	if out == "" {
		out = filepath.Join(*work, "out")
	}
	if err := os.MkdirAll(*work, 0o755); err != nil {
		fatal(err)
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	var (
		io  *ingest.Output
		f   *facts.Facts
		err error
	)
	if *factsIn != "" {
		fmt.Println("[1-2/4] skipped — loading facts:", *factsIn)
		io = &ingest.Output{Mezzanine: *in}
		b, err := os.ReadFile(*factsIn)
		if err != nil {
			fatal(fmt.Errorf("read facts: %w", err))
		}
		f = &facts.Facts{}
		if err := json.Unmarshal(b, f); err != nil {
			fatal(fmt.Errorf("parse facts: %w", err))
		}
	} else {
		// 1. INGEST — normalize to mezzanine
		fmt.Println("[1/4] ingest…")
		ing := &ingest.Stage{WorkDir: *work}
		io, err = ing.Run(ctx, *in)
		if err != nil {
			fatal(fmt.Errorf("ingest: %w", err))
		}
		fmt.Printf("      mezzanine: %s (%.1fs, %dx%d@%.0f)\n",
			io.Mezzanine, io.Meta.Duration, io.Meta.Width, io.Meta.Height, io.Meta.FPS)

		// 2. ANALYZE — facts.json
		fmt.Println("[2/4] analyze…")
		an := &analyze.Stage{WorkDir: *work}
		f, err = an.Run(ctx, io.Mezzanine)
		if err != nil {
			fatal(fmt.Errorf("analyze: %w", err))
		}
	}
	factsPath := filepath.Join(out, "facts.json")
	writeJSON(factsPath, f)
	fmt.Printf("      facts: %d words, %d silences, %d scenes, LUFS %.1f\n",
		len(f.Transcript.Words), len(f.Silences), len(f.Scenes), f.Audio.LUFS)

	var p *ir.Plan
	if *planIn != "" {
		fmt.Println("[3/4] skipped — loading plan:", *planIn)
		b, err := os.ReadFile(*planIn)
		if err != nil {
			fatal(fmt.Errorf("read plan: %w", err))
		}
		p = &ir.Plan{}
		if err := json.Unmarshal(b, p); err != nil {
			fatal(fmt.Errorf("parse plan: %w", err))
		}
	} else {
		// 3. PLAN — plan.json (LLM if configured, else deterministic baseline)
		fmt.Println("[3/4] plan…")
		pp := plan.Params{
			SrcKey: io.Mezzanine, Aspect: *aspect,
			CaptionSt: *capStyle, CaptionOn: *captions,
			Scenes:           *planMode == "scenes",
			AssetsManifest:   plan.AssetManifest(os.Getenv("MUSIC_DIR"), os.Getenv("SFX_DIR")),
			RegistryManifest: composition.RegistryCatalogText(),
		}
		if *aspects != "" {
			pp.Aspects = strings.Split(*aspects, ",")
		}
		doctrine := plan.DoctrineFromEnv()
		p, err = generatePlan(ctx, f, pp, doctrine)
		if err != nil {
			fatal(fmt.Errorf("plan: %w", err))
		}
	}
	planPath := filepath.Join(out, "plan.json")
	writeJSON(planPath, p)
	fmt.Printf("      plan v%d: %d segments, captions=%v, overlays=%d\n",
		p.Meta.Version, len(p.FootageSegments()), p.Captions != nil, len(p.Overlays))

	if *planOnly {
		fmt.Println("pipeline complete (plan only)")
		return
	}

	// 3b. VARIANTS — style-compare sheet instead of renders
	if *variants != "" {
		if len(p.Scenes) == 0 {
			fatal(fmt.Errorf("-variants needs a scenes plan (composition renderer)"))
		}
		grades := strings.Split(*variants, ",")
		opts := composition.RenderOpts{
			WorkDir:  filepath.Join(*work, "hf-cmp"),
			HFQuality: "draft",
			Timeout:  3 * time.Hour,
			MusicDir: os.Getenv("MUSIC_DIR"),
			SfxDir:   os.Getenv("SFX_DIR"),
		}
		sheet := filepath.Join(out, "compare.png")
		if _, err := composition.CompareVariants(ctx, io.Mezzanine, p, p.Meta.Outputs[0],
			opts.WorkDir, grades, 0, sheet, opts); err != nil {
			fatal(fmt.Errorf("compare: %w", err))
		}
		fmt.Printf("      compare sheet: %s\n", sheet)
		return
	}

	// 4. RENDER — preview.mp4 + QA
	fmt.Println("[4/4] render…")
	useComp := len(p.Scenes) > 0 && (*renderer == "auto" || *renderer == "composition")
	var rendered []string
	if useComp {
		hq := "draft"
		if *quality == "master" {
			hq = "delivery"
		}
		opts := composition.RenderOpts{
			WorkDir:    filepath.Join(*work, "hf"),
			HFQuality:  hq,
			Timeout:    3 * time.Hour,
			MusicDir:   os.Getenv("MUSIC_DIR"),
			SfxDir:     os.Getenv("SFX_DIR"),
			VoiceSpans: composition.SpeechSpans(f.Transcript.Words, 0.6),
		}
		for _, o := range p.Meta.Outputs {
			dst := filepath.Join(out, "render-"+strings.ReplaceAll(o.Aspect, ":", "x")+".mp4")
			if len(p.Meta.Outputs) == 1 {
				dst = filepath.Join(out, "preview.mp4")
			}
			if err := composition.Render(ctx, io.Mezzanine, p, o, dst, opts.WorkDir, opts); err != nil {
				fatal(fmt.Errorf("composition render: %w", err))
			}
			rendered = append(rendered, dst)
		}
	} else {
		rn := &render.Stage{
			WorkDir:  filepath.Join(*work, "render"),
			Quality:  render.Quality(*quality),
			MusicDir: os.Getenv("MUSIC_DIR"),
			SfxDir:   os.Getenv("SFX_DIR"),
		}
		if len(p.Meta.Outputs) > 1 {
			rendered, err = rn.RunAll(ctx, io.Mezzanine, p, f, out)
		} else {
			mp4 := filepath.Join(out, "preview.mp4")
			err = rn.Run(ctx, io.Mezzanine, p, f, mp4)
			rendered = []string{mp4}
		}
		if err != nil {
			fatal(fmt.Errorf("render: %w", err))
		}
	}
	for _, path := range rendered {
		fmt.Printf("      done: %s\n", path)
	}
	mp4 := rendered[0]

	checks := p.QA
	if len(checks) == 0 {
		checks = []string{"duration_match", "black_frames", "loudness"}
	}
	results := render.RunChecks(ctx, mp4, render.ExpectedDuration(p), checks)
	fmt.Print(render.Summarize(results))
	for _, r := range results {
		if !r.Pass {
			fmt.Println("warning: QA check failed:", r.Name, "-", r.Detail)
		}
	}
	fmt.Println("pipeline complete")
}

// generatePlan prefers the LLM planner when LLM_API_KEY is set; falls
// back to the deterministic baseline on any failure (logged, not fatal).
func generatePlan(ctx context.Context, f *facts.Facts, pp plan.Params, doctrine string) (*ir.Plan, error) {
	if cfg := plan.FromEnv(); cfg != nil {
		p, err := cfg.Generate(ctx, f, pp, doctrine)
		if err == nil {
			fmt.Println("      planner: llm")
			return p, nil
		}
		fmt.Println("      planner: llm failed →", err, "— using baseline")
	}
	p, err := plan.Baseline(f, pp)
	if err != nil {
		return nil, err
	}
	fmt.Println("      planner: baseline")
	return p, nil
}

func writeJSON(path string, v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fatal(fmt.Errorf("marshal %s: %w", path, err))
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		fatal(fmt.Errorf("write %s: %w", path, err))
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
