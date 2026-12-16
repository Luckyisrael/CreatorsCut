# 0012 — Asset resolution, transcript ducking, Parakeet, beat grid

This round closed the "mechanism ≠ content" gaps and settled two A/B
questions by testing both sides on real media.

## Asset resolution: catalog, not folders

`workers/composition/assets.go` resolves the plan's audio before render:
local `MUSIC_DIR`/`SFX_DIR` first, then `hyperframes media-use resolve`
into `workDir/media`. HeyGen auth was already live on this machine, so
the 10k-track catalog + bundled SFX are reachable for free; Openverse is
the no-auth fallback. Missing assets degrade to silence — a render never
fails over a whoosh.

`pkg/media/assets.go` holds `MediaUseResolve` (JSON-envelope parsing,
90s timeout) and `SfxFile` (exact → name.ext → glob lookup).

**Env discovery:** HyperFrames only scans *trusted* PATH dirs for
ffmpeg/ffprobe — `/tmp/ffbin` is ignored. It honors
`HYPERFRAMES_FFMPEG_PATH`/`HYPERFRAMES_FFPROBE_PATH` overrides, so
`media.CLIEnv()` now exports both (mapped from our `FFMPEG_PATH` /
`FFPROBE_PATH`) for every child CLI: media-use, transcribe, beats.

## SFX on both render paths

- Composition: `muxAudio` mixes each `audio.sfx[]` event as an
  `adelay`+`apad` bed into the final `amix` beside voice and music.
- ffmpeg path (`workers/render`): same bed logic ported into
  `buildGraph`; `Stage.SfxDir` wired from `SFX_DIR` in jobs + pipeline.
  This also fixed a latent bug: `[acat]` fed both the sidechain key and
  the amix — link labels can't fan out, so it now goes through `asplit`.
  Music on the ffmpeg path was silently broken before this.

## Planner sees the assets

`workers/plan/assets.go` scans `MUSIC_DIR`/`SFX_DIR` into a short
"available audio" manifest; `plan.Params.AssetsManifest` injects it into
the scene prompt (jobs + pipeline both populate it). The planner picks
real filenames instead of hallucinating.

## A/B 1 — ducking: transcript spans beat sidechain compression

HF's `audio-duck.mjs` isn't an ffmpeg chain at all — it emits GSAP-style
volume keyframes from transcript word spans (duck to ~0.25× during speech,
release ~0.4s). That's deterministic speech-span ducking vs our reactive
`sidechaincompress` threshold compressor.

Winner: **transcript-driven**. Speech spans are exact (no threshold
hunting, no pumping on loud music), music returns to full level in every
gap — the "music fills every gap" property from the reference video.
Implemented as `workers/composition/duck.go`: `SpeechSpans` merges
transcript words into output-timeline intervals per scene;
`duckExpr` emits an ffmpeg `volume` expression (`if(between(t,…),0.25,1)`)
that replaces the compressor when spans exist and aren't too fragmented
(>600 segments falls back). Verified: `TestMuxAudioSmoke` passes with
`CC_TEST_SPANS=1`.

## A/B 2 — transcription: Parakeet beats whisper

`workers/analyze/transcribe.go` now tries
`hyperframes transcribe --engine parakeet` first (sherpa-onnx, local,
free — model installed via `npx hyperframes models install parakeet`),
imports its `transcript.json` word array, and falls back to the whisper
sidecar on any failure. `TRANSCRIBE_ENGINE=whisper` forces the old path.

On the 9.4s fixture clip Parakeet produced correct "Lisk"/"price" where
whisper heard "Leask"/"prize", with tighter timestamps. Verdict:
**Parakeet primary, whisper fallback.**

## Beat grid

`hyperframes beats <audio> --json` returns `{bpm, beatTimes[]}`.
`media.BeatTimes` wraps it; `composition.Render` resolves the music bed
*before* `BuildProject` and runs `snapScenesToBeats`: card/composite
`dur` values are nudged (±tolerance = half the median beat interval,
clamped 0.8–15s) so scene boundaries land on beats. Footage scenes are
never touched — their duration is bound to the source trim. Cuts into
and out of cards now land on the grid; the music-video feel for free.
Unit-tested in `beats_test.go`.

## Also fixed

`workers/analyze`: relative sidecar paths (`sidecars/…`) broke under
`go test` (cwd = package dir). `repoPath()` resolves env/default paths
against the module root via `runtime.Caller` + `go.mod` walk-up.

## Honest remainder

- Beat snapping adjusts card durations but can't move footage cuts —
  true beat-cut footage editing would need retiming speech, which fights
  the content-first doctrine.
- `media-use resolve` is called per render; repeated jobs re-resolve.
  A project-level asset cache (`.media/` ledger reuse) is the next step.
- Transitions are still fades/dips — registry transition blocks remain
  unexplored.
- `hyperframes beats` needs the Parakeet/ffmpeg env; on machines without
  it, snapping silently no-ops (by design).
