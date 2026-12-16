package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// BeatTimes runs `hyperframes beats` on an audio file and returns the beat
// positions in seconds (empty slice when the file has no detectable grid).
// Requires ffmpeg/ffprobe — supplied via CLIEnv's HYPERFRAMES_FF*_PATH.
func BeatTimes(ctx context.Context, audioPath string) ([]float64, error) {
	if audioPath == "" {
		return nil, fmt.Errorf("beats: empty path")
	}
	bin := envOr("HYPERFRAMES_BIN", "npx")
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--yes", "hyperframes@"+HFVersion,
		"beats", audioPath, "--json")
	cmd.Env = CLIEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		tail := string(out)
		if len(tail) > 1200 {
			tail = tail[len(tail)-1200:]
		}
		return nil, fmt.Errorf("hyperframes beats: %w\n%s", err, tail)
	}
	var res struct {
		OK        bool      `json:"ok"`
		BeatTimes []float64 `json:"beatTimes"`
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "{") {
			if err := json.Unmarshal([]byte(line), &res); err == nil && res.OK {
				return res.BeatTimes, nil
			}
		}
	}
	// Pretty-printed JSON spans multiple lines — try the whole output.
	if err := json.Unmarshal(out, &res); err == nil && res.OK {
		return res.BeatTimes, nil
	}
	return nil, fmt.Errorf("hyperframes beats: no beat data in output")
}
