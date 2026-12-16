package render

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
)

// Quality selects the render tier. Preview is fast/cheap for the approval
// gate; master is the deliverable.
type Quality string

const (
	Preview Quality = "preview"
	Master  Quality = "master"
)

// Stage renders plan against mezzanine src into dst.
type Stage struct {
	WorkDir string
	Quality Quality
	// MusicDir resolves plan.Audio.Music ids to audio files
	// (<id>.mp3|wav|m4a). Empty disables music mixing.
	MusicDir string
}

func (s *Stage) quality() Quality {
	if s.Quality == "" {
		return Preview
	}
	return s.Quality
}

// timeMapFn maps a source-time to output-timeline time through the plan's
// segments. Returns ok=false when t falls outside all segments.
type timeMapFn func(srcT float64) (float64, bool)

// segmentMap builds the source→output clock mapping for a plan.
func segmentMap(p *ir.Plan) timeMapFn {
	type span struct {
		srcIn, srcOut, outT, speed float64
	}
	var spans []span
	outT := 0.0
	for _, s := range p.FootageSegments() {
		sp := span{srcIn: s.In, srcOut: s.Out, outT: outT, speed: s.Speed}
		if sp.speed == 0 {
			sp.speed = 1
		}
		spans = append(spans, sp)
		outT += (s.Out - s.In) / sp.speed
	}
	return func(t float64) (float64, bool) {
		for _, sp := range spans {
			if t >= sp.srcIn && t <= sp.srcOut {
				return sp.outT + (t-sp.srcIn)/sp.speed, true
			}
		}
		return 0, false
	}
}

// ExpectedDuration is the output length implied by the plan.
func ExpectedDuration(p *ir.Plan) float64 {
	return p.Duration()
}

// Run executes the render for the plan's first output. plan must already
// pass Validate().
func (s *Stage) Run(ctx context.Context, src string, p *ir.Plan, f *facts.Facts, dst string) error {
	if err := p.Validate(); err != nil {
		return fmt.Errorf("render: invalid plan: %w", err)
	}
	if len(p.Meta.Outputs) == 0 {
		return fmt.Errorf("render: plan has no outputs")
	}
	return s.renderOne(ctx, src, p, f, p.Meta.Outputs[0], dst)
}

// RunAll renders every declared output to dir/render-<aspect>.mp4 and
// returns the produced paths in plan order.
func (s *Stage) RunAll(ctx context.Context, src string, p *ir.Plan, f *facts.Facts, dir string) ([]string, error) {
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("render: invalid plan: %w", err)
	}
	var paths []string
	for _, out := range p.Meta.Outputs {
		dst := filepath.Join(dir, "render-"+strings.ReplaceAll(out.Aspect, ":", "x")+".mp4")
		if err := s.renderOne(ctx, src, p, f, out, dst); err != nil {
			return paths, err
		}
		paths = append(paths, dst)
	}
	return paths, nil
}

func (s *Stage) renderOne(ctx context.Context, src string, p *ir.Plan, f *facts.Facts, out ir.Output, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(s.WorkDir, 0o755); err != nil {
		return err
	}

	assPath := filepath.Join(s.WorkDir, "captions.ass")
	ass, err := buildASS(p, f, segmentMap(p), out.Width, out.Height)
	if err != nil {
		return err
	}
	if err := os.WriteFile(assPath, []byte(ass), 0o644); err != nil {
		return err
	}

	music, err := s.musicPath(p)
	if err != nil {
		return err
	}
	vf, af := buildGraph(p, out, assPath, music != "")

	args := []string{"-y", "-i", src}
	if music != "" {
		args = append(args, "-stream_loop", "-1", "-i", music)
	}
	args = append(args, "-filter_complex", vf+";"+af,
		"-map", "[vout]", "-map", "[aout]")
	args = append(args, codecArgs(s.quality())...)
	args = append(args, "-movflags", "+faststart", dst)
	if err := media.RunFFmpeg(ctx, args...); err != nil {
		return fmt.Errorf("render ffmpeg: %w", err)
	}
	if _, err := os.Stat(dst); err != nil {
		return fmt.Errorf("render: output missing: %w", err)
	}
	return nil
}

