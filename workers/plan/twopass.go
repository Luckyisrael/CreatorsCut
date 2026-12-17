package plan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
)

// Two-pass directing: pass 1 sees the whole video and writes the brief
// + beat outline; pass 2 directs one chapter at a time with only local
// facts. This keeps each LLM call inside free-tier token budgets on
// long footage and forces the creative choice (brief + signature
// device) to be made once, globally, instead of drifting per chunk.

type beatOutline struct {
	ID     int     `json:"id"`
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
	Intent string  `json:"intent"`
	Device string  `json:"device"`
}

type briefOutline struct {
	Brief           string        `json:"brief"`
	SignatureDevice string        `json:"signature_device"`
	Grade           string        `json:"grade,omitempty"`
	BrandKit        string        `json:"brand_kit,omitempty"`
	Music           string        `json:"music,omitempty"`
	Beats           []beatOutline `json:"beats"`
}

type chapterFragment struct {
	Scenes   []ir.Scene    `json:"scenes"`
	Overlays []ir.Overlay  `json:"overlays,omitempty"`
	SFX      []ir.SFXEvent `json:"sfx,omitempty"`
}

// GenerateTwoPass runs brief → chapters → assembled plan. doctrineBrief
// and doctrineScenes are the two runtime skill bundles.
// GenerateTwoPass is the preferred directing path; when it fails
// (chapter TPM exhaustion, guardrail breach at assembly) it falls
// back to single-pass Generate rather than discarding directing
// altogether — callers would otherwise land on the deterministic
// baseline. Live: FreshTest assembly breached the faceless guardrail
// at 8.1s and the whole plan was thrown away.
func (c *LLMConfig) GenerateTwoPass(ctx context.Context, f *facts.Facts, p Params, doctrineBrief, doctrineScenes string) (*ir.Plan, error) {
	plan, err := c.generateTwoPassStrict(ctx, f, p, doctrineBrief, doctrineScenes)
	if err == nil {
		return plan, nil
	}
	single, serr := c.Generate(ctx, f, p, doctrineScenes)
	if serr != nil {
		return nil, fmt.Errorf("%w (single-pass fallback also failed: %v)", err, serr)
	}
	return single, nil
}

func (c *LLMConfig) generateTwoPassStrict(ctx context.Context, f *facts.Facts, p Params, doctrineBrief, doctrineScenes string) (*ir.Plan, error) {
	factsJSON, err := json.Marshal(compactFactsLite(f))
	if err != nil {
		return nil, fmt.Errorf("plan: marshal facts: %w", err)
	}
	outline, err := c.planBrief(ctx, factsJSON, p, doctrineBrief)
	if err != nil {
		return nil, err
	}
	chapters := groupBeats(outline.Beats)
	plan := &ir.Plan{
		Meta: ir.Meta{
			Type:     "talking_head_reel",
			Version:  ir.PlanVersion,
			Brief:    outline.Brief,
			Grade:    outline.Grade,
			BrandKit: outline.BrandKit,
			Outputs:  requestedOutputs(p),
		},
		Audio: &ir.Audio{VoiceCleanup: true, Music: outline.Music},
		QA:    []string{"duration_match", "black_frames", "loudness"},
	}
	outOffset := 0.0
	for ci, beats := range chapters {
		frag, err := c.planChapter(ctx, f, p, doctrineScenes, outline, beats, ci, len(chapters))
		if err != nil {
			return nil, err
		}
		for i := range frag.Scenes {
			s := &frag.Scenes[i]
			if s.Kind == ir.SceneFootage || s.Kind == ir.SceneComposite {
				s.Src = p.SrcKey
			}
			plan.Scenes = append(plan.Scenes, *s)
		}
		for _, ov := range frag.Overlays {
			ov.At += outOffset
			plan.Overlays = append(plan.Overlays, ov)
		}
		for _, ev := range frag.SFX {
			ev.At += outOffset
			plan.Audio.SFX = append(plan.Audio.SFX, ev)
		}
		for _, s := range frag.Scenes {
			outOffset += s.Duration()
		}
	}
	if err := plan.Validate(); err != nil {
		return nil, fmt.Errorf("plan: two-pass assembly invalid: %w", err)
	}
	return plan, nil
}

