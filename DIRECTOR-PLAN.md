# CreatorsCut — Director Layer: Codebase Brief & Build Plan

> Written for an outside reviewer (Claude) and for the implementing agent.
> Companion docs: `PLAN.md` (product source of truth), `AGENTS.md` (rules),
> `education/0001–0019` (engineering log, incl. `0019` Example.mp4 teardown).

## 0. What this project is

CreatorsCut turns raw phone footage into a finished, *designed* video.
Architecture in one sentence (PLAN.md §1): **the LLM is the director's
brain — it produces structured edit plans; deterministic workers are the
hands.** The LLM never sees pixels; it consumes measured `facts.json`
and emits a semantic `ir.Plan`. An approval gate (storyboard/review)
sits between planning and the expensive render.

## 1. Codebase as it stands (main @ b3c43c7)

### Layout & wiring
- `cmd/api` — Go HTTP control plane (stdlib only). Envelope on every
  endpoint: `{success, data, message}`. Chunked resumable uploads
  (8MiB parts, size-verified assembly), projects/jobs CRUD, plan/facts
  artifacts, review payload (+ per-segment thumbs, composition
  storyboards), approve/reject, multi-output video serving, device
  registry for future push. Jobs run as in-process goroutines today.
- `cmd/pipeline` — CLI harness over the same stages
  (`-in/-work/-out/-aspect(s)/-captions/-capstyle/-quality`,
  stage-skip flags `-facts/-plan/-planonly`, `-renderer auto|ffmpeg|composition`,
  `-promo/-voice/-assets`, `-brandkit` override, `-variants`, `-compareout`).
- `internal/jobs` — state machine (queued→ingesting→analyzing→
  awaiting_approval→rendering→done/failed/rejected), per-job work/out
  dirs, `Notify` seam (LogNotifier today), promo mode (`runPromo`).
- `internal/store` — JSON-file persistence (Postgres swap planned behind
  the same surface). `internal/upload`, `internal/notify`,
  `internal/config` (dotenv loader; real env wins).
- `workers/ingest` — ffprobe + mezzanine normalize (h264 ≤1080p30).
- `workers/analyze` — the "eyes": Parakeet transcription via
  `hyperframes transcribe` (primary) with faster-whisper sidecar
  fallback; silero-VAD + YuNet face ONNX sidecar (models vendored in
  `sidecars/models/`); silence/loudness/RMS envelope via ffmpeg;
  scene cuts + motion classification (face_cam/screen_rec/mixed);
  HF `measure` cuts/look + audio onsets; retake detection (4-gram repeats).
  Voice activity is the *union* of silence-complement, VAD, word timings.
- `workers/plan` — two planners behind one signature:
  - `Baseline` (deterministic floor): voice segments, dead-air splits,
    ≤10s pacing splits, one hero overlay, optional music pick.
  - LLM planner (`llm.go`): provider profiles via env (Groq
    `gpt-oss-120b` default today; OpenRouter profile also wired),
    compacted facts (time-anchored transcript chunks, merged scenes,
    capped takes, downsampled envelope, face coverage), doctrine bundle
    (`skills/ours/talking-head-reel` + `skills/ours/director`, distilled
    from vendored craft skills), component/registry/brand-kit/asset
    manifests injected into the prompt. Output validated against
    `pkg/ir`, one retry with the error fed back, then baseline fallback.
    Modes: segments (v1) and **scenes/director mode** (v2, default in
    jobs), plus promo mode (script→ad, `buildPromoPrompt`).
- `workers/render` — ffmpeg path: segment trims → concat → ASS captions
  + text overlays (5 caption styles) → scale/pad → music sidechain-duck
  mix + SFX beds → loudnorm −16 LUFS. QA checks (duration/black/loudness).
