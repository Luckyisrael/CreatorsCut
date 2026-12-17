package plan

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
)

// LLMConfig configures the model-backed planner. Empty APIKey → Baseline.
type LLMConfig struct {
	BaseURL string // e.g. https://api.anthropic.com or router root
	APIKey  string
	Model   string
	Style   string // "anthropic" | "openai" (default anthropic)
	Timeout time.Duration
	// Temperature sent on every completion (0 = provider default via
	// env in FromEnv; direct struct use sends 0 unless set).
	Temperature float64
	// MaxTokens caps completion length per model (0 = 32768 default).
	MaxTokens int
}

// llmProfile presets provider endpoints/models so switching is one env var.
type llmProfile struct {
	baseURL   string
	keyEnv    string
	model     string
	maxTokens int // per-model completion cap (0 = 32768 default below)
}

var llmProfiles = map[string]llmProfile{
	"openrouter": {baseURL: "https://openrouter.ai/api", keyEnv: "OPENROUTER_API_KEY", model: "meta/muse-ember-1.1"},
	"groq":       {baseURL: "https://api.groq.com/openai", keyEnv: "GROQ_API_KEY", model: "qwen/qwen3.8-27b", maxTokens: 16384},
}

// FromEnv resolves LLM config. LLM_PROFILE picks a preset; LLM_API_KEY,
// LLM_BASE_URL, LLM_MODEL always override. Returns nil when no key exists.
func FromEnv() *LLMConfig {
	profile := llmProfiles[os.Getenv("LLM_PROFILE")]
	key := firstEnv("LLM_API_KEY", profile.keyEnv)
	if key == "" {
		return nil
	}
	base := os.Getenv("LLM_BASE_URL")
	if base == "" {
		base = profile.baseURL
	}
	model := os.Getenv("LLM_MODEL")
	if model == "" {
		model = profile.model
	}
	style := os.Getenv("LLM_STYLE")
	if style == "" {
		style = "openai" // both presets are chat-completions APIs
	}
	temp := 0.6
	if v := os.Getenv("LLM_TEMPERATURE"); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			temp = f
		}
	}
	return &LLMConfig{
		BaseURL:     strings.TrimRight(base, "/"),
		APIKey:      key,
		Model:       model,
		Style:       style,
		Timeout:     240 * time.Second, // reasoning models + one TPM backoff retry
		Temperature: temp,
		MaxTokens:   profile.maxTokens,
	}
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if k == "" {
			continue
		}
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// Generate asks the LLM for an edit plan, validates it, and retries once
// with the validation error fed back. doctrine is the skill-pack text.
func (c *LLMConfig) Generate(ctx context.Context, f *facts.Facts, p Params, doctrine string) (*ir.Plan, error) {
	// The planner needs structure, not every word — full facts.json on a
	// long video can exceed model context (seen on 8.6min footage).
	factsJSON, err := json.Marshal(compactFacts(f))
	if err != nil {
		return nil, fmt.Errorf("plan: marshal facts: %w", err)
	}
	prompt := buildPrompt(factsJSON, p, doctrine)
	if p.Promo {
		prompt = buildPromoPrompt(factsJSON, p, doctrine)
	} else if p.Scenes {
		prompt = buildScenePrompt(factsJSON, p, doctrine)
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		raw, err := c.complete(ctx, prompt)
		if err != nil {
			lastErr = err
			continue
		}
		plan, err := parsePlan(raw)
		if err == nil {
			err = plan.Migrate()
		}
		if err == nil {
			err = plan.Validate()
		}
		if err == nil {
			// Phase 1 is single-source: normalize src to the mezzanine
			// key regardless of what the model guessed.
			for i := range plan.Timeline.Segments {
				plan.Timeline.Segments[i].Src = p.SrcKey
			}
			for i := range plan.Scenes {
				if plan.Scenes[i].Kind == ir.SceneFootage || plan.Scenes[i].Kind == ir.SceneComposite {
					plan.Scenes[i].Src = p.SrcKey
				}
			}
			return plan, nil
		}
		lastErr = err
		prompt += "\n\nPrevious output was invalid: " + err.Error() +
			"\nReturn ONLY corrected JSON."
	}
	return nil, fmt.Errorf("plan: LLM failed after retries: %w", lastErr)
}

