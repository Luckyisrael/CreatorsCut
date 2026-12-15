# 0002 — Phase 1 vertical slice: footage → facts → plan → MP4

## What now runs end-to-end

`cmd/pipeline` chains the four stages on one file:

```
test_talking_head.mp4
  → ingest   mezzanine.mp4 (h264 1080p30 faststart)
  → analyze  facts.json (silences, LUFS, envelope, scenes, whisper words)
  → plan     plan.json (ir.Plan — segments, captions, hero overlay)
  → render   preview.mp4 (concat + ASS captions + loudnorm)
```

Verified on the fixture: 18 words transcribed, plan validated, ~5MB MP4 out.

## Key decisions

**Deterministic baseline planner, not LLM — yet.** `workers/plan.Baseline`
picks voice segments (drops >1.2s dead air, merges <0.3s gaps), captions the
transcript, and plants one callout at the loudest envelope moment. It's the
product's quality floor and the test harness for the IR: any LLM planner
must beat this bar, and the render path doesn't care which produced the plan.

**Whisper runs as a sidecar, not a library.** `sidecars/whisper/transcribe.py`
is invoked with a configurable python (`WHISPER_PYTHON`), model
(`WHISPER_MODEL`), writes `transcript.json`. Go stays stdlib-only; Python
dependency is isolated to one file. We decode audio to PCM via ffmpeg inside
the script because faster-whisper's PyAV path broke on version drift —
always feed it a numpy array, never a file path.

**ASS for all burned text.** Captions AND hero overlays are Dialogue events
in one `.ass` file (styles `Default`/`Hero`). One ffmpeg `ass=` filter burns
both — no drawtext/fontconfig fragility, and the same file later drives the
HyperFrames caption styles.

**Source→output time mapping.** Captions are timed in *source* seconds but
the render cuts dead air, so `segmentMap` translates every cue/overlay time
through the segment list before writing ASS. Without this, captions drift
after the first cut.

**Degradation is explicit.** No `WHISPER_PYTHON` → no transcript → captions
simply absent, video still renders. Every stage fails loudly on real errors
but treats missing optional inputs as "skip", not "crash".

## Bugs the verify-first rule caught

- ffprobe `format.duration` is decimal seconds, not `HH:MM:SS` (probe failed)
- `context.WithTimeout` cancel discarded → `go vet` failure (leak)
- whisper PyAV `metadata_errors` kwarg incompatibility → bypassed via PCM
- Go newline-before-method-call syntax slip, unused imports, wrong test math

## What's deliberately NOT in Phase 1 yet

LLM planner (needs provider keys), face-track/matting (need ONNX sidecars),
VAD (silero), takes/retakes, music/SFX mixing, multi-output renders, the Go
API/DB/queue. The pipeline is a library of stages — `cmd/pipeline` is the
development harness, not the product entrypoint.
