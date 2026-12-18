// Package jobs owns the job state machine and runs pipeline stages.
// Stages are idempotent; status transitions are persisted through Store.
package jobs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"creatorscut/internal/notify"
	"creatorscut/internal/store"
	"creatorscut/pkg/facts"
	"creatorscut/pkg/ir"
	"creatorscut/workers/analyze"
	"creatorscut/workers/composition"
	"creatorscut/workers/ingest"
	"creatorscut/workers/plan"
	"creatorscut/workers/render"
)

// Status values follow the pipeline lifecycle.
const (
	StatusQueued           = "queued"
	StatusIngesting        = "ingesting"
	StatusAnalyzing        = "analyzing"
	StatusAwaitingApproval = "awaiting_approval"
	StatusRendering        = "rendering"
	StatusDone             = "done"
	StatusFailed           = "failed"
	StatusRejected         = "rejected"
)

// Job is one render request against a project.
type Job struct {
	ID         string `json:"id"`
	ProjectID  string `json:"project_id"`
	SourcePath string `json:"source_path"`
	// Mode is "" (footage pipeline) or "promo" (script→voiceover→ad).
	Mode      string    `json:"mode,omitempty"`
	Script    string    `json:"script,omitempty"` // promo narration text or .txt path
	Voice     string    `json:"voice,omitempty"`  // promo TTS voice id
	Assets    []string  `json:"assets,omitempty"` // promo product/brand files or dirs
	Status    string    `json:"status"`
	Stage     string    `json:"stage,omitempty"`
	WorkDir   string    `json:"work_dir"`
	OutDir    string    `json:"out_dir"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Project groups jobs + artifacts.
type Project struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Manager creates jobs and executes the pipeline.
type Manager struct {
	Store    *store.Store
	RootDir  string // base dir for work/out artifacts
	Aspect   string
	CapStyle string
	Quality  render.Quality  // empty → preview
	Notify   notify.Notifier // nil → no-op
}

func NewManager(st *store.Store, root string) *Manager {
	return &Manager{Store: st, RootDir: root, Aspect: "9:16", CapStyle: "clean",
		Quality: render.Preview, Notify: notify.Nop{}}
}

// CreateProject persists a new project.
func (m *Manager) CreateProject(name string) (*Project, error) {
	p := &Project{
		ID:        fmt.Sprintf("p_%d", time.Now().UnixNano()),
		Name:      name,
		CreatedAt: time.Now().UTC(),
	}
	if err := m.Store.Save("project", p.ID, p); err != nil {
		return nil, err
	}
	return p, nil
}

// CreateJob registers a job for srcPath under projectID.
func (m *Manager) CreateJob(projectID, srcPath string) (*Job, error) {
	if _, err := os.Stat(srcPath); err != nil {
		return nil, fmt.Errorf("source not found: %w", err)
	}
	if !m.sourceAllowed(srcPath) {
		return nil, fmt.Errorf("source outside data dir: %s (set CREATORSCUT_ALLOW_ANY_SOURCE=1 for dev fixtures)", srcPath)
	}
	id := fmt.Sprintf("j_%d", time.Now().UnixNano())
	j := &Job{
		ID:         id,
		ProjectID:  projectID,
		SourcePath: srcPath,
		Status:     StatusQueued,
		WorkDir:    filepath.Join(m.RootDir, "work", id),
		OutDir:     filepath.Join(m.RootDir, "out", id),
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	if err := m.Store.Save("job", j.ID, j); err != nil {
		return nil, err
	}
	return j, nil
}

// CreatePromo registers an ad/promo job: script narration + optional
// product assets, no source footage. Runs the same approval gate.
func (m *Manager) CreatePromo(projectID, script, voice string, assets []string) (*Job, error) {
	id := fmt.Sprintf("j_%d", time.Now().UnixNano())
	j := &Job{
		ID:        id,
		ProjectID: projectID,
		Mode:      "promo",
		Script:    script,
		Voice:     voice,
		Assets:    assets,
		Status:    StatusQueued,
		WorkDir:   filepath.Join(m.RootDir, "work", id),
		OutDir:    filepath.Join(m.RootDir, "out", id),
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	if err := m.Store.Save("job", j.ID, j); err != nil {
		return nil, err
	}
	return j, nil
}

// GetJob loads a job by id.
func (m *Manager) GetJob(id string) (*Job, error) {
	var j Job
	if err := m.Store.Load("job", id, &j); err != nil {
		return nil, err
	}
	return &j, nil
}

// Approve marks an awaiting_approval job as approved and kicks off render.
func (m *Manager) Approve(ctx context.Context, id string) (*Job, error) {
	j, err := m.GetJob(id)
	if err != nil {
		return nil, err
	}
	if j.Status != StatusAwaitingApproval {
		return nil, fmt.Errorf("job %s not awaiting approval (status %s)", id, j.Status)
	}
	j.Status = StatusRendering
	j.UpdatedAt = time.Now().UTC()
	if err := m.Store.Save("job", j.ID, j); err != nil {
		return nil, err
	}
	go m.runRender(ctx, j)
	return j, nil
}

// Reject marks an awaiting_approval job as rejected — terminal, no render.
func (m *Manager) Reject(id string) (*Job, error) {
	j, err := m.GetJob(id)
	if err != nil {
		return nil, err
	}
	if j.Status != StatusAwaitingApproval {
		return nil, fmt.Errorf("job %s not awaiting approval (status %s)", id, j.Status)
	}
	j.Status = StatusRejected
	j.UpdatedAt = time.Now().UTC()
	if err := m.Store.Save("job", j.ID, j); err != nil {
		return nil, err
	}
	m.notify(j, "edit rejected")
	return j, nil
}

func (m *Manager) setStatus(j *Job, status, stage string) {
	j.Status = status
	j.Stage = stage
	j.UpdatedAt = time.Now().UTC()
	if err := m.Store.Save("job", j.ID, j); err != nil {
		log.Printf("[jobs] save status %s for %s: %v", status, j.ID, err)
	}
	switch status {
	case StatusAwaitingApproval:
		m.notify(j, "edit plan ready for review")
	case StatusDone:
		m.notify(j, "video ready")
	case StatusFailed:
		m.notify(j, "job failed: "+j.Error)
	}
}

func (m *Manager) notify(j *Job, msg string) {
	if m.Notify != nil {
		m.Notify.Notify(context.Background(), j.ID, j.Status, msg)
	}
}

func (m *Manager) fail(j *Job, err error) {
	j.Status = StatusFailed
	j.Error = err.Error()
	j.UpdatedAt = time.Now().UTC()
	if err := m.Store.Save("job", j.ID, j); err != nil {
		log.Printf("[jobs] save failure for %s: %v", j.ID, err)
	}
	m.notify(j, "job failed: "+err.Error())
}

// Run executes ingest→analyze→plan synchronously up to the approval gate.
// Render runs after Approve. Safe to call in a goroutine.
func (m *Manager) Run(ctx context.Context, j *Job) {
	defer func() {
		if r := recover(); r != nil {
			m.fail(j, fmt.Errorf("panic: %v", r))
		}
	}()
	if err := os.MkdirAll(j.WorkDir, 0o755); err != nil {
		m.fail(j, err)
		return
	}
	if err := os.MkdirAll(j.OutDir, 0o755); err != nil {
		m.fail(j, err)
		return
	}
	if j.Mode == "promo" {
		m.runPromo(ctx, j)
		return
	}

	m.setStatus(j, StatusIngesting, "ingest")
	ing := &ingest.Stage{WorkDir: j.WorkDir}
	io, err := ing.Run(ctx, j.SourcePath)
	if err != nil {
		m.fail(j, fmt.Errorf("ingest: %w", err))
		return
	}

	m.setStatus(j, StatusAnalyzing, "analyze")
	an := &analyze.Stage{WorkDir: j.WorkDir}
	f, err := an.Run(ctx, io.Mezzanine)
	if err != nil {
		m.fail(j, fmt.Errorf("analyze: %w", err))
		return
	}
	writeArtifact(j.OutDir, "facts.json", f)

	m.setStatus(j, StatusAnalyzing, "plan")
	pp := plan.Params{SrcKey: io.Mezzanine, Aspect: m.Aspect,
		CaptionSt: m.CapStyle, CaptionOn: true, Scenes: true, TwoPass: true,
		AssetsManifest:   plan.AssetManifest(plan.MusicDir(), os.Getenv("SFX_DIR")),
		MusicTrack:       plan.FirstMusicTrack(plan.MusicDir()),
		RegistryManifest: composition.RegistryCatalogText(),
		BrandKitManifest: composition.BrandKitCatalogText()}
	doctrine := plan.DoctrineFromEnv()
	plannerName, provModel, provTemp := "baseline", "", 0.0
	var p *ir.Plan
	cfg := plan.FromEnv()
	if cfg != nil {
		var lp *ir.Plan
		var err error
		if pp.TwoPass {
			lp, err = cfg.GenerateTwoPass(ctx, f, pp, plan.DoctrineForPass("brief"), plan.DoctrineForPass("scenes"))
		} else {
			lp, err = cfg.Generate(ctx, f, pp, doctrine)
		}
		if err == nil {
			p = lp
			plannerName, provModel, provTemp = "llm", cfg.Model, cfg.Temperature
		}
	}
	if p == nil {
		p, err = plan.Baseline(f, pp)
		if err != nil {
			m.fail(j, fmt.Errorf("plan: %w", err))
			return
		}
	}
	if plan.EnsureMusic(p, plan.FirstMusicTrack(plan.MusicDir())) {
		fmt.Fprintf(os.Stderr, "[jobs] %s music defaulted from local library\n", j.ID)
	}
	writeArtifact(j.OutDir, "plan.json", p)
	prov := plan.ComputeProvenance(f, pp, doctrine, provModel, provTemp, plannerName)
	if pp.TwoPass {
		prov = plan.ComputeProvenanceTwoPass(f, pp, plan.DoctrineForPass("brief"), plan.DoctrineForPass("scenes"), provModel, provTemp, plannerName)
	}
	writeArtifact(j.OutDir, "plan-meta.json", prov)

	if os.Getenv("CREATORSCUT_CRITIC") == "1" && cfg != nil {
		m.critiqueRevision(ctx, j, &p, f, pp, doctrine, io.Mezzanine)
	}
	m.setStatus(j, StatusAwaitingApproval, "awaiting_approval")
}

// runRender executes the render stage after approval.
func (m *Manager) runRender(ctx context.Context, j *Job) {
	defer func() {
		if r := recover(); r != nil {
			m.fail(j, fmt.Errorf("panic: %v", r))
		}
	}()
	p, err := readPlan(j.OutDir)
	if err != nil {
		m.fail(j, fmt.Errorf("load plan: %w", err))
		return
	}
	var f facts.Facts
	if err := readArtifact(j.OutDir, "facts.json", &f); err != nil {
		m.fail(j, fmt.Errorf("load facts: %w", err))
		return
	}
	// Find the mezzanine: newest .mp4 in workdir root.
	mezz, err := findMezzanine(j.WorkDir, j.SourcePath)
	if err != nil {
		m.fail(j, err)
		return
	}
	var rendered []string
	if len(p.Scenes) > 0 {
		// Scene plans render through the composition path (HyperFrames).
		hq := "draft"
		if m.quality() == render.Master {
			hq = "delivery"
		}
		opts := composition.RenderOpts{
			WorkDir:       filepath.Join(j.WorkDir, "hf"),
			HFQuality:     hq,
			Timeout:       3 * time.Hour,
			MusicDir:      plan.MusicDir(),
			SfxDir:        os.Getenv("SFX_DIR"),
			VoiceSpans:    composition.SpeechSpans(f.Transcript.Words, 0.6),
			Words:         f.Transcript.Words,
			Faces:         f.Face.Samples,
			AssetsDir:     filepath.Join(j.WorkDir, "assets"),
			BrandKitsDir:  os.Getenv("BRAND_KITS_DIR"),
			SceneCacheDir: filepath.Join(m.RootDir, "cache", "scenes"),
		}
		if j.Mode == "promo" {
			// Continuous narration under every scene; the voiceover file
			// is the single voice source (footage legs become silence).
			if _, err := os.Stat(filepath.Join(j.WorkDir, "voice", "vo.wav")); err == nil {
				opts.VoiceOver = filepath.Join(j.WorkDir, "voice", "vo.wav")
			}
		}
		planBytes, _ := os.ReadFile(filepath.Join(j.OutDir, "plan.json"))
		cacheKey := renderCacheKey(planBytes, mezz, m.quality(), os.Getenv("BRAND_KITS_DIR"))
		cacheDir := filepath.Join(m.RootDir, "cache")
		for _, o := range p.Meta.Outputs {
			dst := filepath.Join(j.OutDir, "render-"+strings.ReplaceAll(o.Aspect, ":", "x")+".mp4")
			if len(p.Meta.Outputs) == 1 {
				dst = filepath.Join(j.OutDir, "preview.mp4")
			}
			cachePath := filepath.Join(cacheDir, "render-"+cacheKey+"-"+strings.ReplaceAll(o.Aspect, ":", "x")+".mp4")
			if _, err := os.Stat(cachePath); err == nil {
				if err := copyFile(cachePath, dst); err == nil {
					fmt.Fprintf(os.Stderr, "[jobs] %s render cache hit (%s)\n", cacheKey, o.Aspect)
					rendered = append(rendered, dst)
					continue
				}
			}
			if err := composition.Render(ctx, mezz, &p, o, dst, opts.WorkDir, opts); err != nil {
				m.fail(j, fmt.Errorf("composition render: %w", err))
				return
			}
			if err := os.MkdirAll(cacheDir, 0o755); err == nil {
				_ = copyFile(dst, cachePath)
			}
			rendered = append(rendered, dst)
		}
	} else {
		rn := &render.Stage{WorkDir: filepath.Join(j.WorkDir, "render"),
			Quality: m.quality(), MusicDir: plan.MusicDir(), SfxDir: os.Getenv("SFX_DIR")}
		if len(p.Meta.Outputs) > 1 {
			rendered, err = rn.RunAll(ctx, mezz, &p, &f, j.OutDir)
		} else {
			mp4 := filepath.Join(j.OutDir, "preview.mp4")
			err = rn.Run(ctx, mezz, &p, &f, mp4)
			rendered = []string{mp4}
		}
		if err != nil {
			m.fail(j, fmt.Errorf("render: %w", err))
			return
		}
	}

	// QA on every produced output; results persisted as qa.json artifact.
	checks := p.QA
	if len(checks) == 0 {
		checks = []string{"duration_match", "black_frames", "loudness"}
	}
	expected := render.ExpectedDuration(&p)
	qaByFile := map[string][]render.CheckResult{}
	for _, path := range rendered {
		qaByFile[filepath.Base(path)] = render.RunChecks(ctx, path, expected, checks)
	}
	qaByFile["_plan"] = render.PerceivedEditChecks(&p, &f)
	metrics := render.PlanMetrics(&p, &f)
	if prev := m.previousPlanScenes(j); prev != nil {
		sim := render.DeviceSimilarity(prev, p.Scenes)
		metrics["diversity_similarity_prev"] = sim
		qaByFile["_plan"] = append(qaByFile["_plan"], render.DiversityCheck(sim))
	}
	writeArtifact(j.OutDir, "qa.json", qaByFile)
	writeArtifact(j.OutDir, "plan-metrics.json", metrics)
	m.setStatus(j, StatusDone, "done")
}

func (m *Manager) quality() render.Quality {
	if m.Quality == "" {
		return render.Preview
	}
	return m.Quality
}

// readPlan loads plan.json and migrates it to the current schema
// version (stored plans can predate the scenes spine).
func readPlan(dir string) (ir.Plan, error) {
	var p ir.Plan
	if err := readArtifact(dir, "plan.json", &p); err != nil {
		return p, err
	}
	if err := p.Migrate(); err != nil {
		return p, err
	}
	return p, nil
}

func writeArtifact(dir, name string, v any) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("[jobs] artifact dir %s: %v", dir, err)
		return
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Printf("[jobs] marshal %s: %v", name, err)
		return
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
		log.Printf("[jobs] write %s: %v", name, err)
	}
}

func readArtifact(dir, name string, v any) error {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func findMezzanine(workDir, fallback string) (string, error) {
	matches, _ := filepath.Glob(filepath.Join(workDir, "*.mp4"))
	for _, m := range matches {
		if filepath.Base(m) == "mezzanine.mp4" {
			return m, nil
		}
	}
	if len(matches) > 0 {
		return matches[0], nil
	}
	if fallback != "" {
		if _, err := os.Stat(fallback); err == nil {
			return fallback, nil
		}
	}
	return "", fmt.Errorf("no mezzanine found in %s", workDir)
}

// sourceAllowed reports whether path (absolute) lives inside the job
// data root. CREATORSCUT_ALLOW_ANY_SOURCE=1 bypasses for local dev
// fixtures outside the data dir.
func (m *Manager) sourceAllowed(path string) bool {
	if os.Getenv("CREATORSCUT_ALLOW_ANY_SOURCE") == "1" {
		return true
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	root, err := filepath.Abs(m.RootDir)
	if err != nil {
		return false
	}
	return abs == root || strings.HasPrefix(abs, root+string(filepath.Separator))
}

// renderCacheKey identifies a rendered output by everything that can
// change its pixels: plan bytes, source identity (path+size+mtime),
// quality tier, and brand-kit dir. Identical re-renders are free.
func renderCacheKey(planBytes []byte, src string, quality render.Quality, brandDir string) string {
	h := sha256.New()
	h.Write(planBytes)
	if st, err := os.Stat(src); err == nil {
		fmt.Fprintf(h, "|%s|%d|%d", src, st.Size(), st.ModTime().UnixNano())
	}
	fmt.Fprintf(h, "|%s|%s", quality, brandDir)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// previousPlanScenes returns the scenes of the most recent other job
// (by creation time), for the diversity-similarity metric.
func (m *Manager) previousPlanScenes(cur *Job) []ir.Scene {
	ids, err := m.Store.List("job")
	if err != nil {
		return nil
	}
	var best []ir.Scene
	var bestAt time.Time
	for _, id := range ids {
		if id == cur.ID {
			continue
		}
		oj, err := m.GetJob(id)
		if err != nil {
			continue
		}
		if oj.Status != StatusDone && oj.Status != StatusAwaitingApproval && oj.Status != StatusRendering {
			continue
		}
		op, err := readPlan(oj.OutDir)
		if err != nil {
			continue
		}
		if oj.CreatedAt.After(bestAt) {
			bestAt, best = oj.CreatedAt, op.Scenes
		}
	}
	return best
}

// storyboardFramePaths lists cached storyboard PNGs evenly sampled to
// at most max frames (scene order preserved).
func storyboardFramePaths(outDir string, max int) []string {
	entries, _ := os.ReadDir(filepath.Join(outDir, "story"))
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "scene-") && strings.HasSuffix(e.Name(), ".png") {
			names = append(names, filepath.Join(outDir, "story", e.Name()))
		}
	}
	if len(names) <= max {
		return names
	}
	picked := make([]string, 0, max)
	for i := 0; i < max; i++ {
		picked = append(picked, names[i*len(names)/max])
	}
	return picked
}

// critiqueRevision is the one capped vision-feedback pass: storyboard
// frames + brief go to the critic model; any issues trigger exactly
// one revision generation with the fixes appended to the doctrine.
// Failures keep the original plan (critic is secondary, never a gate).
func (m *Manager) critiqueRevision(ctx context.Context, j *Job, p **ir.Plan, f *facts.Facts, pp plan.Params, doctrine, mezz string) {
	cfg := plan.FromEnv()
	if cfg == nil {
		return
	}
	if err := m.ensureStoryboards(j, *p, mezz, f.Transcript.Words, f.Face.Samples); err != nil {
		fmt.Fprintf(os.Stderr, "[jobs] %s critic storyboard failed (%v) — keeping plan\n", j.ID, err)
		return
	}
	frames := storyboardFramePaths(j.OutDir, 3) // Qwen vision cap is 3 images/request
	if len(frames) == 0 {
		return
	}
	issues, err := cfg.Critique(ctx, (*p).Meta.Brief, frames)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[jobs] %s critic failed (%v) — keeping plan\n", j.ID, err)
		return
	}
	if len(issues) == 0 {
		fmt.Fprintf(os.Stderr, "[jobs] %s critic: no issues\n", j.ID)
		return
	}
	fmt.Fprintf(os.Stderr, "[jobs] %s critic found %d issue(s), revising once\n", j.ID, len(issues))
	// Surgical revision: replace only flagged scenes. Full-plan
	// regeneration reshuffles every metric (measured on Test.mp4,
	// NEXT-STEPS B2) and burns a full generation's tokens.
	aug := doctrine + "\n\nCRITIQUE FIXES REQUIRED (address every issue, keep everything else):\n" + plan.DescribeIssues(issues)
	lp, err := cfg.ReviseScenes(ctx, f, pp, doctrine, *p, issues)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[jobs] %s critic revision failed (%v) — keeping plan\n", j.ID, err)
		return
	}
	*p = lp
	plan.EnsureMusic(*p, plan.FirstMusicTrack(plan.MusicDir()))
	writeArtifact(j.OutDir, "plan.json", *p)
	writeArtifact(j.OutDir, "plan-meta.json", plan.ComputeProvenance(f, pp, aug, cfg.Model, cfg.Temperature, "llm"))
}
