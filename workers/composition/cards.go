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
.diagram-icon{width:30%;margin-bottom:3%}
.diagram-icon svg{width:100%;height:auto;display:block}
.wbar{transform-box:fill-box;transform-origin:50% 100%}
.chat-wrap{position:absolute;inset:0;display:flex;flex-direction:column;justify-content:center;padding:8% 18%}
.bub{max-width:78%;padding:.22em .4em;border-radius:.45em;font-size:.34em;font-weight:600;line-height:1.3;margin-top:3%;box-shadow:0 10px 28px rgba(0,0,0,.18)}
.bub-user{align-self:flex-end;background:__ACCENT__;color:#fff}
.bub-bot{align-self:flex-start;background:#fff;color:#171410}
.slam-wrap{position:absolute;inset:0;display:flex;align-items:center;justify-content:center;flex-wrap:wrap;gap:.18em;padding:8%;font-weight:900;text-transform:uppercase;letter-spacing:-.02em;line-height:1.05;text-align:center}
.slam-w{display:inline-block;background:rgba(10,10,10,.68);border-radius:.3em;padding:.08em .3em;box-decoration-break:clone;-webkit-box-decoration-break:clone}
.compare-wrap{height:100%;display:flex;flex-direction:column;justify-content:center;padding:6% 18%}
.cmp-row{display:flex;gap:4%;margin-top:5%}
.cmp-panel{flex:1;position:relative}
.cmp-vid{position:relative;width:100%;aspect-ratio:3/4;object-fit:cover;border-radius:20px;border:4px solid #fff;background:#000}
.cmp-cap{text-align:center;font-weight:700;font-size:.30em;margin-top:4%;text-transform:uppercase;letter-spacing:.08em}
.mock-phone{width:60%;background:#fff;color:#171410;border-radius:38px;border:3px solid rgba(0,0,0,.18);box-shadow:0 24px 60px rgba(0,0,0,.35);padding:5% 4%;display:flex;flex-direction:column;gap:3%}
.mock-title{font-weight:800;font-size:.34em;text-transform:uppercase;letter-spacing:.06em;text-align:center;margin-bottom:4%}
.mock-row{padding:3.5% 4%;border-radius:14px;background:#f3efe6;font-size:.30em;font-weight:600}
.mock-hl{outline:4px solid __ACCENT__;outline-offset:2px}
.composite-overlay .slam-wrap{flex-direction:column;flex-wrap:nowrap;justify-content:flex-end;align-items:flex-end;padding:8%;padding-bottom:12%;font-size:.58em !important}
.composite-overlay .stat-num{background:rgba(10,10,10,.82);border-radius:.25em;padding:.04em .22em}
.composite-overlay .stat-label{background:rgba(10,10,10,.82);border-radius:.4em;padding:.15em .5em}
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
