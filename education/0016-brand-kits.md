# 0016 — Brand kits: style packs as data

## What changed

The composition renderer's look stopped being three hardcoded hex
constants in `scene.go` and became a style pack:

- `styles/brand-kits/<id>.json` — `{id, ground, ink, accent}`. `default`
  preserves the historical look exactly (#101014/#f5f2ea/#e5487f);
  `cream-gold` (#f6f1e7/#171410/#d99100) is the second pack.
- `workers/composition/stylepack.go` — `LoadBrandKit(id, dir)` with
  `BRAND_KITS_DIR` override and repo-root resolution (same pattern as
  doctrine paths). Unknown/malformed packs degrade to default with a log
  line; empty fields inherit defaults. The id is basename-sanitized —
  it comes from planner JSON.
- Threading: `plan.meta.brand_kit` → `Render`/`Storyboard`/`CompareVariants`
  load the kit → `BuildProject(..., kit)` → scene CSS tokens
  (`__GROUND__/__INK__/__ACCENT__`) and `cardData.Accent` for templates.
  `RenderOpts.BrandKitsDir` plumbed through jobs and the pipeline CLI.
- Same plan, different pack = different look, zero re-planning (the IR
  promise from 0001, now true for composition renders too).

## Bug caught by looking at frames (not tests)

First full render of Test.mp4 through the composition path passed QA —
and was pillarboxed with black side bars. The footage `<video>` carried
`id="footage"` but the cover CSS targets a `.footage` class it never
had, so the browser defaulted to contain. Fixed by adding the class;
`TestFootageVideoCoversFrame` now asserts it. Lesson repeated from 0006:
render success ≠ correct output — inspect frames.

## Verified

- `go build/vet/test ./workers/composition/...` green, incl. new
  `stylepack_test.go` (default fallback, cream-gold load from repo root,
  kit colors present and default colors absent in generated HTML).
- Test.mp4 composition render (draft): QA duration/black/loudness pass;
  contact sheet confirms full-bleed footage after the fix.
