package composition

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
)

// mediaAsset is the project-relative path scenes reference for footage.
const mediaAsset = "assets/footage.mp4"

// gsapJS is the vendored GSAP runtime (standard license, header
// retained in-file). Generated projects reference it locally so
// renders never depend on the jsdelivr CDN.
//
//go:embed assets/gsap.min.js
var gsapJS []byte

// Project is a generated HyperFrames project on disk.
type Project struct {
	Dir       string
	TotalDur  float64
	Width     int
	Height    int
	Scenes    []ir.Scene // source scenes, index-aligned with SceneDur/SceneKind
	SceneDur  []float64  // output-timeline span per scene, in order
	SceneKind []string
}

// BuildProject writes a complete HyperFrames project for p's scenes into
// dir and links src as the footage asset. grade is a raw
// data-color-grading JSON payload applied to footage <video> elements
// ("" = ungraded). assetsDir holds loose files referenced by image scenes
// (scene.Src is a basename resolved under it, staged to assets/). Returns
// the project descriptor.
func BuildProject(dir string, p *ir.Plan, src string, out ir.Output, grade string, assetsDir string, kit BrandKit, words []facts.Word, faces []facts.FaceSample) (*Project, error) {
	if len(p.Scenes) == 0 {
		return nil, fmt.Errorf("composition: plan has no scenes")
	}
	if err := os.MkdirAll(filepath.Join(dir, "compositions"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o755); err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(dir, "assets", "gsap.min.js"), string(gsapJS)); err != nil {
		return nil, fmt.Errorf("composition: write gsap asset: %w", err)
	}
	// HF resolves asset paths relative to the project dir, so the link
	// target must be absolute — a relative src would dangle inside assets/.
	needsFootage := false
	for _, s := range p.Scenes {
		if s.Kind == ir.SceneFootage || s.Kind == ir.SceneComposite ||
			ir.CanonicalComponent(s.Component) == "compare_card" {
			needsFootage = true
			break
		}
	}
	if needsFootage {
		abs, err := filepath.Abs(src)
		if err != nil {
			return nil, fmt.Errorf("composition: resolve footage path: %w", err)
		}
		if _, err := os.Stat(abs); err != nil {
			return nil, fmt.Errorf("composition: footage source missing: %w", err)
		}
		link := filepath.Join(dir, mediaAsset)
		_ = os.Remove(link) // clear stale link/file from a previous build
		if err := os.Symlink(abs, link); err != nil {
			return nil, fmt.Errorf("composition: link footage asset: %w", err)
		}
	}

	proj := &Project{Dir: dir, Width: out.Width, Height: out.Height, Scenes: p.Scenes}
	var hosts strings.Builder
	start := 0.0
	regWritten := map[string]bool{}
	for i, s := range p.Scenes {
		id := fmt.Sprintf("scene-%02d", i)
		// Registry components are complete sub-compositions with their own
		// fixed duration — the scene slot becomes the component's duration
		// (normalized back into the plan so review/QA stay consistent).
		if s.Kind == ir.SceneCard {
			if rc := lookupRegistry(s.Component); rc != nil {
				p.Scenes[i].Dur = rc.Dur
				if !regWritten[rc.Name] {
					if err := writeFile(filepath.Join(dir, "compositions", "reg-"+rc.Name+".html"), rc.HTML); err != nil {
						return nil, err
					}
					regWritten[rc.Name] = true
				}
				vars := ""
				if len(s.Params) > 0 {
					if b, err := json.Marshal(s.Params); err == nil {
						// Single-quoted attr: a raw ' in params would break
						// out — \u0027 is valid JSON escaping, decoded by
						// the variable parser.
						safe := strings.ReplaceAll(string(b), "'", "\\u0027")
						vars = fmt.Sprintf(` data-variable-values='%s'`, safe)
					}
				}
				hosts.WriteString(fmt.Sprintf(
					`<div id="%s" class="clip" data-composition-id="%s" data-composition-src="compositions/reg-%s.html" data-start="%s" data-duration="%s" data-track-index="0" data-track-kind="graphics"%s></div>`+"\n",
					id, id, rc.Name, fnum(start), fnum(rc.Dur), vars))
				proj.SceneDur = append(proj.SceneDur, rc.Dur)
				proj.SceneKind = append(proj.SceneKind, s.Kind)
				start += rc.Dur
				continue
			}
		}
		if s.Kind == ir.SceneImage {
			// Stage the still into assets/ and point the scene at the
			// project-relative path. Missing files degrade to the brand
			// ground — a promo render never dies over one product shot.
			base := filepath.Base(s.Src)
			local := filepath.Join(assetsDir, base)
			if assetsDir == "" {
				local = s.Src
			}
			if b, err := os.ReadFile(local); err == nil {
				if err := writeFile(filepath.Join(dir, "assets", base), string(b)); err != nil {
					return nil, err
				}
				p.Scenes[i].Src = "assets/" + base
				s.Src = p.Scenes[i].Src
			} else {
				log.Printf("[composition] image asset %q missing (%v) — scene renders on brand ground", s.Src, err)
				p.Scenes[i].Src = ""
				s.Src = ""
			}
		}
		d := s.Duration()
		var spans []overlaySpan
		for _, ov := range p.Overlays {
			if ov.Text == "" {
				continue
			}
			od := ov.Dur
			if od <= 0 {
				od = 1.5
			}
			lo := maxf(ov.At, start)
			hi := minf(ov.At+od, start+d)
			if hi > lo+0.05 {
				spans = append(spans, overlaySpan{Start: lo - start, Dur: hi - lo, Text: ov.Text, Kind: ov.Type})
			}
		}
		if err := writeFile(filepath.Join(dir, "compositions", id+".html"),
			sceneFile(s, id, out.Width, out.Height, grade, kit, words, faces, spans)); err != nil {
			return nil, err
		}
		hosts.WriteString(fmt.Sprintf(
			`<div id="%s" class="clip" data-composition-id="%s" data-composition-src="compositions/%s.html" data-start="%s" data-duration="%s" data-track-index="0" data-track-kind="graphics"></div>`+"\n",
			id, id, id, fnum(start), fnum(d)))
		proj.SceneDur = append(proj.SceneDur, d)
		proj.SceneKind = append(proj.SceneKind, s.Kind)
		start += d
	}
	proj.TotalDur = start

	meta := fmt.Sprintf(`{"id":"creatorscut-%d","name":"creatorscut render","createdAt":"%s"}`,
		out.Width, "2026-01-01T00:00:00.000Z")
	pkg := `{"name":"creatorscut-render","private":true,"type":"module","scripts":{"render":"npx --yes hyperframes@` + media.HFVersion + ` render"}}` + "\n"

	files := map[string]string{
		"package.json":     pkg,
		"meta.json":        meta,
		"hyperframes.json": hfConfig,
		"index.html":       indexHTML(proj, hosts.String()),
	}
	for name, content := range files {
		if err := writeFile(filepath.Join(dir, name), content); err != nil {
			return nil, err
		}
	}
	return proj, nil
}

