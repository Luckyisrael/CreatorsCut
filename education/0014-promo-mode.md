# 0014 — Promo mode: script-to-ad without footage

## What was built

A second pipeline mode alongside footage editing: the user supplies a
**script** (and optionally product/brand images), and the pipeline produces
a narrated promotional video — hook card, product-image scenes, claim card,
CTA — with a TTS voiceover, music/SFX ducking, and the same check gate.

Entry points:

- API: `POST /projects/{id}/promo` with `{script, voice?, assets?}`
- CLI: `pipeline -promo script.txt -assets dir/ -work … -out …`
- Jobs: `Manager.CreatePromo` → `runPromo` (same approval gate as footage)

## The key design decision: a generated source video

The promo has no footage, but ingest/analyze/planner/render all assume one.
Rather than fork the pipeline, `runPromo` **generates a slate source**: a
solid brand-color video carrying the TTS audio at output resolution. That
file flows through ingest → analyze unchanged — Parakeet transcribes the
TTS narration into word timestamps for free, which feed `VoiceSpans`
(ducking) and captions exactly like real speech.

Cost of this trick: none at runtime. The slate is never seen — image and
card scenes cover every frame.

## Voice: Kokoro TTS (free, local)

`pkg/media/voice.go` wraps `hyperframes tts` (Kokoro-ONNX, 54 voices, no
credentials). Requires `HYPERFRAMES_PYTHON` pointing at a Python with
`kokoro-onnx` + `soundfile`. Avatar/lipsync stays parked — it's paid
($2.31–$6.00/min speech) and a billing decision, not a code one.

## New scene kind: `image`

`ir.SceneImage` renders a staged still full-bleed with an optional caption
band and a slow Ken Burns push-in (scale 1.0→1.07 over the scene — motion
that performs, not wobble). `BuildProject` copies the file from
`RenderOpts.AssetsDir` into the project's `assets/`; a missing file logs a
warning and degrades to the brand ground rather than failing the render.

## Continuous voiceover in the audio conform

`muxAudio` gained a `voPath` mode: the narration file takes input slot 1 —
the same slot source audio would occupy — so music/SFX input indices never
shift. `apad`+`atrim` pins it to the composition's exact duration; the
transcript-span duck expression keys off `[vobus]` so music fills every
pause in the narration. Per-scene voice concat is skipped entirely.

## Planner

`plan.Params.Promo` switches `buildScenePrompt` to `buildPromoPrompt` (ad
structure, no facts dependence) and injects `ImageManifest` — the exact
product-image filenames, so the LLM can't invent asset names.
`BaselinePromo` is the deterministic fallback: hook text from the script's
first sentence, one image scene per staged asset, mid claim, CTA — weights
normalized to the voiceover duration.

## Verified on real media

Script → Kokoro wav (22.6s) → slate → Parakeet (64 words) → promo plan
(3 cards + 2 image scenes) → HF render (2m6s, draft) → QA all pass.
Frame pixel checks confirmed each product image appears in its scene
(blue ~8s, red ~12s) and audio carries the narration (mean −19.5 dB).

## Known gaps

- LLM planner path untested end-to-end (provider model 404'd during the
  run; baseline covered it). `buildPromoPrompt` needs a live-LLM pass.
- No avatar tier yet — Phase 2 is `media-use generate --type avatar`,
  gated on a billing decision.
- Product images are local-path only in the API (`assets` are server paths);
  an upload flow is a separate feature.
- `PROMO_VOICE_SPEED` env is read in jobs but the CLI flag doesn't expose it.
