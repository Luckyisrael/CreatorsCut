// Package media wraps ffprobe/ffmpeg invocations shared by all workers.
// Binaries are located via FFMPEG_PATH/FFPROBE_PATH env vars, falling back
// to PATH. Stdlib only — workers shell out, they don't link.
package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// Resolved lazily: .env loading happens in main(), after package init.
func ffmpegBin() string  { return envOr("FFMPEG_PATH", "ffmpeg") }
func ffprobeBin() string { return envOr("FFPROBE_PATH", "ffprobe") }

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// FFmpegBin / FFprobeBin expose resolved binary paths for workers that need
// raw exec access (filter-graph stderr parsing).
func FFmpegBin() string  { return ffmpegBin() }
func FFprobeBin() string { return ffprobeBin() }

// Probe is the subset of ffprobe output workers need.
type Probe struct {
	Duration   float64 `json:"duration"`
	FPS        float64 `json:"fps"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	HasAudio   bool    `json:"has_audio"`
	VideoCodec string  `json:"video_codec"`
	AudioCodec string  `json:"audio_codec"`
}

type probeJSON struct {
	Streams []struct {
		CodecType    string `json:"codec_type"`
		CodecName    string `json:"codec_name"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		AvgFrameRate string `json:"avg_frame_rate"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

// FFProbe returns media metadata for path. ctx bounds the call.
func FFProbe(ctx context.Context, path string) (*Probe, error) {
	ctx, cancel := withDefaultTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobeBin(), "-v", "error",
		"-print_format", "json", "-show_format", "-show_streams", path).Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe %s: %w", path, err)
	}
	var pj probeJSON
	if err := json.Unmarshal(out, &pj); err != nil {
		return nil, fmt.Errorf("ffprobe parse %s: %w", path, err)
	}
	p := &Probe{}
	// ffprobe reports format.duration as decimal seconds, not HH:MM:SS.
	if d, err := strconv.ParseFloat(pj.Format.Duration, 64); err == nil {
		p.Duration = d
	}
	for _, s := range pj.Streams {
		switch s.CodecType {
		case "video":
			if p.Width == 0 {
				p.Width, p.Height = s.Width, s.Height
				p.VideoCodec = s.CodecName
				p.FPS = parseRate(s.AvgFrameRate)
			}
		case "audio":
			p.HasAudio = true
			p.AudioCodec = s.CodecName
		}
	}
	if p.Duration <= 0 {
		return nil, errors.New("ffprobe: no duration found")
	}
	return p, nil
}

func parseRate(s string) float64 {
	var n, d int
	if _, err := fmt.Sscanf(s, "%d/%d", &n, &d); err != nil || d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}

// RunFFmpeg executes ffmpeg with args. Stderr is captured for error context.
// Applies a default 10-minute timeout when ctx has no deadline.
func RunFFmpeg(ctx context.Context, args ...string) error {
	ctx, cancel := withDefaultTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpegBin(), args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg: %w\n%s", err, tail(string(out), 2000))
	}
	return nil
}

// ExtractFrame writes a JPEG frame at t seconds.
func ExtractFrame(ctx context.Context, src, dst string, t float64) error {
	return RunFFmpeg(ctx, "-y", "-ss", fmt.Sprintf("%.3f", t), "-i", src,
		"-frames:v", "1", "-q:v", "3", dst)
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func withDefaultTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}

// DefaultTimeout bounds a single ffmpeg/ffprobe invocation.
func WithTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, d)
}

// ArtifactPath builds a storage-style artifact key.
func ArtifactPath(projectID, name string) string {
	return filepath.ToSlash(filepath.Join("projects", projectID, name))
}
