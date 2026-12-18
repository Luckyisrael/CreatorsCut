package composition

import (
	"context"
	"image"
	_ "image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
)

func TestLoadBrandKitDefaults(t *testing.T) {
	if kit := LoadBrandKit("", ""); kit != DefaultBrandKit {
		t.Fatalf("empty id: got %+v want default %+v", kit, DefaultBrandKit)
	}
	if kit := LoadBrandKit("no-such-kit", ""); kit != DefaultBrandKit {
		t.Fatalf("unknown id: got %+v want default %+v", kit, DefaultBrandKit)
	}
}

func TestLoadBrandKitCreamGold(t *testing.T) {
	kit := LoadBrandKit("cream-gold", "")
	if kit.Ground != "#f6f1e7" || kit.Ink != "#171410" || kit.Accent != "#d99100" {
		t.Fatalf("cream-gold kit wrong: %+v", kit)
	}
}

func TestBuildProjectAppliesKit(t *testing.T) {
	dir := t.TempDir()
	kit := BrandKit{ID: "test", Ground: "#f6f1e7", Ink: "#171410", Accent: "#d99100"}
	p := &ir.Plan{
		Meta: ir.Meta{Type: "talking_head_reel", Version: 2,
			Outputs: []ir.Output{{Aspect: "9:16", Width: 1080, Height: 1920}}},
		Scenes: []ir.Scene{
			{Kind: ir.SceneCard, Component: "stat_card", Text: "42", Items: []string{"percent"}, Dur: 2},
		},
	}
	if _, err := BuildProject(filepath.Join(dir, "proj"), p, "footage.mp4",
		ir.Output{Aspect: "9:16", Width: 1080, Height: 1920}, "", "", kit, nil, nil); err != nil {
		t.Fatalf("build: %v", err)
	}
	html, err := os.ReadFile(filepath.Join(dir, "proj", "compositions", "scene-00.html"))
	if err != nil {
		t.Fatalf("read scene: %v", err)
	}
	s := string(html)
	for _, want := range []string{"#f6f1e7", "#171410", "#d99100"} {
		if !strings.Contains(s, want) {
			t.Fatalf("scene HTML missing kit color %s\n---\n%s", want, s[:min(len(s), 800)])
		}
	}
	for _, bad := range []string{"#101014", "#e5487f"} {
		if strings.Contains(s, bad) {
			t.Fatalf("scene HTML still contains default color %s", bad)
		}
	}
}

func TestBuildProjectMissingFootageErrors(t *testing.T) {
	dir := t.TempDir()
	p := &ir.Plan{
		Meta: ir.Meta{Type: "talking_head_reel", Version: 2,
			Outputs: []ir.Output{{Aspect: "9:16", Width: 1080, Height: 1920}}},
		Scenes: []ir.Scene{
			{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 2},
		},
	}
	_, err := BuildProject(filepath.Join(dir, "proj"), p, filepath.Join(dir, "nope.mp4"),
		ir.Output{Aspect: "9:16", Width: 1080, Height: 1920}, "", "", DefaultBrandKit, nil, nil)
	if err == nil {
		t.Fatal("expected error for missing footage source, got nil")
	}
}

// List items are phrases: the flex column must not shrink-wrap them
// mid-phrase (frame inspection on FreshTest showed "Define / objective"
// wrapping inside its own item).
func TestListItemsDoNotWrap(t *testing.T) {
	s := ir.Scene{Kind: ir.SceneCard, Component: "list_card", Text: "KEY STEPS",
		Items: []string{"Define objective", "Set budget"}, Dur: 2}
	out := sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil)
	if !strings.Contains(out, "white-space:nowrap") {
		t.Fatalf("list items missing nowrap:\n%s", out[:min(len(out), 800)])
	}
}

// Full-layout footage must crop-cover the frame: without the .footage
// object-fit rule the video pillarboxes with black bars (caught by
// frame inspection on a real render, not by any test).
func TestFootageVideoCoversFrame(t *testing.T) {
	s := ir.Scene{Kind: ir.SceneFootage, Src: "assets/footage.mp4", In: 0, Out: 5, Layout: ir.LayoutFull}
	out := sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil)
	if !strings.Contains(out, `class="clip footage"`) {
		t.Fatalf("footage video missing cover class:\n%s", out[:min(len(out), 800)])
	}
	comp := ir.Scene{Kind: ir.SceneComposite, Src: "assets/footage.mp4", In: 0, Out: 5, Text: "band"}
	out = sceneFile(comp, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil)
	if !strings.Contains(out, `class="clip footage"`) {
		t.Fatalf("composite video missing cover class:\n%s", out[:min(len(out), 800)])
	}
}

