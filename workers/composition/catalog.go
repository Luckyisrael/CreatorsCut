package composition

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"strings"

	"creatorscut/pkg/ir"
)

// The card catalog is data, not code: each component is an HTML template in
// catalog/ selected by canonical name. Adding a look means adding a file —
// no renderer changes. Unknown components degrade to text_card so content
// is never silently dropped.
//
//go:embed catalog/*.html
var catalogFS embed.FS

// cardData is what templates see. W is the canvas width in px; U(n) returns
// n/1000 of the width (permille sizing), TS(f) scales the headline size.
type cardData struct {
	Title  string
	Items  []string
	Words  []string // typed_card only: Title split on whitespace
	End    bool     // title/end card variant
	Accent string
	W      int
	// diagram_card / chat_card / compare_card / mockup_card extras.
	IconSVG   template.HTML
	Lines     []chatLine
	Highlight int
	CmpDur    string
	CmpAIn    string
	CmpBIn    string
	CmpALabel string
	CmpBLabel string
}

type chatLine struct {
	Role string // "user" | "bot"
	Text string
}

func (d cardData) U(n int) int      { return d.W * n / 1000 }
func (d cardData) TS(f float64) int { return int(float64(titleSize(d.W)) * f) }

var cardFuncs = template.FuncMap{
	"inc":  func(i int) int { return i + 1 },
	"last": func(i int, words []string) bool { return i == len(words)-1 },
}

var cardTemplates = func() map[string]*template.Template {
	m := map[string]*template.Template{}
	entries, err := catalogFS.ReadDir("catalog")
	if err != nil {
		return m
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".html")
		src, err := catalogFS.ReadFile("catalog/" + e.Name())
		if err != nil {
			continue
		}
		tpl, err := template.New(name).Funcs(cardFuncs).Parse(string(src))
		if err == nil {
			m[name] = tpl
		}
	}
	return m
}()

// cardTemplateName resolves a canonical component to its template file
// stem. end_card shares title_card's template; anything without a file
// falls back to text_card. entranceSelectors MUST key on the same
// resolution — selectors that don't match rendered ids silently kill
// entrances (this exact bug shipped once).
func cardTemplateName(component string) string {
	if component == "end_card" {
		return "title_card"
	}
	if _, ok := cardTemplates[component]; ok {
		return component
	}
	return "text_card"
}

// cardBody renders the scene's component template. durW/durH are canvas px.
func cardBody(s ir.Scene, durW, durH int, kit BrandKit) string {
	title, items := cardParts(s)
	component := ir.CanonicalComponent(s.Component)
	tpl := cardTemplates[cardTemplateName(component)]
	if tpl == nil {
		return fmt.Sprintf(`<div class="card-wrap"><div class="card-title">%s</div></div>`, title)
	}
	d := cardData{
		Title:  title,
		Items:  items,
		Words:  strings.Fields(title),
		End:    component == "end_card",
		Accent: kit.Accent,
		W:      durW,
	}
	switch component {
	case "diagram_card":
		d.IconSVG = template.HTML(iconSVG(paramString(s.Params, "icon", "chart")))
	case "chat_card":
		d.Lines = parseChatLines(items)
	case "mockup_card":
		d.Highlight = int(paramFloat(s.Params, "highlight", -1))
	case "compare_card":
		d.CmpDur = fnum(sceneDur(s))
		d.CmpAIn = fnum(paramFloat(s.Params, "a_in", s.In))
		d.CmpBIn = fnum(paramFloat(s.Params, "b_in", s.In))
		d.CmpALabel = paramString(s.Params, "a_label", "A")
		d.CmpBLabel = paramString(s.Params, "b_label", "B")
	}
	var b bytes.Buffer
	if err := tpl.Execute(&b, d); err != nil {
		return fmt.Sprintf(`<div class="card-wrap"><div class="card-title">%s</div></div>`, title)
	}
	return b.String()
}

// paramString/paramFloat read typed values out of scene params (JSON
// numbers decode as float64). Missing keys return the fallback.
func paramString(m map[string]any, key, fallback string) string {
	if v, ok := m[key].(string); ok && v != "" {
		return v
	}
	return fallback
}

func paramFloat(m map[string]any, key string, fallback float64) float64 {
	if v, ok := m[key].(float64); ok {
		return v
	}
	return fallback
}

// parseChatLines splits items into chat bubbles: "u:" prefixes the user
// side, "b:" (or no prefix) the other side.
func parseChatLines(items []string) []chatLine {
	lines := make([]chatLine, 0, len(items))
	for _, it := range items {
		role, text := "bot", it
		if strings.HasPrefix(it, "u:") {
			role, text = "user", strings.TrimSpace(strings.TrimPrefix(it, "u:"))
		} else if strings.HasPrefix(it, "b:") {
			text = strings.TrimSpace(strings.TrimPrefix(it, "b:"))
		}
		lines = append(lines, chatLine{Role: role, Text: text})
	}
	return lines
}