func buildPrompt(factsJSON []byte, p Params, doctrine string) string {
	var b strings.Builder
	if doctrine != "" {
		b.WriteString(doctrine)
		b.WriteString("\n\n")
	}
	b.WriteString(`You are the edit planner for CreatorsCut. Output ONLY a JSON Edit Plan — no prose, no markdown fences.

Schema:
{"meta":{"type":"talking_head_reel","version":1,"outputs":[{"aspect":"9:16","width":1080,"height":1920}]},
 "timeline":{"segments":[{"src":"SRC","in":0.0,"out":1.0,"speed":1.0,"transition":"cut","reason":"why"}]},
 "captions":{"style":"`)
	b.WriteString(p.CaptionSt)
	b.WriteString(`","mode":"word_by_word"},
 "overlays":[{"at":0.0,"type":"callout","text":"...","dur":1.5,"track":1}],
 "audio":{"voice_cleanup":true},
 "qa":["av_sync","duration_match"]}

Rules: facts.transcript.chunks are time-anchored (start/end = source seconds, ~8s windows) — use them to find the strongest moments. The source is LONG: your segments must sample the ENTIRE timeline, never just the opening — pick the best lines spread across the whole video. Target a tight reel (~30-90s output unless doctrine says otherwise); every segment in/out is source seconds. Drop retakes flagged in facts.takes and dead air in facts.silences; word timestamps in facts.transcript are source seconds; overlay 'at' is output-timeline seconds estimated from segment order; renderable overlay types: hero_text, lower_third, callout, title_card, end_card (text required for all).
Requested outputs: `)
	b.WriteString(strings.Join(requestedAspects(p), ", "))
	b.WriteString(` — emit one outputs[] entry per requested aspect with correct width/height (9:16=1080x1920, 1:1=1080x1080, 16:9=1920x1080, 4:5=1080x1350).

Facts:
`)
	b.Write(factsJSON)
	return b.String()
}