// Headlines must be large enough to read at phone size on a 1080px
// canvas (frame inspection showed 56px titles vanishing in the frame),
// and sub/list text must inherit a scaled root size, not the 16px
// browser default.
func TestTitleSizeScalesWithCanvas(t *testing.T) {
	if sz := titleSize(1080); sz < 120 || sz > 140 {
		t.Fatalf("titleSize(1080)=%d, want ~129 (12%% of width)", sz)
	}
	s := ir.Scene{Kind: ir.SceneCard, Component: "text_card", Text: "HEADLINE", Dur: 2}
	out := sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil)
	if !strings.Contains(out, "font-size:108px") {
		t.Fatalf("scene root missing scaled font-size:\n%s", out[:min(len(out), 800)])
	}
	if !strings.Contains(out, "font-size:129px") {
		t.Fatalf("text_card title not sized via titleSize:\n%s", out[:min(len(out), 800)])
	}
}

// The performing components must emit their animated ids and content
// hooks — a template that renders without its JS targets is silent slop.
func TestPerformingComponentsRender(t *testing.T) {
	cases := []struct {
		scene ir.Scene
		want  []string
	}{
		{ir.Scene{Kind: ir.SceneCard, Component: "diagram_card", Text: "LISTEN", Items: []string{"quiet room"}, Params: map[string]any{"icon": "waveform"}}, []string{"wbar", "dg-title"}},
		{ir.Scene{Kind: ir.SceneCard, Component: "diagram_card", Text: "GROW", Params: map[string]any{"icon": "chart"}}, []string{`pathLength="100"`, `id="dg-icon"`}},
		{ir.Scene{Kind: ir.SceneCard, Component: "chat_card", Text: "FEEDBACK", Items: []string{"u: caption covers my face", "b: Moving it now"}}, []string{"bub-user", "bub-bot", "ch-0"}},
		{ir.Scene{Kind: ir.SceneCard, Component: "kinetic_slam", Text: "BIG CLAIM HERE"}, []string{`id="ks-0"`, "slam-w"}},
		{ir.Scene{Kind: ir.SceneCard, Component: "compare_card", Text: "RAW VS CLEAN", Dur: 3, Params: map[string]any{"a_in": 1.0, "b_in": 5.0}}, []string{"cmp-a", "cmp-b", "assets/footage.mp4"}},
		{ir.Scene{Kind: ir.SceneCard, Component: "mockup_card", Text: "SIGN UP", Items: []string{"Email", "Continue"}, Params: map[string]any{"highlight": 1.0}}, []string{"mock-hl", "mk-row-1"}},
	}
	for _, tc := range cases {
		body := cardBody(tc.scene, 1080, 1920, DefaultBrandKit)
		for _, want := range tc.want {
			if !strings.Contains(body, want) {
				t.Errorf("%s: body missing %q\n%s", tc.scene.Component, want, body[:min(len(body), 400)])
			}
		}
	}
	// Kinetic JS must slam words with scale+blur tweens.
	js := sceneJS(ir.Scene{Kind: ir.SceneCard, Component: "kinetic_slam", Text: "BIG CLAIM", Dur: 2}, nil, nil, nil)
	if !strings.Contains(js, "#ks-0") || !strings.Contains(js, "scale:1.45") {
		t.Fatalf("kinetic JS missing slam tween: %s", js[:min(len(js), 400)])
	}
	// Typed words land at length-weighted times, not uniform steps.
	js = sceneJS(ir.Scene{Kind: ir.SceneCard, Component: "typed_card", Text: "a bb ccc", Dur: 3}, nil, nil, nil)
	if !strings.Contains(js, "#ty-w-2") {
		t.Fatalf("typed JS missing word tweens: %s", js[:min(len(js), 400)])
	}
}

