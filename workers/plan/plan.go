// Package plan builds Edit Plans. Phase 1 ships a deterministic baseline
// planner that turns facts.Facts into a valid ir.Plan without an LLM —
// the product's quality floor. The LLM planner slots in behind the same
// signature once keys/providers are configured.
package plan

import (
	"fmt"
	"strings"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
)

// Params controls baseline planning decisions.
type Params struct {
	SrcKey     string   // artifact key for the mezzanine
	Aspect     string   // "9:16" | "1:1" | "16:9" (used when Aspects empty)
	Aspects    []string // multi-output; overrides Aspect when set
	CaptionSt  string   // caption style id, e.g. "terminal"
	CaptionOn  bool
	TwoPass    bool   // scenes mode: brief pass + per-chapter scene passes
	MusicTrack string // resolved local music bed id for audio.music ("" = none)
	MaxSegs    int    // safety cap on output segments
	Scenes     bool   // ask the LLM for the scenes spine (composition render)
	// AssetsManifest is pre-rendered audio-asset text (AssetManifest) injected
	// into the scene prompt so the planner picks real music/SFX names.
	AssetsManifest string
	// RegistryManifest lists vendored HyperFrames registry components
	// (composition.RegistryCatalogText) so the planner can pick production
	// scenes and fill their variable params.
	RegistryManifest string
	// Promo marks an ad/promo plan: no source footage exists — scenes are
	// cards, images and registry components over a continuous voiceover.
	Promo bool
	// Script is the narration text (user-provided or LLM-drafted upstream).
	Script string
	// ImageManifest lists available product/brand image filenames for
	// image scenes (ImageManifest). Empty = no product shots.
	ImageManifest string
	// BrandKitManifest lists available style packs (composition.
	// BrandKitCatalogText) so the planner can set meta.brand_kit.
	BrandKitManifest string
}

var outputDims = map[string][2]int{
	"9:16": {1080, 1920},
	"1:1":  {1080, 1080},
	"16:9": {1920, 1080},
	"4:5":  {1080, 1350},
}

// Baseline produces a plan: keep voice, drop dead air > maxSilence,
// merge short gaps, caption the transcript, one hero callout at the
// highest-energy moment.
func Baseline(f *facts.Facts, p Params) (*ir.Plan, error) {
	if f == nil || f.Meta.Duration <= 0 {
		return nil, fmt.Errorf("plan: invalid facts")
	}
	segs := pickSegments(f, p.MaxSegs)
	if len(segs) == 0 {
		return nil, fmt.Errorf("plan: no usable segments in facts")
	}
	for i := range segs {
		segs[i].Src = p.SrcKey
	}

	aspects := p.Aspects
	if len(aspects) == 0 {
		aspects = []string{p.Aspect}
	}
	var outputs []ir.Output
	for _, a := range aspects {
		dims, ok := outputDims[a]
		if !ok {
			return nil, fmt.Errorf("plan: unknown aspect %q", a)
		}
		outputs = append(outputs, ir.Output{Aspect: a, Width: dims[0], Height: dims[1]})
	}

	plan := &ir.Plan{
		Meta: ir.Meta{
			Type:    "talking_head_reel",
			Version: 2,
			Outputs: outputs,
		},
		Timeline: ir.Timeline{Segments: segs},
		Audio:    &ir.Audio{VoiceCleanup: true},
		QA:       []string{"duration_match", "black_frames", "loudness"},
	}
	if p.CaptionOn && len(f.Transcript.Words) > 0 {
		style := p.CaptionSt
		if style == "" {
			style = "clean"
		}
		plan.Captions = &ir.Captions{Style: style, Mode: "word_by_word"}
	}
	plan.Scenes = baselineScenes(f, segs)
	if p.MusicTrack != "" {
		plan.Audio.Music = p.MusicTrack
	}
	if ov := heroOverlay(f, segs); ov != nil {
		plan.Overlays = []ir.Overlay{*ov}
	}
	if err := plan.Validate(); err != nil {
		return nil, fmt.Errorf("baseline plan failed validation: %w", err)
	}
	return plan, nil
}

// pickSegments converts voice intervals into timeline segments, dropping
// silences longer than 1.2s and merging gaps under 0.3s.
func pickSegments(f *facts.Facts, maxSegs int) []ir.Segment {
	const dropSilence = 1.2
	const mergeGap = 0.3
	if maxSegs <= 0 {
		maxSegs = 200
	}

	var segs []ir.Segment
	for _, v := range f.Voice {
		if v.End-v.Start < 0.25 { // drop blips
			continue
		}
		if len(segs) > 0 && v.Start-segs[len(segs)-1].Out <= mergeGap {
			segs[len(segs)-1].Out = v.End
			continue
		}
		segs = append(segs, ir.Segment{
			Src: "", // filled by caller via SrcKey
			In:  v.Start, Out: v.End, Speed: 1.0,
			Reason: "voice",
		})
	}
	// Cut filler intervals out of kept ranges (word-level tightening).
	segs = subtractIntervals(segs, f.Fillers)
	// Split any segment that swallows a long silence.
	var out []ir.Segment
	for _, s := range segs {
		for _, sil := range f.Silences {
			if sil.End-sil.Start > dropSilence && sil.Start > s.In+0.2 && sil.End < s.Out-0.2 {
				out = append(out,
					ir.Segment{Src: s.Src, In: s.In, Out: sil.Start, Speed: 1.0, Reason: "voice"},
					ir.Segment{Src: s.Src, In: sil.End, Out: s.Out, Speed: 1.0, Reason: "voice"})
				goto next
			}
		}
		out = append(out, s)
	next:
	}
	// Long videos need pacing: no kept segment over maxSegLen. Split at
	// the deepest internal silence, else midpoint.
	const maxSegLen = 10.0
	var paced []ir.Segment
	for _, s := range out {
		paced = append(paced, splitLong(s, f.Silences, maxSegLen)...)
	}
	out = paced
	if len(out) > maxSegs {
		out = out[:maxSegs]
	}
	return out
}

