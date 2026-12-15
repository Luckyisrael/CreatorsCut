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
// Hero style for callouts. All times already mapped to output timeline.
func buildASS(plan *ir.Plan, facts *facts.Facts, timeMap func(float64) (float64, bool)) (string, error) {
	var b strings.Builder
	b.WriteString("[Script Info]\nScriptType: v4.00+\nPlayResX: 1080\nPlayResY: 1920\n\n")
	b.WriteString("[V4+ Styles]\n")
	b.WriteString("Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	b.WriteString("Style: Default,DejaVu Sans,58,&H00FFFFFF,&H000000FF,&H00000000,&H80000000,-1,0,0,0,100,100,0,0,1,3,0,2,60,60,180,1\n")
	b.WriteString("Style: Hero,DejaVu Sans,72,&H0000FFFF,&H000000FF,&H00000000,&H80000000,-1,0,0,0,100,100,0,0,1,4,0,8,60,60,420,1\n\n")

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
	for _, ov := range plan.Overlays {
		if ov.Type != ir.OverlayCallout && ov.Type != ir.OverlayHeroText {
			continue
		}
		s, ok1 := timeMap(ov.At)
		end := ov.At + ov.Dur
		if end == 0 {
			end = ov.At + 1.5
		}
		e, ok2 := timeMap(end)
		if !ok1 || !ok2 || e <= s {
			continue
		}
		fmt.Fprintf(&b, "Dialogue: 1,%s,%s,Hero,,0,0,0,,%s\n",
			assTime(s), assTime(e), escapeASS(strings.ToUpper(ov.Text)))
	}
	return b.String(), nil
}