// Footage punch-ins scale the wrapper (never the timed <video>), and
// rail captions + keyword overlays land inside footage scenes at
// scene-local times derived from transcript words / output timeline.
func TestFootageZoomCaptionsAndOverlays(t *testing.T) {
	s := ir.Scene{Kind: ir.SceneFootage, Src: "assets/footage.mp4", In: 10, Out: 16,
		Layout: ir.LayoutFull, Zoom: 1.4, Focus: []float64{0.5, 0.4}}
	words := []facts.Word{
		{Text: "hello", Start: 10.2, End: 10.6},
		{Text: "world", Start: 10.7, End: 11.1},
		{Text: "far", Start: 30, End: 30.4},
	}
	ovs := []overlaySpan{{Start: 3.0, Dur: 1.5, Text: "KEYWORD", Kind: ir.OverlayLowerThird}}
	faces := []facts.FaceSample{{T: 13, BBox: facts.BBox{X: 0.3, Y: 0.5, W: 0.4, H: 0.35}, Confidence: 0.9}}
	out := sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit, words, faces, ovs)
	for _, want := range []string{`id="vidwrap"`, "transform-origin:50.000% 40.000%", `id="cap-0"`, "hello world", `id="ol-0"`, "KEYWORD", "#vidwrap"} {
		if !strings.Contains(out, want) {
			t.Fatalf("scene HTML missing %q\n%s", want, out[:min(len(out), 900)])
		}
	}
	// Face bottom at 0.85 of frame height lifts the rail to the 20% floor.
	if !strings.Contains(out, "bottom:20.000%") {
		t.Fatalf("rail caption not lifted above low face:\n%s", out[:min(len(out), 900)])
	}
	js := sceneJS(s, ovs, captionSpans(s, words), nil)
	if !strings.Contains(js, "scale:1.400") {
		t.Fatalf("zoom tween missing: %s", js[:min(len(js), 600)])
	}
	if strings.Contains(out, "far") && strings.Contains(out, "cap-1") {
		t.Fatal("words outside the scene range leaked into captions")
	}
}

// Registry params land in a single-quoted HTML attribute — a quote in
// planner text must never break out of it.
func TestRegistryVarsEscapeBreakout(t *testing.T) {
	dir := t.TempDir()
	p := &ir.Plan{
		Meta: ir.Meta{Type: "talking_head_reel", Version: 2,
			Outputs: []ir.Output{{Aspect: "9:16", Width: 1080, Height: 1920}}},
		Scenes: []ir.Scene{
			{Kind: ir.SceneCard, Component: "chart-story", Dur: 2,
				Params: map[string]any{"title": "x'><script>alert(1)</script>"}},
		},
	}
	if _, err := BuildProject(filepath.Join(dir, "proj"), p, "footage.mp4",
		ir.Output{Aspect: "9:16", Width: 1080, Height: 1920}, "", "", DefaultBrandKit, nil, nil); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "proj", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "'><script>") {
		t.Fatalf("params broke out of the attribute:\n%s", string(b))
	}
	if !strings.Contains(string(b), "\u0027") {
		t.Fatalf("expected escaped quote in data-variable-values:\n%s", string(b))
	}
}

// Generated projects must be byte-identical for identical inputs —
// every timestamp, ordering, and formatting choice in the emitters is
// part of the determinism contract (no wall-clock, no map iteration
// leaking into output order).
func TestBuildProjectDeterministicHTML(t *testing.T) {
	src := filepath.Join(t.TempDir(), "footage.mp4")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	mk := func() *ir.Plan {
		return &ir.Plan{
			Meta: ir.Meta{Type: "talking_head_reel", Version: 2,
				Outputs: []ir.Output{{Aspect: "9:16", Width: 1080, Height: 1920}}},
			Scenes: []ir.Scene{
				{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 3, Layout: ir.LayoutFull},
				{Kind: ir.SceneCard, Component: "typed_card", Text: "deterministic output every time", Dur: 2},
			},
		}
	}
	var first map[string][]byte
	for i := 0; i < 2; i++ {
		dir := filepath.Join(t.TempDir(), "proj")
		if _, err := BuildProject(dir, mk(), src, ir.Output{Aspect: "9:16", Width: 1080, Height: 1920}, "", "", DefaultBrandKit, nil, nil); err != nil {
			t.Fatal(err)
		}
		cur := map[string][]byte{}
		for _, name := range []string{"index.html", "compositions/scene-00.html", "compositions/scene-01.html"} {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			cur[name] = b
		}
		if first == nil {
			first = cur
			continue
		}
		for name, b := range cur {
			if string(b) != string(first[name]) {
				t.Errorf("%s differs between builds", name)
			}
		}
	}
}

