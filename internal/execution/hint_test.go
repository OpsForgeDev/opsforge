package execution

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

// The advice holds sudo commands a person pastes. It is checked as printed,
// after the escaping every message goes through: whatever the folder is called,
// no command in it does anything but name that folder.
func TestAdviceCannotInject(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "injected")
	accept := func(string) error { return nil }
	for _, evil := range []string{
		"a'; touch " + marker + "; '", "a'$(touch " + marker + ")'", "a`touch " + marker + "`",
		`a\`, "a\x1b[2J", "a\nsudo rm", "a$(id)", "a;id", "a&id", "a|id", `a"b`, "a$HOME", "a*b",
	} {
		dir := filepath.Join(t.TempDir(), evil)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			continue // the name holds a separator: not a folder name
		}
		os.WriteFile(filepath.Join(dir, "docker"), []byte("x"), 0o755)
		none := operation.Escape(HowToProtect("docker", filepath.Join(dir, "docker"), "", accept))
		later := operation.Escape(HowToProtect("docker", "/elsewhere/docker", dir, accept))
		for _, shown := range []string{none, later} {
			if strings.Contains(shown, "sudo install") || strings.Contains(shown, "export ") {
				t.Errorf("%q: a command was printed: %s", evil, shown)
			}
		}
		if !strings.Contains(later, "A root-owned copy is later on PATH") {
			t.Errorf("%q: the copy was not mentioned: %s", evil, later)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("injected")
	}
}

// A printed command reads the same after escaping and names the folder exactly.
func TestAdviceQuotesOrdinaryPaths(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My Tools+1.0 (x)")
	dir = strings.ReplaceAll(dir, " (x)", " x")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "docker"), []byte("x"), 0o755)
	msg := operation.Escape(HowToProtect("docker", "/elsewhere/docker", dir, func(string) error { return nil }))
	_, command, ok := strings.Cut(msg, "try again: ")
	if !ok {
		t.Fatal(msg)
	}
	out, err := exec.Command("/bin/sh", "-c", "PATH=/nowhere; "+command+`; printf %s "$PATH"`).Output()
	if err != nil || string(out) != dir+":/nowhere" {
		t.Fatalf("%q %v from %s", out, err, command)
	}
}

// A PATH entry is printed as the folder that was checked, not as written: a
// quote hidden before "/.." disappears from the joined path but not from the
// entry.
func TestAdviceUncleanedPathEntry(t *testing.T) {
	base := t.TempDir()
	good := filepath.Join(base, "good")
	marker := filepath.Join(base, "injected")
	os.MkdirAll(good, 0o755)
	os.WriteFile(filepath.Join(good, "docker"), []byte("x"), 0o755)
	// No slash inside the quoted part, so "/.." removes all of it.
	entry := good + "/x'; touch injected; '/.."
	msg := operation.Escape(HowToProtect("docker", "/elsewhere/docker", entry, func(string) error { return nil }))
	_, command, ok := strings.Cut(msg, "try again: ")
	if !ok {
		t.Fatal(msg)
	}
	sh := exec.Command("/bin/sh", "-c", "PATH=/usr/bin; "+command+`; printf %s "$PATH"`)
	sh.Dir = base
	out, _ := sh.Output()
	if _, err := os.Stat(marker); err == nil || string(out) != good+":/usr/bin" {
		t.Fatalf("%q from %s", out, command)
	}
}
