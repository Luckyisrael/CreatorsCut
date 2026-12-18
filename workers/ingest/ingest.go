package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/media"
)

// Stage normalizes uploaded footage into the mezzanine format every
// downstream worker expects: h264 1080p max, 30fps, faststart, stereo AAC.
type Stage struct {
	WorkDir string // local scratch dir for intermediates
}

// Output describes what ingest produced.
type Output struct {
	Mezzanine string      // normalized video path
	Meta      media.Probe // probed source metadata
	FactsMeta facts.Meta  // seed for the facts doc
}

// Run probes src and writes a normalized mezzanine next to it.
func (s *Stage) Run(ctx context.Context, src string) (*Output, error) {
	if src == "" {
		return nil, errors.New("ingest: empty source path")
	}
	probe, err := media.FFProbe(ctx, src)
	if err != nil {
		return nil, fmt.Errorf("ingest probe: %w", err)
	}

	out := &Output{Meta: *probe}
	if needsNormalize(probe) {
		mezz, err := s.normalize(ctx, src, probe)
		if err != nil {
			return nil, err
		}
		out.Mezzanine = mezz
		// Re-probe the mezzanine — downstream trusts these numbers.
		mp, err := media.FFProbe(ctx, mezz)
		if err != nil {
			return nil, fmt.Errorf("ingest re-probe: %w", err)
		}
		out.Meta = *mp
	} else {
		// Already-conforming sources skip the transcode, but
		// downstream (findMezzanine) expects the mezzanine inside
		// WorkDir — link it there so the contract holds either way.
		// (Live jobs test on testdata/vertical_short.mp4 hit this.)
		if err := os.MkdirAll(s.WorkDir, 0o755); err != nil {
			return nil, fmt.Errorf("ingest workdir: %w", err)
		}
		dst := filepath.Join(s.WorkDir, "mezzanine.mp4")
		abs, err := filepath.Abs(src)
		if err != nil {
			return nil, fmt.Errorf("ingest mezzanine path: %w", err)
		}
		if abs == dst {
			out.Mezzanine = src
		} else {
			_ = os.Remove(dst)
			if err := os.Symlink(abs, dst); err != nil {
				return nil, fmt.Errorf("ingest link mezzanine: %w", err)
			}
			out.Mezzanine = dst
		}
	}

	out.FactsMeta = facts.Meta{
		Duration: out.Meta.Duration,
		FPS:      out.Meta.FPS,
		Width:    out.Meta.Width,
		Height:   out.Meta.Height,
		HasAudio: out.Meta.HasAudio,
	}
	return out, nil
}

// needsNormalize: anything not already h264 + reasonable size/fps gets
// transcoded. 4K/HEVC/variable-fps sources all land here.
func needsNormalize(p *media.Probe) bool {
	return p.VideoCodec != "h264" || p.Width > 1920 || p.Height > 1920 || p.FPS <= 0 || p.FPS > 60
}

func (s *Stage) normalize(ctx context.Context, src string, p *media.Probe) (string, error) {
	if err := os.MkdirAll(s.WorkDir, 0o755); err != nil {
		return "", fmt.Errorf("ingest workdir: %w", err)
	}
	dst := filepath.Join(s.WorkDir, "mezzanine.mp4")
	vf := "scale='min(1920,iw)':-2,fps=30,format=yuv420p"
	args := []string{
		"-y", "-i", src,
		"-vf", vf,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "20",
		"-c:a", "aac", "-b:a", "160k", "-ar", "48000", "-ac", "2",
		"-movflags", "+faststart",
	}
	if !p.HasAudio {
		args = append(args, "-an")
	}
	args = append(args, dst)
	if err := media.RunFFmpeg(ctx, args...); err != nil {
		return "", fmt.Errorf("ingest normalize: %w", err)
	}
	if _, err := os.Stat(dst); err != nil {
		return "", fmt.Errorf("ingest: mezzanine missing: %w", err)
	}
	return dst, nil
}