// TestDeterminismSmoke renders the same project twice and compares a
// mid-scene frame pixel-wise (mean abs diff < 2.0). Gated behind
// CC_SMOKE=1: two headless-Chrome renders take minutes.
func TestDeterminismSmoke(t *testing.T) {
	if os.Getenv("CC_SMOKE") != "1" {
		t.Skip("set CC_SMOKE=1")
	}
	root := repoRoot()
	if root == "" {
		t.Skip("repo root not found")
	}
	src := filepath.Join(root, "testdata", "test_talking_head.mp4")
	frames := make([]string, 2)
	for i := 0; i < 2; i++ {
		dir := t.TempDir()
		p := &ir.Plan{
			Meta: ir.Meta{Type: "talking_head_reel", Version: 2,
				Outputs: []ir.Output{{Aspect: "9:16", Width: 1080, Height: 1920}}},
			Scenes: []ir.Scene{
				{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 3, Layout: ir.LayoutFull},
				{Kind: ir.SceneCard, Component: "text_card", Text: "HELLO", Dur: 2},
			},
		}
		proj, err := BuildProject(filepath.Join(dir, "proj"), p, src,
			ir.Output{Aspect: "9:16", Width: 1080, Height: 1920}, "", "", DefaultBrandKit, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "out.mp4")
		if err := RunHyperFrames(context.Background(), proj.Dir, out, RenderOpts{Timeout: 10 * time.Minute}); err != nil {
			t.Fatalf("render %d: %v", i, err)
		}
		jpg := filepath.Join(dir, "frame.jpg")
		cmd := exec.Command(media.FFmpegBin(), "-y", "-v", "error", "-ss", "1", "-i", out, "-frames:v", "1", jpg)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("extract frame: %v\n%s", err, b)
		}
		frames[i] = jpg
	}
	decode := func(path string) image.Image {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, _, err := image.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	a, b := decode(frames[0]), decode(frames[1])
	bounds := a.Bounds()
	if bounds != b.Bounds() {
		t.Fatalf("frame bounds differ: %v vs %v", bounds, b.Bounds())
	}
	var sum uint64
	var n uint64
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			sum += uint64(absDiff(int(r1>>8), int(r2>>8)) + absDiff(int(g1>>8), int(g2>>8)) + absDiff(int(b1>>8), int(b2>>8)))
			n += 3
		}
	}
	if mean := float64(sum) / float64(n); mean > 2.0 {
		t.Fatalf("mean abs pixel diff %.3f exceeds 2.0 — renders are not deterministic", mean)
	}
}

func absDiff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

// Composite slams ride over footage: they must justify to the lower
// third so the words never cover the speaker's face.
func TestCompositeSlamJustifiesLow(t *testing.T) {
	s := ir.Scene{Kind: ir.SceneComposite, Component: "kinetic_slam", Src: "x.mp4", In: 0, Out: 6, Dur: 6, Text: "PRICE MATTERS"}
	out := sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil)
	if !strings.Contains(out, ".composite-overlay .slam-wrap{flex-direction:column;flex-wrap:nowrap;justify-content:flex-end") {
		t.Fatalf("composite slam not justified low:\n%s", out[:min(len(out), 900)])
	}
	if !strings.Contains(out, "composite-overlay") || !strings.Contains(out, `id="ks-0"`) || !strings.Contains(out, `fromTo("#ks-0"`) {
		t.Fatalf("composite kinetic slam not rendered over footage:\n%s", out[:min(len(out), 900)])
	}
}