// splitLong recursively splits a segment at the longest internal silence
// until every piece is <= maxLen (midpoint fallback when no silence fits).
func splitLong(s ir.Segment, silences []facts.Interval, maxLen float64) []ir.Segment {
	if s.Out-s.In <= maxLen {
		return []ir.Segment{s}
	}
	best, bestLen := -1.0, -1.0
	for _, sil := range silences {
		if sil.Start > s.In+0.5 && sil.End < s.Out-0.5 && sil.End-sil.Start > bestLen {
			best, bestLen = (sil.Start+sil.End)/2, sil.End-sil.Start
		}
	}
	cut := best
	if cut < 0 {
		cut = (s.In + s.Out) / 2
	}
	return append(
		splitLong(ir.Segment{Src: s.Src, In: s.In, Out: cut, Speed: s.Speed, Reason: s.Reason}, silences, maxLen),
		splitLong(ir.Segment{Src: s.Src, In: cut, Out: s.Out, Speed: s.Speed, Reason: s.Reason}, silences, maxLen)...)
}

// heroOverlay places one callout at the loudest envelope window, texted
// from the transcript sentence covering that moment (fallback: first
// sentence). Nil when no transcript exists.
func heroOverlay(f *facts.Facts, segs []ir.Segment) *ir.Overlay {
	if len(f.Transcript.Words) == 0 || len(f.Audio.Envelope) == 0 {
		return nil
	}
	// Map envelope index → time (0.5s windows from audio.go).
	peak, peakIdx := -1e9, 0
	for i, v := range f.Audio.Envelope {
		if v > peak {
			peak, peakIdx = v, i
		}
	}
	at := float64(peakIdx) * 0.5
	text := sentenceAt(f.Transcript.Words, at)
	if text == "" {
		return nil
	}
	outAt, ok := srcToOutput(segs, at)
	if !ok {
		return nil // peak falls in a cut region — no overlay
	}
	return &ir.Overlay{
		At: outAt, Type: ir.OverlayCallout, Text: truncate(text, 60),
		Style: "hero.pop", Dur: 1.6, Track: 1,
	}
}

// srcToOutput maps a source timestamp to output-timeline seconds through
// the segment list (Overlay.At is output-time per the IR contract).
func srcToOutput(segs []ir.Segment, srcT float64) (float64, bool) {
	outT := 0.0
	for _, s := range segs {
		sp := s.Speed
		if sp == 0 {
			sp = 1
		}
		if srcT >= s.In && srcT <= s.Out {
			return outT + (srcT-s.In)/sp, true
		}
		outT += (s.Out - s.In) / sp
	}
	return 0, false
}

