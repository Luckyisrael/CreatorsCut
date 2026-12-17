# 0024 — Two-pass director planner (v2 Step 1)

## Why

Single-pass planning forces one prompt to carry doctrine + whole-video
facts + manifests, which is exactly what free-tier TPM limits punish
(and why the prompt kept shrinking). It also lets structure emerge
accidentally per chunk. Two passes split the jobs: pass 1 decides
*what kind of video this is*; pass 2 directs beats into shots with
only local facts in context.

## What changed

- `workers/plan/twopass.go` — `GenerateTwoPass`:
  - Pass 1 (`buildBriefPrompt` over lite facts: chunks + face center +
    loudness only) returns brief, signature device, grade, brand kit,
    music pick, and a beat outline (2–8s beats, `intent` + `device`).
  - Beats group into ≤30s chapters (gap >2.5s also splits).
  - Pass 2 per chapter: local facts slice (absolute source times kept),
    chapter header with brief + its beats, standard scene prompt.
    Output is a fragment `{scenes, overlays, sfx}`; overlays/SFX get
    output-timeline offsets during assembly. Range violations or parse
    failures retry once per chapter, then the whole plan falls back.
  - Assembly validates the full plan (guardrails included) before
    returning. Single-pass `Generate` remains for promo and
    `TwoPass=false`.
- Runtime skills split: `director-brief` (intent/outline) and
  `director-scenes` (seam law, performance routes, captions, audio) in
  `skills/ours/`; `DoctrineForPass` loads per-pass bundles with the
  repo-root path resolution from 0020. The combined `director` skill
  remains the single-pass bundle.
- Jobs and pipeline default to two-pass for scene mode; provenance for
  two-pass plans hashes both pass prompts.

## Verified

- Mock-server test: outline → 2 chapters → assembled plan with brief,
  music carried from pass 1, overlay offsets applied per chapter.
- Live on New.mp4 facts (Groq/Qwen): brief "intimate spiritual
  revelation; open on the 'joy will be complete' promise; signature
  device: kinetic scripture slams", brand cream-gold self-selected,
  music picked, 15 scenes using kinetic_slam cards *and* a composite
  kinetic slam, 3 full cards (within cap), validator green. The
  signature device named in pass 1 is the one pass 2 actually used —
  the anti-uniformity mechanism working as intended.

## Honest remainder

- Device choice still varies run to run (zoom rarely chosen, music
  sometimes omitted — jobs defaulting covers the latter mechanically).
- Composite components other than caption_band currently render as a
  text band; rendering full card templates over footage is next.
