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
	"creatorscut/workers/render"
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
	music := ""
	var sfx []sfxClip
	if p.Audio != nil {
		music = render.MusicFile(opts.MusicDir, p.Audio.Music)
		for _, e := range p.Audio.SFX {
			if f := sfxFile(opts.SfxDir, e.Name); f != "" {
				sfx = append(sfx, sfxClip{path: f, at: e.At})
			}
		}
	}
	if err := muxAudio(ctx, src, proj, raw, dst, music, sfx); err != nil {
		return fmt.Errorf("composition audio: %w", err)
	}
	if _, err := os.Stat(dst); err != nil {
		return fmt.Errorf("composition: output missing: %w", err)
	}
	return nil
}

// sfxClip is one resolved sound effect: file path + output-timeline offset.
type sfxClip struct {
	path string
	at   float64
}

// sfxFile resolves an event name to an audio file under dir: exact path,
// then dir/name, then the first dir/name.* match. Empty dir or no match
// returns "" — missing SFX must never fail a render.
func sfxFile(dir, name string) string {
	if dir == "" || name == "" {
		return ""
	}
	if filepath.IsAbs(name) {
		if _, err := os.Stat(name); err == nil {
			return name
		}
		return ""
	}
	for _, cand := range []string{name, name + ".wav", name + ".mp3", name + ".m4a", name + ".ogg"} {
		p := filepath.Join(dir, cand)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	matches, _ := filepath.Glob(filepath.Join(dir, name+".*"))
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}

// muxAudio builds the output audio track: footage scenes play their source
// range (retimed), card/mute scenes contribute silence, then music ducks
// under the voice bus, SFX land at their timestamps, and loudnorm finishes.
// Video is stream-copied from the HyperFrames render.
func muxAudio(ctx context.Context, src string, proj *Project, videoPath, dst, music string, sfx []sfxClip) error {
	probe, err := media.FFProbe(ctx, src)
	if err != nil {
		return err
	}
	hasSrcAudio := probe.HasAudio
	var parts []string
	var refs []string
	// One asplit feeds every footage scene — an input pad can't feed two
	// filter chains directly.
	var splitLabels []string
	splitIdx := 0
	for i, kind := range proj.SceneKind {
		sc := proj.Scenes[i]
		if (kind == ir.SceneFootage || kind == ir.SceneComposite) && hasSrcAudio && sc.Audio != ir.AudioMute {
			splitLabels = append(splitLabels, fmt.Sprintf("[sa%d]", splitIdx))
			splitIdx++
		}
	}
	var fc strings.Builder
	if splitIdx > 0 {
		fc.WriteString("[1:a]asplit=" + strconv.Itoa(splitIdx))
		for _, l := range splitLabels {
			fc.WriteString(l)
		}
		fc.WriteString(";")
	}
	si := 0
	for i, kind := range proj.SceneKind {
		label := fmt.Sprintf("[a%d]", i)
		sc := proj.Scenes[i]
		// Cards, muted scenes, and sources without audio all get silence.
		if (kind == ir.SceneFootage || kind == ir.SceneComposite) && hasSrcAudio && sc.Audio != ir.AudioMute {
			parts = append(parts, fmt.Sprintf("%satrim=start=%s:end=%s,asetpts=PTS-STARTPTS%s,aformat=sample_rates=48000:channel_layouts=stereo[a%d]",
				splitLabels[si], fnum(sc.In), fnum(sc.Out), atempoChain(sceneSpeed(sc)), i))
			si++
		} else {
			parts = append(parts, fmt.Sprintf("anullsrc=channel_layout=stereo:sample_rate=48000,atrim=start=0:end=%s,asetpts=PTS-STARTPTS,aformat=sample_rates=48000:channel_layouts=stereo[a%d]",
				fnum(proj.SceneDur[i]), i))
		}
		refs = append(refs, label)
	}
	n := len(proj.SceneKind)
	for _, p := range parts {
		fc.WriteString(p)
		fc.WriteString(";")
	}
	fc.WriteString(strings.Join(refs, ""))
	fc.WriteString(fmt.Sprintf(" concat=n=%d:v=0:a=1 [acat];", n))
	// Final bus: voice always leads (amix duration=first bounds the mix),
	// ducked music and SFX are beds mixed in beside it.
	voice := "[acat]"
	var beds []string
	sfxBase := 2 // input index of the first sfx file
	if music != "" {
		sfxBase = 3
		fc.WriteString("[2:a]aformat=sample_rates=48000:channel_layouts=stereo,volume=0.14,apad[mus];" +
			"[acat]asplit=2[voice][key];" +
			"[mus][key]sidechaincompress=threshold=0.02:ratio=8:attack=20:release=400[duck];")
		voice = "[voice]"
		beds = append(beds, "[duck]")
	}
	for j, s := range sfx {
		ms := int(s.at * 1000)
		if ms < 0 {
			ms = 0
		}
		lbl := fmt.Sprintf("[sfx%d]", j)
		beds = append(beds, lbl)
		fc.WriteString(fmt.Sprintf("[%d:a]aformat=sample_rates=48000:channel_layouts=stereo,adelay=%d|%d,volume=0.9,apad%s;",
			sfxBase+j, ms, ms, lbl))
	}
	if len(beds) == 0 {
		fc.WriteString(voice + "loudnorm=I=-16:TP=-1.5:LRA=11[aout]")
	} else {
		mix := voice
		for _, b := range beds {
			mix += b
		}
		fc.WriteString(fmt.Sprintf("%samix=inputs=%d:duration=first:dropout_transition=2,loudnorm=I=-16:TP=-1.5:LRA=11[aout]",
			mix, len(beds)+1))
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	args := []string{"-y", "-i", videoPath, "-i", src}
	if music != "" {
		args = append(args, "-stream_loop", "-1", "-i", music)
	}
	for _, s := range sfx {
		args = append(args, "-i", s.path)
	}
	args = append(args, "-filter_complex", fc.String(),
		"-map", "0:v", "-map", "[aout]",
		"-c:v", "copy", "-c:a", "aac", "-b:a", "192k",
		"-movflags", "+faststart", "-shortest", dst)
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
