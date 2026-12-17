# 0020 — Director planner: brief-first plans with guardrails

## Why

Lab renders were valid but inert: untouched footage alternating with
faceless text cards. The planner needed to *direct* — state an intent,
choose devices per beat, and be mechanically prevented from shipping
the two failure shapes (speaker gone too long; footage left static
too long). Guardrails, not quotas: inside them the director is free.

## What changed

- **Schema** (`pkg/ir`): `Meta.Brief` (one-line mood/opening/signature
  device), `Scene.Zoom` + `Scene.Focus` for punch-ins, and
  `perceivedEditGuardrails()` in validation — faceless share >40%,
  faceless stretch >8s, static full-footage stretch >24s, or >5
  full-screen cards now fail validation (so the LLM retry loop gets the
  reason and converts beats to composite/pip instead of re-emitting).
  `FootageSegments()` now includes composite ranges so the ffmpeg
  fallback preserves timing.
- **Facts**: filler-word intervals (`um/uh/…`) detected in analyze;
  compact facts carry fillers (capped), face center (zoom focus), and
  interval caps so long-video prompts fit free-tier TPM.
- **Prompt**: brief-first directing, zoom/focus guidance, filler
  cutting, mandatory music pick, face-presence rule, hard card cap.
  Groq TPM needs care: prompt + facts for 95s footage measured ~6.5k
  tokens; `complete()` now backs off 65s and retries once on 429/413
  instead of burning the generation-retry window instantly.
- **Baseline planner emits scenes**: alternating footage and
  caption-band composites (speaker always present), music track from
  the local library when present. The fallback is now a credible
  simple director, not a placeholder.

## Verified live

- New.mp4 (95s): first LLM attempt (7 full cards) rejected twice by the
  card cap with the reason fed back; final compliant plan: brief
  present ("bright uplifting reel; open with hook sentence; signature
  device: caption-band hero callout"), 13 scenes mixing footage,
  composites and 3 rationed cards, validator green. On TPM-limited
  runs the baseline path produced the same composite alternation.
- `go build/vet/test` green across touched packages incl. new
  guardrail, filler, baseline-scene, and prompt-rule tests.

## Still honest gaps

- Music selection is prompt-only for LLM plans (model often omits it);
  jobs will default it from the local library in the audio phase.
- Zoom/focus are schema-supported; the renderer honors them next phase.
