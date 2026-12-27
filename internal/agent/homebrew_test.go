package agent

import (
	"os"
	"path/filepath"
	"testing"
)

// A Homebrew upgrade removes the versioned folder, so the assistants are given
// the path that follows the installed version.
func TestAssistantsUseStableHomebrewPath(t *testing.T) {
	prefix, _ := filepath.EvalSymlinks(t.TempDir())
	install := func(version string) string {
		dir := filepath.Join(prefix, "Cellar", "opsforge", version, "bin")
		os.MkdirAll(dir, 0o755)
		self := filepath.Join(dir, "opsforge")
		os.WriteFile(self, []byte(version), 0o755)
		os.MkdirAll(filepath.Join(prefix, "opt"), 0o755)
		os.Remove(filepath.Join(prefix, "opt", "opsforge"))
		if err := os.Symlink(filepath.Join("..", "Cellar", "opsforge", version), filepath.Join(prefix, "opt", "opsforge")); err != nil {
			t.Fatal(err)
		}
		return self
	}
	want := filepath.Join(prefix, "opt", "opsforge", "bin", "opsforge")
	for _, version := range []string{"0.0.1", "0.0.2"} {
		for _, a := range Assistants(t.TempDir(), install(version)) {
			if a.Self != want || a.Add[len(a.Add)-3] != want {
				t.Errorf("%s %s given %s", version, a.CLI, a.Self)
			}
		}
	}
	old := filepath.Join(prefix, "Cellar", "opsforge", "0.0.1", "bin", "opsforge")
	// opt points at another version: it does not stand for this binary.
	for _, a := range Assistants(t.TempDir(), old) {
		if a.Self != old {
			t.Errorf("%s given %s", a.CLI, a.Self)
		}
	}
	if a := Assistants(t.TempDir(), "/usr/local/bin/opsforge")[0]; a.Self != "/usr/local/bin/opsforge" {
		t.Error(a.Self)
	}
}
