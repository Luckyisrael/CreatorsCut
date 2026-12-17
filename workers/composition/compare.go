package composition

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"creatorscut/pkg/ir"
	"creatorscut/pkg/media"
)

// CompareVariants builds one project per grade intent and renders a labeled
// contact sheet (`hyperframes compare`) at time `at` — the style-approval
// artifact: same scenes, different looks, one image to pick from.
// Grades may include "" for the ungraded baseline. Returns the sheet path.
func CompareVariants(ctx context.Context, src string, p *ir.Plan, out ir.Output,
	workDir string, grades []string, at float64, dst string, opts RenderOpts) (string, error) {

	if len(grades) < 2 {
		return "", fmt.Errorf("compare: need at least 2 variants")
	}
	var dirs, labels []string
	for i, g := range grades {
		vdir := filepath.Join(workDir, fmt.Sprintf("cmp-%d", i))
		grade := ""
		if g != "" {
			resolved, err := media.ResolveGrade(ctx, vdir, g)
			if err != nil {
				fmt.Fprintf(os.Stderr, "[composition] variant %q grade unresolved, using ungraded: %v\n", g, err)
			} else {
				grade = resolved
			}
		}
		kit := LoadBrandKit(p.Meta.BrandKit, opts.BrandKitsDir)
		if _, err := BuildProject(vdir, p, src, out, grade, opts.AssetsDir, kit, nil, nil); err != nil {
			return "", fmt.Errorf("compare variant %d: %w", i, err)
		}
		dirs = append(dirs, vdir)
		label := g
		if label == "" {
			label = "none"
		}
		labels = append(labels, label)
	}
	if at <= 0 {
		at = p.Duration() / 2
	}
	if err := runCompare(ctx, dirs, labels, at, dst, opts); err != nil {
		return "", err
	}
	return dst, nil
}

// runCompare shells out to `hyperframes compare` for the contact sheet.
func runCompare(ctx context.Context, dirs, labels []string, at float64, dst string, opts RenderOpts) error {
	bin := os.Getenv("HYPERFRAMES_BIN")
	if bin == "" {
		bin = "npx"
	}
	args := []string{"--yes", "hyperframes@" + media.HFVersion, "compare"}
	args = append(args, dirs...)
	args = append(args, "--at", fmt.Sprintf("%.2f", at),
		"--labels", strings.Join(labels, ","),
		"--out", dst, "--json")
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = hfEnv(opts)
	var buf bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stderr, &buf)
	cmd.Stderr = io.MultiWriter(os.Stderr, &buf)
	if err := cmd.Run(); err != nil {
		tail := buf.String()
		if len(tail) > 1500 {
			tail = tail[len(tail)-1500:]
		}
		return fmt.Errorf("hyperframes compare: %w\n%s", err, tail)
	}
	if _, err := os.Stat(dst); err != nil {
		return fmt.Errorf("hyperframes compare: sheet missing: %w", err)
	}
	return nil
}
