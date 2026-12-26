package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

// The test binary runs as opsforge itself when asked to.
func TestMain(m *testing.M) {
	if os.Getenv("OPSFORGE_TEST_AS_MAIN") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

// A registered project must not supply the "claude" or "copilot" that doctor
// and agent install start.
func TestFindingAssistantFromProject(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	home, root := filepath.Join(base, "home"), filepath.Join(base, "proj")
	os.MkdirAll(home, 0o700)
	os.MkdirAll(root, 0o755)
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "")
	stateDir, err := state.DefaultRoot()
	if err != nil {
		t.Fatal(err)
	}
	d, err := state.Open(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := (project.Registry{Dir: d}).Save(&project.Project{ID: "p1", Name: "demo", Root: root}); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(base, "ran")
	for _, cli := range []string{"claude", "copilot"} {
		os.WriteFile(filepath.Join(root, cli), []byte("#!/bin/sh\necho ran >>'"+marker+"'\nexit 1\n"), 0o755)
	}
	self, _ := os.Executable()
	for _, args := range [][]string{{"doctor"}, {"agent", "install"}, {"agent", "remove"}} {
		cmd := exec.Command(self, args...)
		cmd.Dir = home
		cmd.Env = []string{"OPSFORGE_TEST_AS_MAIN=1", "HOME=" + home, "PATH=" + root + ":/usr/bin:/bin"}
		out, _ := cmd.CombinedOutput()
		if os.Geteuid() == 0 {
			t.Skip("opsforge refuses to run as root")
		}
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("%v ran a binary from the project:\n%s", args, out)
		}
	}
}