// buildScenePrompt asks for the composition spine: scenes of footage, cards
// and composites instead of a bare segment list. Card/composite scenes are
// designed graphics — the renderer draws them, footage scenes carry the
// speaker. This is the "director" mode.
func buildScenePrompt(factsJSON []byte, p Params, doctrine string) string {
	var b strings.Builder
	if doctrine != "" {
		b.WriteString(doctrine)
		b.WriteString("\n\n")
	}
	b.WriteString(`You are the director-planner for CreatorsCut. Output ONLY a JSON Edit Plan — no prose, no markdown fences.

Schema:
{"meta":{"type":"talking_head_reel","version":2,"grade":"GRADE_INTENT","brand_kit":"KIT_ID","brief":"BRIEF","outputs":[{"aspect":"9:16","width":1080,"height":1920}]},
 "scenes":[SCENES],
 "overlays":[{"at":0.0,"type":"lower_third","text":"KEYWORD","dur":1.5}],
 "audio":{"voice_cleanup":true}}

meta.grade (optional): a color-grade intent applied to all footage — e.g. "warm cinematic", "moody teal", "bright natural", "film fade". Pick one that fits the content's mood; omit for no grade.
meta.brief (required): one line naming this video's mood, opening strategy, and signature device (e.g. "warm teaching reel; open mid-sentence; signature device: typed thesis cards"). Choose a structure that fits THIS content — do not force every video into the same shape.
Punch-ins: footage/composite scenes may set "zoom":1.15-1.6 with "focus":[x,y] (fractions; facts.face.center is the speaker's measured center) on emphasis beats (onsets, key words). Zoom is a directing choice, not decoration on every scene.
Fillers: facts.fillers lists um/uh intervals — cut segment ranges AROUND them so they never sound.
Music: set audio.music to a track from the available-audio manifest that fits the brief's mood; omit only when the manifest is empty.
Face presence: while narration continues over a designed beat, prefer composite/pip so the speaker stays present; spend full-screen cards on climaxes. (Validator rejects faceless stretches over 8s, faceless share over 40%, and visually static footage over 24s.)
Keyword labels: sparse overlays ride footage beats — "lower_third" for a ≤4-word keyword label, "hero_text"/"callout" for one big climax phrase. at/dur are OUTPUT-timeline seconds (walk your scenes in order), at most one label per ~8s, never covering the face.
meta.brand_kit (optional): a style pack id — sets the palette for every designed scene. Pick one whose ground/ink/accent fit the content's mood (dark+moody for serious, light+warm for friendly); omit for default.

Scene kinds (scenes play IN ORDER on the output timeline):
- footage: {"kind":"footage","src":"SRC","in":0.0,"out":1.0,"speed":1.0,"layout":"full","audio":"voice_full","transition":"cut","reason":"why"}
  in/out are SOURCE seconds; output span = (out-in)/speed. layout: full|pip|split|panel (default full).
- card: {"kind":"card","component":"ID","text":"...","items":["..."],"dur":2.5,"transition":"cut","reason":"why"}
  A designed graphic scene with NO footage. dur is output seconds (1.5–4 typical).
- composite: {"kind":"composite","component":"ID","src":"SRC","in":0.0,"out":1.0,"dur":3.0,"text":"...","items":[...],"audio":"voice_pip","transition":"cut","reason":"why"}
  Footage plays while graphics overlay it. dur is output seconds; in/out are source seconds.

transition: "cut" (default, hard cut) or "fade" (dip through black at both ends — use on bigger beat changes, not every scene).

Components (card + composite) — pick by name:
` + ir.ComponentCatalogText() + `
caption_band is composite-only (footage + text strip). Unknown component names fall back to text_card.

Directing rules:
- Total output ~30–90s. REQUIRED STRUCTURE: open on a 3–6s footage hook, then alternate — footage block (2–4 scenes) → card/composite → footage block → card → close on footage or end_card.
- At least 25% of scenes MUST be kind card or composite; never more than 3 footage scenes in a row. A plan of only footage scenes is a failure. HARD LIMIT: at most 5 scenes may be kind=card (validator rejects more) — convert extra designed beats to composite or pip/split layouts so the speaker stays present.
- Cards must ADD information (a list, a quote, a framework, a stat) — never just repeat what the speaker said. Lift card text from transcript.chunks: real claims become list_card items, striking lines become quote_card, the thesis becomes text_card. List/steps items are complete phrases (2+ words) — never split one phrase into single-word items.
- Demonstrate, don't just tell: when content shows a process, comparison, or sequence, use the matching device — chat_card for conversations/feedback, mockup_card for UI/forms (params.highlight = the row to ring), diagram_card for cause/effect or rules (params.icon), compare_card for before/after. A paragraph card describing a process is a missed beat.
- Sample the ENTIRE source timeline — transcript.chunks are time-anchored source seconds; pick the strongest moments spread across the whole video.
- Drop retakes (facts.takes) and dead air (facts.silences) inside footage ranges; keep speech continuous — narration never stops for a card.
- facts.shots/cuts are frame-accurate shot boundaries — prefer cutting footage scenes on them over mid-shot.
- facts.onsets are audio transient peaks — strong landing points for audio.sfx events.
- facts.look describes the footage's grade (luma/contrast/warmth); set meta.grade to complement it, not fight it.
- Use pip/split/panel layouts or composite scenes when a graphic moment still needs the face visible.
- Keep card text short — it renders large, 1–6 words per line ideal.
- Never invent facts: no fabricated numbers, names, quotes, or metrics — card text must trace to transcript.chunks/facts. Registry components require params filled with real content from the facts; if you cannot fill one, do not use it.
`)
	b.WriteString(p.AssetsManifest)
	b.WriteString(p.RegistryManifest)
	b.WriteString(p.BrandKitManifest)
	b.WriteString(`
Requested outputs: `)
	b.WriteString(strings.Join(requestedAspects(p), ", "))
	b.WriteString(` — emit one outputs[] entry per requested aspect with correct width/height (9:16=1080x1920, 1:1=1080x1080, 16:9=1920x1080, 4:5=1080x1350).

Facts:
`)
	b.Write(factsJSON)
	return b.String()
}

