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
	SrcKey    string   // artifact key for the mezzanine
	Aspect    string   // "9:16" | "1:1" | "16:9" (used when Aspects empty)
	Aspects   []string // multi-output; overrides Aspect when set
	CaptionSt string   // caption style id, e.g. "terminal"
	CaptionOn bool
	MaxSegs   int  // safety cap on output segments
	Scenes    bool // ask the LLM for the scenes spine (composition render)
	// AssetsManifest is pre-rendered audio-asset text (AssetManifest) injected
	// into the scene prompt so the planner picks real music/SFX names.
	AssetsManifest string
	// RegistryManifest lists vendored HyperFrames registry components
	// (composition.RegistryCatalogText) so the planner can pick production
	// scenes and fill their variable params.
	RegistryManifest string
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
			Version: 1,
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
