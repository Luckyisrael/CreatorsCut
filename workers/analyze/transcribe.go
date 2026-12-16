package analyze

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/media"
)

// transcribe runs the faster-whisper sidecar on the 16kHz WAV and merges
// word-level output into facts.Transcript. Skipped (not fatal) when no
// python env is configured — the pipeline still produces video without
// captions, which is the correct degraded mode.
type transcriptJSON struct {
	Language string       `json:"language"`
	Text     string       `json:"text"`
	Words    []facts.Word `json:"words"`
}

func (s *Stage) transcribe(ctx context.Context, wav string, f *facts.Facts) error {
	// Parakeet via `hyperframes transcribe` is the primary engine — more
	// accurate and faster than whisper on our fixtures. TRANSCRIBE_ENGINE=
	// whisper forces the sidecar; any HF failure falls back to it.
	if os.Getenv("TRANSCRIBE_ENGINE") != "whisper" {
		if err := s.transcribeHF(ctx, wav, f); err == nil {
			return nil
		} else {
			log.Printf("[analyze] hf transcribe failed (%v) — falling back to whisper sidecar", err)
		}
	}
	return s.transcribeWhisper(ctx, wav, f)
}

// hfWord mirrors the [{text,start,end}] rows in hyperframes' transcript.json.
type hfWord struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// transcribeHF runs `hyperframes transcribe` (Parakeet/whisper auto) on the
// 16kHz WAV and imports its transcript.json word list.
func (s *Stage) transcribeHF(ctx context.Context, wav string, f *facts.Facts) error {
	dir := filepath.Join(s.WorkDir, "hf-transcribe")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	bin := os.Getenv("HYPERFRAMES_BIN")
	if bin == "" {
		bin = "npx"
	}
	cmd := exec.CommandContext(ctx, bin, "--yes", "hyperframes@"+media.HFVersion,
		"transcribe", wav, "--json", "-d", dir)
	cmd.Dir = dir
	cmd.Env = media.CLIEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("hyperframes transcribe: %w\n%s", err, tailStr(string(out), 800))
	}
	data, err := os.ReadFile(filepath.Join(dir, "transcript.json"))
	if err != nil {
		return fmt.Errorf("read hf transcript: %w", err)
	}
	var rows []hfWord
	if err := json.Unmarshal(data, &rows); err != nil {
		return fmt.Errorf("parse hf transcript: %w", err)
	}
	words := make([]facts.Word, 0, len(rows))
	for _, r := range rows {
		if r.End > r.Start && r.Start >= 0 {
			words = append(words, facts.Word{Text: r.Text, Start: r.Start, End: r.End})
		}
	}
	if len(words) == 0 {
		return errors.New("hyperframes transcribe returned no words")
	}
	f.Transcript = facts.Transcript{Words: words}
	return nil
}

func (s *Stage) transcribeWhisper(ctx context.Context, wav string, f *facts.Facts) error {
	py := os.Getenv("WHISPER_PYTHON")
	if py == "" {
		return nil // sidecar not configured; captions will be empty
	}
	script := repoPath(os.Getenv("WHISPER_SCRIPT"))
	if script == "" {
		script = repoPath("sidecars/whisper/transcribe.py")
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
