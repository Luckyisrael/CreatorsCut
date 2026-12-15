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

// analyzeScenes detects hard cuts, scores motion per frame, then labels
// each segment. Per-frame luma deltas (tblend difference → signalstats
// YAVG at 2fps) are bucketed into scene segments for a real per-segment
// motion score. Type stays "mixed" until face-track/VAD workers feed the
// classifier their signals.
func (s *Stage) analyzeScenes(ctx context.Context, src string, f *facts.Facts) error {
	cuts, err := detectCuts(ctx, src, 0.35)
	if err != nil {
		return err
	}
	frames, err := motionFrames(ctx, src)
	if err != nil {
		return err
	}
	f.Scenes = classifyScenes(cuts, frames, f.Face.Samples, f.Meta.Duration)
	f.Meta.HasMotion = avgMotion(f.Scenes) > 1.0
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

// motionFrame is one sampled luma-delta measurement.
type motionFrame struct {
	T    float64
	YAVG float64
}

var (
	reFramePts = regexp.MustCompile(`pts_time:([\d.]+)`)
	reYAVG     = regexp.MustCompile(`YAVG=([\d.]+)`)
)

// motionFrames samples inter-frame luma difference at 2fps on tiny frames.
func motionFrames(ctx context.Context, src string) ([]motionFrame, error) {
	vf := "fps=2,scale=160:90,tblend=all_mode=difference,signalstats,metadata=mode=print"
	cmd := exec.CommandContext(ctx, ffmpegBin(), "-hide_banner", "-i", src,
		"-vf", vf, "-f", "null", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("motion score: %w", err)
	}
	var frames []motionFrame
	var curT float64 = -1
	for _, line := range strings.Split(string(out), "\n") {
		if m := reFramePts.FindStringSubmatch(line); m != nil {
			if t, err := strconv.ParseFloat(m[1], 64); err == nil {
				curT = t
			}
		}
		if m := reYAVG.FindStringSubmatch(line); m != nil && curT >= 0 {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				frames = append(frames, motionFrame{T: curT, YAVG: v})
			}
		}
	}
	return frames, nil
}

// classifyScenes builds timeline segments from cuts, scores each by mean
// motion, and types them: face present → face_cam; near-zero motion →
// screen_rec; otherwise mixed.
func classifyScenes(cuts []float64, frames []motionFrame, face []facts.FaceSample, dur float64) []facts.SceneSeg {
	bounds := append([]float64{0}, cuts...)
	bounds = append(bounds, dur)
	segs := make([]facts.SceneSeg, 0, len(bounds)-1)
	for i := 0; i+1 < len(bounds); i++ {
		segs = append(segs, facts.SceneSeg{
			Interval:    facts.Interval{Start: bounds[i], End: bounds[i+1]},
			Type:        classifyType(bounds[i], bounds[i+1], frames, face),
			MotionScore: meanMotion(frames, bounds[i], bounds[i+1]),
		})
	}
	return segs
}

// classifyType: face coverage wins (talking-head content), then the
// low-motion heuristic for screen recordings, else mixed.
func classifyType(start, end float64, frames []motionFrame, face []facts.FaceSample) string {
	for _, s := range face {
		if s.T >= start && s.T < end && s.Confidence > 0.5 {
			return "face_cam"
		}
	}
	if meanMotion(frames, start, end) < 0.8 {
		return "screen_rec"
	}
	return "mixed"
}

func meanMotion(frames []motionFrame, start, end float64) float64 {
	var sum float64
	var n int
	for _, fr := range frames {
		if fr.T >= start && fr.T < end {
			sum += fr.YAVG
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func avgMotion(segs []facts.SceneSeg) float64 {
	var sum float64
	for _, s := range segs {
		sum += s.MotionScore
	}
	if len(segs) == 0 {
		return 0
	}
	return sum / float64(len(segs))
}
