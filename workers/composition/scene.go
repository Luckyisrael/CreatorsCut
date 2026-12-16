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
func sceneFile(s ir.Scene, id string, durW, durH int) string {
	body := sceneBody(s, durW, durH)
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="UTF-8"/>
</head>
<body>
<template>
<script src="https://cdn.jsdelivr.net/npm/gsap@3.15.0/dist/gsap.min.js"></script>
<style>
#root{position:absolute;inset:0;width:%dpx;height:%dpx;overflow:hidden;background:%s}
.clip{position:absolute;inset:0}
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
</html>`, durW, durH, brandGround, baseCSS,
		id, durW, durH, body, sceneJS(s), id)
}

const brandGround = "#101014"
const brandInk = "#f5f2ea"
const brandAccent = "#e5487f"

// baseCSS is shared scene styling. Element font sizes are set inline per
// canvas width; the px values here are fallbacks only.
const baseCSS = `
*{margin:0;padding:0;box-sizing:border-box}
html,body{margin:0;width:100%;height:100%;overflow:hidden}
#root{font-family:Inter,'Helvetica Neue',Arial,sans-serif;color:` + brandInk + `}
.card-wrap{position:absolute;inset:0;display:flex;flex-direction:column;align-items:center;justify-content:center;padding:8%}
.card-title{font-weight:800;letter-spacing:-0.02em;text-align:center;line-height:1.08;text-transform:uppercase}
.card-sub{margin-top:3%;font-weight:500;opacity:.72;text-align:center;line-height:1.35;max-width:80%}
.card-items{margin-top:4%;display:flex;flex-direction:column;gap:2.2%;align-items:flex-start}
.card-item{display:flex;align-items:center;gap:3%;font-weight:600}
.card-item .tick{width:1.1em;height:1.1em;border-radius:50%;background:` + brandAccent + `;color:#fff;display:inline-flex;align-items:center;justify-content:center;font-size:.62em;flex:none}
.accent-bar{width:18%;height:6px;border-radius:3px;background:` + brandAccent + `;margin-bottom:4%}
.shot{position:absolute;inset:0}
.footage{width:100%;height:100%;object-fit:cover;background:#000}
.pip-frame{position:absolute;right:6%;bottom:8%;width:34%;aspect-ratio:9/16;border-radius:24px;overflow:hidden;border:4px solid #fff;box-shadow:0 12px 40px rgba(0,0,0,.45)}
.pip-frame video{width:100%;height:100%;object-fit:cover}
.panel-frame{position:absolute;left:6%;bottom:8%;width:46%;aspect-ratio:16/10;border-radius:20px;overflow:hidden;border:4px solid #fff;box-shadow:0 12px 40px rgba(0,0,0,.45)}
.panel-frame video{width:100%;height:100%;object-fit:cover}
.split-frame{position:absolute;right:0;top:0;bottom:0;width:52%}
.split-frame video{width:100%;height:100%;object-fit:cover}
.split-panel{position:absolute;left:0;top:0;bottom:0;width:48%;background:` + brandGround + `;display:flex;align-items:center;justify-content:center;padding:6%}
.caption-band{position:absolute;top:auto;left:8%;right:8%;bottom:12%;background:rgba(0,0,0,.55);border-radius:16px;padding:4% 5%;backdrop-filter:blur(6px)}
`

// sceneBody emits the inner HTML for a scene. durW is canvas width used to
// scale type sizes.
func sceneBody(s ir.Scene, durW, durH int) string {
	switch s.Kind {
	case ir.SceneFootage:
		return footageBody(s, durW, durH)
	case ir.SceneComposite:
		return compositeBody(s, durW, durH)
	default:
		return cardBody(s, durW, durH)
	}
}

// footageBody renders a <video> clip trimmed via data-media-start and
// retimed via data-playback-rate. Layout picks the frame treatment.
func footageBody(s ir.Scene, durW, durH int) string {
	d := sceneDur(s)
	layout := s.Layout
	if layout == "" {
		layout = ir.LayoutFull
	}
	vid := fmt.Sprintf(`<video id="footage" class="clip" src="assets/footage.mp4" data-start="0" data-duration="%s" data-media-start="%s" data-playback-rate="%s" muted playsinline></video>`,
		fnum(d), fnum(s.In), fnum(speedOf(s)))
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
func compositeBody(s ir.Scene, durW, durH int) string {
	d := sceneDur(s)
	vid := fmt.Sprintf(`<video id="footage" class="clip" src="assets/footage.mp4" data-start="0" data-duration="%s" data-media-start="%s" data-playback-rate="%s" muted playsinline style="object-fit:cover"></video>`,
		fnum(d), fnum(s.In), fnum(speedOf(s)))
	text := s.Text
	if text == "" && len(s.Items) > 0 {
		text = strings.Join(s.Items, "  •  ")
	}
	if text == "" {
		return vid
	}
	return vid + fmt.Sprintf(`<div class="caption-band clip" id="band" data-start="0.2" data-duration="%s"><div class="card-title" id="band-text">%s</div></div>`,
		fnum(d-0.4), html.EscapeString(text))
}

// cardBody dispatches on component id; unknown components degrade to a
// generic text card so content is never silently dropped.
func cardBody(s ir.Scene, durW, durH int) string {
	title := s.Text
	if title == "" && len(s.Items) > 0 {
		title = s.Items[0]
	}
	items := s.Items
	if title != "" && len(items) > 0 && items[0] == title {
		items = items[1:]
	}
	switch s.Component {
	case "list_card", "checklist":
		return listCard(title, items, durW)
	case "quote_card", "quote":
		return quoteCard(title, items, durW)
	case "title_card", "end_card":
		return titleCard(title, items, durW, s.Component == "end_card")
	default:
		return textCard(title, items, durW)
	}
}

func textCard(title string, items []string, durW int) string {
	var b strings.Builder
	b.WriteString(`<div class="card-wrap"><div class="accent-bar" id="cb-bar"></div>`)
	b.WriteString(fmt.Sprintf(`<div class="card-title" id="cb-title" style="font-size:%dpx">%s</div>`, titleSize(durW), html.EscapeString(title)))
	for i, it := range items {
		b.WriteString(fmt.Sprintf(`<div class="card-sub" id="cb-sub-%d" style="margin-top:%s">%s</div>`, i, pct(float64(3+i)), html.EscapeString(it)))
	}
	b.WriteString(`</div>`)
	return b.String()
}

func listCard(title string, items []string, durW int) string {
	var b strings.Builder
	b.WriteString(`<div class="card-wrap" style="align-items:flex-start;left:12%;right:12%">`)
	if title != "" {
		b.WriteString(fmt.Sprintf(`<div class="card-title" id="lc-title" style="font-size:%dpx;align-self:center">%s</div>`, titleSize(durW)*3/4, html.EscapeString(title)))
	}
	b.WriteString(`<div class="card-items">`)
	for i, it := range items {
		b.WriteString(fmt.Sprintf(`<div class="card-item" id="lc-item-%d"><span class="tick">✓</span><span>%s</span></div>`, i, html.EscapeString(it)))
	}
	b.WriteString(`</div></div>`)
	return b.String()
}

func quoteCard(title string, items []string, durW int) string {
	attr := ""
	if len(items) > 0 {
		attr = fmt.Sprintf(`<div class="card-sub" id="qc-attr" style="font-style:italic">— %s</div>`, html.EscapeString(items[0]))
	}
	return fmt.Sprintf(`<div class="card-wrap"><div class="card-title" id="qc-quote" style="font-size:%dpx;font-weight:600;font-style:italic;text-transform:none;line-height:1.3">“%s”</div>%s</div>`,
		titleSize(durW)*4/5, html.EscapeString(title), attr)
}

func titleCard(title string, items []string, durW int, end bool) string {
	sub := ""
	if len(items) > 0 {
		sub = fmt.Sprintf(`<div class="card-sub" id="tc-sub">%s</div>`, html.EscapeString(items[0]))
	}
	label := "TITLE"
	if end {
		label = "END"
	}
	return fmt.Sprintf(`<div class="card-wrap"><div class="card-sub" id="tc-label" style="letter-spacing:.35em;font-size:%dpx;color:%s">%s</div><div class="card-title" id="tc-title" style="font-size:%dpx">%s</div>%s</div>`,
		titleSize(durW)/4, brandAccent, label, titleSize(durW)*5/4, html.EscapeString(title), sub)
}

// sceneJS builds the GSAP timeline. Kinetic but restrained: content arrives,
// holds, and leaves — motion performs, never breathes.
func sceneJS(s ir.Scene) string {
	if s.Kind == ir.SceneFootage || s.Kind == ir.SceneComposite {
		return `const tl=gsap.timeline({paused:true});`
	}
	d := sceneDur(s)
	enter := minf(0.5, d*0.25)
	var b strings.Builder
	b.WriteString(`const tl=gsap.timeline({paused:true});`)
	for _, sel := range entranceSelectors(s) {
		b.WriteString(fmt.Sprintf(`tl.fromTo("%s",{opacity:0,y:26},{opacity:1,y:0,duration:%s,ease:"power3.out"},0.15);`, sel, fnum(enter)))
	}
	return b.String()
}

func entranceSelectors(s ir.Scene) []string {
	switch s.Component {
	case "list_card", "checklist":
		var sels []string
		if s.Text != "" || len(s.Items) > 0 {
			sels = append(sels, "#lc-title")
		}
		for i := range s.Items {
			sels = append(sels, fmt.Sprintf("#lc-item-%d", i))
		}
		return sels
	case "quote_card", "quote":
		sels := []string{"#qc-quote"}
		if len(s.Items) > 0 {
			sels = append(sels, "#qc-attr")
		}
		return sels
	case "title_card", "end_card":
		sels := []string{"#tc-label", "#tc-title"}
		if len(s.Items) > 0 {
			sels = append(sels, "#tc-sub")
		}
		return sels
	default:
		sels := []string{"#cb-bar", "#cb-title"}
		for i := range s.Items {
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

// titleSize scales headline type to canvas width (~5.2% of width, capped).
func titleSize(w int) int {
	sz := w * 52 / 1000
	if sz < 40 {
		sz = 40
	}
	if sz > 120 {
		sz = 120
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
