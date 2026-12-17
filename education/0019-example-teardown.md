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
