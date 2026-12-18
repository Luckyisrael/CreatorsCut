package composition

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
	// Resolve audio assets first: the music bed's beat grid snaps card
	// durations before the project is built.
	music, sfx := resolveAssets(ctx, workDir, p, opts)
	plan := *p
	if music != "" {
		if beats, err := media.BeatTimes(ctx, music); err == nil {
			plan.Scenes = snapScenesToBeats(plan.Scenes, beats)
		}
	}

	projDir := filepath.Join(workDir, "hf-"+strings.ReplaceAll(out.Aspect, ":", "x"))
	grade := ""
	if g, err := media.ResolveGrade(ctx, projDir, plan.Meta.Grade); err == nil {
		grade = g
	} else if plan.Meta.Grade != "" {
		fmt.Fprintf(os.Stderr, "[composition] grade %q unresolved, rendering ungraded: %v\n", plan.Meta.Grade, err)
	}
	kit := LoadBrandKit(plan.Meta.BrandKit, opts.BrandKitsDir)
	proj, err := BuildProject(projDir, &plan, src, out, grade, opts.AssetsDir, kit, opts.Words, opts.Faces)
	if err != nil {
		return err
	}
	if err := gateCheck(ctx, projDir, opts); err != nil {
		return err
	}
	raw := filepath.Join(projDir, "rendered.mp4")
	cached := false
	if os.Getenv("CREATORSCUT_NO_SCENE_CACHE") == "" && len(plan.Scenes) > 1 {
		if assembled, err := renderScenesCached(ctx, src, &plan, proj, out, grade, kit, opts); err == nil {
			raw = assembled
			cached = true
		} else {
			fmt.Fprintf(os.Stderr, "[composition] per-scene render failed (%v); falling back to whole-project render\n", err)
		}
	}
	if !cached {
		if err := RunHyperFrames(ctx, projDir, raw, opts); err != nil {
			return err
		}
	}
	spans := outputSpans(opts.VoiceSpans, proj)
	if err := muxAudio(ctx, src, proj, raw, dst, music, sfx, opts.VoiceOver, spans); err != nil {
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

// muxAudio builds the output audio track: footage scenes play their source
// range (retimed), card/mute scenes contribute silence, then music ducks
// under the voice bus, SFX land at their timestamps, and loudnorm finishes.
// Video is stream-copied from the HyperFrames render. voPath (promo
// voiceover) replaces the per-scene voice bus with one continuous track —
// narration plays under every scene, cards and images included.
func muxAudio(ctx context.Context, src string, proj *Project, videoPath, dst, music string, sfx []sfxClip, voPath string, spans []facts.Interval) error {
	probe, err := media.FFProbe(ctx, src)
	if err != nil {
		return err
	}
	hasSrcAudio := probe.HasAudio && voPath == ""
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
	voice := "[acat]"
	if voPath != "" {
		// The voiceover occupies input 1 (same slot src audio would);
		// apad+atrim pins it to the composition's exact duration.
		fc.WriteString("[1:a]aformat=sample_rates=48000:channel_layouts=stereo,apad," +
			"atrim=start=0:duration=" + fnum(proj.TotalDur) + "[vobus];")
		voice = "[vobus]"
	} else if splitIdx > 0 {
		fc.WriteString("[1:a]asplit=" + strconv.Itoa(splitIdx))
		for _, l := range splitLabels {
			fc.WriteString(l)
		}
		fc.WriteString(";")
	}
	if voPath == "" {
		si := 0
		for i, kind := range proj.SceneKind {
			label := fmt.Sprintf("[a%d]", i)
			sc := proj.Scenes[i]
			// Cards, muted scenes, and sources without audio all get silence.
			if (kind == ir.SceneFootage || kind == ir.SceneComposite) && hasSrcAudio && sc.Audio != ir.AudioMute {
				durOut := (sc.Out - sc.In) / sceneSpeed(sc)
				fade := ""
				if durOut > 0.1 {
					fade = fmt.Sprintf(",afade=t=in:st=0:d=0.015,afade=t=out:st=%s:d=0.015", fnum(durOut-0.015))
				}
				parts = append(parts, fmt.Sprintf("%satrim=start=%s:end=%s,asetpts=PTS-STARTPTS%s,aformat=sample_rates=48000:channel_layouts=stereo%s[a%d]",
					splitLabels[si], fnum(sc.In), fnum(sc.Out), atempoChain(sceneSpeed(sc)), fade, i))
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
	}
	// Final bus: voice always leads (amix duration=first bounds the mix),
	// the music bed and SFX are beds mixed in beside it.
	var beds []string
	sfxBase := 2 // input index of the first sfx file
	if music != "" {
		sfxBase = 3
		// Transcript-driven ducking (HF audio-duck doctrine) beats reactive
		// sidechain compression: exact speech spans, full level in gaps.
		// Falls back to the compressor when spans are absent or too many.
		keySrc := "[acat]"
		if voPath != "" {
			keySrc = "[vobus]"
		}
		if expr := duckExpr(spans, 600); expr != "" {
			fc.WriteString("[2:a]aformat=sample_rates=48000:channel_layouts=stereo," +
				"volume=0.14,volume='" + expr + "':eval=frame,apad[mus];")
			beds = append(beds, "[mus]")
		} else {
			fc.WriteString("[2:a]aformat=sample_rates=48000:channel_layouts=stereo,volume=0.14,apad[mus];" +
				keySrc + "asplit=2[voice][key];" +
				"[mus][key]sidechaincompress=threshold=0.02:ratio=8:attack=20:release=400[duck];")
			voice = "[voice]"
			beds = append(beds, "[duck]")
		}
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
	// Input 1 is the voice source: src audio normally, the voiceover track
	// in promo mode — same slot, so music/SFX indices never shift.
	voiceInput := src
	if voPath != "" {
		voiceInput = voPath
	}
	args := []string{"-y", "-i", videoPath, "-i", voiceInput}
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
