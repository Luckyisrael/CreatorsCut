# 0017 — Lab runs: the director actually directs (and what frames caught)

## What this round proved

1. **LLM planner is live again.** `.env` now selects Groq
   (`gpt-oss-120b`); the OpenRouter free slug 404s and the code default
   was updated to the paid-available slug. Smoke on Test.mp4: valid v2
   scenes plan with grade intent, where the dead profile silently fell
   back to baseline.
2. **Doctrine reaches the prompt.** `skills/ours/director/SKILL.md`
   distills the five vendor craft skills into planner-actionable rules
   (seam law translated to the transitions this renderer supports,
   performance routes, drop/rail/embed captions, anti-patterns). Default
   bundle = talking-head + director (8.6KB — fits Groq free tier with
   facts). `DoctrineFromEnv` resolves paths from the repo root, not cwd.
3. **Style packs are data.** `styles/brand-kits/*.json` selected by
   `plan.meta.brand_kit`, threaded into scene CSS and card templates.
   Same plan re-renders in a new look with zero re-planning. Unknown
   packs degrade to `default` with a log line.
4. **Three real lab rats directed end-to-end** (draft renders, QA green):
   - Test.mp4 (9.4s): single-scene plan renders full-bleed.
   - New.mp4 (94.7s): 9 scenes — quote_card, list_card "Steps to Joy",
     thesis text_card, end_card — rendered in the cream-gold pack.
   - FreshTest.mp4 (110.5s raw home footage): 14-scene plan with
     composites, pills, quote; re-planned to 10 scenes after the
     phrase-items rule (below).

## Defects only frame inspection found (all fixed + tested)

- **Pillarboxed footage.** Full-layout `<video>` lacked the `.footage`
  cover class — black bars, QA green. Same omission in composite scenes.
  Regression tests assert the class on both emitters.
- **Vanishing card type.** Headlines were ~5% of canvas width and
  sub/list text inherited the 16px browser default. `titleSize` is now
  ~10.5% of width (capped 200), scene root carries a scaled font-size,
  `.card-sub`/`.card-item` size off it, caption bands get explicit sizes.
- **Mid-phrase list wraps.** The shrink-to-fit flex column wrapped
  "Define / objective". `width:100%` + `white-space:nowrap` on items.
- **Missing-footage dangling symlink.** `BuildProject` now errors
  clearly when the source is absent, and skips the asset link entirely
  for card-only plans. (Surfaced by my own wrong `-in` path — the HF
  check gate correctly refused the render first.)
- **Fabricated promo content.** The planner invented a "12,000+
  creators" stat and mounted the social-proof registry component with
  no params, rendering its vendored HyperFrames demo content verbatim.
  Fixes: prompt anti-fabrication rules in both scene and promo prompts,
  and `pkg/ir` now rejects registry-component scenes without params —
  demo content can never render.

## Honest remainder

- List item text (~35px at 1080w) is readable but still small next to
  headlines; a future pack-level type scale (not per-template numbers)
  is the clean fix.
- Registry components still render their baked-in defaults for any
  param the planner omits — validation now guarantees *some* params,
  not *correct* params. Visual QA on registry scenes remains manual.
- HF CLI pin is 0.10.21 (deliberate, but two adoption rounds old);
  a bump + regression render is queued as its own change.
- Render cost: ~5–6× realtime at draft plus the check gate. Pricing and
  UX must assume minutes per video, not seconds.
