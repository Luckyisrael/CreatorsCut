# 0001 — The two contracts: `pkg/ir` and `pkg/facts`

## What we built

Two Go packages that are the **only** shapes data is allowed to take as it
flows through the pipeline:

- `pkg/ir` — the **Edit Plan** (what the LLM produces, what the renderer
  consumes): meta, timeline segments, captions, overlays, audio, QA checks.
- `pkg/facts` — the **analysis output** (what the workers produce, what the
  LLM consumes): transcript words, voice/silence intervals, takes, face
  track, scene segments, audio stats, safe zones.

Each package has `types.go` (the shape), `validate.go` (the rules), and a
`*_test.go` proving valid docs pass and broken docs fail.

## Why these two and not something else first

Everything else in the engine — workers, LLM prompts, renderers, the future
app — either **produces** facts, **consumes** facts to produce a plan, or
**consumes** a plan to produce pixels. If these two schemas are wrong or
fuzzy, every downstream component inherits the ambiguity. We locked them
first so all later code has a fixed target to aim at. This is the "define the
API before the services" rule applied to data.

## Design decisions worth understanding

**1. Semantic, not presentational.**
The plan says *what* happens (`hero_text "PRICE MATTERS" at 6.78s`) but never
*how* it looks (font, pixels, easing). Look-and-feel lives in `styles/` packs
and the style compiler. If the LLM wrote pixel coordinates, every style
change would require regenerating plans — and the plan would be wrong the
moment a style updates. Keeping the IR semantic means one plan renders in 35
caption identities.

**2. The LLM never sees pixels — it sees `facts`.**
`pkg/facts` is deliberately rich enough that a planner can make every edit
decision from JSON alone: word timings for captions, face boxes for safe
placement, scene types for pacing, takes for retake removal. If the planner
needed an image, we'd need a vision model in the loop — slower, costlier,
less reliable. Facts are also **human-inspectable**: you can open `facts.json`
and see exactly what the machine believed about your video.

**3. Validation lives in Go, next to the types.**
`Validate()` methods reject malformed documents before they move to the next
stage. Two layers of defense: the LLM is *instructed* (via skill doctrine) to
produce good plans, and validators *guarantee* it mechanically. Prompting
reduces failures; validation makes them impossible to ship.

**4. Overlay types are a closed registry.**
`hero_text`, `lower_third`, `callout`, etc. are constants in `overlay.go`.
Adding a new overlay means adding a constant **and** teaching the renderer —
unknown types fail validation immediately. This is how we keep the LLM's
output space finite and testable.

**5. Stdlib only.**
No JSON-schema library, no ORM, no framework. `encoding/json` + plain
structs + hand-rolled validators. For two schemas this size, a dependency
would cost more than it saves — and every dependency is a supply-chain and
upgrade surface. We can adopt a schema lib later if contracts get complex.

## What this enables next

- `workers/analyze/*` will each emit a *partial* facts doc; a consolidator
  merges them into a full `facts.Facts` that must pass `Validate()`.
- `workers/plan` will prompt the LLM with facts + skill doctrine and require
  output that unmarshals into `ir.Plan` and passes `Validate()`.
- `workers/render` will switch on `ir.Overlay.Type` and `plan.Captions.Style`
  — the renderer registry grows as styles land.

## Verification evidence

`go build ./...`, `go vet ./...`, `go test ./...` — all pass.
`pkg/ir`: valid plan passes, JSON round-trips, 12 rejection cases.
`pkg/facts`: valid facts pass, JSON round-trips, 7 rejection cases.