// codecArgs returns codec settings per quality tier.
func codecArgs(q Quality) []string {
	if q == Master {
		return []string{"-c:v", "libx264", "-preset", "slow", "-crf", "18",
			"-c:a", "aac", "-b:a", "192k"}
	}
	return []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "23",
		"-c:a", "aac", "-b:a", "128k"}
}

// musicPath resolves plan.Audio.Music to a file under MusicDir.
func (s *Stage) musicPath(p *ir.Plan) (string, error) {
	if p.Audio == nil {
		return "", nil
	}
	return MusicFile(s.MusicDir, p.Audio.Music), nil
}

// MusicFile resolves a music id to a file under dir
// (<id>.mp3|wav|m4a|aac). Empty dir or id, or a missing asset, yields "".
func MusicFile(dir, id string) string {
	if id == "" || dir == "" {
		return ""
	}
	for _, ext := range []string{".mp3", ".wav", ".m4a", ".aac"} {
		cand := filepath.Join(dir, id+ext)
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return ""
}

// buildGraph produces the filter_complex string. Video: per-segment
// trim+setpts → concat → ass burn → scale/pad. Audio: same trims →
// concat → [music duck under voice] → loudnorm.
func buildGraph(p *ir.Plan, out ir.Output, assPath string, hasMusic bool) (string, string) {
	segs := p.FootageSegments()
	var vparts, aparts []string
	for i, s := range segs {
		vchain := fmt.Sprintf("trim=start=%s:end=%s,setpts=(PTS-STARTPTS)/%s",
			fnum(s.In), fnum(s.Out), fnum(speedOf(s)))
		achain := fmt.Sprintf("atrim=start=%s:end=%s,asetpts=PTS-STARTPTS%s",
			fnum(s.In), fnum(s.Out), atempoChain(speedOf(s)))
		vparts = append(vparts, fmt.Sprintf("[0:v]%s[v%d]", vchain, i))
		aparts = append(aparts, fmt.Sprintf("[0:a]%s[a%d]", achain, i))
	}
	concatIn := func(prefix string) string {
		var refs []string
		for i := range p.FootageSegments() {
			refs = append(refs, fmt.Sprintf("[%s%d]", prefix, i))
		}
		return strings.Join(refs, "")
	}
	vchain := concatIn("v")
	achain := concatIn("a")
	n := len(p.FootageSegments())

	vf := strings.Join(vparts, ";") + ";" +
		fmt.Sprintf("%s concat=n=%d:v=1:a=0 [vcat];", vchain, n) +
		fmt.Sprintf("[vcat]ass='%s'", escapeFilterPath(assPath)) +
		fmt.Sprintf(",scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1[vout]",
			out.Width, out.Height, out.Width, out.Height)

	af := strings.Join(aparts, ";") + ";" +
		fmt.Sprintf("%s concat=n=%d:v=0:a=1 [acat];", achain, n)
	if hasMusic {
		af += "[1:a]volume=0.14,apad[mus];" +
			"[mus][acat]sidechaincompress=threshold=0.02:ratio=8:attack=20:release=400[duck];" +
			"[duck][acat]amix=inputs=2:duration=first:dropout_transition=2,loudnorm=I=-16:TP=-1.5:LRA=11[aout]"
	} else {
		af += "[acat]loudnorm=I=-16:TP=-1.5:LRA=11[aout]"
	}
	return vf, af
}

func fnum(f float64) string { return strconv.FormatFloat(f, 'f', 3, 64) }

func speedOf(s ir.Segment) float64 {
	if s.Speed == 0 {
		return 1
	}
	return s.Speed
}

// atempoChain emits atempo filters whose product equals speed. atempo
// accepts 0.5–2.0 per instance (older ffmpeg), so larger factors chain.
func atempoChain(speed float64) string {
	if speed == 1 {
		return ""
	}
	var parts []string
	for speed > 2.0 {
		parts = append(parts, "atempo=2.0")
		speed /= 2.0
	}
	for speed < 0.5 {
		parts = append(parts, "atempo=0.5")
		speed /= 0.5
	}
	parts = append(parts, fmt.Sprintf("atempo=%s", fnum(speed)))
	return "," + strings.Join(parts, ",")
}

// escapeFilterPath quotes a path for use inside a filtergraph option.
func escapeFilterPath(p string) string {
	return strings.ReplaceAll(p, "'", "\\'")
}