// buildPromoPrompt directs an ad/promo plan: no footage exists — the source
// is a voiceover slate — so scenes are cards, product images and registry
// components timed to the narration. facts.transcript.chunks carry the
// spoken words with timing.
func buildPromoPrompt(factsJSON []byte, p Params, doctrine string) string {
	var b strings.Builder
	if doctrine != "" {
		b.WriteString(doctrine)
		b.WriteString("\n\n")
	}
	b.WriteString(`You are the ad director for CreatorsCut promo videos. Output ONLY a JSON Edit Plan — no prose, no markdown fences.

Schema:
{"meta":{"type":"product_promo","version":2,"brand_kit":"KIT_ID","brief":"BRIEF","outputs":[{"aspect":"9:16","width":1080,"height":1920}]},
 "scenes":[SCENES],
 "audio":{"voice_cleanup":true}}

This is a PROMO: there is NO footage. A continuous voiceover plays under every scene. Use ONLY these scene kinds:
- card: {"kind":"card","component":"ID","text":"...","items":["..."],"dur":2.5,"transition":"cut","reason":"why"} — designed graphic, dur is output seconds (1.5–4 typical).
- image: {"kind":"image","src":"EXACT_FILENAME","dur":3.0,"text":"optional caption line","transition":"cut","reason":"why"} — a product/brand still with a slow push-in; dur 2–5s. src MUST be an exact filename from the image list below.

transition: "cut" (default) or "fade" (dip through black — bigger beat changes only).

Components (card scenes) — pick by name:
` + ir.ComponentCatalogText() + `
caption_band does not apply (no footage). Unknown component names fall back to text_card.

Registry components (production HyperFrames scenes — content goes in "params" keyed by variable id; dur is fixed by the component):
` + p.RegistryManifest + `

Ad structure — this is a commercial, not a reel:
- HOOK first 1.5–2.5s: boldest claim or product shot — text_card with the offer, or an image scene of the hero product.
- MIDDLE: alternate image scenes (product in use/context) with cards that name benefits — every card must add a concrete claim (price, feature, proof), never filler.
- CLOSE: end_card or a registry component (social-proof-card, chart-story) with the CTA — price, URL, "link in bio".
- Total duration MUST roughly equal the voiceover length in facts.meta.duration — scenes play back-to-back and the narration never stops. Slightly under is fine; never over.
- The script below is what the voiceover SPEAKS — card/image text should complement it, not repeat it verbatim.
- meta.brand_kit: pick the pack whose palette fits the brand/product; omit for default.
- Never invent facts: no fabricated numbers, metrics, or claims beyond the script and image list. Registry components require params with real script content — if you cannot fill one, skip it.
- Set audio.music to a manifest track that fits the ad's energy; omit only when the manifest is empty.

The script (voiceover):
` + p.Script + `

`)
	b.WriteString(p.AssetsManifest)
	b.WriteString(p.ImageManifest)
	b.WriteString(p.BrandKitManifest)
	b.WriteString(`
Requested outputs: `)
	b.WriteString(strings.Join(requestedAspects(p), ", "))
	b.WriteString(` — emit one outputs[] entry per requested aspect with correct width/height (9:16=1080x1920, 1:1=1080x1080, 16:9=1920x1080, 4:5=1080x1350).

Facts:
`)
	b.Write(factsJSON)
	return b.String()
}

