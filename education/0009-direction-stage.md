# 0009 — Direction stage + gap fixes

## What was built

Three follow-ups to the composition renderer:

1. **Planner emits scenes** — `plan.Params.Scenes` switches the LLM prompt
   from the segment schema to the scene schema (`buildScenePrompt`):
   footage/card/composite kinds, the component catalog, layouts, voice
   treatments, and directing rules (≥25% designed scenes, ≤3 footage in a
   row, required hook→block→card structure, cards must add information).
   `cmd/pipeline -planmode scenes|segments` (default scenes) and the API
   job path (`Params.Scenes=true`) both use it. The deterministic baseline
   still emits v1 segments — it's the quality floor, not the director.

2. **Jobs render path** — `internal/jobs.runRender` routes scene plans to
   `composition.Render` (per-output, master→delivery HF quality), segment
   plans to the ffmpeg stage as before.

3. **Review payload is scene-aware** — `planRows()` flattens scenes or
   segments into review rows; cards/composites appear in the cut list with
   kind/component/text, footage rows keep thumbnails. Output timing now
   accounts for card spans (previously cards were invisible and timing
   drifted).

## Verified

- Groq `gpt-oss-120b` on Example.mp4 facts (515s, 2134 words) produced a
  valid 9-scene plan: footage hook → list_card ("5 Female Rules" + items)
  → footage → quote_card → footage → end_card, ~33s.
- That plan rendered end-to-end through the composition path: 33.3s
  1080×1920 MP4, QA pass. Frame checks confirmed footage vs card scenes.
- `pkg/ir` validator now requires composite scenes to carry a valid
  footage range (in < out) — they play source media.

## Render speed findings

- `chrome-headless-shell` (puppeteer browser) enables BeginFrame capture:
  ~1.5× faster than screenshot mode (13.9s → 73s vs 110s). Install:
  `npx @puppeteer/browsers install chrome-headless-shell@stable --path DIR`,
  point `HYPERFRAMES_BROWSER_PATH` at the binary. Documented in
  `.env.example`.
- `--workers N` beyond auto (3 on 8 cores) gave only ~5% — capture is
  GPU/CPU bound per frame, not worker-starved. `HYPERFRAMES_WORKERS` env
  is wired through anyway.
- Realistic budget: ~5–6× realtime at draft. A 60s reel ≈ 6–8 min render.
  That's the price of designed frames; ffmpeg path stays for previews.

## Provider notes

- OpenRouter `meta/muse-ember-1.1:free` is gone (404) — free model churn
  is real; `LLM_MODEL` env overrides without code changes.
- Groq free tier: 8k TPM. The scene prompt + doctrine must stay lean —
  scene mode works with talking-head doctrine alone; captions-overlay is
  irrelevant there (composition path doesn't burn captions).

## Still open

- Music bed / SFX in the composition audio conform (voice-only today).
- Storyboard frames for the approval gate (HF `snapshot` could generate
  them per scene — natural next step).
- Card components are minimal (4 types + fallbacks); the "million ways"
  come from growing this catalog + style packs, not more plumbing.
