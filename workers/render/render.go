package render

import (
	"context"
	"fmt"
	"log"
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
	// SfxDir resolves plan.Audio.SFX event names to audio files. Empty
	// disables sound effects (media-use resolve is not used on this path).
	SfxDir string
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
	var sfx []sfxEvent
	if p.Audio != nil {
		for _, e := range p.Audio.SFX {
			if f := media.SfxFile(s.SfxDir, e.Name); f != "" {
				sfx = append(sfx, sfxEvent{path: f, at: e.At})
			} else {
				log.Printf("[render] sfx %q unresolved — skipped", e.Name)
			}
		}
	}
	sfxAts := make([]float64, len(sfx))
	for i, e := range sfx {
		sfxAts[i] = e.at
	}
	vf, af := buildGraph(p, out, assPath, music != "", sfxAts)

	args := []string{"-y", "-i", src}
	if music != "" {
		args = append(args, "-stream_loop", "-1", "-i", music)
	}
	for _, e := range sfx {
		args = append(args, "-i", e.path)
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

// sfxEvent is one resolved sound effect: file path + output-timeline offset.
type sfxEvent struct {
	path string
	at   float64
}

// buildGraph produces the filter_complex string. Video: per-segment
// trim+setpts → concat → ass burn → scale/pad. Audio: same trims →
// concat → [music duck under voice] → [sfx beds] → loudnorm.
// Input layout: 0=src, 1=music (if hasMusic), then sfx files in order.
func buildGraph(p *ir.Plan, out ir.Output, assPath string, hasMusic bool, sfxAts []float64) (string, string) {
	segs := p.FootageSegments()
	var vparts, aparts []string
	for i, s := range segs {
		vchain := fmt.Sprintf("trim=start=%s:end=%s,setpts=(PTS-STARTPTS)/%s",
			fnum(s.In), fnum(s.Out), fnum(speedOf(s)))
		achain := fmt.Sprintf("atrim=start=%s:end=%s,asetpts=PTS-STARTPTS%s",
			fnum(s.In), fnum(s.Out), atempoChain(speedOf(s)))
		achain += microFade(s)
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
	// Voice leads the final amix (duration=first bounds the mix); ducked
	// music and SFX are beds. acat must be split before multiple consumers —
	// a link label feeds exactly one filter input.
	voice := "[acat]"
	var beds []string
	sfxBase := 1
	if hasMusic {
		sfxBase = 2
		af += "[1:a]aformat=sample_rates=48000:channel_layouts=stereo,volume=0.14,apad[mus];" +
			"[acat]asplit=2[voice][key];" +
			"[mus][key]sidechaincompress=threshold=0.02:ratio=8:attack=20:release=400[duck];"
		voice = "[voice]"
		beds = append(beds, "[duck]")
	}
	for j, at := range sfxAts {
		ms := int(at * 1000)
		if ms < 0 {
			ms = 0
		}
		lbl := fmt.Sprintf("[sfx%d]", j)
		beds = append(beds, lbl)
		af += fmt.Sprintf("[%d:a]aformat=sample_rates=48000:channel_layouts=stereo,adelay=%d|%d,volume=0.9,apad%s;",
			sfxBase+j, ms, ms, lbl)
	}
	if len(beds) == 0 {
		af += voice + "loudnorm=I=-16:TP=-1.5:LRA=11[aout]"
	} else {
		mix := voice
		for _, b := range beds {
			mix += b
		}
		af += fmt.Sprintf("%samix=inputs=%d:duration=first:dropout_transition=2,loudnorm=I=-16:TP=-1.5:LRA=11[aout]",
			mix, len(beds)+1)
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

// microFade returns 15ms in/out fades for one audio segment so hard
// concat cuts never click. Duration-preserving (no acrossfade drift).
func microFade(s ir.Segment) string {
	sp := speedOf(s)
	d := (s.Out - s.In) / sp
	if d <= 0.1 {
		return ""
	}
	return fmt.Sprintf(",afade=t=in:st=0:d=0.015,afade=t=out:st=%s:d=0.015", fnum(d-0.015))
}
