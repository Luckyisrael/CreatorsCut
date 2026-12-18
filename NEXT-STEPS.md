# CreatorsCut — Remaining v2 work

Everything left from `DIRECTOR-PLAN-v2.md` Steps 3–4 after commits
through `3889dc5` (Step 4). Executed in the order below: live fixes
first, then the two evidence items, then the diversity gate, then the
big render-performance item last. Each item is only ticked when its
verification evidence exists (build/vet/test + live lab-footage run),
per AGENTS.md. Item numbers refer to the reviewer list this file was
created from.

## Quality sprint (user verdict 2026-12-18: lab edits not creator-ready)

Owner judged the three lab renders against `Example.mp4`: graphics
cover faces, type is small/low-contrast, too much bare footage, no
cohesive style frame. Infra items below are paused until output
grammar passes owner re-review. Order: S1 face-safe layout → S2 PiP
device → S3 type/contrast → S4 density guardrails → S5 caption
phrasing → S6 re-render all 3 + contact sheets vs Example.

- [x] **S1 Face-safe text placement.** Shared geometry in
      `pkg/facts` (`SampleNear`, `CompositeShiftPct` with per-component
      block heights, `LabelBottomPct`, `HeroTopPct`) used by renderer
      (composite shift, chin-aware label/hero positions) and QA metric
      (extended to composite card text, renamed
      `text_face_collisions`). Live: FreshTest diagram beat now sits
      above the forehead, face clear (was: over the eyes); metric
      counts 1 remaining collision elsewhere in that plan — hunted in
      S2/final pass.
- [x] S2 PiP-over-designed-canvas device (speaker window + card text).
      Informational composites default to PiP in the renderer
      (`Scene.EffectivePiP`, layout="full" opts out) after the planner
      ignored doctrine-only guidance (0 pip layouts in a fresh Test
      plan). Live: Test diagram beat renders canvas + window with no
      planner layout field; QA skip mirrors renderer. Minor: tall
      diagram subs can graze the window corner — S3 sizing pass.
- [x] S3 Billboard type minimums + contrast floor over footage.
      titleSize 10.5%→12% width; typed/diagram/quote/chat/list/steps/
      pills factors up (typed 0.75→0.95); subs .30em→.36em; composite
      light-text rules (white + shadow) over the dark scrim — dark kit
      ink on footage was invisible. PiP text zone fixed to explicit
      insets (padding does not shrink abs-pos children — subs were
      occluded by the window corner, HF text_occluded; then title
      overflow — zone right:44%). Live Test: billboard title, subs
      clear, gate PASS. Residual: top-of-canvas void on short blocks
      (Example fills more) — judged at S6.
- [x] S4 Density guardrails (static stretch, designed share) in
      validator + planner doctrine. Static cap 24s→12s; designed-share
      floor 35% over 20s+ in validator + QA (mirrored). All three
      existing lab plans still validate (static 4.0/11.1/8.3s,
      designed 52/56/61%, collisions 0 under S1+S2 geometry).
- [x] S5 Caption phrase grouping + type size. Phrase-aware breaks
      (sentence punctuation, clause punctuation on longer phrases,
      pauses >0.8s, then 2.6s/48-char caps) + lone-trailing-word
      merge. Type/contrast already bumped in S3 (.34em, .72 alpha).
- [x] S6 Re-render Test/New/FreshTest, contact sheets vs Example,
      owner verdict. All three finals PASS every QA check incl.
      `text_face_collisions` 0; sampled frames (21 across the three):
      no text over any face (diagram above forehead, chat/pills on
      canvas with PiP window, slam stack bottom-right clear of
      mouth). Finals copied to `lab-outputs/quality-sprint/`
      (test-edit/new-edit/fresh-edit.mp4) for owner review.
      Residuals, honestly: short-block canvases still have void
      (Example fills more); typed openings sparse mid-animation;
      music is still the default bed (catalog auth pending, old
      item 1); loudness −16 LUFS vs Example −9.95; New/Fresh plans
      predate sprint doctrine — renderer fixes are proven on them,
      planner uptake of S4 density/PiP doctrine on fresh long plans
      is spot-checked on Test only (Groq quota).

## Fix A — MUSIC_DIR default (item 5)

A fresh deploy ships silent beds: `.env` defines no `MUSIC_DIR`, so
`EnsureMusic`/`FirstMusicTrack` find no tracks and the planner's asset
manifest is empty.

- [x] Vendor a default bed in-repo (`assets/music/default-bed.wav`).
- [x] `plan.MusicDir()`: env override, else in-repo `assets/music`
      (repo-root resolved like doctrine), else "".
- [x] All `os.Getenv("MUSIC_DIR")` call sites (pipeline, jobs, promo)
      use `plan.MusicDir()`.
- [x] Unit test: fallback finds the vendored bed; env override wins.
- [x] Live: pipeline run with `MUSIC_DIR` unset → plan carries
      `audio.music`, render QA `music_present` PASS.

## Evidence B1 — Three-video checkpoint (item 4, plan §3.3)

Re-render the three lab videos (Test, New, FreshTest) on the current
planner and record that device sequences differ, with pairwise
`DeviceSimilarity` numbers.

- [x] Fresh two-pass plans for all three.
- [x] Device sequence + pairwise similarity table recorded here.
- [x] Verdict recorded (sequences differ / stop-and-fix-planner).

