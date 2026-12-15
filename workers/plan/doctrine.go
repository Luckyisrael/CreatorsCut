package plan

import "os"

// DoctrineFromEnv loads the skill-pack doctrine injected into planner
// prompts. SKILL_DOCTRINE overrides the default talking-head skill path.
// Missing file → empty doctrine (planner still works, just less guided).
func DoctrineFromEnv() string {
	path := os.Getenv("SKILL_DOCTRINE")
	if path == "" {
		path = "skills/ours/talking-head-reel/SKILL.md"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}
