package analyze

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"

	"creatorscut/pkg/facts"
)

// sidecarJSON mirrors media_analyze.py output.
type sidecarJSON struct {
	Voice []facts.Interval `json:"voice"`
	Face  struct {
		FPS     float64            `json:"fps"`
		Samples []facts.FaceSample `json:"samples"`
	} `json:"face"`
}

// runSidecar invokes the python media-analysis sidecar (VAD + face track)
// and merges results into facts. Skipped when SIDECAR_PYTHON is unset.
func (s *Stage) runSidecar(ctx context.Context, video, wav string, f *facts.Facts) error {
	py := os.Getenv("SIDECAR_PYTHON")
	if py == "" {
		return nil
	}
	script := os.Getenv("SIDECAR_SCRIPT")
	if script == "" {
		script = "sidecars/analyze/media_analyze.py"
	}
	models := os.Getenv("SIDECAR_MODELS")
	if models == "" {
		models = "sidecars/models"
	}

	out := filepath.Join(s.WorkDir, "sidecar.json")
	args := []string{script, video, wav, out, models}
	cmd := exec.CommandContext(ctx, py, args...)
	if combined, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("media sidecar: %w\n%s", err, tailStr(string(combined), 1500))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return fmt.Errorf("read sidecar output: %w", err)
	}
	var sj sidecarJSON
	if err := json.Unmarshal(data, &sj); err != nil {
		return fmt.Errorf("parse sidecar output: %w", err)
	}

	// VAD refines voice activity but is trigger-happy on short files —
	// keep it as a parallel signal; analyze.go unions it with transcript
	// word timings for the final voice map.
	if len(sj.Voice) > 0 {
		f.Voice = mergeIntervals(f.Voice, sj.Voice)
	}
	if len(sj.Face.Samples) > 0 {
		f.Face = facts.FaceTrack{FPS: sj.Face.FPS, Samples: sj.Face.Samples}
	}
	return nil
}

// mergeIntervals unions two interval sets, bridging gaps under 0.4s.
func mergeIntervals(a, b []facts.Interval) []facts.Interval {
	all := append(append([]facts.Interval{}, a...), b...)
	if len(all) == 0 {
		return nil
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Start < all[j].Start })
	out := []facts.Interval{all[0]}
	for _, iv := range all[1:] {
		last := &out[len(out)-1]
		if iv.Start-last.End < 0.4 {
			if iv.End > last.End {
				last.End = iv.End
			}
		} else {
			out = append(out, iv)
		}
	}
	return out
}
