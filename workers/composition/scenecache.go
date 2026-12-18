package composition

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
)

// Per-scene render cache (DIRECTOR-PLAN-v2 §4.3): each scene renders
// once as its own single-scene HyperFrames project and is cached by a
// hash of everything that can change its pixels. A plan revision then
// re-renders only the scenes it changed, and independent scenes render
// in parallel. The whole-project render remains the fallback path.

type sceneKeyInputs struct {
	Grade     string
	Kit       BrandKit
	Out       ir.Output
	Quality   string
	Src       string // absolute footage path
	SrcSize   int64
	SrcMod    int64
	AssetsDir string
	WordsJSON []byte
	FacesJSON []byte
}

func sceneCacheKey(sc ir.Scene, overlays []ir.Overlay, start float64, in sceneKeyInputs) string {
	h := sha256.New()
	fmt.Fprintf(h, "hf=%s|q=%s|grade=%s|out=%s:%dx%d|src=%s|%d|%d|assets=%s\n",
		media.HFVersion, in.Quality, in.Grade, in.Out.Aspect, in.Out.Width, in.Out.Height,
		in.Src, in.SrcSize, in.SrcMod, in.AssetsDir)
	fmt.Fprintf(h, "kit=%#v\n", in.Kit)
	sb, _ := json.Marshal(sc)
	h.Write(sb)
	h.Write([]byte("\n"))
	end := start + sc.Duration()
	for _, ov := range overlays {
		if ov.At+ov.Dur > start && ov.At < end {
			ob, _ := json.Marshal(ov)
			h.Write(ob)
			h.Write([]byte("\n"))
		}
	}
	h.Write(in.WordsJSON)
	h.Write(in.FacesJSON)
	if sc.Kind == ir.SceneImage && in.AssetsDir != "" {
		if st, err := os.Stat(filepath.Join(in.AssetsDir, sc.Src)); err == nil {
			fmt.Fprintf(h, "|img=%d|%d", st.Size(), st.ModTime().UnixNano())
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}

func sceneWorkers() int {
	if v := os.Getenv("CREATORSCUT_SCENE_WORKERS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			if n > 4 {
				return 4
			}
			return n
		}
	}
	return 2
}

// renderScenesCached renders every scene of proj (already built and
// gate-checked whole) into cacheDir, reusing clips whose key matches,
// and concats them into one video-only mp4. Normal-mode audio is
// unaffected: muxAudio builds it from the plan directly.
func renderScenesCached(ctx context.Context, src string, plan *ir.Plan, proj *Project, out ir.Output, grade string, kit BrandKit, opts RenderOpts) (string, error) {
	cacheDir := opts.SceneCacheDir
	if cacheDir == "" {
		cacheDir = filepath.Join(opts.WorkDir, "scene-cache")
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return "", err
	}
	var srcSize, srcMod int64
	if st, err := os.Stat(absSrc); err == nil {
		srcSize, srcMod = st.Size(), st.ModTime().UnixNano()
	}
	wordsJSON, _ := json.Marshal(opts.Words)
	facesJSON, _ := json.Marshal(opts.Faces)
	inputs := sceneKeyInputs{
		Grade: grade, Kit: kit, Out: out, Quality: hfQuality(opts.HFQuality),
		Src: absSrc, SrcSize: srcSize, SrcMod: srcMod, AssetsDir: opts.AssetsDir,
		WordsJSON: wordsJSON, FacesJSON: facesJSON,
	}

	clips := make([]string, len(proj.Scenes))
	type job struct {
		i   int
		key string
	}
	var misses []job
	hits := 0
	start := 0.0
	for i, sc := range proj.Scenes {
		key := sceneCacheKey(sc, plan.Overlays, start, inputs)
		start += proj.SceneDur[i]
		clips[i] = filepath.Join(cacheDir, key+".mp4")
		if _, err := os.Stat(clips[i]); err == nil {
			hits++
			continue
		}
		misses = append(misses, job{i, key})
	}

	if len(misses) > 0 {
		subOpts := opts
		subOpts.NoLock = true // parallel HF renders would queue on the account lock otherwise
		sem := make(chan struct{}, sceneWorkers())
		var wg sync.WaitGroup
		var mu sync.Mutex
		var firstErr error
		for _, jb := range misses {
			wg.Add(1)
			go func(jb job) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				sc := proj.Scenes[jb.i]
				subPlan := *plan
				subPlan.Scenes = []ir.Scene{sc}
				dir := filepath.Join(cacheDir, jb.key, "project")
				if _, err := BuildProject(dir, &subPlan, src, out, grade, opts.AssetsDir, kit, opts.Words, opts.Faces); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					return
				}
				tmp := clips[jb.i] + ".tmp.mp4"
				if err := RunHyperFrames(ctx, dir, tmp, subOpts); err != nil {
					os.Remove(tmp)
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					return
				}
				if err := os.Rename(tmp, clips[jb.i]); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
				}
			}(jb)
		}
		wg.Wait()
		if firstErr != nil {
			return "", firstErr
		}
	}
	fmt.Fprintf(os.Stderr, "[composition] scene cache: %d rendered, %d hits (%d scenes)\n", len(misses), hits, len(clips))

	assembled := filepath.Join(proj.Dir, "rendered-scenes.mp4")
	if len(clips) == 1 {
		return clips[0], nil
	}
	var list strings.Builder
	for _, c := range clips {
		fmt.Fprintf(&list, "file '%s'\n", strings.ReplaceAll(c, "'", "'\\''"))
	}
	listPath := filepath.Join(cacheDir, "concat.txt")
	if err := os.WriteFile(listPath, []byte(list.String()), 0o644); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, media.FFmpegBin(), "-y", "-v", "error",
		"-f", "concat", "-safe", "0", "-i", listPath, "-c", "copy", assembled)
	if outb, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("composition: concat scene clips: %w: %s", err, outb)
	}
	return assembled, nil
}
