# 0026 — Vision critique loop, render cache, diversity metric (v2 Step 4)

## What changed

- **Vision critic** (`workers/plan/critique.go`): storyboard frames +
  the plan brief go to the same Groq/Qwen profile as the planner; the
  model returns structured scene-keyed issues
  (`face_covered`, `text_overflow`, `dead_frame`, …). When
  `CREATORSCUT_CRITIC=1`, jobs run exactly one revision generation with
  the issues appended (`critiqueRevision`); any failure keeps the
  original plan — the critic is a taste pass, never a gate. Geometry
  validators stay primary.
- **Render cache** (jobs composition path): outputs are keyed by
  sha256(plan bytes + source path/size/mtime + quality + brand-kit
  dir) under `<root>/cache/`. Identical re-renders copy from cache.
  Key-stability is unit-tested (stable for identical inputs, changes
  when plan or quality changes).
- **Diversity metric**: `DeviceSimilarity` (Jaccard over consecutive
  device bigrams) is written to `plan-metrics.json` as
  `diversity_similarity_prev` against the previous job's plan. ~1.0
  across very different content would mean one house template; the
  metric is diagnostic, not a gate.

## Live verification (all on Test.mp4 through the jobs manager)

- First live critic call failed: Qwen rejects >3 images/request
  (HTTP 400 "Too many images"). Sampling capped to 3 in both
  `Critique` (defensive, even sampling) and jobs.
- Critic then returned real issues (kinetic text over eyes, dead
  black frame); job log: `critic found 2 issue(s), revising once`,
  revised plan rendered, all QA checks PASS, music bed applied.
- Cache: re-approving the identical job hit the cache
  (`render cache hit`, ~10s vs a multi-minute render).
- Diversity: second job (different brief/device grammar) recorded
  `diversity_similarity_prev: 0.333`.
- Two render defects found by frame inspection during this pass and
  fixed: composite `stat_card` text over bright footage failed the
  HF contrast gate (1.26:1) — dark scrim on `.composite-overlay` plus
  near-black pills behind stat text; rail captions colliding with
  composite card text — suppressed on composite card scenes; caption
  band text was dark-on-dark — forced white. Each fix re-rendered
  through the pipeline gate and frame-checked.

## Honest remainder

- The critic's scene ids map to sampled frames, so ids are
  approximate when sampling down (≤3 frames for long videos).
- Cache key covers plan/source/quality/brand dir, not binary/tool
  versions — bump the key inputs when HF or templates change
  materially (the HF pin bump commit is a good reminder).
- MUSIC_DIR must be set in the environment for the music default to
  find a bed; `.env` currently doesn't define it, so API deployments
  without it ship silent beds unless the planner names a track.