// compactFacts strips planner-irrelevant bulk: word-level transcript
// (captions are timed at render, not plan time), the fine RMS envelope,
// and safe zones. Keeps everything needed for cut/style decisions.
func compactFacts(f *facts.Facts) map[string]any {
	env := f.Audio.Envelope
	if step := len(env)/60 + 1; len(env) > 60 {
		down := make([]float64, 0, 60)
		for i := 0; i < len(env); i += step {
			down = append(down, env[i])
		}
		env = down
	}
	return map[string]any{
		"meta": f.Meta,
		"transcript": map[string]any{
			"language":   f.Transcript.Language,
			"word_count": len(f.Transcript.Words),
			"chunks":     transcriptChunks(f.Transcript.Words),
		},
		"voice":    capIntervals(f.Voice, 40),
		"silences": capIntervals(f.Silences, 40),
		"takes":    compactTakes(f.Takes),
		"fillers":  capIntervals(f.Fillers, 60),
		"face": map[string]any{
			"fps":          f.Face.FPS,
			"sample_count": len(f.Face.Samples),
			"coverage":     faceCoverage(f),
			"center":       faceCenter(f),
		},
		"scenes": mergeScenes(f.Scenes),
		"audio": map[string]any{
			"lufs":         f.Audio.LUFS,
			"mean_volume":  f.Audio.MeanVolume,
			"music_detect": f.Audio.MusicDetect,
			"envelope":     env,
		},
	}
}

// compactTakes keeps only planner-relevant take fields, capped — the id and
// flags list are render/debug detail the planner never uses.
func compactTakes(takes []facts.Take) []map[string]any {
	const max = 40
	if len(takes) > max {
		takes = takes[:max]
	}
	out := make([]map[string]any, 0, len(takes))
	for _, t := range takes {
		out = append(out, map[string]any{
			"start": t.Start, "end": t.End,
			"score": t.Score, "reason": t.Reason,
		})
	}
	return out
}

// mergeScenes collapses consecutive same-type scenes — 122 raw cuts on a
// long video is noise; ~40 merged segments carry the same signal at a
// fraction of the token cost.
func mergeScenes(scenes []facts.SceneSeg) []facts.SceneSeg {
	var out []facts.SceneSeg
	for _, s := range scenes {
		if n := len(out); n > 0 && out[n-1].Type == s.Type {
			out[n-1].End = s.End
			continue
		}
		out = append(out, s)
	}
	return out
}

// transcriptChunk is a time-anchored slice of the transcript so the planner
// can localize content in source seconds without word-level bulk.
type transcriptChunk struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// transcriptChunks groups words into ~8s windows. Without this the planner
// sees an untimecoded wall of text and cannot map moments to the timeline.
func transcriptChunks(words []facts.Word) []transcriptChunk {
	const window = 8.0
	var chunks []transcriptChunk
	var cur strings.Builder
	start, end := -1.0, -1.0
	flush := func() {
		if cur.Len() > 0 {
			chunks = append(chunks, transcriptChunk{Start: start, End: end, Text: strings.TrimSpace(cur.String())})
			cur.Reset()
		}
	}
	for _, w := range words {
		if start < 0 {
			start = w.Start
		}
		if w.Start-start >= window {
			flush()
			start = w.Start
		}
		end = w.End
		cur.WriteString(w.Text)
		cur.WriteByte(' ')
	}
	flush()
	return chunks
}

// faceCoverage reports the fraction of the video with a confident face.
func faceCoverage(f *facts.Facts) float64 {
	if f.Meta.Duration <= 0 || len(f.Face.Samples) == 0 {
		return 0
	}
	var covered float64
	for _, s := range f.Face.Samples {
		if s.Confidence > 0.5 {
			covered += 1.0 / f.Face.FPS
		}
	}
	c := covered / f.Meta.Duration
	if c > 1 {
		c = 1
	}
	return c
}

func requestedAspects(p Params) []string {
	if len(p.Aspects) > 0 {
		return p.Aspects
	}
	return []string{p.Aspect}
}

// parsePlan extracts the first JSON object from model output.
func parsePlan(raw string) (*ir.Plan, error) {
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
	var p ir.Plan
	if err := json.Unmarshal([]byte(s), &p); err != nil {
		return nil, fmt.Errorf("plan: parse LLM JSON: %w", err)
	}
	return &p, nil
}

