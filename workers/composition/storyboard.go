package composition

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
)

// RunSnapshot captures PNG frames at the given output-timeline seconds via
// `hyperframes snapshot`. Returns snapshot paths in --at order.
func RunSnapshot(ctx context.Context, projectDir string, times []float64, outDir string, opts RenderOpts) ([]string, error) {
	if len(times) == 0 {
		return nil, nil
	}
	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}
	bin := os.Getenv("HYPERFRAMES_BIN")
	if bin == "" {
		bin = "npx"
	}
	var ats []string
	for _, t := range times {
		ats = append(ats, strconv.FormatFloat(t, 'f', 2, 64))
	}
	args := []string{"--yes", "hyperframes@" + media.HFVersion, "snapshot",
		"--at", strings.Join(ats, ","), "--no-end", "-o", outDir, "--json"}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = projectDir
	cmd.Env = hfEnv(opts)
	out, err := cmd.CombinedOutput()
	if err != nil {
		tail := string(out)
		if len(tail) > 2000 {
			tail = tail[len(tail)-2000:]
		}
		return nil, fmt.Errorf("hyperframes snapshot: %w\n%s", err, tail)
	}
	// Snapshots land as frame-NN-at-<t>s.png in --at order; zero-padded
	// sequence numbers sort correctly.
	entries, err := filepath.Glob(filepath.Join(outDir, "frame-*.png"))
	if err != nil {
		return nil, err
	}
	sort.Strings(entries)
	return entries, nil
}

// Storyboard renders the scene composition project (no video encode) and
// captures one PNG per scene at its midpoint — the approval-gate preview.
// dstDir receives frame-*.png files; returned paths align with p.Scenes.
func Storyboard(ctx context.Context, src string, p *ir.Plan, out ir.Output, workDir, dstDir string, opts RenderOpts, words []facts.Word, faces []facts.FaceSample) ([]string, error) {
	if len(p.Scenes) == 0 {
		return nil, fmt.Errorf("composition: plan has no scenes")
	}
	projDir := filepath.Join(workDir, "hf-story-"+strings.ReplaceAll(out.Aspect, ":", "x"))
	grade := ""
	if g, err := media.ResolveGrade(ctx, projDir, p.Meta.Grade); err == nil {
		grade = g
	}
	kit := LoadBrandKit(p.Meta.BrandKit, opts.BrandKitsDir)
	proj, err := BuildProject(projDir, p, src, out, grade, opts.AssetsDir, kit, words, faces)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return nil, err
	}
	// Midpoint of each scene on the output timeline.
	var times []float64
	start := 0.0
	for _, d := range proj.SceneDur {
		times = append(times, start+d/2)
		start += d
	}
	return RunSnapshot(ctx, projDir, times, dstDir, opts)
}
