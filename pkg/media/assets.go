package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// HFVersion pins the HyperFrames CLI so projects render identically over
// time. Bump deliberately, never float.
const HFVersion = "0.10.21"

// CLIEnv returns os.Environ with the ffmpeg/ffprobe directory prepended to
// PATH — for child CLIs (hyperframes media-use/transcribe/beats) that shell
// out to ffmpeg themselves. HyperFrames only scans "trusted" PATH dirs, so
// the explicit HYPERFRAMES_FF*_PATH overrides carry the real binary paths.
func CLIEnv() []string {
	env := os.Environ()
	ffmpeg := os.Getenv("FFMPEG_PATH")
	ffprobe := os.Getenv("FFPROBE_PATH")
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	if ffprobe == "" {
		ffprobe = "ffprobe"
	}
	env = setEnv(env, "HYPERFRAMES_FFMPEG_PATH", ffmpeg)
	env = setEnv(env, "HYPERFRAMES_FFPROBE_PATH", ffprobe)
	if dir := filepath.Dir(ffmpeg); dir != "" && dir != "." {
		prefix := dir + string(os.PathListSeparator)
		for i, e := range env {
			if strings.HasPrefix(e, "PATH=") {
				env[i] = "PATH=" + prefix + strings.TrimPrefix(e, "PATH=")
				return env
			}
		}
		env = append(env, "PATH="+prefix+os.Getenv("PATH"))
	}
	return env
}

func setEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := env[:0]
	for _, e := range env {
		if !strings.HasPrefix(e, prefix) {
			out = append(out, e)
		}
	}
	return append(out, prefix+value)
}

// MediaUseResolve asks `hyperframes media-use resolve` for an asset of the
// given type ("bgm", "sfx", "image", …) matching intent, inside projectDir.
// Returns the absolute path of the resolved file. Uses the HeyGen catalog
// when signed in, bundled/Openverse assets otherwise — free paths only.
func MediaUseResolve(ctx context.Context, projectDir, typ, intent string) (string, error) {
	if projectDir == "" || typ == "" || intent == "" {
		return "", fmt.Errorf("media-use: empty project/type/intent")
	}
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		return "", err
	}
	bin := os.Getenv("HYPERFRAMES_BIN")
	if bin == "" {
		bin = "npx"
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--yes", "hyperframes@"+HFVersion,
		"media-use", "resolve", "--type", typ, "--intent", intent,
		"--project", projectDir, "--json")
	cmd.Dir = projectDir
	cmd.Env = CLIEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		tail := string(out)
		if len(tail) > 1500 {
			tail = tail[len(tail)-1500:]
		}
		return "", fmt.Errorf("media-use resolve %s %q: %w\n%s", typ, intent, err, tail)
	}
	// Log lines precede the JSON envelope — take the last {"ok"…} line.
	var resolved struct {
		OK   bool   `json:"ok"`
		Path string `json:"path"`
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, `{"ok"`) {
			if err := json.Unmarshal([]byte(line), &resolved); err == nil && resolved.OK {
				break
			}
		}
	}
	if !resolved.OK || resolved.Path == "" {
		return "", fmt.Errorf("media-use resolve %s %q: no asset in output", typ, intent)
	}
	p := resolved.Path
	if !filepath.IsAbs(p) {
		p = filepath.Join(projectDir, p)
	}
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("media-use resolve %s %q: file missing at %s", typ, intent, p)
	}
	return p, nil
}

// SfxFile resolves an SFX event name to a file under dir: exact path, then
// name, name.<ext> for common audio extensions, then first name.* glob.
// Empty dir/name or no match returns "".
func SfxFile(dir, name string) string {
	if dir == "" || name == "" {
		return ""
	}
	if filepath.IsAbs(name) {
		if _, err := os.Stat(name); err == nil {
			return name
		}
		return ""
	}
	for _, cand := range []string{name, name + ".wav", name + ".mp3", name + ".m4a", name + ".ogg", name + ".aac"} {
		p := filepath.Join(dir, cand)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	matches, _ := filepath.Glob(filepath.Join(dir, name+".*"))
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}
