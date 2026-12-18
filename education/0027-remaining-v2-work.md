# 0027 — Remaining v2 work: fixes, evidence, per-scene cache

Tracker: `NEXT-STEPS.md` (items executed in order: fixes → evidence →
diversity gate → render performance). Outcome per item:

## MUSIC_DIR default (live defect, fixed)

Fresh deploys shipped silent beds: `.env` had no `MUSIC_DIR`, so the
manifest was empty and `EnsureMusic` no-oped. Now a bed is vendored
in-repo (`assets/music/default-bed.wav`) and `plan.MusicDir()`
resolves env → vendored dir → "" at all 15 call sites. Verified live
with the env unset: plan picks `default-bed`, render QA
`music_present` PASS.

## Planner robustness (three live failures, fixed)

Evidence runs on real footage broke the two-pass planner three ways,
each silently falling back to the deterministic baseline:

1. Brief beats overlapped → sanitized (sort, clamp, drop inverted)
   instead of discarding the plan.
2. Groq rolling OTPM cap (1000/min) mid-chapters → `doChat` now
   backs off twice (65s) inside the call timeout.
3. Assembly guardrail breach (faceless 8.1s > 8s on FreshTest) →
   two-pass falls back to single-pass LLM, not baseline.

Plus a render-side find: planner overlays/captions colliding with
composite card text and hero overlays failed the HF layout gate —
suppressed at `sceneFile` (`sceneCaptions`, overlays dropped on
composite card scenes).

## B1 checkpoint: PASS

Fresh plans + preview renders for Test/New/FreshTest. Device
grammars differ materially (diagram composite / typed scripture +
cream-gold / kinetic claims + mockup+chat); pairwise
`DeviceSimilarity` 0.07 / 0.07 / 0.21. Numbers in NEXT-STEPS.

## B2 critic gate: NOT PROVEN (measured, then fixed)

Test: critic found 3 real issues; full-regeneration revision improved
faceless/caption metrics but worsened designed_share (0.58→0.35) and
longest_static (0→2.9s) — regeneration reshuffles everything.
Replace-only-flagged-scenes surgical revision (`plan.ReviseScenes`,
jobs wiring, mock tests) is the fix; its live measurement plus
New/FreshTest rows are pending Groq daily quota (TPD 200k/org/day —
this round's evidence runs exhausted it; New's critic found 3 real
issues before the revision call was denied). Strict gate verdict and
rerun path are recorded in NEXT-STEPS.

## Diversity gate: warning live

Threshold 0.60 from B1 evidence (cross-video ≤0.21, same-source
replan 0.33). `device_diversity` appended to jobs `qa.json` when a
previous plan exists. Live proof is an env-gated integration test
(`TestLiveDiversityCheckInQA`, baseline planner so no quota needed)
that also exposed a latent bug: already-conforming sources got no
workdir mezzanine and renders failed in `findMezzanine` — ingest now
links the mezzanine into the workdir and lookup falls back to the
job source.

## Per-scene render cache

Each scene renders as its own HF project, cached by hash of scene IR
+ grade + kit + output + footage identity + words/faces + HF version;
2 parallel workers (`HYPERFRAMES_RENDER_LOCK=off` for scene renders),
concat-copy, existing `muxAudio` unchanged, whole-render fallback,
jobs share `<root>/cache/scenes`. Live: Test second run 0 rendered /
2 hits with pixel-identical frame (223s→116s); New 19 scenes
QA-equivalent to whole-render. Honest cost: cold many-scene renders
pay ~30–45s startup per scene — the cache wins on revision/re-render,
loses on first render. Alpha spike: MOV ProRes 4444 carries alpha
(`yuva444p12le`, corners α=0), WebM rendered opaque — overlay-only
rendering is proven-feasible via MOV and deferred as a sequenced
second refactor (design in NEXT-STEPS).

## Lesson

Every "should work" assumption in this round broke on real footage
first: quota caps, beat overlaps, guardrail breaches, layout-gate
collisions, mezzanine contract. The evidence-first order (fix →
measure → gate → optimize) is what surfaced them; keep it.
