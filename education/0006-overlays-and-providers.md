# 0006 — Overlays that actually render, and a two-provider planner

## Overlays: declared ≠ rendered

The LLM had been writing overlays into plans since `0005` — and the renderer
was silently dropping almost all of them. Two bugs hid behind each other:

1. **Type coverage**: only `callout`/`hero_text` had an ASS path. Now all
   text-bearing types render — `lower_third`, `title_card`, `end_card` got
   dedicated ASS styles (positioning via ASS alignment: bottom-left,
   dead-center). `pip`/`broll`/`meme_insert` still need asset compositing —
   they stay valid in the IR but the renderer skips them honestly.
2. **Time semantics**: `Overlay.At` was being run through `segmentMap`
   (source→output), but the planner prompt — and the model — correctly
   treated it as *output-timeline* seconds. Every overlay landed at the
   wrong time or was dropped for falling in a cut gap. `At` is now defined
   as output-timeline in the schema comment, the renderer uses it directly,
   and the prompt only offers the five renderable types so plans stop
   requesting overlays we can't draw.

Verified: all 4 overlays from the Example.mp4 plan emit Dialogue events at
the correct output times; render passes QA.

## Provider reality check: Groq's free tier is tight

First Groq run failed with HTTP 413 — **8,000 tokens-per-minute limit**,
request was 11,293. Even compacted facts + prompt + doctrine were too big.
Second pass slimmed `compactFacts` further: scenes merged by type
(122→~40), takes stripped to `{start,end,score,reason}` capped at 40.
Groq then planned successfully (~1min).

**Same footage, two planners:**

| | OpenRouter `muse-ember-1.1:free` | Groq `gpt-oss-120b` |
|---|---|---|
| Segments | 16, ~64s | 11, ~77s |
| Coverage | 2s→513s, full arc | 0→514s, full span |
| Style | narrative-shaped (hook→lessons→close) | editorial (uses take scores, "first read" picks) |
| Overlays | 4 | 1 |

Both legitimately good — different taste. `LLM_PROFILE` switches with one
line; the env-driven design paid off exactly as intended.

## Lessons

- **Semantic bugs survive schema validation.** The overlay timing bug
  produced valid JSON, valid plans, successful renders — just misplaced
  text. Only reading the ASS output caught it.
- **Rate limits are a prompt-design constraint.** Groq's 8k TPM forced
  facts compaction that made *both* providers' prompts cheaper. Constraints
  beget better design.
- **Honest degradation beats silent dropping.** Asset-backed overlays are
  skipped explicitly, not faked — the plan/UI can later surface "3 overlays
  pending asset support."
