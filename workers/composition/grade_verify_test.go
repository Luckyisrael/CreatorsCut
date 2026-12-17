package composition

import (
	"strings"
	"testing"

	"creatorscut/pkg/ir"
)

func TestGradeAttrApplied(t *testing.T) {
	grade := `{"intensity":1,"lut":{"src":"assets/grade.cube","intensity":0.85}}`
	s := ir.Scene{Kind: ir.SceneFootage, In: 0, Out: 2}
	out := sceneFile(s, "scene-00", 1080, 1920, grade, DefaultBrandKit, nil, nil, nil)
	if !strings.Contains(out, "data-color-grading='"+grade+"'") {
		t.Fatalf("grade attr missing or malformed in scene html")
	}
	if strings.Contains(sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil), "data-color-grading") {
		t.Fatal("ungraded scene should have no grading attr")
	}
}