- `workers/composition` — HyperFrames path: `ir.Scenes` → generated HF
  project (one sub-composition per scene, footage symlinked) →
  `hyperframes check` gate → pinned CLI render (headless Chrome) →
  ffmpeg audio conform (per-scene voice/silence, transcript-span ducking
  or sidechain fallback, SFX beds, loudnorm) → mux. Card catalog is
  data (`catalog/*.html` templates + shared `pkg/ir` component registry);
  10 vendored registry components mountable via `data-composition-src`;
  brand kits (`styles/brand-kits/*.json`: default dark+magenta,
  cream-gold) selected by `plan.meta.brand_kit`, planner-exposed since
  `b3c43c7`; beat-snapping of card durations; storyboard snapshots for
  the approval gate; grading via `meta.grade` → resolved LUT attribute.
- `pkg/ir` — Edit Plan contract: `meta` (type/version/outputs/grade/
  brand_kit), optional v1 `timeline.segments`, v2 `scenes`
  (footage/card/composite/image kinds, layouts full/pip/split/panel,
  audio treatments), captions, overlays (output-timeline `at`),
  audio (music/duck/sfx), QA list. Closed overlay/component vocabularies;
  registry scenes must carry params (demo content must never render).
- `pkg/facts` — analysis contract: transcript words, voice/silences,
  takes, face samples, scene segments, audio stats/envelope, safe zones.
- `pkg/media` — ffprobe/ffmpeg wrappers, HF CLI env plumbing
  (`HYPERFRAMES_FF*_PATH` — HF ignores untrusted PATH dirs), grade/
  measure/beats/voice (Kokoro TTS) wrappers, asset resolution
  (local dirs first, then `media-use resolve` catalog).
- `sidecars/` — Python: `whisper/transcribe.py` (PCM-fed, PyAV-proof),
  `analyze/media_analyze.py` (silero VAD + YuNet).
- `skills/` — vendored+pinned craft skills (`vendor/`: motion-doctrine,
  cut-the-curve, seam-craft, oversized-cursor, captions-overlay,
  style-sampling) as reference; `ours/` is what actually reaches the
  planner prompt (distilled director doctrine).
- `app/`, `infra/`, `cmd/worker`, `cmd/renderd`, auth — placeholders.
  Flutter app deferred; engine-first per PLAN.

### Conventions that matter (AGENTS.md)
Stdlib-first Go; files ~300-line soft cap; handlers/services/workers
separated; errors wrapped, no panic-as-flow; comments only for *why*.
**Verification is non-negotiable:** `go build/vet/test` for touched
packages and a real-fixture run per stage — "should work" is not done.
Education note per phase. Commits concise, why-focused, **no agent
attribution or co-author trailers** (identity = repo git config).
Current git state: `main` ahead of origin; `redo/main` is a full
replay of history (identical trees) pushed to GitHub as a reference.

### Local toolchain (persistent — do not point at /tmp)
ffmpeg/ffprobe static builds in `~/tools/ffmpeg-7.0.2-amd64-static/`
(symlinked from `~/.local/bin`); Python deps in user site-packages
(`faster-whisper onnxruntime opencv-python-headless kokoro-onnx
soundfile`); Parakeet model cached in `~/.cache/hyperframes/`.
`.env` (gitignored) carries keys + these paths. /tmp does **not**
survive reboots — never store deliverables or toolchains there.

## 2. The reference: Example.mp4 (see education/0019 for full teardown)

8m35s, 1920×1080. One continuous phone talking-head performance + phone
screen recordings were the raw inputs. Everything else was manufactured
in the edit. Device inventory by timestamp:

- **0–18s** pure-face hook; pink phone icon animates in; “NO LAPTOP /
  NO CapCut” icon cards; diagonal pink wipe transition (~9s).
- **18–36s** typed sentence card (“WHAT YOU WILL GET…”) building
  word-by-word (grey→black) with PiP inset; tiny bottom-left keyword
  label on footage (“BY THE END OF THIS VIDEO”, pink underline).
- **36–47s** capability montage: laptop/timeline mock → numbered
  process cards (1 CLEAN IT UP raw→clean clip, 2 ANIMATION, 3 MOTION
  GRAPHICS gear icon, 4 SOUNDS bars) → ALL DONE filmstrip + check.
