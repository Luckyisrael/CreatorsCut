# 0013 — HF adoption round 2: check gate, grading, registry comps, measure facts

Second audit of "what does HyperFrames already do" (~452 registry items,
full CLI surface). Everything HF has that we lacked was adopted; contested
capabilities were A/B'd on real footage.

## 1. `hyperframes check` as the render gate

`workers/composition/check.go` runs `check --json` on the generated
project before render. It's lint + runtime + layout + contrast in one
pass — catches things `lint` alone misses (WCAG contrast, real layout).
First run on our generated project found real issues: text outside
TikTok/IG safe zones, sub-28px type floor violations. Expected
`audio_none`/`film_silent` info findings are filtered — our audio is
conformed post-render by design. Costs ~1-2min per render (media proxies
cached after first).

## 2. Color grading — `media-use resolve --type grade`

`pkg/media/grade.go` `GradeResolve` returns either a preset JSON or a
`.cube` LUT path under `.media/luts/`. The plan gains `meta.grade` (an
intent string, planner-set). `BuildProject` resolves it once and stamps
`data-color-grading` on every footage `<video>` tag — deterministic,
seek-safe, exactly how the media-treatment doctrine wants it. This is
the "warm grade" capability Example.mp4 has that we couldn't produce.

## 3. Registry components — vendored, mounted, cataloged

10 curated HF registry components vendored into
`workers/composition/registry/` (marker-checklist-card, stat card,
chart story, title/end cards, caption treatments, etc.). They mount via
`data-composition-src` + `data-composition-variables` /
`data-variable-values` — the registry's parameterization contract.
`registry.go` normalizes `s.Dur` to each component's natural duration
inside `BuildProject` (QA uses `p.Duration()`, so mutating the plan
keeps review and QA consistent). `pkg/ir`'s component catalog now lists
them so the planner can pick them deliberately.

## 4. measure/audio → facts

`pkg/media/measure.go` wraps `hyperframes measure cuts|look` and
`hyperframes audio`. `workers/analyze/hfmeasure.go` runs them after
probe: shot boundaries (with `continues` jump-cut detection — ~100 real
cuts found on Example.mp4), luma/contrast/warmth stats, onset times.
New facts fields: `ShotSeg`, `CutPoint`, `LookStats`, `Onset`. Tolerant
by design — falls back to ffmpeg scene-detect if HF fails. Planner
prompt updated with the new fields. Gotcha: HF wants absolute video
paths.

## 5. benchmark → tuned defaults

`hyperframes benchmark` on a real project (i5-8350U, 8s comp):
draft ≈ 2× faster than standard; **4 workers ~15% faster than 2** —
now the default in `hf.go` (env `HYPERFRAMES_WORKERS` still overrides).
60fps wasn't slower. File sizes tiny (screen comps compress well).

## 6. compare → `CompareVariants`

`workers/composition/compare.go` wraps `hyperframes compare`; pipeline
`-compareout` writes `compare-<aspect>.png` contact sheets after render
for style-variant approval. Smoke-tested (66s, 1212×1101 sheet).

## The gate already paid for itself

First `check`-gated E2E render (33.3s, real plan, real footage):
check passed `ok:true` but reported 36 runtime warnings — every card's
GSAP entrance targeted `#lc-title`/`#qc-quote`/etc. and found nothing.
Root cause was a Go template gotcha: `template.New("list_card").ParseFS`
registers the parsed content under the *file's* base name
(`list_card.html`), leaving `list_card` an empty template — so every
card silently rendered the fallback literal (title only, no items, no
ids). Fixed by reading the embedded file and calling `Parse` directly,
plus an `end_card`→`title_card` alias (no `end_card.html` existed, so
end cards fell back to `text_card` with mismatched `cb-*` ids). Added
`catalog_test.go` asserting every component emits its selector ids —
the smoke test built projects but never asserted on the HTML, which is
how this shipped. Render completed: 33.3s h264+aac, 4.5MB, ~3.5min
including the check gate.

## Hardening: making silent fallbacks loud

The template bug survived because fallbacks were silent *and* untested.
Follow-up pass:

- `cardTemplateName()` is now the single resolution point — `cardBody`
  and `entranceSelectors` both key on it, so aliases/fallbacks can't
  diverge again.
- `catalog_test.go` iterates `ir.SceneComponents` automatically (new
  components are covered the day they're added) and asserts the real
  contract: **every GSAP selector must exist as an id in the rendered
  HTML**. Verified live: fresh card project through `hyperframes check`
  now reports **zero runtime warnings** (was 36).
- Degradations now log instead of vanishing: unresolved music/SFX
  (both render paths), registry load failure, HF measure/transcribe
  fallbacks, check-gate findings (top 10 with code+message+timestamp,
  not just counts), job store/artifact write failures.
- `check_test.go` covers the mixed log+JSON output parsing.

## Still parked (deliberately)

- **TTS/voice/avatar/lipsync/clones** — users record their own footage;
  no audio generation. Parked, not deleted.
- **`hyperframes auto`** — HF's own talking-head pipeline overlaps our
  direction stage but bills HeyGen for transcription and is a CLI
  workflow, not our product planner. Ours stays the differentiator.
- **reverse-any-video, templates, share** — Pro-gated.

## Verification

- `go build`/`vet`/`test` green across touched packages.
- Grade resolve→LUT→attribute verified (`grade_verify_test`).
- Registry mount verified (`regbuild_test`).
- measure facts verified on real Example.mp4 (`measure_check_test`).
- compare smoke test passed.
- E2E render test (`TestRenderE2E`, `CC_E2E=1` + `CC_PLAN`/`CC_SRC`)
  exercises the full check-gated path — kept as a manual gate since it
  takes minutes.
