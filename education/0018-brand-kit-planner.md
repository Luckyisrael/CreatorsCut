# 0018 — Brand kits become reachable: planner selects the pack

## The gap

0016 shipped style packs end-to-end on the renderer side — but nothing
could ever *choose* one. `meta.brand_kit` was absent from both planner
prompt schemas, the pack list was never injected, and neither baseline
set it. Packs only applied to hand-edited plan.json files.

## What changed

- `composition.BrandKitCatalogText()` scans `styles/brand-kits/*.json`
  and renders `id (ground, ink, accent)` lines — same injection pattern
  as `RegistryCatalogText()`.
- `plan.Params.BrandKitManifest` carries it into `buildScenePrompt` and
  `buildPromoPrompt`; both schemas now show `"brand_kit":"KIT_ID"` with a
  pick-by-mood rule (dark+moody for serious, light+warm for friendly).
- Wired through all three plan call sites: jobs footage, jobs promo,
  pipeline CLI.
- `pipeline -brandkit <id>` overrides `meta.brand_kit` after planning —
  the iterate loop the packs were built for: same plan, new look, zero
  re-planning.

## Verified

Live on Test.mp4 through Groq: the plan now emits
`meta.brand_kit: "default"` and `meta.grade: "bright natural"` — the
field is reachable and the model uses it deliberately rather than
omitting.

## Review of the lab-round commits (a8d6408 and friends)

Verified correct: build/vet/test green; registry params marshal into
`data-variable-values`; `.footage` cover class present on both video
emitters; card type scales off canvas width; brand kit CSS tokens
substitute cleanly; missing-footage now errors instead of dangling.
