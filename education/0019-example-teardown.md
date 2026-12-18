# 0019 — Teardown: Example.mp4 (the Claude-edited reference)

8m35s, 1920x1080@30, ~2Mbps, 129MB. Method: Parakeet transcript (2131
words, ~248wpm — dense narration), ffmpeg scene-cut detection (~100
cuts ≈ one every 5s), 64 frames at 8s intervals described by a vision
model, plus targeted hi-res frame reads and audio stats. Transcript
saved at `~/Videos/transcript.json` (copy in /tmp/ex-teardown).

## What the video IS

A tutorial: "Claude edited this video you're watching right now."
The creator teaches phone-filmers to replicate the exact workflow that
produced this video — Claude Pro + GitHub repo + Google Drive +
Claude Code tab + a reference video, with storyboard approval before
render. Ends in a CTA for her "ContentPilot" creator kit. The video
is simultaneously tutorial, proof, and ad.

## The craft — what actually makes it look expensive

### 1. One design world, not per-scene improvisation

EVERY non-footage frame lives on the same beige graph-paper grid.
Palette is three colors: beige ground, black condensed bold type,
magenta/pink accent. Every graphic card carries the speaker's photo
in a small white-bordered rounded inset, bottom-right. It is a brand
system applied uniformly — this is what "art direction" means, and
our 3-color brand kit is a seed of it, not the thing itself.

### 2. Scene grammar (observed distribution over 64 samples)

- ~25% talking-head footage — warm natural grade, shallow DOF, direct
  address. Clean, never decorated.