- **48–95s** the failure story told *through simulated chat UI*
  (typing bubbles, working timers 00:42/05:49, progress bar), an
  “ERRORS” stamp, a popup-over-face visual gag, then the storyboard
  solution shown as storyboard-of-this-video frames.
- **96–125s** feedback loop in chat (“Second 23 caption covering my
  mouth”, font change, pop-up move) → “FIXING A VIDEO” thumbnail-strip
  progress; DON’T LET AI → **GUESS** kinetic slam; APPROVE button.
- **125–252s** six filming rules, each with bespoke diagram cards
  (lamp→person rays, waveform “BAD AUDIO”, “shhh…” pill, scissors
  “EASY TO CUT”, hourglass + chart draw-on for the subscribe interlude
  with animated Subscribe→Subscribed/like/comment buttons) interleaved
  with clean head footage carrying tiny keyword labels. Rule 6 is
  *performed* (she packs her braids on camera).
- **252–445s** setup tutorial: real phone screen recordings inside
  device frames with a pink annotation layer (highlight boxes/circles
  synced to taps, step-pill labels top-left: “TAP THE PLUS”, “NAME IT:
  MAIN VIDEO”), PiP presenter throughout; the prompt to Claude types
  itself out live; storyboard returns in-chat.
- **445–515s** ContentPilot pitch: style-library mosaic wall, product
  cards, slash-command showcases, competitor-outlier tables, platform
  cards (X/LinkedIn/Instagram), logo lockup; ends on ~15s plain head.

Measured: 125 cuts (median ~2.5s in dense sections), visual *type*
alternates constantly, zero silences >0.4s, music bed throughout,
−9.95 LUFS integrated (hot/dense). No burned word-captions over the
face anywhere — text lives on cards, bands, and tiny keyword labels.

## 3. Gap analysis (our lab outputs vs the reference)

Our pipeline renders valid, QA-green videos that still feel like
“trimmed footage + text slides.” Missing, in order of impact:

1. **Beat-level direction.** Planner thinks in segments, not beats with
   a chosen device per beat. No creative brief, no per-beat device
   reasoning, no signature-device choice. Output structure is uniform
   across videos (hook footage → card → footage…) regardless of content.
2. **Performing components.** Our catalog templates fade/rise; the
   reference’s components *act*: sentences type in sync with speech,
   diagrams draw on, chat bubbles type, charts draw, buttons change
   state, arrows sketch themselves. We have no diagram primitive, no
   chat/UI simulation, no screen-recording annotation layer, no
   hand-drawn elements, no cursor.
3. **Footage-scene life.** Zero punch-ins, no labels/icons over footage,
   no rail captions on the composition path, no transitions beyond
   cut/dip. Long stretches are literally the untouched source frame.
4. **Face-presence discipline.** Full-screen cards remove the speaker
   for whole beats; the reference keeps PiP/composite presence almost
   everywhere and spends faceless cards rarely. Our planner has no
   budget or validator for this.
5. **Word-level audio editing.** Segments keep everything inside their
   ranges (fillers, breaths, loose pauses). Reference cuts inside
   sentences to a continuous dense master with music always under.
6. **Critique loop.** We render once and ship. The reference’s own
   workflow (storyboard → feedback → revise) is the quality mechanism;
   our CLI runs skip it and no mechanical “perceived edit” QA exists.

## 4. What to build (phases, each gated by tests + a lab render)

### Phase A — Director planner v2 (`pkg/ir`, `workers/plan`, `workers/analyze`)
- Schema: `Scene.Zoom` + focal point for footage punch-ins; `Meta.Brief`
  (one-line creative intent: mood, opening strategy, signature device).
- Facts: filler-word intervals (`um/uh/…`) and face-center summary in
  compact facts; planner cuts segments at word boundaries around fillers.
