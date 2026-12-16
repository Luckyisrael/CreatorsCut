# 0008 — The composition renderer (HyperFrames path)

## What was built

`workers/composition/` — the renderer for scene-based plans (`plan.Scenes`,
IR v2). This is the piece that turns "designed video" plans into actual
motion graphics instead of ffmpeg text burns.

Pipeline: `ir.Plan.Scenes` → generated HyperFrames HTML project →
`npx hyperframes render` (headless Chrome, frame-by-frame capture) → ffmpeg
audio conform + mux → final MP4.

## Files

- `hf.go` — pinned CLI wrapper (`hyperframes@0.10.21`), env plumbing:
  ffmpeg/ffprobe dir prepended to PATH (replaces, not appends — duplicate
  PATH entries resolve last-wins on some platforms), Chrome binary via
  `HYPERFRAMES_BROWSER_PATH` (falls back to /usr/bin/google-chrome etc.).
- `project.go` — writes the HF project: `index.html` root mounting one
  sub-composition per scene back-to-back, `compositions/scene-NN.html`,
  `assets/footage.mp4` symlink → mezzanine (absolute path required —
  relative targets dangle inside assets/).
- `scene.go` — scene → HTML emitters. footage → `<video>` trimmed by
  `data-media-start` / retimed by `data-playback-rate`; layouts full/PiP/
  split/panel become CSS frames; card → designed components (text_card,
  list_card, quote_card, title_card/end_card, unknown → generic text card
  so content never silently drops); composite → footage + caption band.
- `render.go` — orchestrator + audio conform: per-scene atrim/anullsrc
  concat → loudnorm → mux onto the HF video stream.

## Verified

Hand-authored 6-scene plan (footage → card → footage → composite →
list card → pip footage) on the 9.4s fixture: 13.9s 1080×1920 MP4,
`hyperframes lint` 0/0, QA pass, correct duration, audio present.
Frame luminance checks confirmed each scene type rendered distinctly.

## Hard-won contract details (HF format)

- Scene files wrap everything in `<template>` — styles/scripts outside it
  are silently dropped (this was a real bug: baseCSS in `<head>` never
  applied).
- Host, scene root, and timeline key share one id (`scene-NN`); hosts also
  need `data-composition-id`.
- `<video>` needs an `id` or it renders FROZEN.
- Local asset paths resolve against the project dir; `assets/footage.mp4`
  must actually exist (symlinks OK once the target is absolute).
- GSAP loads from CDN inside each scene file; timelines register paused on
  `window.__timelines["scene-NN"]`.
- Render speed: ~8× realtime at draft on this box (13.9s → 110s). Budget
  accordingly; `HFQuality` maps preview→draft, master→delivery.

## What's deliberately NOT here yet

- Captions/overlays from v1 plans are ignored on the composition path —
  scene design owns the visuals now.
- Music bed / SFX mixing (audio conform is voice-only).
- `internal/jobs` still routes through the ffmpeg `render.Stage`; wiring
  scene plans through `composition.Render` there is the next step.
- The planner still emits v1 segments — the direction stage that writes
  `scenes` is the next milestone.
