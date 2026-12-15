# CreatorsCut — Product Plan

> Living document. Decisions, architecture, and execution phases for the mobile AI video editing product.
> Update as we discuss and agree on things.
>
> **Project name: CreatorsCut.** Monorepo bootstrapped at
> `~/Desktop/Projects/something/creatorscut/` (git initialized, structure-only
> commit — no code yet). Mobile app folder exists but Flutter work is deferred;
> focus is the core engine first.

---

## 1. Product concept

A mobile app that turns raw recordings into finished, styled videos — the
"Claude Code for video editing" experience, productized for non-technical
creators. The user records or uploads footage; the app transcribes, analyzes,
proposes an edit plan, renders it, and pings the user when done.

**Core principle (validated by the Claude/ffmpeg ecosystem):** the LLM is the
editor's *brain* — it produces structured edit plans and style choices. It never
touches pixels. Deterministic workers (ffmpeg, whisper, ONNX, renderers) are the
*hands*. This separation is what makes it reliable, cacheable, debuggable, and
cheap.

**The approval loop is the product.** Fully-auto editing is mediocre. Every job
shows the user what will happen (cut list, style on sample frames, chapter
list) before the expensive render. Iterate → re-render → approve.

---

## 2. Confirmed decisions

| # | Decision | Detail |
|---|----------|--------|
| D1 | Input | User records in-app (optional) **or** uploads existing footage |
| D2 | Notification | Push notification when a render completes (all cases) |
| D3 | Preview | On-device preview of the edit plan / low-res cut before final render |
| D4 | LLM strategy | Minimize cost aggressively. Skill/harness system ("Claude Code for video") — reusable skill packs that guide the model, small/fast models for routine decisions, expensive models only where taste matters |
| D5 | Stack | Go backend (control plane), polyglot media plane (ffmpeg, whisper, ONNX sidecars, headless-Chrome renderer) |
| D6 | Mobile | Flutter app (single codebase iOS/Android) |

---

## 3. Two product axes

```
AXIS 1 — INPUT
  Footage-in  → edit-out    (talking head, vlog, tutorial, demo, podcast)
  Brief-in    → video-out   (explainer, promo, ad — no footage exists yet)

AXIS 2 — AUDIO
  User's voice (recorded)   vs   TTS voiceover (generated)
```

Everything else hangs off these axes. Explainer ≠ tutorial: explainer is mostly
generated (script → scenes → motion gfx/stock → TTS); tutorial is mostly
footage (screen rec + voice → cut dead air → callouts → captions).

---

## 4. Video-type matrix

| Type | Input | Core pipeline | Signature features | Approval gate |
|------|-------|---------------|--------------------|---------------|
| Talking head / reel | 1 cam, 1 mic | transcribe → take-select → cut → captions → style | retake detection, silence trim, face-aware captions, hook-first reorder | cut plan + style preview |
| Tutorial / how-to | screen rec + cam | transcribe → chapter detect → step segmentation → callouts | step markers, zoom-on-action, chapter titles, click highlights | chapter list + timestamps |
| Sales / product | footage or none | script → shot list → footage/stock → VO → brand kit | brand fonts/logos/colors, testimonial cards, CTA end card, aspect variants | storyboard frames + script |
| Explainer | topic/article | script → scene plan → visuals → TTS | scene-by-scene, diagrams, ken-burns, music bed | script + scene thumbnails |
| Fun / meme | footage | transcribe → moment detect → effect stack | zoom punches, meme inserts, SFX on punchlines, beat-sync | highlight picks |

Footage types share ~80% pipeline. Generated types share a different ~80%.
Each type = a **recipe**: pipeline DAG config + style pack + prompt templates.

---

## 5. Architecture

```
┌─────────────┐      ┌──────────────────────────────────────────┐
│  Flutter app│─────▶│  Go API (control plane)                  │
│ record/     │      │  auth · projects · jobs · edit plans     │
│ upload ·    │      └──────┬───────────────┬───────────────────┘
│ preview ·   │             │               │
│ approve     │      Postgres +        Job queue (River)
└─────────────┘      S3 (media)              │
                                            ▼
                          ┌─────────────────────────────────────┐
                          │  Worker pool (media plane):         │
                          │  1. ingest/transcode  (ffmpeg)      │
                          │  2. transcribe        (whisper svc) │
                          │  3. analyze           (silence,     │
                          │     retakes, face-track, scenes,    │
                          │     safe-zones, audio envelope)     │
                          │  4. edit-plan        (LLM → JSON)   │
                          │  5. [HUMAN GATE]     approve plan   │
                          │  6. render/composite (ffmpeg +      │
                          │     headless-Chrome for motion gfx) │
                          │  7. deliver          push + export  │
                          └─────────────────────────────────────┘
```

