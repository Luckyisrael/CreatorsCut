package plan

import (
	"path/filepath"
	"testing"
)

// A fresh deploy with MUSIC_DIR unset must still resolve a bed: the
// vendored assets/music is the fallback, an explicit env always wins.
func TestMusicDirFallback(t *testing.T) {
	t.Setenv("MUSIC_DIR", "")
	d := MusicDir()
	if d == "" {
		t.Fatal("MusicDir empty with env unset; vendored fallback missing")
	}
	if filepath.Base(d) != "music" {
		t.Fatalf("MusicDir = %q, want .../music", d)
	}
	if got := FirstMusicTrack(d); got != "default-bed" {
		t.Fatalf("FirstMusicTrack(MusicDir()) = %q, want default-bed", got)
	}

	t.Setenv("MUSIC_DIR", "/somewhere/else")
	if got := MusicDir(); got != "/somewhere/else" {
		t.Fatalf("MusicDir with env set = %q, want override", got)
	}
}