const hfConfig = `{
  "$schema": "https://hyperframes.heygen.com/schema/hyperframes.json",
  "paths": {"blocks": "compositions", "components": "compositions/components", "assets": "assets"},
  "media": {"autoProxy": true}
}
`

// indexHTML is the root composition: one full-frame mount per scene, all
// back-to-back on a single lane. The root timeline stays empty — the runtime
// drives each scene's own timeline.
func indexHTML(p *Project, hosts string) string {
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
<meta charset="UTF-8"/>
<meta name="viewport" content="width=%d, height=%d"/>
<script src="assets/gsap.min.js"></script>
<style>
*{margin:0;padding:0;box-sizing:border-box}
html,body{margin:0;width:%dpx;height:%dpx;overflow:hidden;background:#000}
#root{position:relative;width:100%%;height:100%%}
.clip{position:absolute;inset:0}
</style>
</head>
<body>
<div id="root" data-composition-id="main" data-start="0" data-duration="%s" data-width="%d" data-height="%d">
%s</div>
<script>
window.__timelines=window.__timelines||{};
window.__timelines["main"]=gsap.timeline({paused:true});
window.__timelines["main"].seek(0);
</script>
</body>
</html>`, p.Width, p.Height, p.Width, p.Height,
		fnum(p.TotalDur), p.Width, p.Height, hosts)
}