### Key abstraction: the Edit Plan IR

Every video type produces the same JSON intermediate representation —
the "AST for video editing". The LLM writes a *semantic* plan; deterministic
workers execute it. IR fields reference style-pack IDs, never raw
presentational values ("hero_text", not "Anton 112px cyan").

```json
{
  "meta":    { "type": "talking_head_reel", "brand_kit": "liz_co",
               "outputs": [{"aspect":"9:16","w":1080,"h":1920}] },
  "timeline":{ "segments": [
      {"src":"talk.mp4","in":0.8,"out":3.2,"speed":1.0},
      {"src":"broll/pexels_123.mp4","in":0,"out":4.2,"speed":1.5}
  ]},
  "captions":{ "style":"terminal", "mode":"word_by_word" },
  "overlays": [ {"at":6.78,"type":"hero_text","text":"PRICE MATTERS",
                 "style":"terminal.decode"} ],
  "audio":   { "voice_cleanup":true, "music":"upbeat_01","duck_db":-12,
               "sfx":[{"at":6.78,"name":"impact"}] },
  "qa":      { "checks":["av_sync","safe_area","loudness"] }
}
```

Generated types (explainer/sales) replace `timeline` with a `scenes` array —
same idea, different spine. Add it when Phase 4 arrives; don't over-design now.

### Engine rules (non-negotiable)

1. **The LLM never sees pixels or raw video.** It consumes FACTS: word-timed
   transcript, silence intervals, take candidates, face boxes over time,
   scene-type labels, audio energy curve.
2. **Everything measurable is computed, not guessed.** Word times from whisper,
   silence from VAD, face position from tracker, cuts from scene detection.
   The LLM only *chooses among computed options*. Perception-required fields
   are produced by workers first.
3. **IR is semantic, not presentational.** Style packs resolve looks; the same
   IR + different style = different video, zero re-planning.
4. **Facts are human-inspectable.** Analysis output doubles as the approval
   screen's evidence ("3 retakes found, 6.2s dead air, face at 34% height").

### Tool stack (decided)

**Ingestion**
- yt-dlp — URL → footage ("paste a link, get an edit") AND style-reference
  ingestion: user links a video whose editing style they like → we download,
  analyze, extract a style fingerprint → replicate on their footage.
  Phase 2/3. Extract style *parameters* (pacing, palette, caption spec), never
  content — legally cleaner and technically sufficient.
- ffmpeg + ffprobe — transcode, normalize, frame/audio extraction, scene detect

**Analysis (parallel per video → facts.json)**
- faster-whisper — word-level transcription (sidecar; revisit hosted only on accuracy complaints)
- silero-vad — voice activity / silence / retake gaps (tiny ONNX, CPU)
- ffmpeg silencedetect/loudnorm/astats — silence maps, LUFS, audio envelope
- MediaPipe face detection (SCRFD fallback) — per-frame face bbox → safe zones
- u2net/ISNet matting — subject alpha (GPU worker when volume justifies)
- Segment classifier (custom) — motion score + face presence + cut density →
  face-cam / screen-rec / motion-gfx labels

**Brain**
- Tiered LLM access — small/fast for plans, frontier for taste (hook, beats,
  scripts); provider-agnostic gateway, per-task routing
- Skill packs — versioned instruction+example bundles per video type (data, not code)
- Validators — JSON Schema + feasibility checks on every plan (deterministic, free)

**Render**
- ffmpeg filtergraphs — footage edits: cuts, concat, color, loudnorm, ASS
  captions, overlays, audio ducking (~80% of output)
- HyperFrames — motion-graphics renderer (HTML/GSAP → deterministic MP4);
  chosen over Remotion because the whole caption/style system is built on it
- Style compiler (extends embedded-captions) — plan.json + style pack →
  composition + caption data; the "looks" engine

**QA**
- Automated checks (ffmpeg/ffprobe) — A/V sync, duration, black frames,
  loudness, safe-area geometry
- Small vision LLM — frame sanity + B-roll scoring (Phase 3+)

