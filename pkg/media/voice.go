package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"creatorscut/pkg/facts"
)

// Speak synthesizes narration with `hyperframes tts` (local Kokoro-82M —
// free, no credentials). Requires HYPERFRAMES_PYTHON pointing at a python
// with kokoro-onnx + soundfile installed. voice is a Kokoro voice id
// (af_heart default); speed multiplies rate. Writes a WAV to outPath.
func Speak(ctx context.Context, text, voice, speed, outPath string) error {
	if text == "" {
		return errors.New("media: empty narration text")
	}
	if voice == "" {
		voice = "af_heart"
	}
	if speed == "" {
		speed = "1.0"
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	bin := os.Getenv("HYPERFRAMES_BIN")
	if bin == "" {
		bin = "npx"
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--yes", "hyperframes@"+HFVersion,
		"tts", text, "--voice", voice, "--speed", speed, "--out", outPath, "--json")
	cmd.Env = CLIEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		tail := string(out)
		if len(tail) > 1500 {
			tail = tail[len(tail)-1500:]
		}
		return fmt.Errorf("hyperframes tts: %w\n%s", err, tail)
	}
	if _, err := os.Stat(outPath); err != nil {
		return fmt.Errorf("hyperframes tts: output missing: %w", err)
	}
	return nil
}

// hfWord mirrors the [{text,start,end}] rows in hyperframes' transcript.json.
type hfWord struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// TranscribeWords runs `hyperframes transcribe` (Parakeet primary) on an
// audio/video file and returns word-level timestamps. workDir receives the
// transcript.json. This is the shared engine behind analyze's transcript
// stage and the promo voice path.
func TranscribeWords(ctx context.Context, mediaPath, workDir string) ([]facts.Word, error) {
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return nil, err
	}
	bin := os.Getenv("HYPERFRAMES_BIN")
	if bin == "" {
		bin = "npx"
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--yes", "hyperframes@"+HFVersion,
		"transcribe", mediaPath, "--json", "-d", workDir)
	cmd.Dir = workDir
	cmd.Env = CLIEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		tail := string(out)
		if len(tail) > 1500 {
			tail = tail[len(tail)-1500:]
		}
		return nil, fmt.Errorf("hyperframes transcribe: %w\n%s", err, tail)
	}
	data, err := os.ReadFile(filepath.Join(workDir, "transcript.json"))
	if err != nil {
		return nil, fmt.Errorf("read hf transcript: %w", err)
	}
	var rows []hfWord
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, fmt.Errorf("parse hf transcript: %w", err)
	}
	words := make([]facts.Word, 0, len(rows))
	for _, r := range rows {
		if r.End > r.Start && r.Start >= 0 {
			words = append(words, facts.Word{Text: r.Text, Start: r.Start, End: r.End})
		}
	}
	if len(words) == 0 {
		return nil, errors.New("hyperframes transcribe returned no words")
	}
	return words, nil
}
