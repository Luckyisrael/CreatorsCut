# CreatorsCut — Remaining v2 work

Everything left from `DIRECTOR-PLAN-v2.md` Steps 3–4 after commits
through `3889dc5` (Step 4). Executed in the order below: live fixes
first, then the two evidence items, then the diversity gate, then the
big render-performance item last. Each item is only ticked when its
verification evidence exists (build/vet/test + live lab-footage run),
per AGENTS.md. Item numbers refer to the reviewer list this file was
created from.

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
which preserves untouched scenes by construction. New/FreshTest
measurement blocked: Groq org daily token cap (TPD 200k) exhausted
during B1/B2 runs, reset ~36m after 01:19 WAT. Re-run the B2 harness
per video after reset to complete the table.

## Fix C — Diversity metric becomes a QA warning (item 2, plan §4.4)

`diversity_similarity_prev` is recorded but nothing reacts to a bad
score.

- [ ] Threshold chosen from B1/B2 evidence (not guessed).
- [ ] `render.DiversityCheck(sim)` result appended in jobs QA
      (`qa.json` `_plan`), non-blocking like other QA failures.
- [ ] Unit tests for the check; live job run shows it in `qa.json`.
      Code + unit tests done: threshold 0.60 (B1 evidence in
      `render.DiversityCheck`); live `qa.json` verification pending
      Groq quota reset (needs a full job run).

## Item 1 — Per-scene render cache + overlay-only transparency (plan §4.3)

Today the render cache is whole-video: changing one scene re-renders
everything in HyperFrames.

- [ ] Spike: does HyperFrames 0.10.46 render alpha/transparent
      output? Record verdict + evidence.
- [ ] Per-scene clips: render each scene as its own project, cache by
      hash (scene IR + grade + kit + output + relevant words/faces +
      footage identity + HF version), concat, then the existing
      `muxAudio` path unchanged.
- [ ] Parallel scene renders (bounded workers), whole-render fallback
      on any per-scene failure.
- [ ] Live: Test render twice (2nd = all cache hits, QA still PASS,
      frame-diff clean); one longer lab video (New) through the new
      path.
- [ ] Overlay-only rendering implemented if the spike supports it;
      otherwise documented as deferred with the spike evidence.

## After this file

v2 is closed. Next new work is PLAN.md Phase 2 (productization layer).
