# CreatorsCut Director Layer: Revised Plan (v2)

This replaces the phase ordering and several details in `DIRECTOR-PLAN.md`.
Sections 0 to 3 of the original (project brief, codebase state, reference
teardown, gap analysis) are still accurate and are not repeated here.

How to use this document: work through Section 3 in order. Each step has an
exit gate. Do not start the next step until the gate passes. Section 5 covers
the skills that guide the process.

---

## 1. What changed from v1, and why

| # | Change | Why |
|---|--------|-----|
| 1 | Measurement (E-lite) moves to the very start | Without baselines you cannot tell whether A to D improved anything |
| 2 | Components are generic primitives, not copies of Example.mp4 devices | The reference is one creator and one content type. Bespoke lamp and scissors cards do not generalize |
| 3 | Planner becomes two-pass | 8k TPM cannot hold doctrine, facts and manifests for a long video. Pass 1 also carries the creative choice that fixes uniform output |
| 4 | Vision is allowed in the critic only. Geometry handles overlay collisions | v1 says the LLM never sees pixels, yet Phase E feeds it frames. Face collisions are a geometry problem, not a taste problem |
| 5 | Word-level tightening (D) ships together with punch-ins (C) | Cutting inside sentences creates jump cuts. Alternating punch-ins hide them |
| 6 | Face-presence limits depend on content type | Tutorials, talking heads and vlogs need different ratios |
| 7 | HyperFrames version bump happens once, before Phase B | Every new template raises the cost of migrating later |
| 8 | Music licensing and render security move from "later" to "before any user-facing beta" | They are launch blockers, not refinements |
| 9 | Tap highlight rings wait until tap positions are real | A ring in the wrong place is worse than none. This follows your own "no dummy implementations" rule |

---

## 2. Principles that stay

- The LLM plans. Deterministic workers render. The LLM emits params, never HTML.
- Closed vocabularies for overlays and components.
- A device stays out of the planner vocabulary until it can render truthfully.
- Every phase is gated by tests plus a real lab render. "Should work" is not done.
- Warnings first. Hard-fail only on objective extremes.

---

## 3. Build order

### Step 0: Foundations (small, do first)

0.1 Add a `version` field to `ir.Plan` and a migration function with one test
per version. Gate: a plan stored before the change still loads.

0.2 Persist every plan next to its job together with the prompt, model name,
temperature and a hash of the facts. Set temperature low. Gate: any plan can
be reproduced and inspected later.

0.3 Render hardening.
- Escape all params and transcript text before they enter templates.
- Block network access during render if the HyperFrames CLI allows it.
- Resolve footage symlinks and reject any path outside the job directory.
Gate: a test transcript containing `<script>` renders as inert text, and a
path escaping the job directory is rejected.

0.4 Determinism harness. Render frame N of a scene twice and compare hashes.
Gate: this runs inside `go test` for every template.

0.5 E-lite metrics, written into `qa.json`:
- faceless share and longest faceless stretch
- longest visually static stretch
- device-repetition runs (same device three or more times in a row)
- cuts per minute
- caption presence and music presence
- overlay-versus-face box collisions
- integrated loudness

Run them on Example.mp4, Test.mp4, New.mp4, FreshTest.mp4 and three new
fixtures: a vlog with b-roll, a vertical short, and a screen-recording
tutorial. Record the numbers in education note `0020`.
Gate: a baseline table is committed.

### Step 1: Phase A, Director planner v2

1.1 Schema: `Scene.Zoom` (scale plus focal x, y) and `Meta.Brief` (mood,
opening strategy, signature device).

1.2 Facts: filler-word intervals and a face-center summary in compact facts.

1.3 Two-pass planner.
- Pass 1 sees the whole transcript and compact facts only. It outputs the
  brief, the signature device and a beat outline (beat id, time range,
  intent).
- Pass 2 runs per chapter with only the local facts. It outputs scenes with a
  device each. `reason` is required only for non-default devices, to save
  tokens.
- Validate each pass against `pkg/ir`, retry once with the error fed back,
  then fall back to the baseline planner.