// Composite stat text rides over bright footage: accent-pink on raw
// footage measured 1.26:1 and failed the HF contrast gate. Dark pills
// behind stat text + the overlay scrim keep it ≥3:1.
func TestCompositeStatPills(t *testing.T) {
	s := ir.Scene{Kind: ir.SceneComposite, Component: "stat_card", Src: "x.mp4", In: 0, Out: 6, Dur: 6, Text: "AFRICA", Items: []string{"WHERE PRICE MATTERS"}}
	out := sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil)
	for _, want := range []string{".composite-overlay .stat-num{background:rgba(10,10,10,.82)", ".composite-overlay .stat-label{background:rgba(10,10,10,.82)", ".composite-overlay{position:absolute;inset:0;background:rgba(8,8,12,.55);color:#fff"} {
		if !strings.Contains(out, want) {
			t.Fatalf("composite stat missing %q", want)
		}
	}
}

// Rail captions must not stack under a composite card's designed text.
func TestCompositeCardHasNoRailCaptions(t *testing.T) {
	w := []facts.Word{{Text: "hello", Start: 1, End: 2}}
	comp := ir.Scene{Kind: ir.SceneComposite, Component: "stat_card", Src: "x.mp4", In: 0, Out: 6, Dur: 6}
	if got := captionSpans(comp, w); len(got) != 0 {
		t.Fatalf("composite stat_card captions: got %v want none", got)
	}
	foot := ir.Scene{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 6, Dur: 6}
	if got := captionSpans(foot, w); len(got) == 0 {
		t.Fatal("footage scene lost its rail captions")
	}
}

// Overlays must not paint over composite card text, and rail captions
// must yield to hero overlays (HF layout gate failures, live-verified).
func TestOverlayCaptionCollisionsSuppressed(t *testing.T) {
	ovs := []overlaySpan{{Start: 0, Dur: 3, Text: "HERO", Kind: ir.OverlayHeroText}}
	comp := ir.Scene{Kind: ir.SceneComposite, Component: "diagram_card", Src: "x.mp4", In: 0, Out: 6, Dur: 6, Text: "AFRICA"}
	out := sceneFile(comp, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, ovs)
	if strings.Contains(out, `id="ol-0"`) {
		t.Fatalf("overlay rendered over composite card:\n%s", out[:min(len(out), 900)])
	}

	foot := ir.Scene{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 10, Dur: 10}
	inside := []facts.Word{{Text: "hello", Start: 1, End: 2}}
	if got := sceneCaptions(foot, inside, ovs); len(got) != 0 {
		t.Fatalf("caption inside hero window kept: %v", got)
	}
	outside := []facts.Word{{Text: "later", Start: 7, End: 8}}
	if got := sceneCaptions(foot, outside, ovs); len(got) == 0 {
		t.Fatal("caption outside hero window dropped")
	}
	// Lower-third labels share the rail seat too: captions yield.
	labelOvs := []overlaySpan{{Start: 0, Dur: 3, Text: "KEY", Kind: ir.OverlayLowerThird}}
	if got := sceneCaptions(foot, inside, labelOvs); len(got) != 0 {
		t.Fatalf("caption inside label window kept: %v", got)
	}
}

// Composite card text must shift clear of the measured face, and
// overlays must sit below the chin — not center-frame over the eyes.
func TestFaceSafeTextPlacement(t *testing.T) {
	bigFace := []facts.FaceSample{{T: 3, BBox: facts.BBox{X: 0.25, Y: 0.12, W: 0.5, H: 0.43}, Confidence: 0.9}}
	comp := ir.Scene{Kind: ir.SceneComposite, Component: "diagram_card", Layout: ir.LayoutFull, Src: "x.mp4", In: 0, Out: 6, Dur: 6, Text: "PILLARS"}
	out := sceneFile(comp, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, bigFace, nil)
	if !strings.Contains(out, "transform:translateY(2") {
		t.Fatalf("composite text not shifted below big face:\n%s", out[:min(len(out), 900)])
	}

	lowFace := []facts.FaceSample{{T: 3, BBox: facts.BBox{X: 0.3, Y: 0.55, W: 0.4, H: 0.25}, Confidence: 0.9}} // chin 0.80
	foot := ir.Scene{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 6, Dur: 6}
	ovs := []overlaySpan{{Start: 0, Dur: 3, Text: "KEY", Kind: ir.OverlayLowerThird}}
	out = sceneFile(foot, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, lowFace, ovs)
	if !strings.Contains(out, `style="bottom:`) || strings.Contains(out, "bottom:36.000%") {
		t.Fatalf("lower-third not chin-aware for low face:\n%s", out[:min(len(out), 900)])
	}
}

