# 0005 — Teaching the planner to see the whole video

## The bug that looked like success

After the long-video hardening (`0004`), the LLM planner finally returned
valid JSON on `Example.mp4` — and produced a plan covering only **seconds
0.9–51.5 of a 515-second video**. Mechanically perfect, creatively wrong:
a 49-second reel built entirely from the opening minute while 2134 words of
speech went unused.

## Root cause: the planner was blind to time

`compactFacts` (added in `0004`) stripped the word-level transcript to fix a
context overflow — but it left `transcript.text` as one untimecoded wall of
11k characters. The model could read *what* was said but had no way to know
*when*. Faced with 122 scenes and no content timestamps, it did the lazy
thing: picked early scenes and stopped. The prompt said "cover kept speech"
but never said "sample the whole timeline."

Two separate bugs, actually:

1. **No time anchors** — fixed by `transcriptChunks()`: words grouped into
   ~8-second windows as `{start, end, text}` (~65 chunks for 8.6min — tiny,
   but every chunk is locatable on the source timeline).
2. **No coverage instruction** — fixed in the prompt: "segments must sample
   the ENTIRE timeline, never just the opening."

A third latent bug surfaced at the same time: `max_tokens=8192` truncated the
longer plan output ("unexpected end of JSON input"). Reasoning models burn
completion budget on thinking; bumped to 32768.

## The fix that made iteration possible

Re-running the full pipeline costs ~25 minutes (whisper dominates). So
`cmd/pipeline` gained stage-skip flags:

```
-facts facts.json   # skip ingest+analyze
-plan  plan.json    # skip planning
-planonly           # stop before render
```

Planner experiments now cost ~1 minute instead of ~25. This mirrors how the
real workers will behave — stages are artifacts-in/artifacts-out, so any
stage can be re-run against stored artifacts.

## Result

Same footage, same model, same facts — new prompt:

- **16 segments spanning 2s → 513s** of source, ~64s output
- Narrative arc intact: hook → promise → lessons → tutorial steps → close
- Each segment's `reason` cites actual content ("Bad audio cannot be
  forgiven, viewers click away instantly")
- Rendered: valid 63.9s MP4, captions burned, all QA checks pass

## Lessons

- **Compression must preserve the decision-relevant dimension.** We removed
  word timestamps to save tokens — but time was exactly what the planner
  needed. The right compression keeps structure (chunks with ranges), not
  just less text.
- **"Valid output" ≠ "correct output".** The first LLM plan passed schema
  validation and rendered fine. Only inspecting *coverage* caught the bug.
  Validators check shape; judgment checks meaning.
- **Iteration speed is a feature.** Stage-skip flags turned a 25-minute
  debug loop into a 1-minute one. Build the harness for the failure mode
  you expect, not just the happy path.
