# CreatorsCut — Agent Ground Rules

Read `PLAN.md` first — it is the product/architecture source of truth.

## Stack

- **Backend**: Go (control plane: `cmd/`, `internal/`, `pkg/`). Standard library
  first; add a dependency only when stdlib genuinely can't do the job.
- **Media plane**: workers orchestrate external tools (ffmpeg, whisper,
  ONNX sidecars, headless Chrome). Go spawns and babysits; it does not embed
  media DSP.
- **Contracts**: `pkg/ir` (Edit Plan) and `pkg/facts` (analysis output) are
  the shared schemas — versioned, JSON-Schema'd, never duplicated.
- **Data not code**: `skills/` and `styles/` are vendored, pinned artifacts.
  Extending looks/recipes must not require pipeline code changes.

## API contract (non-negotiable)

Every endpoint returns the same envelope:

```json
{ "success": true,  "data": <object|array>, "message": "optional info" }
{ "success": false, "data": null,            "message": "human-readable error" }
```

- `success` is always present and truthful; HTTP status still reflects the
  outcome (4xx/5xx on failure).
- `message` is for humans (shown in UI toasts); never put internals, stack
  traces, or SQL in it.
- List endpoints put pagination inside `data` (`{"items": [...], "next_cursor": "..."}`).
- Plan/facts payloads travel inside `data` unchanged — the IR schema is
  authoritative, the envelope is transport.

## Code style

Follow the installed Go skills — they are the detailed convention source and
win over this summary on any conflict:

- `golang-code-style` — line length, breaking, var declarations, control flow
- `golang-naming` — packages, constructors, structs, errors, booleans, receivers
- `golang-error-handling` — wrapping with `%w`, `errors.Is/As`, sentinel errors,
  no panic for expected failures
- `golang-design-patterns` — functional options, constructor APIs, resource
  cleanup, timeouts/retries
- `golang-project-layout` — cmd/internal/pkg discipline

Plus these project rules:

- **Simple over clever.** No over-engineering, no premature abstraction, no
  framework where stdlib suffices. If a junior dev can't follow it, simplify.
- **Files stay focused.** ~300 lines is the soft cap — split by responsibility
  before a file gets long. One file, one reason to change.
- **Separation of concerns.** Handlers parse/validate/respond only. Services
  hold business logic. Repos/storage own persistence. Workers own stage
  execution. No layer reaching through another.
- **Comments**: none unless the *why* is non-obvious (a constraint, a workaround,
  a spec reference). Never narrate what code does. If it needs a comment to be
  understood, rename or restructure first.
- **Errors**: handled at boundaries, wrapped with context as they propagate.
  No swallowed errors, no `panic` outside `main`/init for programmer bugs.
- **No dead code, no TODO-as-feature.** Unused helpers get deleted, not parked.

## Workers / media plane

- Each stage (`workers/{ingest,analyze,plan,render}`) is independently testable:
  artifacts in → artifacts out, via S3 paths in job payload.
- ffmpeg/whisper/ONNX calls go through thin wrappers in `pkg/media` or the
  worker package — no raw exec strings scattered around.
- Stage jobs are idempotent: re-running a stage on the same input produces the
  same artifacts.

## Before writing code

1. Check `PLAN.md` for the decision/context.
2. Check `pkg/ir` + `pkg/facts` schemas before inventing shapes.
3. Prefer extending an existing worker/skill/style over adding a parallel one.

## Verification (non-negotiable)

- **Never assume something works.** Every change is verified before moving on:
  `go build ./...`, `go vet ./...`, and `go test ./...` for the packages touched.
  For pipeline stages, verify on real fixtures (`testdata/`) — a stage that
  "should work" is not done.
- A phase/item is only complete when its verification evidence exists
  (tests pass, fixture run produces expected artifacts, schema validates).

## Education log

- `education/` holds plain-language write-ups after each phase/chunk: what was
  built, why decisions were made, how the code works, alternatives rejected.
  Written for the product owner to learn the codebase — update it as we go.

## Git

- Commit messages: concise, why-focused. Never add tool/agent attribution
  or co-author trailers — commits must not identify the assistant.