// planBrief is pass 1: brief, signature device, beat outline.
func (c *LLMConfig) planBrief(ctx context.Context, factsJSON []byte, p Params, doctrine string) (*briefOutline, error) {
	prompt := buildBriefPrompt(factsJSON, p, doctrine)
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		raw, err := c.complete(ctx, prompt)
		if err != nil {
			lastErr = err
			continue
		}
		var out briefOutline
		if err := json.Unmarshal([]byte(extractJSONObject(raw)), &out); err != nil {
			lastErr = fmt.Errorf("plan: parse brief: %w", err)
		} else if err := validateOutline(sanitizeOutline(&out)); err != nil {
			lastErr = err
		} else {
			return &out, nil
		}
		prompt += "\n\nPrevious output was invalid: " + lastErr.Error() + "\nReturn ONLY corrected JSON."
	}
	return nil, fmt.Errorf("plan: brief failed after retries: %w", lastErr)
}

// planChapter is pass 2 for one chapter: scenes for its beats only.
func (c *LLMConfig) planChapter(ctx context.Context, f *facts.Facts, p Params, doctrine string, outline *briefOutline, beats []beatOutline, idx, total int) (*chapterFragment, error) {
	start, end := beats[0].Start, beats[len(beats)-1].End
	local := sliceFactsRange(f, start, end)
	localJSON, err := json.Marshal(compactFacts(local))
	if err != nil {
		return nil, fmt.Errorf("plan: marshal chapter facts: %w", err)
	}
	header := fmt.Sprintf("You are directing chapter %d of %d (source %.1f–%.1fs).\nBrief: %s\nSignature device: %s\nBeats in this chapter:\n", idx+1, total, start, end, outline.Brief, outline.SignatureDevice)
	for _, b := range beats {
		header += fmt.Sprintf("- beat %d [%.1f–%.1fs] device=%s intent=%s\n", b.ID, b.Start, b.End, b.Device, b.Intent)
	}
	header += "Write scenes ONLY for this chapter's beats, in source seconds as usual. Output ONLY {\"scenes\":[...],\"overlays\":[...],\"sfx\":[...]} JSON — no prose.\n\n"
	prompt := header + buildScenePrompt(localJSON, p, doctrine)

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		raw, err := c.complete(ctx, prompt)
		if err != nil {
			lastErr = err
			continue
		}
		var frag chapterFragment
		if err := json.Unmarshal([]byte(extractJSONObject(raw)), &frag); err != nil {
			lastErr = fmt.Errorf("plan: parse chapter: %w", err)
		} else if err := validateChapterRange(frag.Scenes, start, end); err != nil {
			lastErr = err
		} else {
			return &frag, nil
		}
		prompt += "\n\nPrevious output was invalid: " + lastErr.Error() + "\nReturn ONLY corrected JSON for this chapter."
	}
	return nil, fmt.Errorf("plan: chapter %d failed after retries: %w", idx+1, lastErr)
}

// sanitizeOutline repairs the flaws LLMs routinely produce in beat
// lists — unsorted beats, small overlaps, inverted ranges — instead of
// discarding the whole two-pass plan over them (live: New.mp4 brief
// overlapped at beats[1] and fell back to the baseline planner).
func sanitizeOutline(o *briefOutline) *briefOutline {
	sort.SliceStable(o.Beats, func(i, j int) bool { return o.Beats[i].Start < o.Beats[j].Start })
	kept := o.Beats[:0]
	prevEnd := 0.0
	for _, b := range o.Beats {
		if b.End <= b.Start {
			continue
		}
		if b.Start < prevEnd {
			b.Start = prevEnd
		}
		if b.End <= b.Start {
			continue
		}
		b.ID = len(kept)
		kept = append(kept, b)
		prevEnd = b.End
	}
	o.Beats = kept
	return o
}

