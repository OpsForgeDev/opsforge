package project

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// macOS reaches the data volume by a second path, which no parent of the usual
// spelling passes through.
func TestResolveRootDataVolume(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	base, _ := filepath.EvalSymlinks(t.TempDir())
	state := filepath.Join(base, "opsforge")
	os.MkdirAll(state, 0o700)
	alias := filepath.Join("/System/Volumes/Data", base)
	if _, err := os.Stat(alias); err != nil {
		t.Fatal("expected the data volume path to exist:", err)
	}
	for _, p := range []string{"/System/Volumes/Data", "/System/Volumes", "/System", alias} {
		if got, err := ResolveRoot(p, state); err == nil {
			t.Error("accepted", got)
		}
	}
	other := filepath.Join(base, "work")
	os.Mkdir(other, 0o755)
	if _, err := ResolveRoot(other, state); err != nil {
		t.Error(err)
	}
}
