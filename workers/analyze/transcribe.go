package analyze

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"creatorscut/pkg/facts"
)

// transcribe runs the faster-whisper sidecar on the 16kHz WAV and merges
// word-level output into facts.Transcript. Skipped (not fatal) when no
// python env is configured — the pipeline still produces video without
// captions, which is the correct degraded mode.
type transcriptJSON struct {
	Language string          `json:"language"`
	Text     string          `json:"text"`
	Words    []facts.Word    `json:"words"`
}

func (s *Stage) transcribe(ctx context.Context, wav string, f *facts.Facts) error {
	py := os.Getenv("WHISPER_PYTHON")
	if py == "" {
		return nil // sidecar not configured; captions will be empty
	}
	script := os.Getenv("WHISPER_SCRIPT")
	if script == "" {
		// Resolve relative to repo root when run via cmd/pipeline.
		script = "sidecars/whisper/transcribe.py"
	}
	model := os.Getenv("WHISPER_MODEL")
	if model == "" {
		model = "small"
	}

	out := filepath.Join(s.WorkDir, "transcript.json")
	args := []string{script, wav, out, model}
	cmd := exec.CommandContext(ctx, py, args...)
	if combined, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("whisper sidecar: %w\n%s", err, tailStr(string(combined), 1500))
	}

	data, err := os.ReadFile(out)
	if err != nil {
		return fmt.Errorf("read transcript: %w", err)
	}
	var tj transcriptJSON
	if err := json.Unmarshal(data, &tj); err != nil {
		return fmt.Errorf("parse transcript: %w", err)
	}
	if len(tj.Words) == 0 {
		return errors.New("whisper returned no words")
	}
	// Whisper occasionally emits degenerate words (end <= start) on long
	// audio — drop them at the boundary; facts.Validate stays strict.
	words := tj.Words[:0]
	for _, w := range tj.Words {
		if w.End > w.Start && w.Start >= 0 {
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		return errors.New("whisper returned only degenerate words")
	}
	f.Transcript = facts.Transcript{
		Language: tj.Language,
		Text:     tj.Text,
		Words:    words,
	}
	// Voice activity refined by VAD inside whisper; keep silero for later.
	return nil
}

func tailStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