1.4 Validators:
- faceless share and longest faceless stretch, with thresholds derived from
  content type (face_cam, screen_rec, mixed)
- longest static stretch
- overlay bounding box against the face track (this catches "caption covering
  my mouth" without any vision model)
- registry params and text traceability (already done)

1.5 Leave the baseline planner as it is. A fallback should be safe and plain.

Gate: the lab videos produce different briefs and different device sequences,
and measured tokens per call stay under budget.

### Step 2: Phases C and D together

2.1 Punch-in zooms: GSAP scale on the footage wrapper, focal-pointed.
Alternate scale values across consecutive cuts.

2.2 Keyword labels and icon pops: render `plan.Overlays` on the composition
path with face-aware placement.

2.3 Sparse rail captions on footage and composite scenes, placed from the
face track.

2.4 Word-level tightening.
- Cut at word boundaries around fillers and long pauses.
- Snap each cut to the nearest low-energy point in the envelope, within 80 ms.
- Keep 30 to 80 ms of padding, because ASR word times can be off.
- Apply a 5 to 20 ms audio crossfade at every cut.

2.5 Music and SFX.
- The planner must choose from the manifest or defend silence in `reason`.
- SFX only for real events (impacts, causes), never every cut.
- Loudness target is a per-output setting. Default -16 LUFS, option -14. Do
  not copy the reference's -9.95.

Gate: no audible clicks on a listening test of ten cuts, zero silences over
0.4 s where tight mode was chosen, and the static-stretch metric beats the
Step 0 baseline.

### Step 3: HyperFrames bump, then Phase B components

3.1 Bump the pin from 0.10.21 to a chosen target in its own commit. Regression
render Test.mp4 and New.mp4 and compare with saved output.

3.2 Build in payoff order:
1. Typed sentence synced to narration (word times from facts, caret
   lifecycle).
2. Generic diagram primitives: draw-on strokes, arrows, underline, box, flow
   nodes, and a vendored icon set (check its license first).
3. Chat or UI simulation card.

3.3 Checkpoint. Re-render the three lab videos. The device sequences must
differ. If they do not, stop and fix the planner before building more.

3.4 Screen-recording staging: device frame, source video, step-pill labels.
Tap rings only with real tap positions (motion-peak detection or positions the
user confirms).

3.5 Comparison and kinetic components.

Every component needs: a template, a GSAP emitter that is a pure function of
time (paused, seeked timeline, no wall-clock CSS animation, no unseeded
randomness), a catalog test, the determinism test, and render tests at both
16:9 and 9:16.

Gate per component: all of the above pass. Until then it stays out of the
planner vocabulary.

### Step 4: Phase E, full critique loop and performance

4.1 Storyboard critique. Send composed frames plus the brief to a
vision-capable model. It returns structured issues that reference scene ids.
Revise the plan once. Cap at one revision.

4.2 Deterministic validators stay primary. The critic is secondary.

4.3 Render performance.
- Render scenes in parallel and cache each scene's output keyed by a hash of
  its IR and inputs. A revision re-renders only what changed.
- Evaluate overlay-only rendering with transparency, so footage-only scenes
  skip the browser. Verify HyperFrames supports this before relying on it.

4.4 Diversity metric: compare device sequences between videos and fail when
they are too similar.

Gate: the revise pass improves at least one metric without worsening the
others on every lab video.

---

## 4. Risks and open decisions

- **Token budget.** The free Groq tier (about 8k TPM) is a dev convenience, not
  a product dependency. Measure before adding prompt text.
- **Render cost.** About 5 to 6 times realtime means 40+ minutes for an
  8-minute video. Iterate with `-planonly` and storyboard snapshots.
- **Music licensing.** Verify the terms of whatever the catalog resolver
  pulls. Decide the source before any user-facing beta.
- **Vertical video.** Most creators publish 9:16. Test every component in it.
- **Plan drift.** Stored plans outlive the schema, hence the version field.
- **Open questions:** which vision model for the critic, which music source,
  which target platforms, which HyperFrames version to pin.

---

## 5. Skills that guide the process

### 5.1 Two kinds of skills

- **Runtime skills** live in `skills/ours/` and reach the planner prompt. Keep
  them short because of the token budget.
- **Process skills** are instructions for the coding agent building the
  project. Keep them in the repo (for Claude Code, `.claude/skills/`) so they
  are versioned with the code.

### 5.2 Naomi Metzger's Editing Cookbook

Source: `https://github.com/naomimetzger/cookbook`. I read the README only,
not the recipe files or the LICENSE text, so check those yourself.

What it is: five free editing recipes for Claude Code or ChatGPT Codex
(`/bigwords`, `/midcaptions`, `/slideup`, `/titlestack`, `/clipsonwhite`).
Each asks a few questions, shows a still first, and renders only after you say
yes. They need Python 3 and ffmpeg and check for what is missing.

License: the README says free to use on your own videos, including paid work,
and not for resale. So use them for your own editing and as taste references.
Do not copy their code or prompts into CreatorsCut or ship them to users.
Reimplement the ideas in your own components.

How the recipes map to your plan:

| Recipe | Idea to reimplement | Where it fits |
|--------|--------------------|---------------|
| `/bigwords` | Huge words, each appearing exactly as spoken | Kinetic type, Step 3.5 |
| `/midcaptions` | Small bold mid-frame captions, one or two words | Rail captions, Step 2.3 |
| `/slideup` | Presenter slides up, pictures slide in below | Composite layout |
| `/titlestack` | Stacked title, one word at a time, clip in a rounded card | Title card |
| `/clipsonwhite` | Clips in a row with exactly equal gaps | Screen-recording staging, Step 3.4 |

Principles worth adopting: one effect at a time, exact word timing, exact
spacing, still before render.

Install, click by click (Linux):
1. Open a terminal.
2. Run `mkdir -p ~/tools && cd ~/tools`
3. Run `git clone https://github.com/naomimetzger/cookbook.git`
4. Run `cat cookbook/LICENSE` and read it.
5. Run `ls cookbook/recipes` and confirm there are five folders.
6. Open each recipe folder and read its instruction file before installing.
   Skills are instructions that run commands on your machine, so this applies
   to any third-party skill.
7. Run `mkdir -p ~/.claude/skills && cp -r cookbook/recipes/* ~/.claude/skills/`
8. Run `claude` to start Claude Code, type `/bigwords`, and confirm it is
   recognized.

The one-line alternative from the README also works: paste "Install the
editing recipes from https://github.com/naomimetzger/cookbook into my skills,
then tell me how to use them in three lines." into Claude Code.

### 5.3 Skills to write for this project

| Skill | Kind | Purpose |
|-------|------|---------|
| `verify-phase` | Process | Runs build, vet, test, the lab ladder, contact-sheet inspection, QA readback and the education note. Refuses to call a phase done without them |
| `add-component` | Process | Checklist for a new component: template, emitter, catalog test, determinism test, 16:9 and 9:16 tests, registry entry |
| `baseline-metrics` | Process | Runs the E-lite metrics and diffs them against stored baselines |
| `plan-review` | Process | Runs `-planonly`, inspects the plan, checks validators and token count |
| `critique-pass` | Process | Storyboard review and a single capped revision |
| `director-brief` | Runtime | Pass 1: brief, signature device, beat outline |
| `director-scenes` | Runtime | Pass 2: per-chapter scenes with devices |

### 5.4 Reuse the recipe interaction pattern in the product

Ask a few questions, show a still, render on approval, and check dependencies
up front. This maps directly onto your approval gate (storyboard before
master render) and gives you a preflight check for ffmpeg, models and keys.

---

## 6. Verification protocol (unchanged, plus two items)

`go build ./... && go vet ./... && go test ./...`, then unit tests for new
schema and components, then live runs on the lab ladder, then 1 fps
contact-sheet inspection, then loudness and QA readback, then an education
note, then commit.

Added: run the E-lite metrics and compare with baselines, and run the
determinism test on every new template.
