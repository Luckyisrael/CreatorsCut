package plan

import (
	"os"
	"strings"
)

// defaultDoctrine is the skill-pack bundle injected into planner prompts.
// Comma-separated SKILL.md paths — keep it lean: Groq's free tier caps
// ~8k tokens/min and the whole prompt must fit.
const defaultDoctrine = "skills/ours/talking-head-reel/SKILL.md," +
	"skills/vendor/captions-overlay/SKILL.md"

// DoctrineFromEnv loads skill-pack doctrine for planner prompts.
// SKILL_DOCTRINE overrides the default bundle (comma-separated paths).
// Missing files are skipped; all-missing → empty doctrine.
func DoctrineFromEnv() string {
	paths := os.Getenv("SKILL_DOCTRINE")
	if paths == "" {
		paths = defaultDoctrine
	}
	var parts []string
	for _, p := range strings.Split(paths, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if b, err := os.ReadFile(p); err == nil {
			parts = append(parts, string(b))
		}
	}
	return strings.Join(parts, "\n\n---\n\n")
}
