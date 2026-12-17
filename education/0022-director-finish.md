# 0022 — Director finish: footage life, audio finish, perceived-edit QA

## What changed (Phases C–E of the director plan)

**Footage scenes perform now** (`workers/composition`):
- Punch-in zoom: `Scene.Zoom` + `Scene.Focus` scale a wrapper div
  around the timed `<video>` (never the clip itself), focal point from
  the planner or face-center default.
- Keyword overlays: `plan.Overlays` (lower_third / hero_text / callout)
  are mapped into scene-local spans and rendered as labels/slams over
  footage — previously the composition path ignored overlays entirely.
- Rail captions: transcript words become phrase cues inside
  footage/composite scenes, timed to the actual speech, pill-styled at
  a phone-safe position (bottom 34%). Drop/rail/embed model: ordinary
  speech rides the rail; peaks are scenes, not captions.

**Audio finish** (`workers/plan`, `internal/jobs`):
- Filler intervals are facts now; the baseline planner cuts segment
  ranges around them deterministically, the LLM prompt instructs the
  same. Fillers are speech-shaped holes, at word boundaries.
- Music is a default, not a garnish: planners must pick from the asset
  manifest, and `EnsureMusic` fills the local library's first bed when
  a plan omits it (jobs, promo, pipeline CLI all wired). Verified live:
  a generated test bed was picked and ducked under narration, loudnorm
  −16.1 LUFS integrated with music present.

**Perceived-edit QA** (`workers/render/qa.go`):
Plan-level checks computed from the plan itself — faceless share,
longest faceless stretch, longest static footage stretch, designed
share, music presence — printed by the pipeline and persisted as
`qa.json["_plan"]` in the API path. These are guardrails against the
two failure shapes viewers actually notice ("same as raw" and
"faceless slides"); taste inside the rails remains the director's free
choice, reviewed via storyboard frames.

## Verified

- `go build/vet/test ./...` green incl. new tests (zoom/caption/overlay
  emission, filler cutting, perceived-edit checks, prompt rules).
- Lab ladder re-rendered through the new path: Test (LLM plan, music
  bed picked, all perceived checks PASS), New (cream-gold pack,
  composites + cards), FreshTest (14→10-scene plans across iterations;
  composite cover-fit and list no-wrap defects found by frame
  inspection and fixed with regression tests), Promo (LLM-directed
  ad, no fabricated stats, no param-less registry scenes).

## Honest remainder

- The planner still under-uses zoom and sometimes omits music despite
  prompt rules; mechanical defaulting (music) covers audio, but device
  *choice* quality still varies run to run — the critique loop
  (storyboard review → revise) is the next lever, not more rules.
- Registry components warn when params are thin; schema now guarantees
  params exist, not that they're well filled.
- HF CLI pin remains 0.10.21 (deliberate bump still queued).
