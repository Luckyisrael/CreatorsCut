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
	"time"

	"creatorscut/workers/analyze"
	"creatorscut/workers/ingest"
	"creatorscut/workers/plan"
	"creatorscut/workers/render"
)

func main() {
	var (
		in      = flag.String("in", "", "input video path (required)")
		work    = flag.String("work", "", "work directory for intermediates (required)")
		outDir  = flag.String("out", "", "output directory (default: <work>/out)")
		aspect  = flag.String("aspect", "9:16", "output aspect: 9:16|1:1|16:9|4:5")
		captions = flag.Bool("captions", true, "burn captions when transcript exists")
		capStyle = flag.String("capstyle", "clean", "caption style id")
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

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	// 1. INGEST — normalize to mezzanine
	fmt.Println("[1/4] ingest…")
	ing := &ingest.Stage{WorkDir: *work}
	io, err := ing.Run(ctx, *in)
	if err != nil {
		fatal(fmt.Errorf("ingest: %w", err))
	}
	fmt.Printf("      mezzanine: %s (%.1fs, %dx%d@%.0f)\n",
		io.Mezzanine, io.Meta.Duration, io.Meta.Width, io.Meta.Height, io.Meta.FPS)

	// 2. ANALYZE — facts.json
	fmt.Println("[2/4] analyze…")
	an := &analyze.Stage{WorkDir: *work}
	f, err := an.Run(ctx, io.Mezzanine)
	if err != nil {
		fatal(fmt.Errorf("analyze: %w", err))
	}
	factsPath := filepath.Join(out, "facts.json")
	writeJSON(factsPath, f)
	fmt.Printf("      facts: %d words, %d silences, %d scenes, LUFS %.1f\n",
		len(f.Transcript.Words), len(f.Silences), len(f.Scenes), f.Audio.LUFS)

	// 3. PLAN — plan.json
	fmt.Println("[3/4] plan…")
	pp := plan.Params{
		SrcKey: io.Mezzanine, Aspect: *aspect,
		CaptionSt: *capStyle, CaptionOn: *captions,
	}
	p, err := plan.Baseline(f, pp)
	if err != nil {
		fatal(fmt.Errorf("plan: %w", err))
	}
	planPath := filepath.Join(out, "plan.json")
	writeJSON(planPath, p)
	fmt.Printf("      plan v%d: %d segments, captions=%v, overlays=%d\n",
		p.Meta.Version, len(p.Timeline.Segments), p.Captions != nil, len(p.Overlays))

	// 4. RENDER — preview.mp4
	fmt.Println("[4/4] render…")
	rn := &render.Stage{WorkDir: filepath.Join(*work, "render")}
	mp4 := filepath.Join(out, "preview.mp4")
	if err := rn.Run(ctx, io.Mezzanine, p, f, mp4); err != nil {
		fatal(fmt.Errorf("render: %w", err))
	}
	fmt.Printf("      done: %s\n", mp4)
	fmt.Println("pipeline complete")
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
