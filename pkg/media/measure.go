package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"creatorscut/pkg/facts"
)

// hfJSON runs a `hyperframes <args> --json` command and returns stdout.
// Media paths are resolved to absolute — the CLI rejects relative ones.
func hfJSON(ctx context.Context, args ...string) ([]byte, error) {
	bin := envOr("HYPERFRAMES_BIN", "npx")
	if ctx == nil {
		ctx = context.Background()
	}
	full := append([]string{"--yes", "hyperframes@" + HFVersion}, args...)
	full = append(full, "--json")
	for i, a := range full {
		if strings.HasSuffix(a, ".mp4") || strings.HasSuffix(a, ".mov") ||
			strings.HasSuffix(a, ".webm") || strings.HasSuffix(a, ".wav") ||
			strings.HasSuffix(a, ".mp3") {
			if abs, err := filepath.Abs(a); err == nil {
				full[i] = abs
			}
		}
	}
	cmd := exec.CommandContext(ctx, bin, full...)
	cmd.Env = CLIEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		tail := string(out)
		if len(tail) > 1200 {
			tail = tail[len(tail)-1200:]
		}
		return nil, fmt.Errorf("hyperframes %s: %w\n%s", args[0], err, tail)
	}
	return out, nil
}

// hfParse extracts the report object from mixed log+JSON output: prefers
// the first brace-matched {...} carrying a top-level "ok" field; falls back
// to the first parseable object (audio reports have no "ok").
func hfParse(out []byte, v any) error {
	text := string(out)
	var fallback string
	for i := 0; i < len(text); i++ {
		if text[i] != '{' {
			continue
		}
		e := jsonEndAt(text, i)
		if e < 0 {
			continue
		}
		slice := text[i:e]
		var probe map[string]any
		if err := json.Unmarshal([]byte(slice), &probe); err != nil {
			continue
		}
		if _, has := probe["ok"]; has {
			return json.Unmarshal([]byte(slice), v)
		}
		if fallback == "" && len(probe) > 0 {
			fallback = slice
		}
	}
	if fallback != "" {
		return json.Unmarshal([]byte(fallback), v)
	}
	return fmt.Errorf("hyperframes: no parseable JSON in output")
}

// jsonEndAt brace-matches a JSON object starting at '{' (string-aware).
func jsonEndAt(s string, start int) int {
	depth := 0
	inStr := false
	esc := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inStr {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

// MeasureCuts returns shot boundaries and per-shot intervals from
// `hyperframes measure cuts` (frame-diff based; catches jump cuts and
// punch-ins that ffmpeg's scene score misses).
func MeasureCuts(ctx context.Context, video string) ([]facts.ShotSeg, []facts.CutPoint, error) {
	out, err := hfJSON(ctx, "measure", "cuts", video)
	if err != nil {
		return nil, nil, err
	}
	var r struct {
		OK   bool `json:"ok"`
		Cuts []struct {
			T      float64 `json:"t"`
			Change float64 `json:"change"`
		} `json:"cuts"`
		Shots []struct {
			Start     float64 `json:"start"`
			End       float64 `json:"end"`
			Continues int     `json:"continues"`
		} `json:"shots"`
	}
	if err := hfParse(out, &r); err != nil {
		return nil, nil, err
	}
	if !r.OK {
		return nil, nil, fmt.Errorf("measure cuts: not ok")
	}
	shots := make([]facts.ShotSeg, 0, len(r.Shots))
	for _, s := range r.Shots {
		shots = append(shots, facts.ShotSeg{Interval: facts.Interval{Start: s.Start, End: s.End}, Continues: s.Continues})
	}
	cuts := make([]facts.CutPoint, 0, len(r.Cuts))
	for _, c := range r.Cuts {
		cuts = append(cuts, facts.CutPoint{T: c.T, Change: c.Change})
	}
	return shots, cuts, nil
}

// MeasureLook returns frame look statistics from `hyperframes measure look`.
func MeasureLook(ctx context.Context, video string) (*facts.LookStats, error) {
	out, err := hfJSON(ctx, "measure", "look", video)
	if err != nil {
		return nil, err
	}
	var r struct {
		OK         bool    `json:"ok"`
		Luma       float64 `json:"luma"`
		Contrast   float64 `json:"contrast"`
		Saturation float64 `json:"saturation"`
		BwShare    float64 `json:"bw_share"`
		Warmth     float64 `json:"warmth"`
	}
	if err := hfParse(out, &r); err != nil {
		return nil, err
	}
	if !r.OK {
		return nil, fmt.Errorf("measure look: not ok")
	}
	return &facts.LookStats{Luma: r.Luma, Contrast: r.Contrast, Saturation: r.Saturation,
		BwShare: r.BwShare, Warmth: r.Warmth}, nil
}

// OnsetTimes returns detected audio onset times (seconds) from
// `hyperframes audio --only onsets` — transients useful for SFX placement
// and beat-aware cutting. Capped at max events.
func OnsetTimes(ctx context.Context, video string, max int) ([]float64, error) {
	out, err := hfJSON(ctx, "audio", video, "--only", "onsets")
	if err != nil {
		return nil, err
	}
	var r struct {
		Items []struct {
			Onsets struct {
				Events []struct {
					T        float64 `json:"t"`
					Strength float64 `json:"strength"`
				} `json:"events"`
			} `json:"onsets"`
		} `json:"items"`
	}
	if err := hfParse(out, &r); err != nil {
		return nil, err
	}
	if len(r.Items) == 0 {
		return nil, nil
	}
	events := r.Items[0].Onsets.Events
	if max > 0 && len(events) > max {
		events = events[:max]
	}
	times := make([]float64, 0, len(events))
	for _, e := range events {
		times = append(times, e.T)
	}
	return times, nil
}