func validateOutline(o *briefOutline) error {
	if strings.TrimSpace(o.Brief) == "" {
		return fmt.Errorf("plan: brief is required")
	}
	if len(o.Beats) == 0 {
		return fmt.Errorf("plan: beats must not be empty")
	}
	prevEnd := 0.0
	for i, b := range o.Beats {
		if b.End <= b.Start {
			return fmt.Errorf("plan: beats[%d] invalid range %.1f–%.1f", i, b.Start, b.End)
		}
		if b.Start < prevEnd-0.01 {
			return fmt.Errorf("plan: beats[%d] overlaps previous beat", i)
		}
		prevEnd = b.End
	}
	return nil
}

func validateChapterRange(scenes []ir.Scene, start, end float64) error {
	if len(scenes) == 0 {
		return fmt.Errorf("plan: chapter produced no scenes")
	}
	for i, s := range scenes {
		if s.Kind == ir.SceneFootage || s.Kind == ir.SceneComposite {
			if s.In < start-2 || s.Out > end+2 {
				return fmt.Errorf("plan: scenes[%d] range %.1f–%.1f outside chapter %.1f–%.1f", i, s.In, s.Out, start, end)
			}
		}
	}
	return nil
}

// groupBeats folds the outline into chapters: a new chapter starts when
// the span would exceed 30s or a >2.5s gap opens between beats.
func groupBeats(beats []beatOutline) [][]beatOutline {
	var chapters [][]beatOutline
	var cur []beatOutline
	for _, b := range beats {
		if len(cur) > 0 {
			span := b.End - cur[0].Start
			gap := b.Start - cur[len(cur)-1].End
			if span > 30 || gap > 2.5 {
				chapters = append(chapters, cur)
				cur = nil
			}
		}
		cur = append(cur, b)
	}
	if len(cur) > 0 {
		chapters = append(chapters, cur)
	}
	return chapters
}

// sliceFactsRange filters facts to a source range (absolute times kept,
// so pass-2 in/out values stay in source seconds).
func sliceFactsRange(f *facts.Facts, start, end float64) *facts.Facts {
	out := *f
	out.Transcript.Words = nil
	for _, w := range f.Transcript.Words {
		if w.End > start && w.Start < end {
			out.Transcript.Words = append(out.Transcript.Words, w)
		}
	}
	keep := func(iv []facts.Interval) []facts.Interval {
		var r []facts.Interval
		for _, x := range iv {
			if x.End > start && x.Start < end {
				r = append(r, x)
			}
		}
		return r
	}
	out.Voice = keep(f.Voice)
	out.Silences = keep(f.Silences)
	out.Fillers = keep(f.Fillers)
	out.Takes = nil
	for _, t := range f.Takes {
		if t.End > start && t.Start < end {
			out.Takes = append(out.Takes, t)
		}
	}
	out.Face.Samples = nil
	for _, s := range f.Face.Samples {
		if s.T >= start && s.T <= end {
			out.Face.Samples = append(out.Face.Samples, s)
		}
	}
	out.Scenes = nil
	for _, s := range f.Scenes {
		if s.End > start && s.Start < end {
			out.Scenes = append(out.Scenes, s)
		}
	}
	lo, hi := int(start/0.5), int(end/0.5)
	if lo < 0 {
		lo = 0
	}
	if hi > len(f.Audio.Envelope) {
		hi = len(f.Audio.Envelope)
	}
	if lo < hi {
		out.Audio.Envelope = f.Audio.Envelope[lo:hi]
	}
	return &out
}

// compactFactsLite is the pass-1 view: shape and content, not detail.
// Kept deliberately small — pass 1 decides intent, pass 2 gets detail.
func compactFactsLite(f *facts.Facts) map[string]any {
	return map[string]any{
		"meta": f.Meta,
		"transcript": map[string]any{
			"language":   f.Transcript.Language,
			"word_count": len(f.Transcript.Words),
			"chunks":     transcriptChunks(f.Transcript.Words),
		},
		"face": map[string]any{
			"coverage": faceCoverage(f),
			"center":   faceCenter(f),
		},
		"audio": map[string]any{
			"lufs":         f.Audio.LUFS,
			"music_detect": f.Audio.MusicDetect,
		},
	}
}

