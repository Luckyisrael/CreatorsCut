package analyze

import (
	"fmt"
	"strings"

	"creatorscut/pkg/facts"
)

// detectTakes finds repeated phrases — the signature of a retake. A
// speaker who flubs a line usually repeats the same words within a short
// window. We normalize words, look for duplicate 4-grams, and emit Take
// records: the earlier occurrence scores higher (first read is usually
// the intended one), repeats get flagged.
func detectTakes(f *facts.Facts) []facts.Take {
	words := f.Transcript.Words
	if len(words) < 8 {
		return nil
	}

	type hit struct {
		startIdx, endIdx int
	}
	const ngram = 4
	const windowSec = 30.0
	seen := map[string][]hit{}

	for i := 0; i+ngram <= len(words); i++ {
		key := ngramKey(words[i : i+ngram])
		if key == "" {
			continue
		}
		seen[key] = append(seen[key], hit{i, i + ngram})
	}

	var takes []facts.Take
	used := map[int]bool{}
	for _, hits := range seen {
		if len(hits) < 2 {
			continue
		}
		// Only flag pairs close in time (a real retake, not a callback
		// to an earlier point minutes later).
		for i := 0; i+1 < len(hits); i++ {
			a, b := hits[i], hits[i+1]
			if used[a.startIdx] || used[b.startIdx] {
				continue
			}
			ta := words[a.startIdx].Start
			tb := words[b.startIdx].Start
			if tb-ta > windowSec {
				continue
			}
			endB := words[min(b.endIdx, len(words)-1)].End
			takes = append(takes,
				facts.Take{
					ID:    takeID(ta, tb),
					Start: ta, End: words[min(a.endIdx, len(words)-1)].End,
					Score: 0.9, Reason: "first read of repeated phrase",
				},
				facts.Take{
					ID:    takeID(tb, ta),
					Start: tb, End: endB,
					Score: 0.4, Flags: []string{"retake"},
					Reason: "repeat of earlier phrase",
				})
			used[a.startIdx], used[b.startIdx] = true, true
		}
	}
	return takes
}

func ngramKey(ws []facts.Word) string {
	var b strings.Builder
	for _, w := range ws {
		t := strings.ToLower(strings.Trim(w.Text, ".,!?;:'\""))
		if t == "" {
			return ""
		}
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(t)
	}
	return b.String()
}

func takeID(a, b float64) string {
	return fmt.Sprintf("take_%.1f_%.1f", a, b)
}

// wordsToVoice groups transcript words into speech intervals, bridging
// gaps under 0.5s — whisper timings are the most reliable speech signal
// when available.
func wordsToVoice(words []facts.Word) []facts.Interval {
	var out []facts.Interval
	for _, w := range words {
		if len(out) > 0 && w.Start-out[len(out)-1].End < 0.5 {
			out[len(out)-1].End = w.End
		} else {
			out = append(out, facts.Interval{Start: w.Start, End: w.End})
		}
	}
	return out
}

// detectFillers flags hesitation words so the planner can cut segment
// ranges around them. Conservative set: only unambiguous fillers —
// "like" and friends are speech, not noise, in most deliveries.
func detectFillers(words []facts.Word) []facts.Interval {
	fillers := map[string]bool{"um": true, "uh": true, "umm": true, "uhm": true, "uhh": true, "eh": true, "mm": true}
	var out []facts.Interval
	for _, w := range words {
		t := strings.ToLower(strings.Trim(w.Text, ".,!?;:\""))
		if fillers[t] && w.End > w.Start {
			out = append(out, facts.Interval{Start: w.Start, End: w.End})
		}
	}
	return out
}
