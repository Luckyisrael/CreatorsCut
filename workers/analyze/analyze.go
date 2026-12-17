package analyze

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/media"
)

// Stage runs the ffmpeg-based analyzers over mezzanine footage and produces
// a partial Facts doc. Model-backed analyzers (whisper, VAD, face-track)
// plug in as additional fields once their sidecars exist.
type Stage struct {
	WorkDir string
	// SilenceThresholdDB / SilenceMinDur tune silencedetect.
	SilenceThresholdDB float64
	SilenceMinDur      float64
}

func (s *Stage) thresholds() (float64, float64) {
	if s.SilenceThresholdDB == 0 {
		return -35, 0.4
	}
	return s.SilenceThresholdDB, s.SilenceMinDur
}

// Run executes all ffmpeg-based analyses and returns a Facts doc that
// passes facts.Validate (model fields may be empty until sidecars land).
func (s *Stage) Run(ctx context.Context, src string) (*facts.Facts, error) {
	probe, err := media.FFProbe(ctx, src)
	if err != nil {
		return nil, fmt.Errorf("analyze probe: %w", err)
	}
	f := &facts.Facts{
		Meta: facts.Meta{
			Duration: probe.Duration,
			FPS:      probe.FPS,
			Width:    probe.Width,
			Height:   probe.Height,
			HasAudio: probe.HasAudio,
		},
	}

	if probe.HasAudio {
		wav, err := s.audioWAV(ctx, src)
		if err != nil {
			return nil, err
		}
		defer os.Remove(wav) // intermediate; downstream workers re-extract if needed
		if err := s.analyzeAudio(ctx, wav, f); err != nil {
			return nil, err
		}
		if err := s.transcribe(ctx, wav, f); err != nil {
			return nil, err
		}
		if err := s.runSidecar(ctx, src, wav, f); err != nil {
			return nil, err
		}
		f.Voice = mergeIntervals(f.Voice, wordsToVoice(f.Transcript.Words))
		f.Takes = detectTakes(f)
		f.Fillers = detectFillers(f.Transcript.Words)
	} else {
		f.Meta.HasMotion = true
	}
	if err := s.analyzeScenes(ctx, src, f); err != nil {
		return nil, err
	}
	s.measureHF(ctx, src, f)

	// Keep transcript/voice/face empty until model sidecars land —
	// Validate tolerates empty slices.
	if err := f.Validate(); err != nil {
		return nil, fmt.Errorf("facts self-check failed: %w", err)
	}
	return f, nil
}

func (s *Stage) audioWAV(ctx context.Context, src string) (string, error) {
	if s.WorkDir == "" {
		return "", fmt.Errorf("analyze: WorkDir required")
	}
	if err := os.MkdirAll(s.WorkDir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(s.WorkDir, "audio_16k.wav")
	if err := media.RunFFmpeg(ctx, "-y", "-i", src,
		"-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", dst); err != nil {
		return "", fmt.Errorf("audio extract: %w", err)
	}
	return dst, nil
}
