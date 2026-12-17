package plan

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CritiqueIssue is one structured problem a vision review found in a
// storyboard frame, keyed by scene index (0-based, plan order).
type CritiqueIssue struct {
	SceneID int    `json:"scene_id"`
	Code    string `json:"code"` // e.g. face_covered, text_overflow, dead_frame
	Message string `json:"message"`
}

// Critique sends storyboard frames + the brief to a vision-capable
// model and returns structured issues. This is the ONLY planner-adjacent
// call that sees pixels — geometry validators stay primary; the critic
// is a secondary taste pass, capped at one revision by its caller.
func (c *LLMConfig) Critique(ctx context.Context, brief string, frames []string) ([]CritiqueIssue, error) {
	if len(frames) == 0 {
		return nil, fmt.Errorf("plan: critic needs at least one frame")
	}
	// Qwen (the Groq vision profile) rejects >3 images per request —
	// verified live (HTTP 400). Sample evenly down to 3.
	if len(frames) > 3 {
		picked := make([]string, 0, 3)
		for i := 0; i < 3; i++ {
			picked = append(picked, frames[i*len(frames)/3])
		}
		frames = picked
	}
	prompt := "You are reviewing storyboard frames from a directed video.\n" +
		"Brief: " + brief + "\n" +
		"Frames are in scene order (scene 0 first). Report ONLY JSON: " +
		`{"issues":[{"scene_id":0,"code":"short_code","message":"what is wrong and what to change"}]}` +
		"\nLook for: text covering faces, text overflow or illegible sizes, " +
		"empty/dead frames, graphics fighting the speaker, anything that reads as unfinished. " +
		"If a frame is fine, say nothing about it. No prose outside the JSON."
	body, err := c.visionBody(prompt, frames)
	if err != nil {
		return nil, err
	}
	raw, err := c.doChat(ctx, body)
	if err != nil {
		return nil, err
	}
	var out struct {
		Issues []CritiqueIssue `json:"issues"`
	}
	if err := json.Unmarshal([]byte(extractJSONObject(raw)), &out); err != nil {
		return nil, fmt.Errorf("plan: parse critique: %w", err)
	}
	return out.Issues, nil
}

// DescribeIssues renders critique issues as prompt lines for a revision
// pass.
func DescribeIssues(issues []CritiqueIssue) string {
	var b strings.Builder
	for _, is := range issues {
		fmt.Fprintf(&b, "- scene %d [%s] %s\n", is.SceneID, is.Code, is.Message)
	}
	return b.String()
}

func (c *LLMConfig) visionBody(prompt string, frames []string) ([]byte, error) {
	if c.Style == "openai" {
		content := []any{map[string]any{"type": "text", "text": prompt}}
		for _, f := range frames {
			uri, err := imageDataURI(f)
			if err != nil {
				return nil, err
			}
			content = append(content, map[string]any{
				"type":      "image_url",
				"image_url": map[string]any{"url": uri},
			})
		}
		return json.Marshal(map[string]any{
			"model":       c.Model,
			"max_tokens":  c.effectiveMaxTokens(),
			"temperature": c.Temperature,
			"messages":    []any{map[string]any{"role": "user", "content": content}},
		})
	}
	content := []any{map[string]any{"type": "text", "text": prompt}}
	for _, f := range frames {
		mt, data, err := imageBase64(f)
		if err != nil {
			return nil, err
		}
		content = append(content, map[string]any{
			"type":   "image",
			"source": map[string]any{"type": "base64", "media_type": mt, "data": data},
		})
	}
	return json.Marshal(map[string]any{
		"model":       c.Model,
		"max_tokens":  4096,
		"temperature": c.Temperature,
		"messages":    []any{map[string]any{"role": "user", "content": content}},
	})
}

func imageDataURI(path string) (string, error) {
	mt, data, err := imageBase64(path)
	if err != nil {
		return "", err
	}
	return "data:" + mt + ";base64," + data, nil
}

func imageBase64(path string) (string, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("plan: read frame %s: %w", path, err)
	}
	mt := "image/png"
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		mt = "image/jpeg"
	case ".webp":
		mt = "image/webp"
	}
	return mt, base64.StdEncoding.EncodeToString(b), nil
}
