package analyze

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"creatorscut/pkg/facts"
)

// analyzeScenes detects hard cuts and scores per-segment motion. Cut times
// come from ffmpeg's scene-score select filter; motion is the mean luma
// delta between consecutive downscaled frames (tblend difference →
// signalstats YAVG). Classification into face_cam/screen_rec/etc. lands
// once face-track and transcript workers feed in — for now segments are
// typed "mixed" with a real motion score.
func (s *Stage) analyzeScenes(ctx context.Context, src string, f *facts.Facts) error {
	cuts, err := detectCuts(ctx, src, 0.35)
	if err != nil {
		return err
	}
	motion, err := motionScore(ctx, src)
	if err != nil {
		return err
	}
	f.Scenes = buildScenes(cuts, motion, f.Meta.Duration)
	f.Meta.HasMotion = motion > 0
	return nil
}

// detectCuts returns timestamps where the scene score exceeds threshold.
var reShowInfo = regexp.MustCompile(`pts_time:([\d.]+)`)

func detectCuts(ctx context.Context, src string, threshold float64) ([]float64, error) {
	vf := fmt.Sprintf("select='gt(scene,%.2f)',showinfo", threshold)
	cmd := exec.CommandContext(ctx, ffmpegBin(), "-hide_banner", "-i", src,
		"-vf", vf, "-f", "null", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("scene detect: %w", err)
	}
	var cuts []float64
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "pts_time:") {
			continue
		}
		if m := reShowInfo.FindStringSubmatch(line); m != nil {
			if t, err := strconv.ParseFloat(m[1], 64); err == nil {
				cuts = append(cuts, t)
			}
		}
	}
	return cuts, nil
}

// motionScore returns mean inter-frame luma difference (0-255 scale) —
// a cheap busyness metric for segment classification.
var reYAVG = regexp.MustCompile(`YAVG=([\d.]+)`)

func motionScore(ctx context.Context, src string) (float64, error) {
	// 2fps, tiny frames: cheap and plenty for a busyness metric.
	vf := "fps=2,scale=160:90,tblend=all_mode=difference,signalstats,metadata=mode=print"
	cmd := exec.CommandContext(ctx, ffmpegBin(), "-hide_banner", "-i", src,
		"-vf", vf, "-f", "null", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("motion score: %w", err)
	}
	var sum float64
	var n int
	for _, m := range reYAVG.FindAllSubmatch(out, -1) {
		if v, err := strconv.ParseFloat(string(m[1]), 64); err == nil {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0, nil
	}
	return sum / float64(n), nil
}

// buildScenes turns cut points + scalar motion into timeline segments.
// Motion is uniform for now; per-segment scoring arrives with the
// face/transcript workers that disambiguate type.
func buildScenes(cuts []float64, motion float64, dur float64) []facts.SceneSeg {
	bounds := append([]float64{0}, cuts...)
	bounds = append(bounds, dur)
	segs := make([]facts.SceneSeg, 0, len(bounds)-1)
	for i := 0; i+1 < len(bounds); i++ {
		segs = append(segs, facts.SceneSeg{
			Interval:    facts.Interval{Start: bounds[i], End: bounds[i+1]},
			Type:        "mixed",
			MotionScore: motion,
		})
	}
	return segs
}
