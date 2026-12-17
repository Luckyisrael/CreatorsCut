package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"creatorscut/pkg/facts"
)

// Provenance records how a plan was produced, persisted next to it as
// plan-meta.json so any plan can be inspected and reproduced later:
// which planner, which model at which temperature, and hashes of the
// exact prompt and facts that produced it.
type Provenance struct {
	Planner      string  `json:"planner"` // "llm" | "baseline"
	Model        string  `json:"model,omitempty"`
	Temperature  float64 `json:"temperature"`
	PromptSHA256 string  `json:"prompt_sha256,omitempty"`
	FactsSHA256  string  `json:"facts_sha256"`
	GeneratedAt  string  `json:"generated_at"`
}

// ComputeProvenance hashes the exact planner prompt (same builder the
// LLM call uses) and the full facts document.
func ComputeProvenance(f *facts.Facts, p Params, doctrine, model string, temp float64, planner string) Provenance {
	factsJSON, _ := json.Marshal(compactFacts(f))
	prompt := buildPrompt(factsJSON, p, doctrine)
	if p.Promo {
		prompt = buildPromoPrompt(factsJSON, p, doctrine)
	} else if p.Scenes {
		prompt = buildScenePrompt(factsJSON, p, doctrine)
	}
	full, _ := json.Marshal(f)
	ph := sha256.Sum256([]byte(prompt))
	fh := sha256.Sum256(full)
	return Provenance{
		Planner:      planner,
		Model:        model,
		Temperature:  temp,
		PromptSHA256: hex.EncodeToString(ph[:]),
		FactsSHA256:  hex.EncodeToString(fh[:]),
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
	}
}
