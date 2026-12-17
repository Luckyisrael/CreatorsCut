package render

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
)

// CheckResult is one QA check outcome.
type CheckResult struct {
	Name   string `json:"name"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail"`
}

var (
	reBlackFrames = regexp.MustCompile(`blackdetect.*blackduration:([\d.]+)`)
	reMeanVol     = regexp.MustCompile(`mean_volume:\s*(-?[\d.]+)`)
)

// RunChecks executes the named QA checks against a rendered file.
// Supported: duration_match, black_frames, loudness, av_sync (duration
// parity is the av_sync proxy at this tier).
func RunChecks(ctx context.Context, path string, expectedDur float64, checks []string) []CheckResult {
	var results []CheckResult
	for _, c := range checks {
		switch c {
		case "duration_match", "av_sync":
			results = append(results, checkDuration(ctx, path, expectedDur))
		case "black_frames":
			results = append(results, checkBlackFrames(ctx, path))
		case "loudness":
			results = append(results, checkLoudness(ctx, path))
		default:
			results = append(results, CheckResult{Name: c, Pass: true, Detail: "unknown check, skipped"})
		}
	}
	return results
}

func checkDuration(ctx context.Context, path string, expected float64) CheckResult {
	p, err := media.FFProbe(ctx, path)
	if err != nil {
		return CheckResult{Name: "duration_match", Pass: false, Detail: err.Error()}
	}
	diff := p.Duration - expected
	if diff < 0 {
		diff = -diff
	}
	pass := diff < 0.6
	return CheckResult{
		Name: "duration_match", Pass: pass,
		Detail: fmt.Sprintf("expected %.2fs got %.2fs (Δ%.2f)", expected, p.Duration, diff),
	}
}

func checkBlackFrames(ctx context.Context, path string) CheckResult {
	cmd := exec.CommandContext(ctx, media.FFmpegBin(), "-hide_banner", "-i", path,
		"-vf", "blackdetect=d=0.1:pix_th=0.10", "-f", "null", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return CheckResult{Name: "black_frames", Pass: false, Detail: err.Error()}
	}
	var total float64
	for _, m := range reBlackFrames.FindAllStringSubmatch(string(out), -1) {
		v, _ := strconv.ParseFloat(m[1], 64)
		total += v
	}
	pass := total < 0.5
	return CheckResult{
		Name: "black_frames", Pass: pass,
		Detail: fmt.Sprintf("black footage %.2fs", total),
	}
}

func checkLoudness(ctx context.Context, path string) CheckResult {
	cmd := exec.CommandContext(ctx, media.FFmpegBin(), "-hide_banner", "-i", path,
		"-af", "volumedetect", "-f", "null", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return CheckResult{Name: "loudness", Pass: false, Detail: err.Error()}
	}
	m := reMeanVol.FindSubmatch(out)
	if m == nil {
		return CheckResult{Name: "loudness", Pass: false, Detail: "no mean_volume in output"}
	}
	v, _ := strconv.ParseFloat(string(m[1]), 64)
	pass := v > -40 && v < -3
	return CheckResult{
		Name: "loudness", Pass: pass,
		Detail: fmt.Sprintf("mean_volume %.1f dB", v),
	}
}

// Summarize prints check results for CLI output.
func Summarize(results []CheckResult) string {
	var b strings.Builder
	for _, r := range results {
		status := "PASS"
		if !r.Pass {
			status = "FAIL"
		}
		fmt.Fprintf(&b, "  [%s] %s — %s\n", status, r.Name, r.Detail)
	}
	return b.String()
}

// PerceivedEditChecks are the plan-level quality gates: they judge the
// plan's shape the way a viewer would — is the speaker present, does
// anything change on screen, is there music? Mechanical extremes fail;
// taste-level shares report as warnings via Detail.
func PerceivedEditChecks(p *ir.Plan) []CheckResult {
	if p == nil || len(p.Scenes) == 0 {
		return []CheckResult{{Name: "perceived_edit", Pass: true, Detail: "segment plan (no scenes to judge)"}}
	}
	var total, faceless, longestFaceless, facelessRun, staticRun, longestStatic, designed float64
	for _, s := range p.Scenes {
		d := s.Duration()
		total += d
		if s.Kind == ir.SceneCard || s.Kind == ir.SceneImage {
			faceless += d
			facelessRun += d
			if facelessRun > longestFaceless {
				longestFaceless = facelessRun
			}
		} else {
			facelessRun = 0
		}
		if s.Kind == ir.SceneCard || s.Kind == ir.SceneComposite || s.Kind == ir.SceneImage {
			designed += d
		}
		if s.Kind == ir.SceneFootage && (s.Layout == "" || s.Layout == ir.LayoutFull) && s.Zoom <= 1 {
			staticRun += d
			if staticRun > longestStatic {
				longestStatic = staticRun
			}
		} else {
			staticRun = 0
		}
	}
	music := p.Audio != nil && p.Audio.Music != ""
	designedShare := 0.0
	if total > 0 {
		designedShare = designed / total
	}
	denom := total
	if denom == 0 {
		denom = 0.001
	}
	return []CheckResult{
		{Name: "faceless_share", Pass: total == 0 || faceless/total <= 0.40,
			Detail: fmt.Sprintf("faceless %.0f%% of %.1fs", 100*faceless/denom, total)},
		{Name: "faceless_stretch", Pass: longestFaceless <= 8,
			Detail: fmt.Sprintf("longest faceless %.1fs (max 8s)", longestFaceless)},
		{Name: "static_stretch", Pass: longestStatic <= 24,
			Detail: fmt.Sprintf("longest static footage %.1fs (max 24s)", longestStatic)},
		{Name: "designed_share", Pass: total < 15 || designedShare >= 0.15,
			Detail: fmt.Sprintf("designed scenes %.0f%% of runtime", 100*designedShare)},
		{Name: "music_present", Pass: music,
			Detail: map[bool]string{true: "music bed set: " + p.Audio.Music, false: "no music bed in plan"}[music]},
	}
}
