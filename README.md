# CreatorsCut

AI-directed video editing: raw phone footage in → designed, finished video
out. Go control plane + polyglot media workers (ffmpeg, whisper, ONNX
sidecars). See `PLAN.md` for the product/architecture source of truth and
`education/` for plain-language engineering notes.

## What works today

- Full pipeline: ingest → analyze (whisper transcript, VAD, face-track,
  retakes, scenes) → LLM plan (OpenRouter/Groq, env-switched) → render
  (cuts, captions, text overlays, multi-aspect) → QA checks
- API: chunked resumable uploads, job state machine with approval gate,
  review payload with thumbnails, approve/reject, video streaming,
  device registry, notify seam
- Promo mode: script + product images → narrated ad (Kokoro TTS,
  image scenes, same approval gate)
- Verified end-to-end on real footage (8.6-min video → 64s captioned reel)

## Requirements

- **Go 1.26+** (see `go.mod`)
- **ffmpeg + ffprobe** on PATH (or set `FFMPEG_PATH`/`FFPROBE_PATH`)
- **Python 3.10+** with a venv for the sidecars:
  ```bash
  python3 -m venv /tmp/ccvenv
  /tmp/ccvenv/bin/pip install faster-whisper onnxruntime opencv-python-headless
  ```
- **Models**: whisper model auto-downloads on first run; YuNet face model +
  silero VAD at `sidecars/models/` (see `sidecars/analyze/media_analyze.py`
  for expected filenames)
- **LLM key** (optional — deterministic baseline planner works without one):
  OpenRouter or Groq key in `.env`
- **Transcription**: Parakeet is primary — install once with
  `npx hyperframes models install parakeet`; the faster-whisper sidecar
  above is the fallback (`TRANSCRIBE_ENGINE=whisper` forces it)
- **Promo TTS**: `HYPERFRAMES_PYTHON` pointing at a python with
  `kokoro-onnx` + `soundfile` (see `.env.example`)

## Setup

```bash
cp .env.example .env   # fill in keys + local paths
```

`.env` keys: `LLM_PROFILE` (`openrouter`|`groq`), provider key, ffmpeg/python
paths, sidecar paths. Everything is env-overridable — see `.env.example`.

## Run

**API server** (jobs, uploads, review, approval gate):

```bash
go run ./cmd/api -addr :8080 -data ./data
```

**Pipeline CLI** (single-file dev harness, no server):

```bash
go run ./cmd/pipeline -in video.mp4 -work /tmp/work -out /tmp/out \
    -aspects 9:16,1:1,16:9 -capstyle clean
# stage-skip flags for iteration:
#   -facts facts.json   skip ingest+analyze
#   -plan  plan.json    skip planning
#   -planonly           stop before render
```

**Promo mode** (script → narrated ad, no footage):

```bash
go run ./cmd/pipeline -promo script.txt -assets ./product-images \
    -work /tmp/work -out /tmp/out
```

## Verify

```bash
go build ./... && go vet ./... && go test ./...
```

Media-worker tests need ffmpeg on PATH: `PATH=/path/to/ffmpeg:$PATH go test ./workers/...`

## Layout

`cmd/` thin entrypoints · `internal/` control plane (api, jobs, store,
upload, notify) · `pkg/` shared contracts (ir, facts, media) · `workers/`
pipeline stages · `sidecars/` python tools · `skills/` + `styles/` vendored
data · `education/` engineering notes · `PLAN.md` source of truth.
