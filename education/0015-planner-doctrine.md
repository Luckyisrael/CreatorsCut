# 0015 — The planner wakes up: working LLM profile + director doctrine

## The problem (honest)

The engine was complete but the director was not running. Two reasons:

1. **The configured LLM model was dead.** `.env` selected OpenRouter whose
   default free slug (`meta/muse-ember-1.1:free`) now 404s ("unavailable
   for free"). Every plan silently fell back to the deterministic baseline
   — plumbing proven, taste absent. Baseline plans are a floor, not a
   director: they cannot choose cards, layouts, or transitions.
2. **The craft doctrine never reached the prompt.** Five vendor skills
   (motion-doctrine, cut-the-curve, seam-craft, oversized-cursor,
   captions-overlay) were pinned in `skills/vendor/` but the injected
   bundle was only the talking-head skill + captions-overlay, and the API
   path initially passed no doctrine at all.

## What changed

- `.env`: `LLM_PROFILE=groq` (gpt-oss-120b; key already present).
  Code: OpenRouter profile default updated to the paid-available slug
  `meta/muse-ember-1.1` per the provider's own 404 guidance.
- `skills/ours/director/SKILL.md` (new): the vendor craft distilled into
  planner-actionable rules that fit a free-tier token budget — structure
  and card selection, the seam law translated to what this renderer can
  actually do (`cut`/`fade` transitions, layout carriers), performance
  routes (staged reveals, camera intent, sequenced UI life, cursor-led
  only for screen content), stillness-before-climax, the drop/rail/embed
  caption model, and anti-patterns. Vendor originals stay pinned and
  untouched as reference.
- `DoctrineFromEnv` now bundles talking-head + director by default and
  resolves relative skill paths from the repo root, not the process cwd
  (go test runs in the package dir — relative paths silently found
  nothing there).

## Verified

- `go build/vet/test ./workers/plan/...` green, incl. new doctrine tests
  (default bundle contents; relative-path resolution from package dir).
- Live on Test.mp4 (9.4s): `planner: llm` — Groq returns a valid v2 scenes
  plan (single footage scene is the right call for one sentence) with a
  grade intent.
- Live on New.mp4 (94.7s, 262 words): 9-scene directed plan — footage
  hook → quote_card (scriptural line lifted from transcript) → list_card
  ("Steps to Joy") → text_card thesis → end_card; 4/9 designed scenes,
  never more than 2 footage in a row, cards carry information instead of
  repeating speech. Prompt (doctrine 8.6KB + facts) fits Groq's free tier
  in one call.

## Still honest gaps

- No per-video-type skill selector yet: one shared bundle for scene and
  promo prompts. The vendor skills remain available via `SKILL_DOCTRINE`.
- LLM quality varies by provider/model; baseline fallback stays the floor
  and every fallback is logged.
