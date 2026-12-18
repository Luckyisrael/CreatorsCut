# 0028 — Quality sprint: the edits stop covering the speaker

Owner verdict on the pre-sprint lab renders: "I'd rather upload my
unedited video." Frame-by-frame teardown against `Example.mp4`
confirmed specific, fixable defects — this sprint (S1–S6 in
NEXT-STEPS.md) addressed each at the layer that owns it.

## What was wrong, mapped to fixes

- **Text over faces** (diagram title across eyes, chat card on
  forehead, pills over mouth). Collision checking covered overlays
  only; card text was center-placed blindly. → S1: shared face
  geometry in `pkg/facts` (sample lookup, per-component block
  heights, below/above-chin placement scored by overlap) drives both
  renderer (composite shift, chin-aware label/hero) and QA metric
  (now text/face collisions incl. composite text).
- **No PiP grammar.** Example's core device — graphic on designed
  canvas, speaker windowed — didn't exist as a combined treatment
  (PiP layout alone had no text partner; planner ignored doctrine
  nudges). → S2: informational composites default to PiP in the
  renderer (`Scene.EffectivePiP`), `layout="full"` opts out.
- **Small type, invisible text.** Typed headlines at ~8% width;
  dark kit ink on dark scrims; white on white shirts. → S3:
  titleSize 12% width, template factors up, composite light-text
  floor. Also found the PiP text zone used padding, which does not
  shrink absolutely-positioned children — subs were occluded by the
  window corner (HF gate). Explicit insets fixed it.
- **Long bare footage.** Static stretches to 11s; designed share
  unguarded. → S4: static cap 12s, designed-share floor 35% (20s+)
  in validator + QA + doctrine. All three lab plans still validate.
- **Caption fragments.** Timebox grouping chopped mid-clause.
  → S5: punctuation/pause-aware phrase grouping + orphan merge.
- **Bonus bug:** composite kinetic slams had an empty GSAP timeline
  (slam tweens lived only in the card branch) — static since the
  feature shipped. Extracted shared `slamTweens`; composite stacks
  are now bottom-anchored columns at capped size.

## S6 verdict (contact sheets, 21 sampled frames)

No text over any face in any sampled frame across the three lab
videos; every QA check passes incl. zero text/face collisions.
Finals in `lab-outputs/quality-sprint/` for owner review. Honest
residuals vs Example: short-block canvases still have void (Example
fills its canvas more), typed openings are sparse mid-animation,
music is the single default bed (catalog auth is old item 1), and
planner uptake of the new density doctrine on fresh long plans is
only spot-checked (Test) because the Groq daily cap limits evidence
runs — renderer-side guarantees carry the safety regardless.

Lesson reinforced: the owner's "I'd rather upload the raw video" was
the most valuable QA signal in the project. The deterministic checks
(collisions, contrast, density) now encode the specific failures
that verdict was based on.
