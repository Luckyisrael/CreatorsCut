package render

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
)

// CheckResult is one QA check outcome.
type CheckResult struct {
	Name   string `json:"name"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail"`
}

var (
	reBlackFrames = regexp.MustCompile(`blackdetect.*blackduration:([\d.]+)`)
	reMeanVol     = regexp.MustCompile(`mean_volume:\s*(-?[\d.]+)`)
)

// RunChecks executes the named QA checks against a rendered file.
// Supported: duration_match, black_frames, loudness, av_sync (duration
// parity is the av_sync proxy at this tier).
func RunChecks(ctx context.Context, path string, expectedDur float64, checks []string) []CheckResult {
	var results []CheckResult
	for _, c := range checks {
		switch c {
		case "duration_match", "av_sync":
			results = append(results, checkDuration(ctx, path, expectedDur))
		case "black_frames":
			results = append(results, checkBlackFrames(ctx, path))
		case "loudness":
			results = append(results, checkLoudness(ctx, path))
		default:
			results = append(results, CheckResult{Name: c, Pass: true, Detail: "unknown check, skipped"})
		}
	}
	return results
}

func checkDuration(ctx context.Context, path string, expected float64) CheckResult {
	p, err := media.FFProbe(ctx, path)
	if err != nil {
		return CheckResult{Name: "duration_match", Pass: false, Detail: err.Error()}
	}
	diff := p.Duration - expected
	if diff < 0 {
		diff = -diff
	}
	pass := diff < 0.6
	return CheckResult{
		Name: "duration_match", Pass: pass,
		Detail: fmt.Sprintf("expected %.2fs got %.2fs (Δ%.2f)", expected, p.Duration, diff),
	}
}

func checkBlackFrames(ctx context.Context, path string) CheckResult {
	cmd := exec.CommandContext(ctx, media.FFmpegBin(), "-hide_banner", "-i", path,
		"-vf", "blackdetect=d=0.1:pix_th=0.10", "-f", "null", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return CheckResult{Name: "black_frames", Pass: false, Detail: err.Error()}
	}
	var total float64
	for _, m := range reBlackFrames.FindAllStringSubmatch(string(out), -1) {
		v, _ := strconv.ParseFloat(m[1], 64)
		total += v
	}
	pass := total < 0.5
	return CheckResult{
		Name: "black_frames", Pass: pass,
		Detail: fmt.Sprintf("black footage %.2fs", total),
	}
}

func checkLoudness(ctx context.Context, path string) CheckResult {
	cmd := exec.CommandContext(ctx, media.FFmpegBin(), "-hide_banner", "-i", path,
		"-af", "loudnorm=I=-16:TP=-1.5:LRA=11:print_format=json", "-f", "null", "-")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return CheckResult{Name: "loudness", Pass: false, Detail: err.Error()}
	}
	m := regexp.MustCompile(`"input_i"\s*:\s*"(-?[\d.]+)"`).FindSubmatch(out)
	if m == nil {
		return CheckResult{Name: "loudness", Pass: false, Detail: "no integrated loudness in output"}
	}
	v, _ := strconv.ParseFloat(string(m[1]), 64)
	return CheckResult{Name: "loudness", Pass: v > -24 && v < -12,
		Detail: fmt.Sprintf("integrated %.1f LUFS (target -16)", v)}
}

// Summarize prints check results for CLI output.
func Summarize(results []CheckResult) string {
	var b strings.Builder
	for _, r := range results {
		status := "PASS"
		if !r.Pass {
			status = "FAIL"
		}
		fmt.Fprintf(&b, "  [%s] %s — %s\n", status, r.Name, r.Detail)
	}
	return b.String()
}

// planStats is the shared computation behind PerceivedEditChecks and
// PlanMetrics — the E-lite baseline numbers (education/0023).
type planStats struct {
	total           float64
	faceless        float64
	longestFaceless float64
	longestStatic   float64
	designed        float64
	captionCoverage float64
	cutsPerMin      float64
	deviceMaxRun    int
	collisions      int
	music           bool
}

func computePlanStats(p *ir.Plan, f *facts.Facts) planStats {
	st := planStats{music: p.Audio != nil && p.Audio.Music != ""}
	var facelessRun, staticRun float64
	prevKey := ""
	run := 0
	for _, s := range p.Scenes {
		d := s.Duration()
		st.total += d
		switch s.Kind {
		case ir.SceneCard, ir.SceneImage:
			st.faceless += d
			facelessRun += d
			if facelessRun > st.longestFaceless {
				st.longestFaceless = facelessRun
			}
		default:
			facelessRun = 0
		}
		if s.Kind == ir.SceneCard || s.Kind == ir.SceneComposite || s.Kind == ir.SceneImage {
			st.designed += d
		}
		if s.Kind == ir.SceneFootage || s.Kind == ir.SceneComposite {
			st.captionCoverage += d
		}
		if s.Kind == ir.SceneFootage && (s.Layout == "" || s.Layout == ir.LayoutFull) && s.Zoom <= 1 {
			staticRun += d
			if staticRun > st.longestStatic {
				st.longestStatic = staticRun
			}
		} else {
			staticRun = 0
		}
		key := deviceKey(s)
		if key == prevKey {
			run++
		} else {
			prevKey, run = key, 1
		}
		if run > st.deviceMaxRun {
			st.deviceMaxRun = run
		}
	}
	if st.total > 0 && len(p.Scenes) > 1 {
		st.cutsPerMin = float64(len(p.Scenes)-1) / (st.total / 60)
	}
	st.collisions = textFaceCollisions(p, f)
	return st
}