// PiP composites put the graphic on the designed canvas with the
// speaker in a window — text physically cannot cover the face.
func TestCompositePiPLayout(t *testing.T) {
	s := ir.Scene{Kind: ir.SceneComposite, Component: "diagram_card", Layout: ir.LayoutPiP,
		Src: "x.mp4", In: 0, Out: 6, Dur: 6, Text: "PILLARS", Items: []string{"Budget"}}
	out := sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil)
	for _, want := range []string{`class="pip-frame"`, `id="dg-title"`, "pip-canvas-text", "right:44%;bottom:24%"} {
		if !strings.Contains(out, want) {
			t.Fatalf("pip composite missing %q:\n%s", want, out[:min(len(out), 900)])
		}
	}
	if strings.Contains(out, `<div class="composite-overlay"`) {
		t.Fatal("pip composite must not use the full-bleed overlay treatment")
	}
}

// Informational composites default to PiP in the renderer even when
// the planner omits layout — centered blocks must never cover the face.
func TestCompositeInfoDefaultsToPiP(t *testing.T) {
	s := ir.Scene{Kind: ir.SceneComposite, Component: "diagram_card",
		Src: "x.mp4", In: 0, Out: 6, Dur: 6, Text: "PILLARS"}
	out := sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil)
	if !strings.Contains(out, `class="pip-frame"`) {
		t.Fatalf("info composite without layout did not default to PiP:\n%s", out[:min(len(out), 900)])
	}

	full := s
	full.Layout = ir.LayoutFull
	out = sceneFile(full, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil)
	if strings.Contains(out, `class="pip-frame"`) || !strings.Contains(out, `<div class="composite-overlay"`) {
		t.Fatal("layout=full composite must stay graphic-over-footage")
	}
}

// Text over footage must render light-on-scrim: kit ink is dark by
// design for light card grounds, and dark-on-dark was invisible
// (New.mp4 diagram title over a dark suit).
func TestCompositeLightTextFloor(t *testing.T) {
	s := ir.Scene{Kind: ir.SceneComposite, Component: "diagram_card", Layout: ir.LayoutFull,
		Src: "x.mp4", In: 0, Out: 6, Dur: 6, Text: "THE REQUIREMENT"}
	out := sceneFile(s, "scene-00", 1080, 1920, "", DefaultBrandKit, nil, nil, nil)
	for _, want := range []string{".composite-overlay .card-title{color:#fff}", ".composite-overlay .card-sub{color:#fff"} {
		if !strings.Contains(out, want) {
			t.Fatalf("composite missing light-text rule %q", want)
		}
	}
}

// Caption phrases must break at sentence/clause boundaries, not at an
// arbitrary timebox mid-clause (S5; live fragments: "buy it they will
// instantly", trailing lone words).
func TestCaptionPhraseGrouping(t *testing.T) {
	foot := ir.Scene{Kind: ir.SceneFootage, Src: "x.mp4", In: 0, Out: 10, Dur: 10}
	mk := func(texts []string, start float64) []facts.Word {
		var ws []facts.Word
		for i, tx := range texts {
			ws = append(ws, facts.Word{Text: tx, Start: start + float64(i)*0.4, End: start + float64(i)*0.4 + 0.3})
		}
		return ws
	}
	ws := mk([]string{"Hello", "world.", "this", "is", "great,", "really"}, 0.5)
	got := captionSpans(foot, ws)
	var texts []string
	for _, g := range got {
		texts = append(texts, g.Text)
	}
	want := []string{"Hello world.", "this is great, really"}
	if strings.Join(texts, "|") != strings.Join(want, "|") {
		t.Fatalf("groups=%q want %q", texts, want)
	}

	// Lone trailing word folds into the previous phrase.
	ws2 := append(mk([]string{"One", "two"}, 1), facts.Word{Text: "three", Start: 4.5, End: 4.8})
	got = captionSpans(foot, ws2)
	if len(got) != 1 || got[0].Text != "One two three" {
		t.Fatalf("orphan merge failed: %+v", got)
	}
}
