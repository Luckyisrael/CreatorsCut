# 0011 — Craft layer: catalog as data, transitions, SFX, planner vocabulary

Fourth pass on the composition renderer. The four "honest remainder" items:
cards moved from Go code to data, transitions exist, SFX events mix, and the
planner finally knows the component vocabulary.

## Cards are data now

Card bodies moved out of Go string-builders into `workers/composition/catalog/*.html`
— one embedded template per canonical component (`text_card`, `list_card`,
`quote_card`, `title_card`, `end_card`, `stat_card`, `steps_card`,
`pills_card`, `typed_card`). `catalog.go` embeds them (`go:embed`), parses at
init, and `cardBody` executes the template selected by component name.

- `cardData` carries Title/Items/Words/End/Accent/W; methods `U(n)` (permille
  of canvas width) and `TS(f)` (headline scale) replace the per-builder px math.
- `html/template` autoescaping replaces the manual `html.EscapeString` calls.
- `end_card` and `title_card` share one template — `.End` flips the label.
- Adding a look = adding a file. No renderer code changes. This is the seam
  where HeyGen registry blocks (`hyperframes add <name>`) can later drop in
  as components — they're HTML too.

`pkg/ir/components.go` is the shared catalog: canonical names, aliases
(`steps`, `framework`, `typed_sentence`…), and one-line descriptions. The
planner prompt renders it via `ir.ComponentCatalogText()` and the renderer
dispatches through `ir.CanonicalComponent()` — plan and render can't drift.

## Transitions

`scene.transition: "fade"` (or `"dip"`) emits a GSAP root-opacity tween —
fade in over the first ~0.3s, fade out over the last ~0.3s — a dip through
black at both ends of the scene. `"cut"` (default) emits nothing, preserving
the hard-cut look. It's per-scene, planner-controlled, and cheap: no timeline
math changes, no overlapping hosts. Real seam transitions (whip pans, zoom
cuts from the cut-the-curve catalog) are the next step — this proves the
field flows plan → scene → render.

## SFX

`plan.audio.sfx[]` (`{at, name}` — the schema existed, nothing consumed it)
now resolves through `SfxDir`/`SFX_DIR`: exact path, `name`, `name.ext`, or
first `name.*` glob. Each event becomes an ffmpeg input with
`aformat→adelay→volume→apad`, then joins the final `amix` beside the voice
bus and ducked music. Missing files are skipped silently — a render never
fails on absent SFX.

The mix restructured: voice leads (`amix duration=first` bounds everything),
`[duck]` music and `[sfxN]` beds mix in. Verified by `TestMuxAudioSmoke`:
voice concat + music duck + delayed blip, with and without music, ~2s.

## Planner vocabulary

`buildScenePrompt` now lists all 10 catalog components with descriptions,
documents `transition`, and notes `caption_band` is composite-only. The LLM
can deliberately pick `steps_card` or `typed_card` instead of guessing.

## Verified

- `TestCardCatalogSmoke` + lint + snapshots: all components + aliases +
  unknown fallback render clean (0 errors/warnings).
- `seamFade` confirmed in generated scene HTML for `transition:"fade"`.
- `TestMuxAudioSmoke`: music+SFX and SFX-only paths pass.
- `go build`, `go vet`, `go test ./...` all green.

## Still open

- **Asset libraries are empty** — `styles/audio/` and `styles/sfx/` have no
  real tracks. The mechanism works; it needs content. HeyGen's media-use
  catalog (10k+ tracks, free sign-in) or bundled CC0 packs are the sources.
- **ffmpeg render path ignores SFX** — `audio.sfx` only works on the
  composition path today.
- **Planner can't pick music/SFX by name** — it doesn't know what assets
  exist. Needs an asset manifest in the prompt (or style-pack assignment).
- **Transitions are dips only** — no directional/velocity-matched seams yet.
