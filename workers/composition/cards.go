package composition

import (
	"fmt"
	"html"
	"strings"

	"creatorscut/pkg/ir"
)

// cardCSS extends baseCSS with the wider component catalog. Font sizes
// stay inline per canvas width.
const cardCSS = `
.stat-wrap{display:flex;flex-direction:column;align-items:center;gap:2%}
.stat-num{font-weight:900;letter-spacing:-0.04em;line-height:1;color:` + brandAccent + `}
.stat-label{font-weight:700;text-transform:uppercase;letter-spacing:.08em;text-align:center;max-width:80%}
.step-row{display:flex;align-items:flex-start;gap:4%;width:100%;max-width:78%}
.step-num{flex:none;border-radius:50%;background:` + brandAccent + `;color:#fff;display:flex;align-items:center;justify-content:center;font-weight:800}
.step-text{font-weight:600;line-height:1.3;padding-top:12px}
.pill-row{display:flex;flex-wrap:wrap;gap:3%;justify-content:center;max-width:86%}
.pill{background:#fff;color:#111;border-radius:999px;font-weight:800;letter-spacing:.04em;text-transform:uppercase;box-shadow:0 8px 24px rgba(0,0,0,.25)}
.typed-line{font-size:56px;font-weight:700;line-height:1.25;text-align:center;max-width:84%;text-transform:none}
.typed-w{opacity:0;display:inline-block}
.caret{display:inline-block;width:.55em;height:1em;background:` + brandAccent + `;vertical-align:-.12em;margin-left:.08em}
`

// cardParts splits a scene into headline + body items: Text wins, else the
// first item is promoted to title and removed from the body.
func cardParts(s ir.Scene) (string, []string) {
	title := s.Text
	items := s.Items
	if title == "" && len(items) > 0 {
		title = items[0]
	}
	if title != "" && len(items) > 0 && items[0] == title {
		items = items[1:]
	}
	return title, items
}

// cardBody dispatches on component id; unknown components degrade to a
// generic text card so content is never silently dropped.
func cardBody(s ir.Scene, durW, durH int) string {
	title, items := cardParts(s)
	switch s.Component {
	case "list_card", "checklist":
		return listCard(title, items, durW)
	case "quote_card", "quote":
		return quoteCard(title, items, durW)
	case "title_card", "end_card":
		return titleCard(title, items, durW, s.Component == "end_card")
	case "stat_card", "stat":
		return statCard(title, items, durW)
	case "steps_card", "steps":
		return stepsCard(title, items, durW)
	case "pills_card", "pills", "framework":
		return pillsCard(title, items, durW)
	case "typed_card", "typed_sentence":
		return typedCard(title, items, durW)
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

// statCard: text is the headline number ("73%"), items[0] the label.
func statCard(title string, items []string, durW int) string {
	label := ""
	if len(items) > 0 {
		label = items[0]
	}
	return fmt.Sprintf(`<div class="card-wrap"><div class="stat-wrap"><div class="stat-num" id="st-num" style="font-size:%dpx">%s</div><div class="stat-label" id="st-label" style="font-size:%dpx">%s</div></div></div>`,
		durW*19/100, html.EscapeString(title), durW*4/100, html.EscapeString(label))
}

// stepsCard: numbered rows — items are the steps, title optional header.
func stepsCard(title string, items []string, durW int) string {
	var b strings.Builder
	b.WriteString(`<div class="card-wrap" style="align-items:flex-start;left:10%;right:10%">`)
	if title != "" {
		b.WriteString(fmt.Sprintf(`<div class="card-title" id="sp-title" style="font-size:%dpx;align-self:center;margin-bottom:6%%">%s</div>`, titleSize(durW)*3/4, html.EscapeString(title)))
	}
	b.WriteString(`<div class="card-items" style="gap:5%">`)
	for i, it := range items {
		b.WriteString(fmt.Sprintf(`<div class="step-row" id="sp-row-%d"><div class="step-num" style="width:%dpx;height:%dpx;font-size:%dpx">%d</div><div class="step-text" style="font-size:%dpx">%s</div></div>`,
			i, durW*6/100, durW*6/100, durW*3/100, i+1, durW*36/1000, html.EscapeString(it)))
	}
	b.WriteString(`</div></div>`)
	return b.String()
}

// pillsCard: items become uppercase pill badges — frameworks, tags, beats.
func pillsCard(title string, items []string, durW int) string {
	var b strings.Builder
	b.WriteString(`<div class="card-wrap">`)
	if title != "" {
		b.WriteString(fmt.Sprintf(`<div class="card-sub" id="pp-title" style="font-size:%dpx;font-weight:700;text-transform:uppercase;letter-spacing:.15em;color:%s;margin-bottom:5%%">%s</div>`,
			titleSize(durW)/3, brandAccent, html.EscapeString(title)))
	}
	b.WriteString(`<div class="pill-row">`)
	for i, it := range items {
		b.WriteString(fmt.Sprintf(`<div class="pill" id="pp-pill-%d" style="padding:%dpx %dpx;font-size:%dpx">%s</div>`,
			i, durW*22/1000, durW*50/1000, durW*32/1000, html.EscapeString(it)))
	}
	b.WriteString(`</div></div>`)
	return b.String()
}

// typedCard: the sentence types itself out — words reveal left-to-right
// with a blinking caret. Deterministic GSAP stagger, seek-safe.
func typedCard(title string, items []string, durW int) string {
	words := strings.Fields(title)
	if len(words) == 0 {
		return textCard(title, items, durW)
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf(`<div class="card-wrap"><div class="typed-line" id="ty-line" style="font-size:%dpx">`, titleSize(durW)*3/4))
	for i, w := range words {
		b.WriteString(fmt.Sprintf(`<span class="typed-w" id="ty-w-%d">%s</span>`, i, html.EscapeString(w)))
		if i < len(words)-1 {
			b.WriteByte(' ')
		}
	}
	b.WriteString(`<span class="caret" id="ty-caret"></span></div>`)
	if len(items) > 0 {
		b.WriteString(fmt.Sprintf(`<div class="card-sub" id="ty-sub" style="margin-top:5%%">%s</div>`, html.EscapeString(items[0])))
	}
	b.WriteString(`</div>`)
	return b.String()
}
