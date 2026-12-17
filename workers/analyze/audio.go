package analyze

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/media"
)

func ffmpegBin() string { return media.FFmpegBin() }

// analyzeAudio fills Silences, Voice (speech proxy = non-silence), and
// AudioFacts (LUFS, mean volume, RMS envelope) from a 16kHz WAV.
func (s *Stage) analyzeAudio(ctx context.Context, wav string, f *facts.Facts) error {
	silences, err := detectSilences(ctx, wav, s.thresholds)
	if err != nil {
		return err
	}
	f.Silences = silences
	f.Voice = complement(silences, f.Meta.Duration)

	audio, err := measureLoudness(ctx, wav)
	if err != nil {
		return err
	}
	env, err := rmsEnvelope(ctx, wav, 0.5)
	if err != nil {
		return err
	}
	audio.Envelope = env
	f.Audio = audio
	return nil
}

// detectSilences parses ffmpeg silencedetect stderr output.
// Emits "silence_start: X" / "silence_end: Y | silence_duration: Z".
var (
	reSilStart = regexp.MustCompile(`silence_start: ([\d.]+)`)
	reSilEnd   = regexp.MustCompile(`silence_end: ([\d.]+)`)
)

func detectSilences(ctx context.Context, wav string, thresh func() (float64, float64)) ([]facts.Interval, error) {
	db, dur := thresh()
	cmd := exec.CommandContext(ctx, ffmpegBin(), "-hide_banner", "-i", wav,
		"-af", fmt.Sprintf("silencedetect=noise=%.1fdB:d=%.2f", db, dur),
		"-f", "null", "-")
	out, _ := cmd.CombinedOutput() // silencedetect logs to stderr; exit 0 expected
	return parseSilenceLog(string(out)), nil
}

func parseSilenceLog(log string) []facts.Interval {
	var out []facts.Interval
	var open float64 = -1
	for _, line := range strings.Split(log, "\n") {
		if m := reSilStart.FindStringSubmatch(line); m != nil {
			open, _ = strconv.ParseFloat(m[1], 64)
		}
		if m := reSilEnd.FindStringSubmatch(line); m != nil {
			end, _ := strconv.ParseFloat(m[1], 64)
			if open >= 0 && end > open {
				out = append(out, facts.Interval{Start: open, End: end})
			}
			open = -1
		}
	}
	return out
}

// complement turns silence intervals into voice-activity intervals.
func complement(silences []facts.Interval, dur float64) []facts.Interval {
	var voice []facts.Interval
	cur := 0.0
	for _, s := range silences {
		if s.Start > cur {
			voice = append(voice, facts.Interval{Start: cur, End: s.Start})
		}
		cur = s.End
	}
	if cur < dur {
		voice = append(voice, facts.Interval{Start: cur, End: dur})
	}
	return voice
}

// measureLoudness uses loudnorm print_format=json for integrated LUFS and
// astats for mean volume.
func measureLoudness(ctx context.Context, wav string) (facts.AudioFacts, error) {
	a := facts.AudioFacts{}

	out, err := exec.CommandContext(ctx, ffmpegBin(), "-hide_banner", "-i", wav,
		"-af", "loudnorm=I=-16:TP=-1.5:LRA=11:print_format=json", "-f", "null", "-").CombinedOutput()
	if err != nil {
		return a, fmt.Errorf("loudnorm: %w", err)
	}
	if m := regexp.MustCompile(`"input_i"\s*:\s*"(-?[\d.]+)"`).FindSubmatch(out); m != nil {
		a.LUFS, _ = strconv.ParseFloat(string(m[1]), 64)
	}

	out2, err := exec.CommandContext(ctx, ffmpegBin(), "-hide_banner", "-i", wav,
		"-af", "volumedetect", "-f", "null", "-").CombinedOutput()
	if err != nil {
		return a, fmt.Errorf("volumedetect: %w", err)
	}
	if m := regexp.MustCompile(`mean_volume:\s*(-?[\d.]+)`).FindSubmatch(out2); m != nil {
		a.MeanVolume, _ = strconv.ParseFloat(string(m[1]), 64)
	}
	return a, nil
}

// rmsEnvelope samples RMS level every windowSec via astats metadata.
func rmsEnvelope(ctx context.Context, wav string, windowSec float64) ([]float64, error) {
	cmd := exec.CommandContext(ctx, ffmpegBin(), "-hide_banner", "-i", wav,
		"-af", fmt.Sprintf("asetnsamples=%d,astats=metadata=1:reset=1,ametadata=mode=print:key=lavfi.astats.Overall.RMS_level",
			int(16000*windowSec)),
		"-f", "null", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("envelope: %w", err)
	}
	return parseRMSLog(out), nil
}

// parseRMSLog extracts RMS levels, flooring non-finite values (digital
// silence reads -inf) to -120dB — encoding/json refuses ±Inf/NaN, and
// one silent segment used to kill the whole facts marshal.
func parseRMSLog(out []byte) []float64 {
	re := regexp.MustCompile(`RMS_level=(-?[\d.]+|-?inf|-?nan)`)
	var env []float64
	for _, m := range re.FindAllSubmatch(out, -1) {
		v, _ := strconv.ParseFloat(string(m[1]), 64)
		if math.IsInf(v, 0) || math.IsNaN(v) {
			v = -120
		}
		env = append(env, v)
	}
	return env
}
