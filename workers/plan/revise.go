package plan

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
)

// ReviseScenes applies critique issues surgically: one LLM call asks
// for replacement scenes ONLY for the flagged indices; every other
// scene is carried over verbatim, so metrics outside the flagged set
// cannot drift. (Full-plan regeneration measured as a tradeoff on
// Test.mp4 — NEXT-STEPS B2: designed share fell while faceless metrics
// improved — because the model reshuffled the whole edit.)
func (c *LLMConfig) ReviseScenes(ctx context.Context, f *facts.Facts, p Params, doctrine string, base *ir.Plan, issues []CritiqueIssue) (*ir.Plan, error) {
	byScene := map[int][]CritiqueIssue{}
	for _, is := range issues {
		if is.SceneID < 0 || is.SceneID >= len(base.Scenes) {
			continue
		}
		byScene[is.SceneID] = append(byScene[is.SceneID], is)
	}
	if len(byScene) == 0 {
		return nil, fmt.Errorf("plan: no critique issue references a valid scene")
	}
	ids := make([]int, 0, len(byScene))
	for id := range byScene {
		ids = append(ids, id)
	}
	sort.Ints(ids)

	var b strings.Builder
	b.WriteString(doctrine)
	b.WriteString("\n\nYou are revising specific scenes of an existing edit plan. Replace ONLY the flagged scenes below; every other scene stays exactly as is. For footage/composite replacements keep the original in/out range (narrower is allowed); for cards keep the same dur. Fix every listed issue. Output ONLY this JSON shape (scene_id as string keys): {\"replacements\":{\"2\":[scene,...]}}\n")
	for _, id := range ids {
		sc := base.Scenes[id]
		sceneJSON, _ := json.Marshal(sc)
		fmt.Fprintf(&b, "\nScene %d:\n%s\nIssues:\n", id, sceneJSON)
		for _, is := range byScene[id] {
			fmt.Fprintf(&b, "- [%s] %s\n", is.Code, is.Message)
		}
		if sc.Kind == ir.SceneFootage || sc.Kind == ir.SceneComposite {
			var words []string
			for _, w := range f.Transcript.Words {
				if w.End > sc.In && w.Start < sc.Out {
					words = append(words, w.Text)
				}
			}
			if len(words) > 0 {
				fmt.Fprintf(&b, "Transcript in range: %s\n", strings.Join(words, " "))
			}
		}
	}

	raw, err := c.complete(ctx, b.String())
	if err != nil {
		return nil, err
	}
	var out struct {
		Replacements map[string][]ir.Scene `json:"replacements"`
	}
	if err := json.Unmarshal([]byte(extractJSONObject(raw)), &out); err != nil {
		return nil, fmt.Errorf("plan: parse replacements: %w", err)
	}
	repl := map[int][]ir.Scene{}
	for k, scenes := range out.Replacements {
		id, err := strconv.Atoi(k)
		if err != nil || len(scenes) == 0 {
			continue
		}
		if _, ok := byScene[id]; ok {
			repl[id] = scenes
		}
	}
	if len(repl) == 0 {
		return nil, fmt.Errorf("plan: revision returned no usable replacements")
	}

	np := *base
	np.Scenes = make([]ir.Scene, 0, len(base.Scenes))
	for i, sc := range base.Scenes {
		if rs, ok := repl[i]; ok {
			for j := range rs {
				if (rs[j].Kind == ir.SceneFootage || rs[j].Kind == ir.SceneComposite) && rs[j].Src == "" {
					rs[j].Src = sc.Src
				}
			}
			np.Scenes = append(np.Scenes, rs...)
			continue
		}
		np.Scenes = append(np.Scenes, sc)
	}
	if err := np.Validate(); err != nil {
		return nil, fmt.Errorf("plan: revised plan invalid: %w", err)
	}
	return &np, nil
}