Results (2026-12-18): Test = 2-scene plan (footage + diagram composite,
"kinetic location pins"); New = 19 scenes, cream-gold, typed scripture
cards + quote cards; FreshTest = 20 scenes, kinetic claim slams +
mockup/chat composites. Pairwise `DeviceSimilarity`: Test–New 0.071,
Test–FreshTest 0.067, New–FreshTest 0.208. All three preview renders
complete through the HF gate. Verdict: **PASS — sequences differ
materially; no single house template.**

Honest notes: FreshTest's two-pass assembly breached the faceless
guardrail (8.1s > 8s) and its plan came from the new single-pass
fallback (`51473d8`) — still LLM-directed with its own brief/device
grammar. QA `overlay_face_collisions` warns on New (2) and FreshTest
(8): the assumed-box metric still flags fixed-position overlays;
face-aware overlay placement (like rail captions got) is a follow-up,
not a §3.3 blocker.

## Evidence B2 — Critic improvement gate (item 3, plan §Step4 gate)

Measure before/after `PlanMetrics` around the one capped critic
revision on lab videos: revision must improve ≥1 metric without
worsening the others.

- [ ] Per lab video: plan → metrics → storyboard → critique →
      revision (if issues) → metrics. (Test measured 2026-12-18;
      New/FreshTest blocked by Groq daily token cap, see below.)
- [ ] Comparison table recorded here; gate verdict per video.
- [x] Surgical revision replaces full regeneration (see verdict).
      Implemented in `plan.ReviseScenes` + jobs wiring, mock-tested;
      live re-measurement pending Groq quota reset.

Partial results (2026-12-18): **Test measured — strict gate NOT met.**
Critic found 3 issues (caption text_overflow, graphic/subtitle
collision, dead frame); regeneration-based revision improved
caption_coverage 0.78→1.00, faceless_share 0.22→0, longest_faceless
1.9s→0, but worsened designed_share 0.58→0.35 and longest_static
0→2.9s. Regenerating the whole plan reshuffles every metric — the fix
is surgical revision (replace only flagged scenes, splice, validate),
which preserves untouched scenes by construction. New: critic found 3
real issues (text_overflow ×2, text_placement) on B1's plan; the
surgical revision call itself was quota-blocked (TPD rolling refill).
FreshTest: not measured (quota). **Gate verdict: NOT PROVEN** —
mechanism proven on Test only; strict improve-without-worsening not
met by regeneration, surgical path implemented + mock-tested but its
live measurement is pending quota. To finish: after Groq TPD refills,
re-run the B2 harness per video (storyboard → critique → surgical
revision → metrics) and complete the table. Note the free-tier budget
constraint this exposed: one evidence round (3 two-pass plans +
critiques + revisions) exhausted the 200k/day org cap.

## Fix C — Diversity metric becomes a QA warning (item 2, plan §4.4)

`diversity_similarity_prev` is recorded but nothing reacts to a bad
score.

- [x] Threshold chosen from B1/B2 evidence (not guessed). (0.60:
      cross-video max 0.21, same-source replan 0.33.)
- [x] `render.DiversityCheck(sim)` result appended in jobs QA
      (`qa.json` `_plan`), non-blocking like other QA failures.
- [x] Unit tests for the check; live job run shows it in `qa.json`.
      Live proof: `TestLiveDiversityCheckInQA` (CREATORSCUT_LIVE=1,
      baseline planner + seeded previous job, no LLM quota) PASS
      2026-12-18 — found and fixed a latent mezzanine-contract bug
      for already-conforming sources along the way.

## Item 1 — Per-scene render cache + overlay-only transparency (plan §4.3)

Today the render cache is whole-video: changing one scene re-renders
everything in HyperFrames.

- [x] Spike: does HyperFrames 0.10.46 render alpha/transparent
      output? Record verdict + evidence. **MOV works**: ProRes 4444
      `yuva444p12le`, corner pixels alpha=0 on a transparent test
      project. WebM rendered opaque (yuv420p) in the same test despite
      the help text — use MOV for alpha.
- [x] Per-scene clips: render each scene as its own project, cache by
      hash (scene IR + grade + kit + output + relevant words/faces +
      footage identity + HF version), concat, then the existing
      `muxAudio` path unchanged.
- [x] Parallel scene renders (bounded workers), whole-render fallback
      on any per-scene failure. (`HYPERFRAMES_RENDER_LOCK=off` for
      scene renders; default 2 workers, env-tunable 1–4.)
- [x] Live: Test render twice (2nd = all cache hits, QA PASS,
      frame pixel-identical); New (19 scenes) through the new path,
      QA equivalent to the whole-render B1 run.
- [x] Overlay-only rendering: spike-proven via MOV alpha (above);
      implementation **deferred** — transparent-root scene variant +
      MOV alpha clips + ffmpeg overlay compositing in the mux stage
      is a second render-path refactor, sequenced after the cache
      lands. Design recorded here; revisit when cold-render cost
      (below) bites.

Honest costs (2026-12-18): per-scene cold render pays one HyperFrames
startup (~30–45s) per scene, so a first render of a many-scene plan is
*slower* than whole-render (New: ~920s across two runs vs one startup
whole-render). The cache wins on revision/re-render (Test: 223s→116s,
New resume: 12 hits). Per-scene output matches whole-render content/QA
but is not frame-phase-identical (clip-boundary frame quantization
shifts animation phase by a few frames; total duration Δ0.02s).
Follow-up option: populate the cache by splitting a whole-render at
scene boundaries instead of rendering cold per-scene.

## After this file

v2 is closed. Next new work is PLAN.md Phase 2 (productization layer).
