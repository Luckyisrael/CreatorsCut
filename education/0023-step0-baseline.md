# 0023 — Step 0 foundations: baselines before building (v2 Step 0)

Adopting DIRECTOR-PLAN-v2 before further component work. This note
records the baseline table its Step 0.5 requires, plus what 0.1–0.4
landed:

- **0.1 Migration**: `ir.Plan.Migrate()` upgrades v1 (segments-only)
  stored plans to the scenes spine on every load path (jobs, review,
  pipeline `-plan`); future versions are rejected, never guessed.
- **0.2 Provenance**: every generated plan ships `plan-meta.json`
  (planner, model, temperature, SHA-256 of the exact prompt and of the
  full facts). Temperature is now explicit in the LLM config
  (default 0.6, `LLM_TEMPERATURE` override).
- **0.3 Hardening**: GSAP vendored locally (generated projects no
  longer load the jsdelivr CDN; renders verified with a broken proxy),
  registry-comp params escaped for their single-quoted attribute,
  `BuildProject` errors clearly on missing footage and skips the asset
  link for card-only plans, API source paths confined to the data dir
  (`CREATORSCUT_ALLOW_ANY_SOURCE=1` for dev fixtures).
- **0.4 Determinism**: generated HTML is byte-identical across builds
  (always-on test); a gated smoke test renders the same project twice
  and compares frames pixel-wise (mean abs diff ≤ 2.0) — passed.
- **0.5 E-lite metrics**: `PlanMetrics` + extended perceived-edit
  checks (cuts/min, device-repetition runs, overlay-vs-face geometry
  collisions, caption coverage, true integrated loudness in QA).
  Persisted as `plan-metrics.json` by jobs; printed by the pipeline.

## Baseline table (plans as currently generated, Groq/Qwen planner)

Computed from each video's `plan.json` + `facts.json` with the same
definitions as `computePlanStats`. Example.mp4 row is from the 0019
teardown measurements (its cards carry PiP insets, so by our
scene-kind definition its "faceless" share reads ~38% while the
speaker is effectively always visible — definition mismatch noted).

| Video | Dur (plan) | Faceless % | Longest faceless | Longest static | Designed % | Cuts/min | Device run | Collisions | Music | Loudness |
|---|---|---|---|---|---|---|---|---|---|---|
| Example.mp4 (reference) | 515s | ~38%* | ~4s* | ~10s* | ~76% | 14.6 | — | 0 by construction | yes | −9.95 LUFS |
| Test.mp4 | 10.4s | 19% | 2.0s | 4.6s | 19% | 11.5 | 1 | 0 | bed-test | −18.8 |
| New.mp4 | 41.8s | 20% | 3.0s | 11.7s | 25% | 17.2 | 3 | 0 | no | −19.0 |
| FreshTest.mp4 | 53.9s | 22% | 3.0s | 8.2s | 28% | 10.0 | 1 | 2 | no | −32.1 |
| vertical_short | 18.8s | 35% | 2.5s | 4.2s | 35% | 15.9 | 1 | 2 | no | −32.8 |
| vlog_broll | 17.7s | 28% | 2.5s | 4.1s | 53% | 17.0 | 1 | 1 | no | −19.1 |
| screen_tutorial | 29.2s | 26% | 3.0s | 9.6s | 26% | 10.0 | 1 | 0 | no | −22.6 |

*Example rows estimated from teardown scene percentages; its cards
carry PiP insets so effective faceless time is near zero.

Readings: cadence and faceless discipline are already in reference
range on the lab ladder. The gaps the numbers expose are (1) music
absent from most LLM plans (defaulting exists, planner must choose),
(2) overlay/face collisions on raw-footage plans (rail captions are
fixed-position today; face-aware placement is Step 2 work), and
(3) quiet sources (FreshTest −32 LUFS, vertical_short −32.8) where
loudnorm −16 output still measures −17-ish integrated after ducking —
mix gain staging is a Step 2 concern, not a QA threshold change.

## New fixtures (testdata/)

- `vertical_short.mp4` — first 30s of FreshTest, re-encoded.
- `vlog_broll.mp4` — New.mp4 with a 5s testsrc2 segment spliced in
  (static ffmpeg has no drawtext; pattern segment stands in for b-roll).
- `screen_tutorial.mp4` — testsrc2 screen with Kokoro TTS narration
  ("Step one… Step two… Step three…"), the screen-recording shape the
  planner/renderer must learn to stage.

## Bug the fixtures caught

Silent segments (b-roll gap, screen tail) made the RMS envelope
contain `-inf`, which encoding/json refuses — `facts.json` failed to
marshal and the pipeline died after analysis. `parseRMSLog` now
floors non-finite values to −120dB, with a regression test.
