# 0021 — Performing components: cards that act, not just sit

## What changed

The card catalog grew from static text blocks into components that
perform, driven by the same `Scene` contract the planner already emits:

- **typed_card** — words now reveal at length-weighted times synced to
  narration pace (first ~62% of the scene), caret fades at the end of
  the typing span instead of binary on/off throughout.
- **kinetic_slam** — words slam in sequentially (scale 1.45 + blur →
  settle), for the one claim that should land like a title hit.
- **diagram_card** — inline SVG icon library (`icons.go`): lamp+person,
  scissors, waveform bars, hourglass, chart polyline, phone, check,
  person. Stroke elements carry `pathLength=100` and draw on via GSAP
  `strokeDashoffset`; waveform bars scale-stagger. Icon chosen by
  `params.icon`; title + labels ride the shared card system.
- **chat_card** — simulated conversation: items prefixed `u:`/`b:`
  become opposing bubbles that type in sequence. This is the component
  the reference video uses to show its own feedback loop.
- **compare_card** — two footage panels side by side (raw vs clean,
  plan vs result) from `params.a_in/b_in` ranges into the same source.
- **mockup_card** — phone-frame UI rows with a pink ring highlighting
  `params.highlight` — the redesigned-interface pattern from the
  reference (mockups, not captured screens).

All five register in `pkg/ir.SceneComponents` (planner prompt picks
them vocabulary-first) and in the template catalog; `catalog_test`
auto-verifies that every GSAP selector exists in the rendered HTML for
every registered component — the test that would have caught the
compare-card missing-id lint error before a render did.

## Gates caught real defects

A `hyperframes check` run over a fixture project exercising every new
component found: compare videos missing `id`s (hard lint error — the
renderer requires ids to discover media) and chat/compare layouts
spilling past 9:16 safe zones. Fixed (unique video ids, wider side
padding, vertically centered compare block); check now reports
`ok:true` with zero errors. Remaining warnings are fixture artifacts
(HEVC test clip, 20s slot vs 9.3s source, silent-by-design project).

## Verified

- `go build/vet/test ./...` green incl. new component render tests.
- `CC_SMOKE=1` catalog project + `hyperframes check --json`: ok:true.
- Live lab renders use the new catalog through the normal pipeline
  (see lab-run notes).
