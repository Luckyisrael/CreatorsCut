package composition

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
)

// Render produces the final mp4 for one output: HyperFrames renders the
// scene composition (video only — scene <video> elements are muted), then
// ffmpeg conforms the audio track from the source footage and muxes it.
func Render(ctx context.Context, src string, p *ir.Plan, out ir.Output, dst, workDir string, opts RenderOpts) error {
	if err := p.Validate(); err != nil {
		return fmt.Errorf("composition: invalid plan: %w", err)
	}
	if len(p.Scenes) == 0 {
		return fmt.Errorf("composition: plan has no scenes")
	}
	projDir := filepath.Join(workDir, "hf-"+strings.ReplaceAll(out.Aspect, ":", "x"))
	proj, err := BuildProject(projDir, p, src, out)
	if err != nil {
		return err
	}
	raw := filepath.Join(projDir, "rendered.mp4")
	if err := RunHyperFrames(ctx, projDir, raw, opts); err != nil {
		return err
	}
	if err := muxAudio(ctx, src, proj, raw, dst); err != nil {
		return fmt.Errorf("composition audio: %w", err)
	}
	if _, err := os.Stat(dst); err != nil {
		return fmt.Errorf("composition: output missing: %w", err)
	}
	return nil
}

// muxAudio builds the output audio track: footage scenes play their source
// range (retimed), card/mute scenes contribute silence, then loudnorm.
// Video is stream-copied from the HyperFrames render.
func muxAudio(ctx context.Context, src string, proj *Project, videoPath, dst string) error {
	probe, err := media.FFProbe(ctx, src)
	if err != nil {
		return err
	}
	hasSrcAudio := probe.HasAudio
	var parts []string
	var refs []string
	for i, kind := range proj.SceneKind {
		label := fmt.Sprintf("[a%d]", i)
		sc := proj.Scenes[i]
		// Cards, muted scenes, and sources without audio all get silence.
		if (kind == ir.SceneFootage || kind == ir.SceneComposite) && hasSrcAudio && sc.Audio != ir.AudioMute {
			parts = append(parts, fmt.Sprintf("[1:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS%s[a%d]",
				fnum(sc.In), fnum(sc.Out), atempoChain(sceneSpeed(sc)), i))
		} else {
			parts = append(parts, fmt.Sprintf("anullsrc=channel_layout=stereo:sample_rate=48000,atrim=start=0:end=%s,asetpts=PTS-STARTPTS[a%d]",
				fnum(proj.SceneDur[i]), i))
		}
		refs = append(refs, label)
	}
	n := len(proj.SceneKind)
	var fc strings.Builder
	for _, p := range parts {
		fc.WriteString(p)
		fc.WriteString(";")
	}
	fc.WriteString(strings.Join(refs, ""))
	fc.WriteString(fmt.Sprintf(" concat=n=%d:v=0:a=1,loudnorm=I=-16:TP=-1.5:LRA=11[aout]", n))

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	args := []string{"-y", "-i", videoPath, "-i", src,
		"-filter_complex", fc.String(),
		"-map", "0:v", "-map", "[aout]",
		"-c:v", "copy", "-c:a", "aac", "-b:a", "192k",
		"-movflags", "+faststart", "-shortest", dst}
	return media.RunFFmpeg(ctx, args...)
}

func sceneSpeed(s ir.Scene) float64 {
	if s.Speed == 0 {
		return 1
	}
	return s.Speed
}

// atempoChain mirrors workers/render's: atempo accepts 0.5–2.0 per instance.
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
	parts = append(parts, "atempo="+strconv.FormatFloat(speed, 'f', 3, 64))
	return "," + strings.Join(parts, ",")
}
