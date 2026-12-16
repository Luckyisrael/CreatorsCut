package media

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestMeasureSmoke(t *testing.T) {
	if os.Getenv("CC_MEASURE_TEST") == "" {
		t.Skip("set CC_MEASURE_TEST=1 (needs hyperframes CLI + ffmpeg)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	v := "../../testdata/test_talking_head.mp4"
	shots, cuts, err := MeasureCuts(ctx, v)
	t.Logf("cuts: shots=%d cuts=%d err=%v", len(shots), len(cuts), err)
	look, err := MeasureLook(ctx, v)
	t.Logf("look: %+v err=%v", look, err)
	onsets, err := OnsetTimes(ctx, v, 300)
	t.Logf("onsets: n=%d err=%v", len(onsets), err)
}
