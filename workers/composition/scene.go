package composition

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"creatorscut/pkg/ir"
)

// sceneFile renders one ir.Scene as a HyperFrames sub-composition document.
// id is the shared host/scene/timeline key (scene-NN); durW/durH are the
// output canvas pixels.
func sceneFile(s ir.Scene, id string, durW, durH int, grade string, kit BrandKit) string {
	body := sceneBody(s, durW, durH, grade, kit)
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="UTF-8"/>
</head>
<body>
<template>
<script src="https://cdn.jsdelivr.net/npm/gsap@3.15.0/dist/gsap.min.js"></script>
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
		id, durW, durH, body, sceneJS(s), id)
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
.card-sub{margin-top:3%;font-weight:500;font-size:.30em;opacity:.72;text-align:center;line-height:1.35;max-width:80%}
.card-items{margin-top:4%;display:flex;flex-direction:column;gap:2.2%;align-items:flex-start;width:100%}
.card-item{display:flex;align-items:center;gap:3%;font-weight:600;font-size:.32em;white-space:nowrap}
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
`

func baseCSSFor(kit BrandKit) string { return kitCSS(baseCSSRaw, kit) }

// sceneBody emits the inner HTML for a scene. durW is canvas width used to
// scale type sizes. grade is a raw data-color-grading JSON payload ("")
// applied to footage elements.
func sceneBody(s ir.Scene, durW, durH int, grade string, kit BrandKit) string {
	switch s.Kind {
	case ir.SceneFootage:
		return footageBody(s, durW, durH, grade)
	case ir.SceneComposite:
		return compositeBody(s, durW, durH, grade)
	case ir.SceneImage:
		return imageBody(s, durW, durH)
	default:
		return cardBody(s, durW, durH, kit)
	}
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
	switch layout {
	case ir.LayoutPiP:
		return fmt.Sprintf(`<div class="pip-frame">%s</div>`, vid)
	case ir.LayoutPanel:
		return fmt.Sprintf(`<div class="panel-frame">%s</div>`, vid)
	case ir.LayoutSplit:
		return fmt.Sprintf(`<div class="split-frame">%s</div><div class="split-panel"><div class="card-title" id="split-text" style="font-size:%dpx">%s</div></div>`,
			vid, titleSize(durW), html.EscapeString(firstNonEmpty(s.Text, s.Component)))
	default:
		return vid
	}
}

// compositeBody is footage with a designed text band — the MVP composite.
func compositeBody(s ir.Scene, durW, durH int, grade string) string {
	d := sceneDur(s)
	vid := fmt.Sprintf(`<video id="footage" class="clip footage" src="assets/footage.mp4" data-start="0" data-duration="%s" data-media-start="%s" data-playback-rate="%s"%s muted playsinline style="object-fit:cover"></video>`,
		fnum(d), fnum(s.In), fnum(speedOf(s)), gradeAttr(grade))
	text := s.Text
	if text == "" && len(s.Items) > 0 {
		text = strings.Join(s.Items, "  •  ")
	}
	if text == "" {
		return vid
	}
	return vid + fmt.Sprintf(`<div class="caption-band clip" id="band" data-start="0.2" data-duration="%s"><div class="card-title" id="band-text" style="font-size:%dpx">%s</div></div>`,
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

// sceneJS builds the GSAP timeline. Kinetic but restrained: content arrives,
// holds, and leaves — motion performs, never breathes.
func sceneJS(s ir.Scene) string {
	d := sceneDur(s)
	if s.Kind == ir.SceneFootage || s.Kind == ir.SceneComposite {
		return `const tl=gsap.timeline({paused:true});` + seamFade(s, d)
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
		title, _ := cardParts(s)
		words := strings.Fields(title)
		total := 0
		for _, w := range words {
			total += len(w) + 1
		}
		t := 0.15
		span := d * 0.55
		for i, w := range words {
			b.WriteString(fmt.Sprintf(`tl.fromTo("#ks-%d",{opacity:0,scale:1.45,filter:"blur(10px)"},{opacity:1,scale:1,filter:"blur(0px)",duration:0.22,ease:"power4.out"},%s);`,
				i, fnum(t)))
			t += span * float64(len(w)+1) / float64(max(total, 1))
		}
		return b.String() + seamFade(s, d)
	}
	if isTyped(s) {
		// Typewriter synced to narration pace: words land proportionally
		// to their length across the first ~62% of the scene, then hold.
		title, items := cardParts(s)
		words := strings.Fields(title)
		total := 0
		for _, w := range words {
			total += len(w) + 1
		}
		span := d * 0.62
		t := 0.25
		for i, w := range words {
			b.WriteString(fmt.Sprintf(`tl.fromTo("#ty-w-%d",{opacity:0,y:8},{opacity:1,y:0,duration:0.14,ease:"power2.out"},%s);`,
				i, fnum(t)))
			t += span * float64(len(w)+1) / float64(max(total, 1))
		}
		if len(items) > 0 {
			b.WriteString(fmt.Sprintf(`tl.fromTo("#ty-sub",{opacity:0,y:14},{opacity:1,y:0,duration:%s,ease:"power3.out"},%s);`,
				fnum(enter), fnum(t+0.05)))
		}
		b.WriteString(`tl.to("#ty-caret",{opacity:0,duration:0.25},` + fnum(minf(t+0.1, d-0.1)) + `);`)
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

// titleSize scales headline type to canvas width (~10.5% of width,
// capped). At 5% headlines vanished on a 1080x1920 frame (frame
// inspection on the New.mp4 lab render) — reference cards run
// 10–14% of width.
func titleSize(w int) int {
	sz := w * 105 / 1000
	if sz < 48 {
		sz = 48
	}
	if sz > 200 {
		sz = 200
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
