package composition

import (
	"testing"

	"creatorscut/pkg/ir"
)

func TestSnapScenesToBeats(t *testing.T) {
	// Beats every 0.5s starting at 1.0 — boundaries near 2.0, 3.0, 4.0.
	beats := []float64{1.0, 1.5, 2.0, 2.5, 3.0, 3.5, 4.0, 4.5, 5.0}
	scenes := []ir.Scene{
		{Kind: ir.SceneFootage, In: 0, Out: 2}, // 2.0s → boundary at 2.0 (on beat)
		{Kind: ir.SceneCard, Dur: 1.3},         // ends 3.3 → nearest beat 3.5 (0.2 ≤ tol)
		{Kind: ir.SceneFootage, In: 2, Out: 4}, // 2.0s → boundary 5.3, beat 5.5 (0.2)
		{Kind: ir.SceneCard, Dur: 2.0},         // last scene — no boundary after
	}
	out := snapScenesToBeats(scenes, beats)
	if out[0].Dur != 0 {
		t.Fatalf("footage scene must not be adjusted, got dur=%v", out[0].Dur)
	}
	// Card 1: boundary was 3.3, beat 3.5 → dur 1.3+0.2=1.5
	if d := out[1].Dur - 1.5; d < -1e-9 || d > 1e-9 {
		t.Fatalf("card dur = %v, want 1.5", out[1].Dur)
	}
	// After snap, cumulative = 2.0+1.5+2.0 = 5.5 → on beat; card2 untouched (last).
	if out[3].Dur != 2.0 {
		t.Fatalf("last card dur = %v, want 2.0", out[3].Dur)
	}
	// Input slice untouched.
	if scenes[1].Dur != 1.3 {
		t.Fatal("snapScenesToBeats mutated its input")
	}
}

func TestSnapScenesToBeatsNoBeats(t *testing.T) {
	scenes := []ir.Scene{{Kind: ir.SceneCard, Dur: 1.3}, {Kind: ir.SceneCard, Dur: 2}}
	if got := snapScenesToBeats(scenes, nil); &got[0] != &scenes[0] {
		t.Fatal("expected same slice back when no beats")
	}
}