**Later phases**
- TTS (Kokoro self-host or hosted) — Phase 4 voiceovers
- Pexels/Mixkit APIs — Phase 3 B-roll
- Licensed music/SFX library (own asset store) — Phase 2+
- DeepFilterNet / ClearerVoice — optional voice enhancement for noisy recordings

**Rejected/deferred**: Remotion (second renderer, unneeded), whisper.cpp
(fallback only), hosted transcription (cost), hosted render services (revisit
if Chrome rendering bottlenecks).

### Pipeline shape

```
footage → analysis workers → FACTS → LLM + skill pack → EDIT PLAN (IR)
        → validators (schema + feasibility) → approval gate → renderer → MP4
```

Validators must catch what users complained about in the wild: captions
covering faces, overlays leaving frame, A/V drift — deterministic checks,
not model judgment.

### The skill/harness system ("Claude Code for video")

- **Skill packs** = versioned directories of instructions + reference material +
  few-shot examples that get injected into the LLM context per video type
  (e.g. `skills/talking-head/SKILL.md` + take-selection rules + style catalog).
- **Tiered models**: small/fast model for routine plans (cuts, captions,
  formatting); frontier model reserved for taste decisions (hook selection,
  beat planning, scriptwriting). Route per-task, not per-video.
- **Deterministic validators**: every plan passes schema + feasibility checks
  (word timings exist, safe zones respected, durations fit) before render —
  same role lint/tests play in code agents.
- Skills are data, not code: creators'/our team can add a new "look" or recipe
  without touching the pipeline.

### Skills.sh integration (decided direction)