// textFaceCollisions counts every text element whose *rendered* box
// still intersects the measured face: planner overlays on footage
// scenes and composite card text layers. Boxes use the renderer's own
// face-aware geometry (pkg/facts), so what remains countable is what
// placement could not fix (clamp limits). The renderer drops overlays
// on composite-card scenes; the metric skips those too.
func textFaceCollisions(p *ir.Plan, f *facts.Facts) int {
	if f == nil || len(f.Face.Samples) == 0 {
		return 0
	}
	type box struct{ x0, y0, x1, y1 float64 }
	hit := func(b box, fb facts.BBox) bool {
		return b.x0 < fb.X+fb.W && b.x1 > fb.X && b.y0 < fb.Y+fb.H && b.y1 > fb.Y
	}
	starts := make([]float64, len(p.Scenes))
	acc := 0.0
	for i, s := range p.Scenes {
		starts[i] = acc
		acc += s.Duration()
	}
	collisions := 0
	dropped := map[int]bool{}
	for i, s := range p.Scenes {
		if s.Kind != ir.SceneComposite {
			continue
		}
		comp := ir.CanonicalComponent(s.Component)
		if comp == "" || comp == "caption_band" || comp == "compare_card" {
			continue
		}
		dropped[i] = true
		if s.EffectivePiP() {
			continue // speaker lives in the window; text zone is canvas-side
		}
		sp := s.Speed
		if sp == 0 {
			sp = 1
		}
		face := facts.SampleNear(f.Face.Samples, s.In+s.Duration()/2*sp)
		if face == nil {
			continue
		}
		var b box
		if comp == "kinetic_slam" {
			b = box{0.08, 0.70, 0.92, 0.90}
		} else {
			half := facts.TextBlockHalfHeight(comp)
			center := 0.5 + facts.CompositeShiftPct(face, half)/100
			b = box{0.08, center - half, 0.92, center + half}
		}
		if hit(b, face.BBox) {
			collisions++
		}
	}
	for _, ov := range p.Overlays {
		if ov.Type != ir.OverlayLowerThird && ov.Type != ir.OverlayHeroText && ov.Type != ir.OverlayCallout {
			continue
		}
		sz := -1
		for i, s := range p.Scenes {
			if ov.At >= starts[i] && ov.At < starts[i]+s.Duration() {
				sz = i
				break
			}
		}
		if sz < 0 || dropped[sz] {
			continue
		}
		sc := p.Scenes[sz]
		sp := sc.Speed
		if sp == 0 {
			sp = 1
		}
		srcT := sc.In + (ov.At-starts[sz])*sp
		face := facts.SampleNear(f.Face.Samples, srcT)
		if face == nil {
			continue
		}
		var b box
		if ov.Type == ir.OverlayLowerThird {
			bp := facts.LabelBottomPct(face)
			b = box{0.10, 1 - bp/100 - 0.06, 0.90, 1 - bp/100}
		} else {
			b = box{0.08, facts.HeroTopPct(face) / 100, 0.92, facts.HeroTopPct(face)/100 + 0.13}
		}
		if hit(b, face.BBox) {
			collisions++
		}
	}
	return collisions
}

// PerceivedEditChecks are the plan-level quality gates: they judge the
// plan's shape the way a viewer would — is the speaker present, does
// anything change on screen, is there music? Mechanical extremes fail;
// taste-level shares report via Detail.
func PerceivedEditChecks(p *ir.Plan, f *facts.Facts) []CheckResult {
	if p == nil || len(p.Scenes) == 0 {
		return []CheckResult{{Name: "perceived_edit", Pass: true, Detail: "segment plan (no scenes to judge)"}}
	}
	st := computePlanStats(p, f)
	denom := st.total
	if denom == 0 {
		denom = 0.001
	}
	musicDetail := "no music bed in plan"
	if st.music {
		musicDetail = "music bed set: " + p.Audio.Music
	}
	shareMax, stretchMax, staticMax := 0.40, 8.0, 12.0
	switch dominantSceneType(f) {
	case "screen_rec":
		shareMax, stretchMax, staticMax = 0.85, 20.0, 40.0
	case "mixed":
		shareMax = 0.60
	}
	captionPass := f == nil || len(f.Transcript.Words) == 0 || st.captionCoverage/denom >= 0.5
	return []CheckResult{
		{Name: "faceless_share", Pass: st.total == 0 || st.faceless/st.total <= shareMax,
			Detail: fmt.Sprintf("faceless %.0f%% of %.1fs", 100*st.faceless/denom, st.total)},
		{Name: "faceless_stretch", Pass: st.longestFaceless <= stretchMax,
			Detail: fmt.Sprintf("longest faceless %.1fs (max 8s)", st.longestFaceless)},
		{Name: "static_stretch", Pass: st.longestStatic <= staticMax,
			Detail: fmt.Sprintf("longest static footage %.1fs (max %.0fs)", st.longestStatic, staticMax)},
		{Name: "designed_share", Pass: st.total < 20 || st.designed/denom >= 0.35,
			Detail: fmt.Sprintf("designed scenes %.0f%% of runtime", 100*st.designed/denom)},
		{Name: "device_repetition", Pass: st.deviceMaxRun < 4,
			Detail: fmt.Sprintf("longest same-device run %d scenes (max 3)", st.deviceMaxRun)},
		{Name: "text_face_collisions", Pass: st.collisions == 0,
			Detail: fmt.Sprintf("%d text/face collisions", st.collisions)},
		{Name: "caption_coverage", Pass: captionPass,
			Detail: fmt.Sprintf("footage/composite %.0f%% of runtime", 100*st.captionCoverage/denom)},
		{Name: "music_present", Pass: st.music, Detail: musicDetail},
	}
}

