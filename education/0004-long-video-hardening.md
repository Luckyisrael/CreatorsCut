# 0004 — Long-video hardening (the 8.6-minute test)

## What happened

We ran `Example.mp4` (515s, 1080p30, 124MB) through the full pipeline for the
first time. Three real failure modes surfaced that the 9-second fixture could
never reveal:

1. **LLM planner produced empty JSON** — `facts.json` was 428KB (2134 words,
   122 scenes, full audio envelope). That blob went verbatim into the prompt;
   the free-tier model either overflowed context or truncated its response,
   and `parse LLM JSON: unexpected end of JSON input` sent us to baseline.
2. **Baseline planner degenerated** — with no usable silence gaps on this
   footage, it emitted ONE segment covering all 515 seconds: "no edit".
3. **Render produced a corrupt MP4** — `moov atom not found`. The pipeline's
   hardcoded 30-minute context expired mid-render; ffmpeg was killed before
   it could write the moov atom (`+faststart` puts it at the end).

## Fixes

- `cmd/pipeline -timeout` flag, default 2h (was hardcoded 30m).
- `compactFacts()` in `workers/plan/llm.go` — the planner gets a trimmed
  view: transcript text + word count (not the word array — captions are timed
  at render from full facts.json anyway), voice/silences/takes/scenes, audio
  stats with the envelope downsampled to ~120 points. Face reduces to
  coverage fraction. This is the "planner sees a storyboard, renderer sees
  the rushes" split.
- `splitLong()` in `workers/plan/plan.go` — baseline pacing guard: no kept
  segment may exceed 10s; splits recursively at the deepest internal silence,
  midpoint as fallback. Deterministic, no LLM needed.

## Why these choices

- **Compact facts, not a bigger model.** The fix isn't "use a model with 1M
  context" — it's that the planner never needed word-level timestamps. Giving
  it less is cheaper, faster, and works on free tiers.
- **Pacing in the baseline, not just the LLM.** The baseline is the floor;
  if it emits degenerate plans on long input, every fallback path inherits
  the bug. A 10s cap with silence-aware splits is dumb but honest.
- **Timeout as a flag, not a constant.** Long videos are a first-class input;
  a magic 30m number was a dev convenience that became a production bug.

## Lesson

Fixture testing proves correctness on small inputs. Only a real 8.6-minute
recording proves the pipeline *scales*. Always keep one real-world fixture
run in the verification loop before calling a stage done.