func (c *LLMConfig) complete(ctx context.Context, prompt string) (string, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 240 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var req *http.Request
	var body []byte
	var err error
	switch c.Style {
	case "openai":
		body, err = json.Marshal(map[string]any{
			"model":       c.Model,
			"max_tokens":  c.effectiveMaxTokens(),
			"temperature": c.Temperature,
			"messages": []map[string]string{
				{"role": "user", "content": prompt},
			},
		})
		if err != nil {
			return "", err
		}
		req, err = http.NewRequestWithContext(ctx, "POST",
			c.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Authorization", "Bearer "+c.APIKey)
			req.Header.Set("Content-Type", "application/json")
		}
	default: // anthropic
		body, err = json.Marshal(map[string]any{
			"model":       c.Model,
			"max_tokens":  4096,
			"temperature": c.Temperature,
			"messages":    []map[string]string{{"role": "user", "content": prompt}},
		})
		if err != nil {
			return "", err
		}
		req, err = http.NewRequestWithContext(ctx, "POST",
			c.BaseURL+"/v1/messages", bytes.NewReader(body))
		if err == nil {
			req.Header.Set("x-api-key", c.APIKey)
			req.Header.Set("anthropic-version", "2023-06-01")
			req.Header.Set("Content-Type", "application/json")
		}
	}
	if err != nil {
		return "", fmt.Errorf("plan: build request: %w", err)
	}

	for attempt := 0; ; attempt++ {
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return "", fmt.Errorf("plan: LLM call: %w", err)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if err != nil {
			return "", fmt.Errorf("plan: read response: %w", err)
		}
		// Free-tier TPM is a rolling per-minute window: a 429/413 on the
		// first attempt often clears after a short wait (the retry in
		// Generate would otherwise burn the whole window instantly).
		if (resp.StatusCode == 429 || resp.StatusCode == 413) && attempt == 0 {
			select {
			case <-ctx.Done():
				return "", fmt.Errorf("plan: LLM HTTP %d: %.300s", resp.StatusCode, data)
			case <-time.After(65 * time.Second):
			}
			req, err = http.NewRequestWithContext(ctx, "POST", req.URL.String(), bytes.NewReader(body))
			if err != nil {
				return "", fmt.Errorf("plan: build request: %w", err)
			}
			if c.Style == "openai" {
				req.Header.Set("Authorization", "Bearer "+c.APIKey)
			} else {
				req.Header.Set("x-api-key", c.APIKey)
				req.Header.Set("anthropic-version", "2023-06-01")
			}
			req.Header.Set("Content-Type", "application/json")
			continue
		}
		if resp.StatusCode != 200 {
			return "", fmt.Errorf("plan: LLM HTTP %d: %.300s", resp.StatusCode, data)
		}
		return extractText(data, c.Style)
	}
}

func extractText(data []byte, style string) (string, error) {
	if style == "openai" {
		var r struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(data, &r); err != nil || len(r.Choices) == 0 {
			return "", fmt.Errorf("plan: bad openai response")
		}
		return r.Choices[0].Message.Content, nil
	}
	var r struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(data, &r); err != nil || len(r.Content) == 0 {
		return "", fmt.Errorf("plan: bad anthropic response")
	}
	return r.Content[0].Text, nil
}

// faceCenter is the mean bbox center of confident face samples, or nil
// when no face was measured. The planner uses it as the default zoom
// focus and to judge caption placement.
func faceCenter(f *facts.Facts) []float64 {
	var sx, sy float64
	var n int
	for _, s := range f.Face.Samples {
		if s.Confidence <= 0.5 {
			continue
		}
		sx += s.BBox.X + s.BBox.W/2
		sy += s.BBox.Y + s.BBox.H/2
		n++
	}
	if n == 0 {
		return nil
	}
	return []float64{sx / float64(n), sy / float64(n)}
}

// capIntervals bounds interval lists in the planner prompt — the LLM
// needs the shape of speech/silence, not every sub-second interval on
// long footage (free-tier TPM is a hard wall: 6.5k-token requests 429).
func capIntervals(iv []facts.Interval, n int) []facts.Interval {
	if len(iv) > n {
		return iv[:n]
	}
	return iv
}

// effectiveMaxTokens resolves the completion cap: per-profile preset,
// else the historical 32768 (long plans on long videos need it).
func (c *LLMConfig) effectiveMaxTokens() int {
	if c.MaxTokens > 0 {
		return c.MaxTokens
	}
	return 32768
}