- ~38% graphic cards — giant uppercase statements ("DON'T LET AI
  GUESS", "RULE 1", "STEP 1"), pink numbered badges, speaker inset.
- ~38% screen-UI scenes — NOT raw screencasts: phone/app mockups
  centered on the grid, with a pink annotation layer (highlight
  boxes, circles, arrows) and pill labels top-left ("TAP THE PLUS",
  "NAME IT: MAIN VIDEO", "COPY THE LINK"). The interface is
  *redesigned*, not captured.

Pacing: ~100 cuts/515s. Type alternates constantly — never more than
a few same-type scenes in a row. Graphics land exactly when the
narration changes topic.

### 3. Sparse captions + keyword callouts

Burned-in captions exist but are restrained — a handwritten/cursive
style seen at lower frame ("editing, or"), plus occasional
lower-left white text labels on footage ("A VIDEO STORYBOARD",
"NO EDITING CAN SAVE YOU", "SHOW ME SUPPORT") that function as
keyword emphasis, not subtitles. Face stays clean.

### 4. Audio is a continuous dense mix

RMS −12.5dB, peak ~0dB, ZERO detected silence at −35dB across 8.6
minutes — music bed under voice the whole time, tight and loud.
Graphic hits presumably carry SFX (she says the workflow adds
"sounds"). No breathing room, no dead air.

### 5. Structure mirrors content

Hook-proofer ("this video was made by the thing I'm teaching") →
lesson/storyboard → numbered rules (RULE 1, filming rules) →
numbered setup steps (STEP 1–4 cards) → product CTA (ContentPilot
card + command showcase) → outro. The numbered-step card grammar is
exactly what a tutorial needs — and what our list_card/steps
components can already express.

## Gap analysis vs our system

| Example.mp4 element | Our status |
|---|---|
| Storyboard approval before render | ✅ built (review.go) |
| Facts-driven direction | ✅ built (analyze→plan) |
| Brand kit (3 colors) | ⚠️ seed only — theirs is a full world: grid bg, photo inset, badge, pill labels |
| Graphic cards | ⚠️ ours are generic centered text; theirs have a consistent frame system |
| Screen-UI mockups + annotation | ❌ nothing — no scene kind for "show a UI with highlights" |
| Caption styles | ❌ styles/captions/ is EMPTY; composition path renders no captions at all |
| Music bed continuous + ducking | ✅ built and verified |
| SFX on graphic hits | ⚠️ mechanism built; needs asset library populated |
| Numbered step/rule cards | ✅ list_card/steps exist; prompt needs to prefer them for enumerations |
| ~5s cut cadence, type alternation | ⚠️ prompt rules exist; no measured pacing target |

## The meta-lesson

The video practices what it preaches: it was itself produced by
"give Claude a reference video + raw footage → storyboard →
approve → render." Our pipeline is the same shape. What's missing
isn't more stages — it's the **design system** (a real brand world:
ground texture, frame chrome, annotation layer, caption identity)
and **scene types for screen content** (mockup+highlight is the
single most reusable pattern in tutorial/product videos).

---

## Addendum — review of the 34 director-layer commits (b3c43c7..99483bb)

Reviewed after the quality sprint landed: two-pass planner, brief +
signature device, critique/revise loop, per-scene render cache,
PiP grammar, face-safe placement, billboard type, density guardrails,
rail captions, punch-in zoom, overlays, plan provenance/migration,
render cache, music defaulting, source-path restrictions, HF pin bump.

### Bugs found (verified)

1. **Promo mode is broken by the new guardrails.** `perceivedEditGuardrails`
   rejects any plan >40% faceless / >8s faceless stretch / >5 cards —
   correct for speaker-driven reels, but `product_promo`/`explainer`/
   `fun_meme` are faceless *by design*. Verified live: `BaselinePromo`
   now fails `plan.Validate()` ("faceless scenes are 100% of runtime").
   The guardrail must be scoped to types with a speaker
   (talking_head_reel, podcast_clip, tutorial) or exempt generated
   types. This shipped silently because no test runs a promo plan
   through Validate.

2. **Per-scene render cache drops plan overlays.** `renderScenesCached`
   renders each scene as a single-scene project but keeps
   `plan.Overlays` with *global* `At` times; `BuildProject` then clamps
   them against a scene starting at t=0, so keyword overlays
   (lower_third/hero_text/callout) silently never render in cached
   clips. Rail captions survive (they come from words, not overlays),
   so the loss is invisible unless you compare frames. Fix: shift
   `ov.At -= sceneStart` in the sub-plan, or bypass cache when
   overlays exist.

3. **Critique provenance doesn't match the prompt.** `critiqueRevision`
   builds `aug` (doctrine + fixes) but calls `ReviseScenes` with plain
   `doctrine`, then hashes `aug` into plan-meta.json. Functionally OK
   (revise.go embeds the issues per scene itself) but the provenance
   hash describes a prompt that was never sent — the sidecar's whole
   purpose is being the deterministic reference.

4. **Render cache key misses pixel inputs.** `renderCacheKey` hashes
   plan bytes + source stat + quality + brand dir, but not: transcript
   words/face samples (rail captions + typed sync read them),
   AssetsDir contents (image scenes), VoiceOver, resolved music/SFX
   files, HF version, worker count. Re-analyzing footage or swapping a
   same-named product image serves a stale render as a "hit".

5. **`sourceAllowed` is symlink-blind.** `filepath.Abs` doesn't resolve
   symlinks — a symlink inside the data root pointing outside passes
   the check. `filepath.EvalSymlinks` closes it. Dev-tool severity.

6. **`sliceFactsRange` hardcodes the envelope step.** `int(start/0.5)`
   assumes 0.5s per envelope sample; if analyze ever changes the step,
   chapter facts silently get the wrong audio envelope. Couple it to
   the facts schema or store the step.

7. **Dead code**: `ComputeProvenanceTwoPass` computes `sliceFactsRange`
   into `_ = sub`. Leftover.

8. **Two-pass chapter prompt is self-contradictory.** The header demands
   `{"scenes":[...]}` only, then appends the full `buildScenePrompt`
   which instructs a complete plan schema. Works (unmarshal ignores
   extras) but wastes tokens and invites weaker models to emit meta.

### Gaps vs Example.mp4 — updated after the sprint

| Element | Status now |
|---|---|
| Storyboard approval | ✅ |
| Facts-driven direction | ✅ two-pass brief+chapters is *better* than theirs |
| Screen-UI mockups + annotation | ✅ `mockup_card`/`chat_card`/`compare_card`/`diagram_card` now exist — the biggest teardown gap closed on paper |
| Punch-in zoom, keyword overlays, rail captions | ✅ implemented (S1–S5) |
| Perceived-edit QA + diversity gate | ✅ implemented |
| Vision critique (one revision) | ✅ implemented, capped correctly |
| Music bed | ⚠️ one vendored `default-bed.wav` — a floor, not a library; Example.mp4's bed is produced, not stock |
| SFX on graphic hits | ❌ still no library |
| Design world | ⚠️ still 3-color kits; no grid texture, no speaker-photo inset chrome, no pill-label grammar — components are generic, not *their* world |
| Caption identity | ⚠️ rail captions exist but `styles/captions/` is still empty — one implicit style, no catalog |
| Guardrail coverage | ❌ footage-centric rules now reject valid non-speaker plans (bug #1) |

### What the sprint got right

The direction is correct: guardrails as *reject-and-retry* constraints
(not quotas), surgical critique revision instead of full regeneration,
provenance sidecars, per-scene caching for the iterate loop, and the
PiP grammar (speaker stays present) all match how a human editor
thinks. The remaining risk is validation drift — rules written for
one plan type silently breaking another (promo is the proof).
