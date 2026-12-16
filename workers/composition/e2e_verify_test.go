package composition

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"creatorscut/pkg/ir"
)

// TestRenderE2E runs the full composition path (build → check gate → HF
// render → audio conform) on a real plan. Set CC_E2E=1 and CC_PLAN/CC_SRC.
func TestRenderE2E(t *testing.T) {
	planPath := os.Getenv("CC_PLAN")
	src := os.Getenv("CC_SRC")
	if planPath == "" || src == "" {
		t.Skip("set CC_PLAN and CC_SRC")
	}
	b, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	p := &ir.Plan{}
	if err := json.Unmarshal(b, p); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	dst := "/tmp/e2e-out.mp4"
	err = Render(ctx, src, p, p.Meta.Outputs[0], dst,
		"/tmp/e2e-work/hf", RenderOpts{WorkDir: "/tmp/e2e-work/hf", HFQuality: "draft", Timeout: 20 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(dst); err != nil || st.Size() < 10000 {
		t.Fatalf("output missing/too small: %v %v", st, err)
	}
}
