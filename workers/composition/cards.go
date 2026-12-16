package composition

import (
	"creatorscut/pkg/ir"
)

// cardCSS extends baseCSS with the wider component catalog. Font sizes
// stay inline per canvas width (templates size via cardData.U/TS).
const cardCSSRaw = `
.stat-wrap{display:flex;flex-direction:column;align-items:center;gap:2%}
.stat-num{font-weight:900;letter-spacing:-0.04em;line-height:1;color:__ACCENT__}
.stat-label{font-weight:700;text-transform:uppercase;letter-spacing:.08em;text-align:center;max-width:80%}
.step-row{display:flex;align-items:flex-start;gap:4%;width:100%;max-width:78%}
.step-num{flex:none;border-radius:50%;background:__ACCENT__;color:#fff;display:flex;align-items:center;justify-content:center;font-weight:800}
.step-text{font-weight:600;line-height:1.3;padding-top:12px}
.pill-row{display:flex;flex-wrap:wrap;gap:3%;justify-content:center;max-width:86%}
.pill{background:#fff;color:#111;border-radius:999px;font-weight:800;letter-spacing:.04em;text-transform:uppercase;box-shadow:0 8px 24px rgba(0,0,0,.25)}
.typed-line{font-size:56px;font-weight:700;line-height:1.25;text-align:center;max-width:84%;text-transform:none}
.typed-w{opacity:0;display:inline-block}
.caret{display:inline-block;width:.55em;height:1em;background:__ACCENT__;vertical-align:-.12em;margin-left:.08em}
`

func cardCSSFor(kit BrandKit) string { return kitCSS(cardCSSRaw, kit) }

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
