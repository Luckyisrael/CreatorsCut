package composition

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
)

// sceneFile renders one ir.Scene as a HyperFrames sub-composition document.
// id is the shared host/scene/timeline key (scene-NN); durW/durH are the
// output canvas pixels.
func sceneFile(s ir.Scene, id string, durW, durH int, grade string, kit BrandKit, words []facts.Word, faces []facts.FaceSample, overlays []overlaySpan) string {
	// Composite card scenes carry designed text; planner overlays would
	// paint over it (HF layout gate: text_occluded — frame-verified).
	if s.Kind == ir.SceneComposite {
		if comp := ir.CanonicalComponent(s.Component); comp != "" && comp != "caption_band" {
			overlays = nil
		}
	}
	body := sceneBody(s, durW, durH, grade, kit, words, faces, overlays)
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="UTF-8"/>
</head>
<body>
<template>
<script src="assets/gsap.min.js"></script>
<style>
#root{position:absolute;inset:0;width:%dpx;height:%dpx;overflow:hidden;background:%s;font-size:%dpx}
.clip{position:absolute;inset:0}
%s
%s
</style>
<div id="root" data-composition-id="%s" data-width="%d" data-height="%d">
%s
</div>
<script>
%s
window.__timelines["%s"]=tl;tl.seek(0);
</script>
</template>
</body>
</html>`, durW, durH, kit.Ground, durW/10, baseCSSFor(kit), cardCSSFor(kit),
		id, durW, durH, body, sceneJS(s, overlays, sceneCaptions(s, words, overlays), typedWordTimes(s, words)), id)
}

// Brand token defaults live in stylepack.go (DefaultBrandKit).

// baseCSS is shared scene styling. Element font sizes are set inline per
// canvas width; the px values here are fallbacks only.
const baseCSSRaw = `
*{margin:0;padding:0;box-sizing:border-box}
html,body{margin:0;width:100%;height:100%;overflow:hidden}
#root{font-family:Inter,'Helvetica Neue',Arial,sans-serif;color:__INK__}
.card-wrap{position:absolute;inset:0;display:flex;flex-direction:column;align-items:center;justify-content:center;padding:8%}
.card-title{font-weight:800;letter-spacing:-0.02em;text-align:center;line-height:1.08;text-transform:uppercase}
.card-sub{margin-top:3%;font-weight:500;font-size:.36em;opacity:.9;text-align:center;line-height:1.35;max-width:80%}
.card-items{margin-top:4%;display:flex;flex-direction:column;gap:2.2%;align-items:flex-start;width:100%}
.card-item{display:flex;align-items:center;gap:3%;font-weight:600;font-size:.36em;white-space:nowrap}
.card-item .tick{width:1.1em;height:1.1em;border-radius:50%;background:__ACCENT__;color:#fff;display:inline-flex;align-items:center;justify-content:center;font-size:.62em;flex:none}
.accent-bar{width:18%;height:6px;border-radius:3px;background:__ACCENT__;margin-bottom:4%}
.shot{position:absolute;inset:0}
.footage{width:100%;height:100%;object-fit:cover;background:#000}
#still{width:100%;height:100%;object-fit:cover;transform-origin:50% 50%}
.pip-frame{position:absolute;right:6%;bottom:8%;width:34%;aspect-ratio:9/16;border-radius:24px;overflow:hidden;border:4px solid #fff;box-shadow:0 12px 40px rgba(0,0,0,.45)}
.pip-frame video{width:100%;height:100%;object-fit:cover}
.panel-frame{position:absolute;left:6%;bottom:8%;width:46%;aspect-ratio:16/10;border-radius:20px;overflow:hidden;border:4px solid #fff;box-shadow:0 12px 40px rgba(0,0,0,.45)}
.panel-frame video{width:100%;height:100%;object-fit:cover}
.split-frame{position:absolute;right:0;top:0;bottom:0;width:52%}
.split-frame video{width:100%;height:100%;object-fit:cover}
.split-panel{position:absolute;left:0;top:0;bottom:0;width:48%;background:__GROUND__;display:flex;align-items:center;justify-content:center;padding:6%}
.caption-band{position:absolute;top:auto;left:8%;right:8%;bottom:12%;background:rgba(0,0,0,.55);border-radius:16px;padding:4% 5%;backdrop-filter:blur(6px)}
.caption-band .card-title{color:#fff}
.vidwrap{position:absolute;inset:0}
.kw-label{position:absolute;left:10%;bottom:36%;background:rgba(10,10,10,.62);color:#fff;border-radius:14px;padding:.16em .4em;font-weight:800;font-size:.30em;text-transform:uppercase;letter-spacing:.05em;opacity:0}
.kw-hero{position:absolute;left:8%;right:8%;top:56%;text-align:center;color:#fff;font-weight:900;font-size:.52em;text-transform:uppercase;letter-spacing:.02em;line-height:1.05;text-shadow:0 4px 24px rgba(0,0,0,.6);opacity:0}
.kw-hero-pill{background:rgba(10,10,10,.62);border-radius:.3em;padding:.08em .35em;box-decoration-break:clone;-webkit-box-decoration-break:clone}
.rail-cap{position:absolute;left:8%;right:8%;bottom:34%;text-align:center;opacity:0}
.rail-cap span{background:rgba(10,10,10,.72);color:#fff;border-radius:999px;padding:.16em .5em;font-weight:700;font-size:.34em;line-height:1.35}
.composite-overlay{position:absolute;inset:0;background:rgba(8,8,12,.55);color:#fff;text-shadow:0 2px 16px rgba(0,0,0,.5)}
.composite-overlay .card-title{color:#fff}
.composite-overlay .card-sub{color:#fff;opacity:.92}
.composite-overlay .typed-line{color:#fff}
.composite-overlay .step-text{color:#fff}
.pip-canvas-text{position:absolute;top:0;left:0}
`

func baseCSSFor(kit BrandKit) string { return kitCSS(baseCSSRaw, kit) }

// sceneBody emits the inner HTML for a scene. durW is canvas width used to
// scale type sizes. grade is a raw data-color-grading JSON payload ("")
// applied to footage elements.
func sceneBody(s ir.Scene, durW, durH int, grade string, kit BrandKit, words []facts.Word, faces []facts.FaceSample, overlays []overlaySpan) string {
	var body string
	switch s.Kind {
	case ir.SceneFootage:
		body = footageBody(s, durW, durH, grade)
	case ir.SceneComposite:
		body = compositeBody(s, durW, durH, grade, kit, faces)
	case ir.SceneImage:
		return imageBody(s, durW, durH)
	default:
		return cardBody(s, durW, durH, kit)
	}
	return body + overlaysHTML(overlays, s, faces) + captionsHTML(sceneCaptions(s, words, overlays), railBottomPct(s, faces))
}

// imageBody renders a still asset full-bleed with an optional caption band.
// src is the project-relative asset path staged by BuildProject.
func imageBody(s ir.Scene, durW, durH int) string {
	d := sceneDur(s)
	if s.Src == "" {
		return "" // missing asset — the scene root's brand ground shows through
	}
	img := fmt.Sprintf(`<img id="still" class="clip" src="%s" alt=""/>`,
		html.EscapeString(s.Src))
	text := s.Text
	if text == "" && len(s.Items) > 0 {
		text = strings.Join(s.Items, "  •  ")
	}
	out := img
	if text != "" {
		out += fmt.Sprintf(`<div class="caption-band clip" id="band" data-start="0.2" data-duration="%s"><div class="card-title" id="band-text" style="font-size:%dpx">%s</div></div>`,
			fnum(d-0.4), titleSize(durW)/2, html.EscapeString(text))
	}
	return out
}

// footageBody renders a <video> clip trimmed via data-media-start and
// retimed via data-playback-rate. Layout picks the frame treatment.
func footageBody(s ir.Scene, durW, durH int, grade string) string {
	d := sceneDur(s)
	layout := s.Layout
	if layout == "" {
		layout = ir.LayoutFull
	}
	vid := fmt.Sprintf(`<video id="footage" class="clip footage" src="assets/footage.mp4" data-start="0" data-duration="%s" data-media-start="%s" data-playback-rate="%s"%s muted playsinline></video>`,
		fnum(d), fnum(s.In), fnum(speedOf(s)), gradeAttr(grade))
	wrapped := wrapVid(vid, s)
	switch layout {
	case ir.LayoutPiP:
		return fmt.Sprintf(`<div class="pip-frame">%s</div>`, wrapped)
	case ir.LayoutPanel:
		return fmt.Sprintf(`<div class="panel-frame">%s</div>`, wrapped)
	case ir.LayoutSplit:
		return fmt.Sprintf(`<div class="split-frame">%s</div><div class="split-panel"><div class="card-title" id="split-text" style="font-size:%dpx">%s</div></div>`,
			wrapped, titleSize(durW), html.EscapeString(firstNonEmpty(s.Text, s.Component)))
	default:
		return wrapped
	}
}

// compositeBody is footage with a designed text band — the MVP composite.
func compositeBody(s ir.Scene, durW, durH int, grade string, kit BrandKit, faces []facts.FaceSample) string {
	d := sceneDur(s)
	vid := fmt.Sprintf(`<video id="footage" class="clip footage" src="assets/footage.mp4" data-start="0" data-duration="%s" data-media-start="%s" data-playback-rate="%s"%s muted playsinline style="object-fit:cover"></video>`,
		fnum(d), fnum(s.In), fnum(speedOf(s)), gradeAttr(grade))
	// PiP grammar (Example.mp4's core device): the designed canvas
	// (scene root kit ground) carries the graphic in the free zone
	// while the speaker continues in a rounded window — graphic text
	// never covers the speaker, by construction.
	if s.EffectivePiP() {
		winStyle, padR, padB := "width:40%;aspect-ratio:4/5", "44%", "24%"
		if durW > durH {
			winStyle, padR, padB = "width:36%;aspect-ratio:16/10", "44%", "12%"
		}
		win := fmt.Sprintf(`<div class="pip-frame" style="%s">%s</div>`, winStyle, wrapVid(vid, s))
		// Explicit insets, not padding: absolutely-positioned card
		// roots fill the padding box, so padding would not shrink the
		// text zone (frame-verified: subs centered frame-wide under
		// the window corner, HF text_occluded).
		return fmt.Sprintf(`<div class="pip-canvas-text" style="right:%s;bottom:%s">%s</div>%s`,
			padR, padB, cardBody(s, durW, durH, kit), win)
	}
	// Full card components (list/quote/kinetic/…) render OVER the
	// footage as a designed layer — the speaker stays visible behind
	// the graphic's transparent areas.
	if comp := ir.CanonicalComponent(s.Component); comp != "" && comp != "caption_band" {
		// Face-safe placement: shift the whole text layer clear of the
		// measured face (centered card text on a close-framed speaker
		// lands on the eyes — frame-verified on FreshTest). Kinetic
		// slams already justify low; compare panels are visual-first.
		style := ""
		if comp != "kinetic_slam" && comp != "compare_card" {
			face := facts.SampleNear(faces, (s.In+s.Out)/2)
			if shift := facts.CompositeShiftPct(face, facts.TextBlockHalfHeight(comp)); shift != 0 {
				style = fmt.Sprintf(` style="transform:translateY(%s%%)"`, fnum(shift))
			}
		}
		return wrapVid(vid, s) + `<div class="composite-overlay"` + style + `>` + cardBody(s, durW, durH, kit) + `</div>`
	}
	text := s.Text
	if text == "" && len(s.Items) > 0 {
		text = strings.Join(s.Items, "  •  ")
	}
	if text == "" {
		return wrapVid(vid, s)
	}
	return wrapVid(vid, s) + fmt.Sprintf(`<div class="caption-band clip" id="band" data-start="0.2" data-duration="%s"><div class="card-title" id="band-text" style="font-size:%dpx">%s</div></div>`,
		fnum(d-0.4), titleSize(durW)/2, html.EscapeString(text))
}

// gradeAttr renders the data-color-grading attribute for a resolved grade
// payload, or "" when ungraded. Single-quoted so the JSON's double quotes
// stay literal; embedded single quotes are escaped for HTML.
func gradeAttr(grade string) string {
	if grade == "" {
		return ""
	}
	return ` data-color-grading='` + strings.ReplaceAll(grade, "'", "&#39;") + `'`
}

// slamTweens emits the per-word slam entrances. Shared by card and
// composite scenes — composites previously got an empty timeline
// here, so their slams rendered static (found in S6 frame review).
func slamTweens(s ir.Scene, d float64) string {
	title, _ := cardParts(s)
	words := strings.Fields(title)
	total := 0
	for _, w := range words {
		total += len(w) + 1
	}
	var b strings.Builder
	t := 0.15
	span := d * 0.55
	for i, w := range words {
		b.WriteString(fmt.Sprintf(`tl.fromTo("#ks-%d",{opacity:0,scale:1.45,filter:"blur(10px)"},{opacity:1,scale:1,filter:"blur(0px)",duration:0.22,ease:"power4.out"},%s);`,
			i, fnum(t)))
		t += span * float64(len(w)+1) / float64(max(total, 1))
	}
	return b.String()
}

// sceneJS builds the GSAP timeline. Kinetic but restrained: content arrives,
// holds, and leaves — motion performs, never breathes.
func sceneJS(s ir.Scene, overlays []overlaySpan, caps []overlaySpan, typedTimes []float64) string {
	d := sceneDur(s)
	if s.Kind == ir.SceneFootage || s.Kind == ir.SceneComposite {
		js := `const tl=gsap.timeline({paused:true});`
		if s.Zoom > 1 {
			js += fmt.Sprintf(`tl.fromTo("#vidwrap",{scale:1},{scale:%s,duration:%s,ease:"power1.inOut"},0);`, fnum(s.Zoom), fnum(d))
		}
		if ir.CanonicalComponent(s.Component) == "kinetic_slam" {
			js += slamTweens(s, d)
		}
		for i, ov := range overlays {
			js += fmt.Sprintf(`tl.fromTo("#ol-%d",{opacity:0,y:14},{opacity:1,y:0,duration:0.18,ease:"power3.out"},%s);`, i, fnum(ov.Start))
			js += fmt.Sprintf(`tl.to("#ol-%d",{opacity:0,duration:0.12,ease:"power2.in"},%s);`, i, fnum(maxf(ov.Start+0.2, ov.Start+ov.Dur-0.12)))
		}
		for i, cp := range caps {
			js += fmt.Sprintf(`tl.fromTo("#cap-%d",{opacity:0},{opacity:1,duration:0.08},%s);`, i, fnum(cp.Start))
			js += fmt.Sprintf(`tl.to("#cap-%d",{opacity:0,duration:0.08},%s);`, i, fnum(maxf(cp.Start+0.1, cp.Start+cp.Dur-0.08)))
		}
		return js + seamFade(s, d)
	}
	if s.Kind == ir.SceneImage {
		// Ken Burns: a slow push-in keeps a still frame alive without
		// reading as idle wobble — the zoom performs for the whole scene.
		js := `const tl=gsap.timeline({paused:true});`
		if s.Src != "" {
			js += fmt.Sprintf(`tl.fromTo("#still",{scale:1.0},{scale:1.07,duration:%s,ease:"none"},0);`, fnum(d))
		}
		return js + seamFade(s, d)
	}
	enter := minf(0.5, d*0.25)
	var b strings.Builder
	b.WriteString(`const tl=gsap.timeline({paused:true});`)
	if ir.CanonicalComponent(s.Component) == "kinetic_slam" {
		b.WriteString(slamTweens(s, d))
		return b.String() + seamFade(s, d)
	}
	if isTyped(s) {
		// Typewriter: true word times when the planner supplied a source
		// range (typedWordTimes), else length-weighted narration pace.
		title, items := cardParts(s)
		words := strings.Fields(title)
		times := typedTimes
		if len(times) != len(words) {
			times = nil
			total := 0
			for _, w := range words {
				total += len(w) + 1
			}
			span := d * 0.62
			t := 0.25
			for _, w := range words {
				times = append(times, t)
				t += span * float64(len(w)+1) / float64(max(total, 1))
			}
		}
		for i := range words {
			b.WriteString(fmt.Sprintf(`tl.fromTo("#ty-w-%d",{opacity:0,y:8},{opacity:1,y:0,duration:0.14,ease:"power2.out"},%s);`,
				i, fnum(times[i])))
		}
		last := 0.25
		if len(times) > 0 {
			last = times[len(times)-1]
		}
		if len(items) > 0 {
			b.WriteString(fmt.Sprintf(`tl.fromTo("#ty-sub",{opacity:0,y:14},{opacity:1,y:0,duration:%s,ease:"power3.out"},%s);`,
				fnum(enter), fnum(last+0.15)))
		}
		b.WriteString(`tl.to("#ty-caret",{opacity:0,duration:0.25},` + fnum(minf(last+0.25, d-0.1)) + `);`)
		return b.String() + seamFade(s, d)
	}
	for _, sel := range entranceSelectors(s) {
		b.WriteString(fmt.Sprintf(`tl.fromTo("%s",{opacity:0,y:26},{opacity:1,y:0,duration:%s,ease:"power3.out"},0.15);`, sel, fnum(enter)))
	}
	if ir.CanonicalComponent(s.Component) == "diagram_card" {
		if paramString(s.Params, "icon", "chart") == "waveform" {
			b.WriteString(`tl.fromTo("#dg-icon .wbar",{scaleY:0.12},{scaleY:1,duration:0.5,ease:"power3.out",stagger:0.05},0.2);`)
		} else {
			b.WriteString(`tl.fromTo("#dg-icon .draw",{strokeDashoffset:100},{strokeDashoffset:0,duration:0.7,ease:"power2.inOut",stagger:0.08},0.2);`)
		}
	}
	return b.String() + seamFade(s, d)
}

// seamFade adds a dip-through fade on the scene root when the scene asks for
// a "fade" (or "dip") transition — the cheap seam-craft move between hard
// cuts. "cut" (default) emits nothing.
func seamFade(s ir.Scene, d float64) string {
	if s.Transition != "fade" && s.Transition != "dip" {
		return ""
	}
	if d < 0.8 {
		return ""
	}
	fd := minf(0.3, d*0.2)
	return fmt.Sprintf(`tl.fromTo("#root",{opacity:0},{opacity:1,duration:%s,ease:"power1.out"},0);tl.to("#root",{opacity:0,duration:%s,ease:"power1.in"},%s);`,
		fnum(fd), fnum(fd), fnum(d-fd))
}

func isTyped(s ir.Scene) bool {
	return ir.CanonicalComponent(s.Component) == "typed_card"
}

func entranceSelectors(s ir.Scene) []string {
	title, items := cardParts(s)
	// Key on the resolved template, not the component name — aliases
	// (end_card→title_card) and fallbacks (unknown→text_card) must select
	// the ids the template actually renders.
	switch cardTemplateName(ir.CanonicalComponent(s.Component)) {
	case "list_card":
		var sels []string
		if title != "" {
			sels = append(sels, "#lc-title")
		}
		for i := range items {
			sels = append(sels, fmt.Sprintf("#lc-item-%d", i))
		}
		return sels
	case "quote_card":
		sels := []string{"#qc-quote"}
		if len(items) > 0 {
			sels = append(sels, "#qc-attr")
		}
		return sels
	case "title_card", "end_card":
		sels := []string{"#tc-label", "#tc-title"}
		if len(items) > 0 {
			sels = append(sels, "#tc-sub")
		}
		return sels
	case "stat_card":
		sels := []string{"#st-num", "#st-label"}
		return sels
	case "steps_card":
		sels := []string{}
		if title != "" {
			sels = append(sels, "#sp-title")
		}
		for i := range items {
			sels = append(sels, fmt.Sprintf("#sp-row-%d", i))
		}
		return sels
	case "pills_card":
		sels := []string{}
		if title != "" {
			sels = append(sels, "#pp-title")
		}
		for i := range items {
			sels = append(sels, fmt.Sprintf("#pp-pill-%d", i))
		}
		return sels
	case "diagram_card":
		sels := []string{}
		if title != "" {
			sels = append(sels, "#dg-title")
		}
		for i := range items {
			sels = append(sels, fmt.Sprintf("#dg-sub-%d", i))
		}
		return sels
	case "chat_card":
		sels := []string{}
		if title != "" {
			sels = append(sels, "#ch-title")
		}
		for i := range items {
			sels = append(sels, fmt.Sprintf("#ch-%d", i))
		}
		return sels
	case "compare_card":
		sels := []string{"#cmp-a", "#cmp-b"}
		if title != "" {
			sels = append([]string{"#cmp-title"}, sels...)
		}
		return sels
	case "mockup_card":
		sels := []string{}
		if title != "" {
			sels = append(sels, "#mk-title")
		}
		for i := range items {
			sels = append(sels, fmt.Sprintf("#mk-row-%d", i))
		}
		return sels
	default:
		sels := []string{"#cb-bar", "#cb-title"}
		for i := range items {
			sels = append(sels, fmt.Sprintf("#cb-sub-%d", i))
		}
		return sels
	}
}

// sceneDur is the scene's output-timeline span in seconds.
func sceneDur(s ir.Scene) float64 {
	if s.Dur > 0 {
		return s.Dur
	}
	sp := speedOf(s)
	if sp == 0 {
		sp = 1
	}
	return (s.Out - s.In) / sp
}

func speedOf(s ir.Scene) float64 {
	if s.Speed == 0 {
		return 1
	}
	return s.Speed
}

// titleSize scales headline type to canvas width (~12% of width,
// capped). At 5% headlines vanished on a 1080x1920 frame (frame
// inspection on the New.mp4 lab render); reference cards run
// 10–14% of width — billboard or it reads as a caption.
func titleSize(w int) int {
	sz := w * 120 / 1000
	if sz < 48 {
		sz = 48
	}
	if sz > 220 {
		sz = 220
	}
	return sz
}

func pct(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) + "%" }

func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// overlaySpan is one timed HTML layer inside a scene (keyword label,
// hero text, or a rail caption phrase), in scene-local seconds.
type overlaySpan struct {
	Start float64
	Dur   float64
	Text  string
	Kind  string
}

// wrapVid wraps a footage <video> in the zoom target div. The wrapper
// carries the focal transform-origin; GSAP scales the wrapper (never
// the timed <video> itself).
func wrapVid(vid string, s ir.Scene) string {
	fx, fy := 50.0, 40.0
	if len(s.Focus) == 2 {
		fx, fy = s.Focus[0]*100, s.Focus[1]*100
	}
	return fmt.Sprintf(`<div class="vidwrap" id="vidwrap" style="transform-origin:%s%% %s%%">%s</div>`, fnum(fx), fnum(fy), vid)
}

func overlaysHTML(overlays []overlaySpan, s ir.Scene, faces []facts.FaceSample) string {
	face := facts.SampleNear(faces, (s.In+s.Out)/2)
	var b strings.Builder
	for i, ov := range overlays {
		cls := "kw-label"
		style := ""
		text := html.EscapeString(ov.Text)
		if ov.Kind == ir.OverlayHeroText || ov.Kind == ir.OverlayCallout || ov.Kind == ir.OverlayTitleCard {
			cls = "kw-hero"
			text = `<span class="kw-hero-pill">` + text + `</span>`
			style = fmt.Sprintf(` style="top:%s%%"`, fnum(facts.HeroTopPct(face)))
		} else {
			style = fmt.Sprintf(` style="bottom:%s%%"`, fnum(facts.LabelBottomPct(face)))
		}
		b.WriteString(fmt.Sprintf(`<div class="%s" id="ol-%d"%s>%s</div>`, cls, i, style, text))
	}
	return b.String()
}

func captionsHTML(caps []overlaySpan, bottom float64) string {
	var b strings.Builder
	for i, cp := range caps {
		b.WriteString(fmt.Sprintf(`<div class="rail-cap" id="cap-%d" style="bottom:%s%%"><span>%s</span></div>`, i, fnum(bottom), html.EscapeString(cp.Text)))
	}
	return b.String()
}

// captionSpans groups transcript words overlapping a footage/composite
// scene's SOURCE range into phrase cues at scene-local times (the
// rail model: sparse phrases, face stays clean).
func captionSpans(s ir.Scene, words []facts.Word) []overlaySpan {
	if s.Kind != ir.SceneFootage && s.Kind != ir.SceneComposite {
		return nil
	}
	// Composite card scenes already carry designed text over the
	// footage; rail captions would collide with it (frame-verified).
	if s.Kind == ir.SceneComposite {
		if comp := ir.CanonicalComponent(s.Component); comp != "" && comp != "caption_band" {
			return nil
		}
	}
	sp := speedOf(s)
	if sp == 0 {
		sp = 1
	}
	type grp struct {
		start, end float64
		text       string
	}
	var groups []grp
	var cur grp
	have := false
	flush := func() {
		if have {
			groups = append(groups, cur)
		}
		have = false
	}
	// Phrase-aware grouping (S5): break at sentence punctuation, at
	// clause punctuation on longer phrases, at real pauses (>0.8s),
	// and only then at timebox/length caps. The previous timebox-only
	// grouping chopped mid-clause ("buy it they will instantly").
	lastWord := ""
	lastEnd := 0.0
	for _, w := range words {
		if w.End <= s.In || w.Start >= s.Out {
			continue
		}
		if have {
			sentenceEnd := strings.HasSuffix(lastWord, ".") || strings.HasSuffix(lastWord, "!") || strings.HasSuffix(lastWord, "?")
			clauseEnd := (strings.HasSuffix(lastWord, ",") || strings.HasSuffix(lastWord, ";") || strings.HasSuffix(lastWord, ":")) && w.Start-cur.start > 1.2
			if sentenceEnd || clauseEnd || w.Start-lastEnd > 0.8 || w.Start-cur.start > 2.6 || len(cur.text)+len(w.Text) > 48 {
				flush()
			}
		}
		if !have {
			cur = grp{start: w.Start, end: w.End, text: w.Text}
			have = true
		} else {
			cur.text += " " + w.Text
			cur.end = w.End
		}
		lastWord = w.Text
		lastEnd = w.End
	}
	flush()
	// A lone trailing word reads as a fragment ("...running as a" was
	// the tail of a split phrase) — fold it into the previous group.
	if len(groups) > 1 {
		last := groups[len(groups)-1]
		if len(strings.Fields(last.text)) == 1 {
			groups[len(groups)-2].text += " " + last.text
			groups[len(groups)-2].end = last.end
			groups = groups[:len(groups)-1]
		}
	}
	out := make([]overlaySpan, 0, len(groups))
	for _, g := range groups {
		if len(out) >= 12 {
			break
		}
		start := (g.start - s.In) / sp
		if start < 0 {
			start = 0
		}
		dur := (g.end - g.start) / sp
		if dur < 0.15 {
			dur = 0.15
		}
		out = append(out, overlaySpan{Start: start, Dur: dur, Text: g.text, Kind: "caption"})
	}
	return out
}

// typedWordTimes maps a typed card's words to scene-local reveal times
// from the transcript when the planner supplied src_in/src_out (the
// source range where the sentence is spoken). Returns nil when no
// usable range — the caller falls back to length-weighted timing.
func typedWordTimes(s ir.Scene, words []facts.Word) []float64 {
	srcIn := paramFloat(s.Params, "src_in", -1)
	srcOut := paramFloat(s.Params, "src_out", -1)
	if srcIn < 0 || srcOut <= srcIn {
		return nil
	}
	d := sceneDur(s)
	scale := d / (srcOut - srcIn)
	var hits []facts.Word
	for _, w := range words {
		if w.Start >= srcIn && w.End <= srcOut+0.01 {
			hits = append(hits, w)
		}
	}
	if len(hits) == 0 {
		return nil
	}
	out := make([]float64, len(hits))
	for i, w := range hits {
		t := (w.Start - srcIn) * scale
		if t < 0.05 {
			t = 0.05
		}
		if maxT := d - 0.3; maxT > 0 && t > maxT {
			t = maxT
		}
		out[i] = t
	}
	return out
}

// railBottomPct places rail captions clear of the speaker's face: the
// default rail (bottom 34%) lifts when the measured face sits low in
// frame, clamped to the phone-safe band.
func railBottomPct(s ir.Scene, faces []facts.FaceSample) float64 {
	const def = 38.0
	if s.Kind != ir.SceneFootage && s.Kind != ir.SceneComposite {
		return def
	}
	best := facts.SampleNear(faces, (s.In+s.Out)/2)
	if best == nil {
		return def
	}
	faceBottom := best.BBox.Y + best.BBox.H
	if faceBottom <= 0.55 {
		return def
	}
	// Caption bottom edge sits just below the chin: bottom% =
	// (1 - faceBottom)*100 - 2, clamped to the phone-safe band.
	v := (1-faceBottom)*100 - 2
	if v < 20 {
		v = 20
	}
	if v > 44 {
		v = 44
	}
	return v
}

// sceneCaptions is captionSpans minus any caption that overlaps an
// overlay in scene-local time: labels/heroes and rail captions share
// the bottom band (chin-aware positions now coincide), and stacked
// they fail the HF layout gate (content_overlap — verified live).
// Designed overlay text wins; rail is the filler layer.
func sceneCaptions(s ir.Scene, words []facts.Word, overlays []overlaySpan) []overlaySpan {
	caps := captionSpans(s, words)
	if len(caps) == 0 {
		return caps
	}
	out := make([]overlaySpan, 0, len(caps))
	for _, cp := range caps {
		clash := false
		for _, ov := range overlays {
			if cp.Start < ov.Start+ov.Dur && ov.Start < cp.Start+cp.Dur {
				clash = true
				break
			}
		}
		if !clash {
			out = append(out, cp)
		}
	}
	return out
}
