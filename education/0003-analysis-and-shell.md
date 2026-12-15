# 0003 — Analysis depth + the control-plane shell

## What was added

**Model-backed analysis (the "eyes" got real):**
- `sidecars/analyze/media_analyze.py` — one Python sidecar running two ONNX
  models: **silero-vad** (2MB, speech segments) and **YuNet face detection**
  (232KB, per-face bbox+confidence at ~2fps). Models are vendored in
  `sidecars/models/` — no runtime downloads.
- `workers/analyze/repeats.go` — retake detection: repeated 4-word phrases
  within 30s get flagged; first read scores 0.9, repeat 0.4.
- `workers/analyze/scenes.go` — per-segment motion scores (luma deltas
  bucketed by scene) and real typing: face present → `face_cam`, near-zero
  motion → `screen_rec`, else `mixed`.
- Voice activity is now a **union of three signals**: silence-complement,
  silero-VAD, and whisper word timings — no single detector gets to veto
  speech alone. (Lesson learned the hard way: VAD alone over-cut our fixture
  to 1.7s of a 9.4s video.)

**LLM planner (`workers/plan/llm.go`):**
- Provider-agnostic: Anthropic messages API or OpenAI-compatible chat
  completions, chosen by `LLM_STYLE`; configured entirely by env vars.
- Validates output against `pkg/ir`, retries once with the error fed back.
- Falls back to the deterministic baseline on any failure — the pipeline
  never hard-depends on a model being reachable.
- `skills/ours/talking-head-reel/SKILL.md` is the doctrine injected into
  the prompt — this is the skill-pack mechanism working as designed.

**Render upgrades:** caption style catalog (5 ASS styles: clean, bold,
terminal, neon, minimal), preview/master quality tiers, optional music bed
with sidechain ducking (`MUSIC_DIR` convention), and QA checks
(duration_match, black_frames, loudness) reported after every render.

**Control-plane shell (`internal/` + `cmd/api`):**
- `internal/store` — JSON-file persistence. Deliberately boring: production
  swaps in Postgres behind the same interface; handlers can't tell.
- `internal/jobs` — the state machine: queued → ingesting → analyzing →
  awaiting_approval → rendering → done/failed. `Run` drives the pipeline to
  the approval gate; `Approve` launches render.
- `internal/api` — every endpoint returns `{success, data, message}` per
  AGENTS.md. Endpoints: projects, jobs, plan/facts artifacts, approve,
  video streaming.

## Bugs the verify-first rule caught this round

- **Request-context cancellation**: `Approve` passed the HTTP request's
  context into a background render — ffmpeg got killed the moment the
  response returned. Fixed by detaching (`context.Background()`). Also a
  stale `go run` binary kept port 18080 bound, masking the fix until killed.
- **Silero VAD window size**: v8 ONNX wants 256-sample (16ms) windows, not
  512 — wrong size silently produced zero speech.
- **ONNX input signature drift**: the model takes `state`+`sr`, not the
  older `h`/`c` — inspected signatures before coding against them.
- **`silero-vad` pip package pulls torch (~2.5GB)** — avoided entirely by
  using onnxruntime + the raw `.onnx` file.

## Verified end-to-end (HTTP)

`POST /projects` → `POST /jobs` → status `awaiting_approval` with
facts.json + plan.json → `POST /approve` → `done` → `GET /video` streams
the 3.4MB preview.mp4.

## Honest gaps remaining for "Phase 1 done"

- **Live LLM plan**: code path tested against mock servers; the env's
  Anthropic token is rejected by its router ("unauthorized client"), so a
  real key is needed for one live run.
- **Music asset**: mixing implemented; no licensed beds in `styles/audio/` yet.
- **Multi-output renders**: plan supports N outputs; renderer does the first.
- **Push notifications, Flutter app, Postgres/River**: Phase 2 productization.
