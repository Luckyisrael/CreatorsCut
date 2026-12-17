# 0025 — Footage life + audio finish (v2 Step 2)

## What changed

- **Composite components render over footage.** A composite scene whose
  component is a card (kinetic_slam, list_card, quote…) now renders the
  full card template as a designed layer over the playing footage
  instead of degrading to a caption band. Slam text justifies to the
  lower third under composites so it never covers the face (frame
  inspection on Test.mp4 caught the centered version over his mouth).
- **Typed cards sync to narration.** When the planner sets
  `params.src_in/src_out`, word reveals use the transcript words in
  that range at their real relative times; otherwise the
  length-weighted pace. Caret lifecycle follows the last word.
- **Face-aware rail captions.** Rail position is computed per scene
  from the measured face track: default bottom 38% (phone-safe),
  lifting when the face sits low. `PlanMetrics` collision counting
  uses the same assumed boxes.
- **Audio micro-fades.** Every concat segment on both render paths
  gets 15ms in/out fades (duration-preserving). Measured on lab
  renders: max sample jump at cuts dropped from ~3,500 to ~1,300–1,900
  (median-relative spike remains — speech transients near cuts still
  dominate; clicks are reduced, not eliminated).
- **Content-type thresholds.** Perceived-edit guardrails now weight by
  dominant facts scene type: screen recordings legitimately run
  faceless/static far longer than talking heads.
- **Music is a default finish.** `EnsureMusic` fills `audio.music`
  from the local library whenever a plan omits it (jobs, promo,
  pipeline). Verified live: planner picked the bed itself in one run,
  defaulting covered the other; loudnorm integrated to −16.0 LUFS.

## Verified

- `go build/vet/test ./...` green incl. new tests (composite slam
  justification, typed timing, micro-fade presence, threshold cases).
- Live renders: Test.mp4 through the HF check gate (contrast defect on
  composite slam text found by the gate itself — fixed with pill
  backings, gate now `ok:true`, all perceived checks PASS), FreshTest
  plan re-rendered with phrase list items and full-bleed composites.

## Honest remainder

- Planner still rarely chooses zoom/music on its own; mechanical
  defaulting covers music, zoom choice remains variance.
- Face-aware placement is approximate (assumed boxes, median sample),
  not per-frame face tracking into layout.
- Vision critique and render caching are v2 Step 4, next.