- Prompt: brief-first directing (choose devices per beat from the full
  vocabulary, argue each in `reason`), face-presence as a *derived*
  consequence of good device choice — not a quota template.
- Validators (guardrails, not recipes): faceless share/stretch caps,
  longest visually-static footage stretch, registry-params rule (done),
  text-traceability (done). Baseline planner upgraded to a beat slicer
  emitting composite caption bands so fallback is credible.

### Phase B — Performing components (`workers/composition`)
In payoff order, each with template + GSAP emitter + catalog test:
1. **Typed sentence synced to narration** (word times from facts, not a
   blind stagger; caret lifecycle).
2. **Diagram primitives** — small inline-SVG icon set (lamp/person,
   scissors, waveform, hourglass, chart polyline, phone) with draw-on
   stroke animation (`pathLength` trick, seek-safe), labels, connector
   lines; a `diagram_card` component composing icon+text+items.
3. **Chat/UI simulation card** — bubbles (user/bot), typing, progress
   bar, timer badge, button state-changes; params-driven script lines.
4. **Screen-rec staging** — device frame + source screen video +
   tap-highlight rings at planner-supplied moments + step-pill labels.
   (For tutorial content; mock-recreated UI panels where no recording
   exists — as in the reference.)
5. **Comparison & kinetic components** — side-by-side frames
   (raw vs clean, plan vs bad clip), slam type with blur/scale,
   subscribe/approve-style button simulations, hand-drawn arrow/underline.

### Phase C — Footage-scene life (`workers/composition`)
- Punch-in zooms (GSAP scale on footage wrapper, focal-pointed, on
  emphasis/onset beats).
- Keyword labels + icon pops over footage (existing `plan.Overlays`
  finally rendered on the composition path, face-aware placement).
- Sparse rail captions: phrase cues as HTML bands on footage/composite
  scenes (drop/rail/embed model), bottom-safe placement from face track.

### Phase D — Audio finish (`workers/plan`, `muxAudio`)
Word-level filler/pause tightening in plans; mandatory music *choice*
(planner must pick from the manifest or defend silence in `reason`);
beat-snapping extended where source allows; SFX reserved for real
events (impacts, causes — never every cut).

### Phase E — Critique loop & perceived-edit QA
- Mechanical checks in `qa.json`: faceless share/longest stretch,
  longest static stretch, device-repetition runs, caption/music
  presence. Warnings first; hard-fail only objective extremes.
- Storyboard critique pass: composed frames + brief → revise plan once
  before master render (CLI: inspect + re-plan; product: approval UI).
- **Diversity criterion:** lab videos (Test/New/FreshTest) must come out
  visibly *different* from each other — same-shape outputs = failed test
  even if every check is green.

## 5. Verification protocol (every phase)

`go build ./... && go vet ./... && go test ./...` → unit tests for new
schema/components → live runs on the lab ladder
(`Test.mp4` 9s → `New.mp4` 95s → `FreshTest.mp4` 110s, all in
`~/Desktop/Projects/something/`) → 1fps contact-sheet frame inspection
→ loudness/QA readback → education note (`0020+`) → commit.
No dummy implementations: if a device can’t render truthfully yet, it
stays out of the planner’s vocabulary until it can.

## 6. Known risks / open decisions

- **Token budget:** Groq free tier ~8k TPM. Doctrine + facts + manifests
  must be measured before adding prompt mass; trim facts windows first.
- **Render cost:** composition ≈5–6× realtime at draft + check-gate
  minutes. Iteration loops must use `-planonly`/storyboard snapshots,
  not full renders, until the final pass.
- **HF pin** is 0.10.21 (current 0.10.46): bump is its own change with a
  regression render, not a drive-by.
- **Screen-rec tap detection** for highlight rings: planner-estimated
  moments from transcript (“tap the plus…”) for v1; real tap detection
  (motion peaks in screen segments) is a later refinement.
- **Music licensing:** render-time catalog resolution works today;
  a bundled licensed library is a Phase-2 business decision.