func buildBriefPrompt(factsJSON []byte, p Params, doctrine string) string {
	var b strings.Builder
	if doctrine != "" {
		b.WriteString(doctrine)
		b.WriteString("\n\n")
	}
	b.WriteString(`You are the creative director for CreatorsCut, pass 1 of 2. Output ONLY JSON — no prose, no markdown fences.

Schema:
{"brief":"mood; opening strategy; signature device","signature_device":"DEVICE","grade":"optional grade intent","brand_kit":"KIT_ID or omit","music":"manifest track or mood or empty","beats":[{"id":1,"start":0.0,"end":12.0,"intent":"what the viewer takes away","device":"footage|composite|card|typed|diagram|chat|compare|mockup|kinetic|image"}]}

Device vocabulary: footage (speaker full-frame), composite (speaker + designed layer), card (full-screen designed scene), typed (sentence types out), diagram (icon + labels), chat (simulated conversation/UI), compare (side-by-side), mockup (phone/UI frame), kinetic (slam type), image (still full-bleed).

Rules: sample the ENTIRE timeline; beats are the moments worth using, 2–8 source seconds each; the opening beat is the strongest claim or demonstration anywhere in the source; end on the matching close. Grade/brand_kit/music come from the manifests below — never invent names.
Requested outputs: `)
	b.WriteString(strings.Join(requestedAspects(p), ", "))
	b.WriteString(`
`)
	b.WriteString(p.AssetsManifest)
	b.WriteString(p.RegistryManifest)
	b.WriteString(p.BrandKitManifest)
	b.WriteString(`
Facts:
`)
	b.Write(factsJSON)
	return b.String()
}

// extractJSONObject pulls the first balanced JSON object out of model
// output (fences/prose tolerant, same approach as parsePlan).
func extractJSONObject(raw string) string {
	s := strings.TrimSpace(raw)
	if i := strings.Index(s, "```"); i >= 0 {
		if j := strings.Index(s[i+3:], "```"); j >= 0 {
			s = s[i+3 : i+3+j]
			s = strings.TrimPrefix(strings.TrimSpace(s), "json")
		}
	}
	if i := strings.Index(s, "{"); i > 0 {
		s = s[i:]
	}
	if j := strings.LastIndex(s, "}"); j >= 0 {
		s = s[:j+1]
	}
	return s
}

func requestedOutputs(p Params) []ir.Output {
	var out []ir.Output
	for _, a := range requestedAspects(p) {
		if dims, ok := outputDims[a]; ok {
			out = append(out, ir.Output{Aspect: a, Width: dims[0], Height: dims[1]})
		}
	}
	return out
}

// ComputeProvenanceTwoPass hashes both pass prompts (brief over lite
// facts, scenes over full compact facts) — the deterministic reference
// to the exact inputs a two-pass plan was derived from.
func ComputeProvenanceTwoPass(f *facts.Facts, p Params, doctrineBrief, doctrineScenes, model string, temp float64, planner string) Provenance {
	liteJSON, _ := json.Marshal(compactFactsLite(f))
	fullJSON, _ := json.Marshal(compactFacts(f))
	prompt := buildBriefPrompt(liteJSON, p, doctrineBrief) + buildScenePrompt(fullJSON, p, doctrineScenes)
	sub := sliceFactsRange(f, 0, f.Meta.Duration)
	_ = sub
	ph := sha256.Sum256([]byte(prompt))
	full, _ := json.Marshal(f)
	fh := sha256.Sum256(full)
	return Provenance{
		Planner:      planner,
		Model:        model,
		Temperature:  temp,
		PromptSHA256: hex.EncodeToString(ph[:]),
		FactsSHA256:  hex.EncodeToString(fh[:]),
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
	}
}