// BaselinePromo is the deterministic promo plan when no LLM is configured:
// hook card → product images cycling → a mid benefit card → end card,
// durations spread across the voiceover length. images are filenames from
// the promo asset dir (may be empty — cards carry the whole spot then).
func BaselinePromo(f *facts.Facts, p Params, images []string, script string) (*ir.Plan, error) {
	if f == nil || f.Meta.Duration <= 0 {
		return nil, fmt.Errorf("plan: invalid facts")
	}
	total := f.Meta.Duration
	aspects := p.Aspects
	if len(aspects) == 0 {
		aspects = []string{p.Aspect}
	}
	var outputs []ir.Output
	for _, a := range aspects {
		dims, ok := outputDims[a]
		if !ok {
			return nil, fmt.Errorf("plan: unknown aspect %q", a)
		}
		outputs = append(outputs, ir.Output{Aspect: a, Width: dims[0], Height: dims[1]})
	}

	// Beat sheet: hook, then alternate image/beneath-text beats sized to
	// fill the narration, then the CTA. Durations are proportional shares
	// of the voiceover so the mix never outruns the picture.
	type beat struct {
		kind      string
		component string
		src       string
		text      string
		weight    float64
	}
	hookText := "New. Better. Yours."
	if len(script) > 0 {
		// First sentence of the script is the hook the voice actually says.
		if i := strings.IndexAny(script, ".!?"); i > 0 && i < 90 {
			hookText = script[:i+1]
		} else if len(script) < 90 {
			hookText = script
		}
	}
	// Second script sentence becomes the mid-roll claim card; the first
	// is already the hook.
	midText := ""
	if sentences := strings.FieldsFunc(script, func(r rune) bool { return r == '.' || r == '!' || r == '?' }); len(sentences) > 1 {
		midText = strings.TrimSpace(sentences[1])
		if len(midText) > 70 {
			midText = midText[:70]
		}
	}
	beats := []beat{
		{kind: ir.SceneCard, component: "text_card", text: hookText, weight: 1.2},
	}
	if len(images) > 0 {
		for i, img := range images {
			cap := ""
			if i == 0 {
				cap = "See it in action"
			}
			beats = append(beats, beat{kind: ir.SceneImage, src: img, text: cap, weight: 1.6})
		}
	}
	if midText != "" {
		beats = append(beats, beat{kind: ir.SceneCard, component: "text_card", text: midText, weight: 1.3})
	}
	beats = append(beats,
		beat{kind: ir.SceneCard, component: "end_card", text: "Get yours today", weight: 1.4},
	)
	// Normalize weights to the voiceover duration, clamped per scene.
	var wsum float64
	for _, b := range beats {
		wsum += b.weight
	}
	var scenes []ir.Scene
	for _, b := range beats {
		d := total * b.weight / wsum
		if d < 1.2 {
			d = 1.2
		}
		if d > 6 {
			d = 6
		}
		s := ir.Scene{Kind: b.kind, Dur: d, Text: b.text, Reason: "promo baseline"}
		if b.component != "" {
			s.Component = b.component
		}
		if b.src != "" {
			s.Src = b.src
		}
		scenes = append(scenes, s)
	}
	plan := &ir.Plan{
		Meta:   ir.Meta{Type: "product_promo", Version: 2, Outputs: outputs},
		Scenes: scenes,
		Audio:  &ir.Audio{VoiceCleanup: true},
		QA:     []string{"duration_match", "black_frames", "loudness"},
	}
	if p.MusicTrack != "" {
		plan.Audio.Music = p.MusicTrack
	}
	if err := plan.Validate(); err != nil {
		return nil, fmt.Errorf("promo baseline failed validation: %w", err)
	}
	return plan, nil
}

func sentenceAt(words []facts.Word, t float64) string {
	var b strings.Builder
	for _, w := range words {
		if w.Start <= t && w.End >= t-0.5 {
			b.WriteString(w.Text)
			b.WriteByte(' ')
		}
	}
	return strings.TrimSpace(b.String())
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

// baselineScenes converts picked voice segments into director scenes:
// odd segments become caption-band composites (speaker stays visible,
// first words ride as a band), even segments stay clean footage. This
// is the deterministic floor — credible, not inspired.
func baselineScenes(f *facts.Facts, segs []ir.Segment) []ir.Scene {
	scenes := make([]ir.Scene, 0, len(segs))
	for i, s := range segs {
		if i%2 == 1 {
			scenes = append(scenes, ir.Scene{
				Kind: ir.SceneComposite, Src: s.Src, In: s.In, Out: s.Out, Speed: 1.0,
				Component: "caption_band", Text: wordsInRange(f, s.In, s.Out, 6),
				Dur:   s.Out - s.In,
				Audio: ir.AudioVoicePiP, Reason: "voice (caption band)",
			})
			continue
		}
		scenes = append(scenes, ir.Scene{
			Kind: ir.SceneFootage, Src: s.Src, In: s.In, Out: s.Out, Speed: 1.0,
			Layout: ir.LayoutFull, Audio: ir.AudioVoiceFull, Reason: "voice",
		})
	}
	return scenes
}

// wordsInRange joins the first n transcript words overlapping [in,out].
func wordsInRange(f *facts.Facts, in, out float64, n int) string {
	var parts []string
	for _, w := range f.Transcript.Words {
		if w.Start >= in && w.End <= out+0.01 && len(parts) < n {
			parts = append(parts, w.Text)
		}
	}
	return strings.Join(parts, " ")
}

// subtractIntervals cuts filler intervals out of segments, dropping
// slivers under 0.25s. Deterministic baseline equivalent of the LLM's
// filler-aware ranges.
func subtractIntervals(segs []ir.Segment, cuts []facts.Interval) []ir.Segment {
	if len(cuts) == 0 {
		return segs
	}
	var out []ir.Segment
	for _, s := range segs {
		pieces := []ir.Segment{s}
		for _, c := range cuts {
			var next []ir.Segment
			for _, pc := range pieces {
				if c.End <= pc.In || c.Start >= pc.Out {
					next = append(next, pc)
					continue
				}
				if c.Start > pc.In+0.05 {
					left := pc
					left.Out = c.Start
					next = append(next, left)
				}
				if c.End < pc.Out-0.05 {
					right := pc
					right.In = c.End
					next = append(next, right)
				}
			}
			pieces = next
		}
		for _, pc := range pieces {
			if pc.Out-pc.In >= 0.25 {
				out = append(out, pc)
			}
		}
	}
	return out
}
