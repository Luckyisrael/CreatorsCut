package composition

import (
	"context"
	"path/filepath"

	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
	"creatorscut/workers/render"
)

// resolveAssets resolves the plan's audio assets: local MUSIC_DIR/SFX_DIR
// first, then `hyperframes media-use resolve` (HeyGen catalog / bundled SFX)
// into workDir/media. Missing assets degrade to silence — a render never
// fails because a music bed or whoosh couldn't be found.
func resolveAssets(ctx context.Context, workDir string, p *ir.Plan, opts RenderOpts) (string, []sfxClip) {
	if p.Audio == nil {
		return "", nil
	}
	mediaDir := filepath.Join(workDir, "media")

	music := render.MusicFile(opts.MusicDir, p.Audio.Music)
	if music == "" && p.Audio.Music != "" {
		if p, err := media.MediaUseResolve(ctx, mediaDir, "bgm", p.Audio.Music); err == nil {
			music = p
		}
	}

	var sfx []sfxClip
	for _, e := range p.Audio.SFX {
		f := media.SfxFile(opts.SfxDir, e.Name)
		if f == "" {
			if r, err := media.MediaUseResolve(ctx, mediaDir, "sfx", e.Name); err == nil {
				f = r
			}
		}
		if f != "" {
			sfx = append(sfx, sfxClip{path: f, at: e.At})
		}
	}
	return music, sfx
}
