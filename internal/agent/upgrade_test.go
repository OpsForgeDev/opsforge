package agent

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A change to an agent file must be recorded, or the next version cannot tell
// the file it replaces from one the user edited.
func TestShippedVersionsAreRecorded(t *testing.T) {
	for _, name := range []string{"opsforge.md", "opsforge.agent.md"} {
		sum := sha256.Sum256(shipped(name))
		if h := hex.EncodeToString(sum[:]); !slices.Contains(versions[name], h) {
			t.Errorf("add %q to versions[%q]", h, name)
		}
	}
}

func TestInstallUpdatesAnEarlierVersion(t *testing.T) {
	// The first version that was committed, as installed by the owner.
	old, err := os.ReadFile("testdata/opsforge-7db225e.md")
	if err != nil {
		t.Fatal(err)
	}
	a := Assistants(t.TempDir(), "/x/opsforge")[0]
	a.Dir = t.TempDir()
	path := filepath.Join(a.Dir, a.File)
	notFound := func(cli string, _ ...string) (string, string, error) { return "", absent(cli), errExit }
	ok := func(string, ...string) (string, string, error) { return "", "", nil }
	var out bytes.Buffer
	install := func() {
		t.Helper()
		out.Reset()
		// The MCP entry is added: "get" fails, "add" works.
		if err := a.install(func(cli string, args ...string) (string, string, error) {
			if args[1] == "get" {
				return notFound(cli, args...)
			}
			return ok(cli, args...)
		}, &out); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string { b, _ := os.ReadFile(path); return string(b) }

	os.WriteFile(path, old, 0o644)
	if s, err := a.State(); err != nil || s != "outdated" {
		t.Fatal(s, err)
	}
	install()
	if read() != string(shipped(a.File)) || !strings.Contains(out.String(), "updated") {
		t.Fatal("not updated", out.String())
	}

	// An edit of an earlier version is the user's and stays.
	edited := string(old) + "my rule\n"
	os.WriteFile(path, []byte(edited), 0o644)
	install()
	if read() != edited || !strings.Contains(out.String(), "not overwritten") {
		t.Fatal("overwrote an edit", out.String())
	}

	// A link is the user's arrangement, whatever it points to.
	target := filepath.Join(t.TempDir(), "mine.md")
	os.WriteFile(target, old, 0o644)
	os.Remove(path)
	os.Symlink(target, path)
	install()
	if fi, _ := os.Lstat(path); fi.Mode()&os.ModeSymlink == 0 || read() != string(old) {
		t.Fatal("replaced a link")
	}

	// Remove takes an unedited earlier version with it.
	os.Remove(path)
	os.WriteFile(path, old, 0o644)
	if err := Remove([]Assistant{a}, all, notFound, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("left the old file")
	}
}
