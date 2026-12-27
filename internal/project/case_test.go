package project

import (
	"os"
	"path/filepath"
	"testing"
)

// A case-insensitive filesystem gives one folder many spellings.
func TestResolveRootOtherLetterCase(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	state := filepath.Join(base, "Library", "opsforge")
	os.MkdirAll(filepath.Join(state, "projects"), 0o700)
	if _, err := os.Stat(filepath.Join(base, "library")); err != nil {
		t.Skip("this filesystem tells letter case apart, so these are other folders")
	}
	for _, p := range []string{
		filepath.Join(base, "library"),                         // holds the state
		filepath.Join(base, "LIBRARY", "OpsForge"),             // is the state
		filepath.Join(base, "library", "opsforge", "PROJECTS"), // is inside it
	} {
		if got, err := ResolveRoot(p, state); err == nil {
			t.Error("accepted", got)
		}
	}
	t.Setenv("HOME", filepath.Join(base, "Library"))
	if got, err := ResolveRoot(filepath.Join(base, "library"), filepath.Join(base, "elsewhere")); err == nil {
		t.Error("accepted the home folder as", got)
	}
}
