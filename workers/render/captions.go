package render

import (
	"fmt"
	"strings"
	"time"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
)

// assTime formats seconds as ASS timestamp H:MM:SS.cc.
func assTime(t float64) string {
	if t < 0 {
		t = 0
	}
	d := time.Duration(t * float64(time.Second))
	cs := d / time.Millisecond % 1000 / 10
	return fmt.Sprintf("%d:%02d:%02d.%02d",
		d/time.Hour, d/time.Minute%60, d/time.Second%60, cs)
}

// escapeASS neutralizes ASS override-block characters in text.
func escapeASS(s string) string {
	r := strings.NewReplacer("{", "(", "}", ")", "\n", " ")
	return r.Replace(s)
}

// wordCues groups transcript words into caption cues: break on pauses
// >0.45s, line length >42 chars, or 1.8s duration.
type cue struct {
	Start, End float64
	Text       string
}

func wordCues(words []facts.Word) []cue {
	var cues []cue
	var b strings.Builder
	start, lastEnd := 0.0, 0.0
	flush := func(end float64) {
		if b.Len() > 0 {
			cues = append(cues, cue{Start: start, End: end, Text: strings.TrimSpace(b.String())})
			b.Reset()
		}
	}
	for _, w := range words {
		if b.Len() > 0 {
			gap := w.Start - lastEnd
			if gap > 0.45 || w.Start-start > 1.8 || len(b.String())+len(w.Text) > 42 {
				flush(lastEnd)
				start = w.Start
			}
		} else {
			start = w.Start
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(w.Text)
		lastEnd = w.End
	}
	flush(lastEnd)
	return cues
}

// buildASS emits a minimal ASS subtitle file: Default style for captions,
// Hero style for callouts. Caption times are mapped to output timeline;
// overlay times are already output-timeline. width/height are the output
// frame dims so PlayRes margins land correctly on any aspect.
func buildASS(plan *ir.Plan, facts *facts.Facts, timeMap func(float64) (float64, bool), width, height int) (string, error) {
	var b strings.Builder
	capID := "clean"
	if plan.Captions != nil && plan.Captions.Style != "" {
		capID = plan.Captions.Style
	}
	b.WriteString(assHeader(capID, width, height))

	b.WriteString("[Events]\n")
	b.WriteString("Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")

	if plan.Captions != nil {
		for _, c := range wordCues(facts.Transcript.Words) {
			s, ok1 := timeMap(c.Start)
			e, ok2 := timeMap(c.End)
			if !ok1 || !ok2 || e <= s {
				continue
			}
			fmt.Fprintf(&b, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s\n",
				assTime(s), assTime(e), escapeASS(c.Text))
		}
	}
	// Overlay At is already output-timeline seconds — no timeMap needed.
	for _, ov := range plan.Overlays {
		style, ok := overlayASSStyle[ov.Type]
		if !ok || ov.Text == "" {
			continue // asset-backed types (pip/broll/meme) not yet rendered
		}
		end := ov.At + ov.Dur
		if ov.Dur <= 0 {
			end = ov.At + 1.5
		}
		text := ov.Text
		if style == "Hero" {
			text = strings.ToUpper(text)
		}
		fmt.Fprintf(&b, "Dialogue: 1,%s,%s,%s,,0,0,0,,%s\n",
			assTime(ov.At), assTime(end), style, escapeASS(text))
	}
	return b.String(), nil
}

// overlayASSStyle maps plan overlay types to ASS style names. Types absent
// here need assets the ffmpeg path can't composite yet.
var overlayASSStyle = map[string]string{
	ir.OverlayHeroText:   "Hero",
	ir.OverlayCallout:    "Hero",
	ir.OverlayLowerThird: "LowerThird",
	ir.OverlayTitleCard:  "TitleCard",
	ir.OverlayEndCard:    "EndCard",
}
