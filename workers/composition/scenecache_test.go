package composition

import (
	"testing"

	"creatorscut/pkg/ir"
)

// Cache keys must be stable for identical inputs and sensitive to
// everything that changes pixels: scene content, grade, kit, output,
// footage identity, and overlays overlapping the scene window.
func TestSceneCacheKey(t *testing.T) {
	in := sceneKeyInputs{
		Grade: "warm", Kit: DefaultBrandKit,
		Out:     ir.Output{Aspect: "9:16", Width: 1080, Height: 1920},
		Quality: "draft", Src: "/x/clip.mp4", SrcSize: 100, SrcMod: 5,
	}
	sc := ir.Scene{Kind: ir.SceneCard, Component: "kinetic_slam", Text: "HELLO", Dur: 3}
	k1 := sceneCacheKey(sc, nil, 0, in)
	if k2 := sceneCacheKey(sc, nil, 0, in); k2 != k1 {
		t.Fatalf("unstable key: %s vs %s", k1, k2)
	}

	mut := sc
	mut.Text = "CHANGED"
	if sceneCacheKey(mut, nil, 0, in) == k1 {
		t.Fatal("key did not change with scene text")
	}
	in2 := in
	in2.Grade = "cold"
	if sceneCacheKey(sc, nil, 0, in2) == k1 {
		t.Fatal("key did not change with grade")
	}
	in3 := in
	in3.SrcSize++
	if sceneCacheKey(sc, nil, 0, in3) == k1 {
		t.Fatal("key did not change with footage identity")
	}

	inside := []ir.Overlay{{At: 1, Dur: 2, Type: ir.OverlayLowerThird, Text: "X"}}
	if sceneCacheKey(sc, inside, 0, in) == k1 {
		t.Fatal("key did not change with overlapping overlay")
	}
	outside := []ir.Overlay{{At: 100, Dur: 2, Type: ir.OverlayLowerThird, Text: "X"}}
	if sceneCacheKey(sc, outside, 0, in) != k1 {
		t.Fatal("key changed for overlay outside the scene window")
	}
}