// PlanMetrics returns the E-lite baseline numbers for a plan as plain
// floats, persisted as plan-metrics.json next to qa.json.
func PlanMetrics(p *ir.Plan, f *facts.Facts) map[string]float64 {
	st := computePlanStats(p, f)
	m := map[string]float64{
		"duration_s":         st.total,
		"faceless_share":     0,
		"longest_faceless_s": st.longestFaceless,
		"longest_static_s":   st.longestStatic,
		"designed_share":     0,
		"caption_coverage":   0,
		"cuts_per_min":       st.cutsPerMin,
		"device_max_run":     float64(st.deviceMaxRun),
		"collisions":         float64(st.collisions),
		"music_present":      0,
	}
	if st.total > 0 {
		m["faceless_share"] = st.faceless / st.total
		m["designed_share"] = st.designed / st.total
		m["caption_coverage"] = st.captionCoverage / st.total
	}
	if st.music {
		m["music_present"] = 1
	}
	if f != nil {
		m["loudness_lufs"] = f.Audio.LUFS
		m["words"] = float64(len(f.Transcript.Words))
	}
	return m
}

// deviceKey identifies a scene's device for repetition/diversity
// metrics: kind + canonical component + layout.
func deviceKey(s ir.Scene) string {
	return s.Kind + "|" + ir.CanonicalComponent(s.Component) + "|" + s.Layout
}

// DeviceSimilarity is the Jaccard similarity of consecutive-device
// bigrams between two scene sequences (0 = unrelated, 1 = identical
// device grammar). Reported as a diagnostic: legitimate similarity
// between two talking-head lessons is fine; near-1.0 across very
// different content means the planner has one house template.
// DiversityWarnThreshold is the device-bigram Jaccard above which a
// new edit is warned as template reuse. Evidence (NEXT-STEPS B1):
// cross-video pairs measured 0.07–0.21, same-source replan 0.33 —
// 0.60 keeps ~2-3x headroom over legitimate similarity.
const DiversityWarnThreshold = 0.60

// DiversityCheck reports the similarity verdict as a QA result.
// Non-blocking like every other QA failure in jobs/pipeline output:
// the render already happened; the warning is for the human reviewing
// qa.json, and for calibrating the planner doctrine over time.
func DiversityCheck(sim float64) CheckResult {
	return CheckResult{
		Name: "device_diversity",
		Pass: sim <= DiversityWarnThreshold,
		Detail: fmt.Sprintf("device-sequence similarity %.2f vs previous edit (warn above %.2f)",
			sim, DiversityWarnThreshold),
	}
}

func DeviceSimilarity(a, b []ir.Scene) float64 {
	grams := func(scenes []ir.Scene) map[string]bool {
		m := map[string]bool{}
		if len(scenes) == 1 {
			m[deviceKey(scenes[0])] = true
			return m
		}
		for i := 0; i+1 < len(scenes); i++ {
			m[deviceKey(scenes[i])+"->"+deviceKey(scenes[i+1])] = true
		}
		return m
	}
	A, B := grams(a), grams(b)
	if len(A) == 0 || len(B) == 0 {
		return 0
	}
	inter := 0
	for k := range A {
		if B[k] {
			inter++
		}
	}
	return float64(inter) / float64(len(A)+len(B)-inter)
}

// dominantSceneType is the facts scene type covering the most source
// time. Screen recordings are legitimately faceless for long stretches
// (the content IS the screen); talking heads are not.
func dominantSceneType(f *facts.Facts) string {
	if f == nil || len(f.Scenes) == 0 {
		return "face_cam"
	}
	totals := map[string]float64{}
	for _, s := range f.Scenes {
		totals[s.Type] += s.End - s.Start
	}
	best, bestD := "face_cam", -1.0
	for k, v := range totals {
		if v > bestD {
			best, bestD = k, v
		}
	}
	return best
}