skills.sh (Vercel's agent-skills directory) is the upstream source for our
skill packs. heygen-com/hyperframes alone ships 55 skills / ~20M installs.
A SKILL.md *is* our skill-pack format — markdown doctrine + rules + scripts.

Three ingestion modes:
1. **Plan-time injection** — relevant skill doctrine enters the LLM context
   when it writes plans/compositions (motion-doctrine, captions-overlay,
   seam-craft teach the judgment rules that prevent bad output).
2. **Worker-stage skills** — skills wrapping deterministic scripts
   (embedded-captions: matte/transcribe/compilers/gates) become pipeline
   stages directly. Proven end-to-end on Test.mp4.
3. **Component registry** — hyperframes-registry's ~450 blocks become the
   overlay/motion catalog the style compiler draws from.

Local inventory: 28 skills in `~/.config/devin/skills` (21 core + 6 new
craft-doctrine: motion-doctrine, cut-the-curve, seam-craft, oversized-cursor,
captions-overlay, changelog-video). Upstream clone at `/tmp/hf-skills`
(ephemeral).

Production rules:
- **Vendor + pin**: copy SKILL.md + scripts into our repo; never hot-depend
  on upstream. Audit via skills.sh security-audit endpoint before ingesting
  third-party skills.
- **Two-layer defense**: validators catch mechanical violations (always on);
  skill doctrine prevents them being proposed (reduces fix-retry loops).

---

## 5b. Codebase structure (CreatorsCut monorepo)

```
creatorscut/
├── cmd/{api,worker,renderd}     # thin Go entrypoints
├── internal/{auth,projects,jobs,plans,skills,llm,storage,notify}
├── pkg/{ir,facts,media}         # shared contracts: Edit Plan schema,
│                                #   facts.json schema, ffprobe helpers
├── workers/{ingest,analyze,plan,render}
├── sidecars/{whisper,onnx,chrome}   # Dockerfiles for non-Go tools
├── skills/{hyperframes,embedded-captions,ours/{talking-head-reel,tutorial,explainer}}
│                                # vendored + pinned skill packs (data)
├── styles/{captions,looks,brand-kits}  # style packs (data, versioned)
├── app/                         # Flutter app — DEFERRED (folder only)
├── api/openapi/  infra/  testdata/
└── PLAN.md
```

Request flow: app → api creates job → River enqueues stage → worker claims →
reads/writes S3 artifacts → next stage. Plan stage: skill pack + facts.json →
LLM → plan.json → pkg/ir validators → approval gate → renderd → preview → QA →
master renders → push → app preview/export.

Three contracts hold it together: `pkg/ir` (Edit Plan schema — Go types +
JSON Schema, versioned), `pkg/facts` (analysis output — workers write, plan
reads, app displays), `skills/`+`styles/` as vendored data (extensible without
code changes — future marketplace story).

## 6. Reference teardown: Example.mp4 ("Claude edits video from your phone")

8.6 min, 1080p30, ~2Mbps, 121 scene cuts (median gap 2.5s — visual change
every few seconds). Full transcript: `/tmp/example_transcript.txt` (ephemeral —
re-extract if gone).

Structure: hook (0–18s) → stakes → mistakes/storyboard lesson (49–123s) →
6 filming rules (125–232s) → setup tutorial: Claude Pro → GitHub → Drive
(234–360s) → upload/prompt/iterate → promo segment → CTA.

Measured facts:
- Motion-diff avg 20–40 through talking-head sections, craters to ~6 during
  screen-recording segments (450–480s, outro). **Visual busyness is a free
  segment classifier**: face-cam vs screen-rec vs motion-gfx detectable from
  motion score + face presence + cut density — no LLM needed.
- The video preaches our core UX: "don't let AI guess — make it show you the
  plan" (storyboard-first approval). Its creator's #1 complaint was captions
  covering faces / popups leaving frame → our deterministic validators exist
  precisely for this.

Product lessons:
- **In-app recorder should coach.** Their 6 filming rules (eye level, face the
  light, quiet room, 1s silence padding, best line first, plain/packed
  background for cutout) are record-time requirements. Detect violations
  during recording — a quality lever upload-only competitors lack.
- **Pacing is a first-class style parameter.** A cut every ~2.5s median means
  style packs encode pacing (cut density, caption dwell, zoom frequency), not
  just looks. Add `pacing` to style-pack spec.
- Screen-recording segments inside a talking-head video are normal — the
  engine must classify and treat them differently (no face track needed,
  different caption placement, lower cut density).

## 7. Research findings that shape the plan

From ghost-editor (most mature open-source equivalent) and the Claude-video
ecosystem:

- **Word-level timestamps are load-bearing.** Cuts land on whisper word times
  (first word −0.12s, last word +0.25s). Invest in transcription quality early.
- **Face tracking is non-negotiable** for captions/overlays on talking head.
  Track every frame; nothing covers the face; respect platform safe areas.
- **Take selection is the hard creative problem.** "Keep the fluent later
  take" — needs VAD + transcript + heuristics, then LLM judgment on ambiguity.
- **Audio is half the product.** Voice cleanup (denoise/EQ), loudness normalize
  (−14/−16 LUFS), music ducking, SFX on punchlines. Cheap, huge perceived quality.
- **QA loops**: render a low-res preview → automated checks (levels, A/V sync,
  safe areas, vision-model checks on B-roll) → fix → then master render.
  Budget 2–3 rounds.
- **B-roll is a subsystem**: stock fetch (Pexels/Mixkit), vision-model scoring
  (does this shot say what the line says?), color/fps conform to the plate.
- **Caption style catalog works** — we proved it: 35+ identities as data files,
  compiled deterministically. Extend the same pattern to all overlay types.

---

## 8. Execution phases

### Phase 0 — Foundations (prove the loop on real footage) ✅ mostly done
- [x] Working caption/overlay pipeline on real talking-head footage (terminal
      theme render of Test.mp4)
- [ ] Formalize the Edit Plan IR schema (JSON Schema + Go types)
- [ ] Define the job/worker contract (stage interfaces, artifact passing)
- [ ] Choose render strategy per output type (ffmpeg-only vs headless-Chrome)

### Phase 1 — Talking-head reel, end to end (the flagship)
Input: phone footage (in-app record or upload)
Pipeline: ingest → transcode → transcribe → silence/retake analysis → face
track → LLM edit plan (cut list + caption style + hero moments + music) →
approval gate → render 9:16 (+1:1, 16:9 variants) → push → on-device preview
- [ ] In-app camera capture (consistent framing, clean audio guidance)
- [ ] Upload pipeline (chunked, resumable, background)
- [ ] Transcription service (whisper sidecar, word timestamps)
- [ ] Analysis workers: VAD/silence, retake detection, face tracking,
      segment classifier (face-cam vs screen-rec vs motion-gfx via motion
      score + face presence + cut density — learned from Example.mp4)
- [ ] LLM edit-plan stage + plan schema + validators
- [ ] Approval UI: cut list, style picker, sample frames
- [ ] Renderer v1: captions (style catalog) + cuts + music bed + loudnorm
- [ ] Push notifications + job status
- [ ] On-device preview player

### Phase 2 — Productization layer
- [ ] Brand kits (fonts/colors/logo → applied to all styles)
- [ ] Multi-format export profiles (platform safe zones, durations, aspects)
- [ ] Plan versioning + iterate loop ("speed up 1.1x", "remove that card")
- [ ] Render cost controls (preview tier vs master tier, per-style budgets)
- [ ] Skill-pack authoring format + first 3-5 looks beyond captions
      (lower thirds, callout cards, title sequences)
- [ ] yt-dlp ingest: paste-a-link footage input
- [ ] **Style-from-reference**: link to a video → style fingerprint
      (measurable: pacing/cut-density/motion/audio profile via existing
      workers; perceptual: caption spec, palette, grade, overlay types via
      vision LLM) → nearest catalog match OR derived style-pack variant.
      Two paths: fingerprint → closest style + measured params (cheap/safe)
      or → LLM-generated parameterized look (the clone path).

### Phase 3 — Tutorial / how-to (second footage type)
- [ ] Screen-recording ingest + classification (screen vs camera vs mixed)
- [ ] Chapter/step detection from transcript + UI-change signals
- [ ] Callout overlays (zoom-on-action, click highlights, step markers)
- [ ] Recipe: `tutorial` with its own approval gate (chapter list)

### Phase 4 — Generated videos (explainer / sales-from-brief)
- [ ] Scriptwriter stage (LLM: topic → script → scene list)
- [ ] Scene planner → asset resolution (stock APIs, motion-graphics
      components, diagrams, brand kit)
- [ ] TTS voiceover stage + music bed
- [ ] Renderer v2: HTML→video motion graphics at scale
      (evaluate self-host vs managed render)
- [ ] Recipe: `explainer`, `product_promo`, `ad`

### Phase 5 — Fun / highlight detection + marketplace
- [ ] Moment detection (energy, quotability) for auto-highlight reels
- [ ] Meme/effect insertion on punchlines
- [ ] Style marketplace (creator-published looks)
- [ ] Team/workspace features if B2B demand appears

---

## 9. Cost model (LLM spend per video — target)

| Stage | Model tier | Est. tokens | Notes |
|-------|-----------|-------------|-------|
| Edit plan (footage) | small/fast | ~10-30k in | transcript + analysis JSON in, plan JSON out |
| Style/taste picks | mid | ~5k | only when user asks or ambiguous |
| Script/scene plan (generated) | frontier | ~50-150k | Phase 4 only, highest-value spend |
| QA/vision checks | small vision | per-check | B-roll scoring, frame sanity |

Rules: never send raw video to the LLM — transcript + timestamps + sampled
frames only. Cache plans per (footage hash + style + prompt). Deterministic
stages are free (ffmpeg/whisper/ONNX on our workers).

---

## 10. Open questions / decisions pending

- [ ] Mobile framework confirm: Flutter (recommended) vs React Native
- [ ] Render infra: self-hosted workers vs managed (Lambda/Cloud Run style)
      for the headless-Chrome motion-graphics renderer — cost vs ops burden
- [ ] GPU needs: matting/face-track on CPU is slow (~19 min for 9s clip);
      GPU workers or smaller/faster models (MediaPipe face, MODNet/ISNet)
- [ ] Transcription: whisper.cpp vs faster-whisper vs hosted API —
      accuracy vs cost vs ops
- [ ] Music/SFX sourcing: licensed library vs generated
- [ ] Pricing model: per-video credits vs subscription vs free-tier hooks
- [ ] Content moderation: what we allow users to upload/create
- [ ] Data/privacy: footage retention policy, on-device vs cloud processing
      options for privacy-sensitive users

---

## 11. References

- `test-edit/` — working HyperFrames caption pipeline proof (terminal theme on
  real footage); `theme.json` is the seed of the style-catalog format
- ghost-editor (github.com/kurbaitaev/ghost-editor) — open-source reference
  implementation: 19 styles, take-selection, face tracking, B-roll QA
- amywork777/video-editing-pipeline — Claude Code + ffmpeg + Drive pipeline
- embedded-captions skill (`~/.config/devin/skills/`) — 35 caption identities,
  theme compiler, matte/transcribe/safe-zones tooling
- Local analysis toolchain (ephemeral, /tmp wiped on reboot — rebuild if
  needed): ffmpeg+ffprobe via imageio-ffmpeg/ffprobe-static, faster-whisper
  in a uv venv. Example.mp4 transcript at `/tmp/example_transcript.txt`.
