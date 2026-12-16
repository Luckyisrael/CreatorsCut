# 0010 — Music bed, storyboard frames, wider card catalog

Third pass on the composition renderer. Three gaps closed: audio finishing,
approval-preview frames, and more card components.

## Music bed in the audio conform

`muxAudio` (workers/composition/render.go) now takes an optional music path
resolved from `p.Audio.Music` via `render.MusicFile(opts.MusicDir, …)` — same
lookup the ffmpeg render path uses, so `MUSIC_DIR` + plan `audio.music` work
identically on both renderers.

The filter graph gained a third input (`-stream_loop -1 -i music`) and a
mix stage after the voice concat:

```
[2:a] aformat→stereo/48k, volume=0.14, apad        → [mus]   (bed, looped)
[acat] asplit → [voice][key]
[mus][key] sidechaincompress (ratio 8, fast attack) → [duck] (music ducks under voice)
[duck][voice] amix duration=first → loudnorm -16 LUFS → [aout]
```

Two ffmpeg correctness bugs surfaced and were fixed:

1. **Pad reuse.** `[1:a]` was referenced by every footage scene's atrim chain.
   ffmpeg does not auto-split input pads — the second consumer makes the whole
   graph fail with "Stream specifier 'X' matches no streams". Fix: one
   `[1:a]asplit=N[sa0]…` fans the source audio out to per-scene chains.
2. **Same bug downstream.** `[acat]` fed both the sidechain key and amix —
   needs its own `asplit=2`. The minimal repro was a 3-input lavfi test that
   failed identically, which is how we isolated it from the 2-minute HF render.

Also: the music leg needs `aformat=sample_rates=48000:channel_layouts=stereo`
before `sidechaincompress` — mp3 inputs are typically 44.1kHz mono and the
compressor requires matching formats on both inputs.

Verified: `MUSIC_DIR=/tmp/music` + `audio.music: "test"` plan → 20.4s MP4,
QA pass, real audio stream.

## Storyboard frames for the approval gate

`workers/composition/storyboard.go` — `Storyboard()` builds the HF project
(same `BuildProject` as the render path, so frames are pixel-faithful to what
will render), then `RunSnapshot()` calls `hyperframes snapshot --at …` at each
scene's output-timeline midpoint. One PNG per scene, aligned to `p.Scenes`.

Wiring:

- `jobs.Manager.ensureStoryboards` runs it lazily inside `Review()` — only for
  scene plans, cached under `OutDir/story/scene-NNN.png`, and deliberately
  best-effort (`_ =`): a missing Chrome/CLI must not break the approval payload.
- `ReviewSegment.StoryURL` points at `/jobs/{id}/story/scene-NNN.png`.
- `api.getStory` serves the PNGs with a strict filename regex.

This is the "show me the storyboard before you render" step from the product
vision — the approver sees the actual composed frames (cards, PiP layouts),
not just footage thumbnails.

Verified: `CC_SMOKE=1 go test` — 3-scene plan → 3 PNGs in ~57s (project build
+ snapshot, no video encode — much cheaper than a render).

## Card catalog: 4 → 9 components

`workers/composition/cards.go` holds the card bodies; `scene.go` keeps
dispatch (`cardBody`) and entrance selectors. New components:

| component | look |
|---|---|
| `stat_card` | giant accent number + small-caps label |
| `steps_card` | numbered rows (1. 2. 3.) |
| `pills_card` / `framework` | uppercase pill badges (HOOK→STORY→LESSON→CTA) |
| `typed_card` / `typed_sentence` | words reveal left-to-right + caret, deterministic GSAP stagger |

Plus aliases (`checklist`, `quote`, `steps`, `pills`, `stat`) so the planner
can use natural names. Unknown components still degrade to `text_card` —
content is never dropped.

Refactor: `cardParts()` now owns the "Text wins, else first item promotes to
title" split, shared by `cardBody` and `entranceSelectors` — previously the
selectors iterated raw `s.Items` and could emit GSAP targets for rows the
shifted item list never rendered.

Verified: `TestCardCatalogSmoke` builds a 5-card project (all new components +
one unknown fallback) → `hyperframes lint` 0 errors/0 warnings → snapshots
confirm distinct non-blank frames.

## Files

- `workers/composition/render.go` — music input, asplit fixes, RenderOpts.Music
- `workers/composition/cards.go` — new (card bodies + cardCSS)
- `workers/composition/scene.go` — cardBody dispatch, entranceSelectors, cardCSS merge
- `workers/composition/storyboard.go` — new (Storyboard + RunSnapshot)
- `workers/composition/storyboard_test.go`, `cards_smoke_test.go` — smoke tests (CC_SMOKE=1)
- `workers/render/render.go` — `MusicPath` exported for reuse
- `internal/jobs/review.go`, `internal/api/review.go` — storyboard wiring + route
- `cmd/pipeline/main.go`, `internal/jobs/jobs.go` — pass MusicDir through

## Still open

- SFX (whooshes/hits) — no asset library yet; music bed only.
- Card catalog is still code, not data — the "million styles" goal wants these
  as vendored components the planner picks by name, not Go functions.
- Transitions between scenes are hard cuts; seam-craft doctrine not yet applied.
