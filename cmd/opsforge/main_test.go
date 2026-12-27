package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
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

// Each assistant's failure is on its own line, and what a CLI printed stays
// escaped. Errors of other commands stay on one line.
func TestAgentErrorsHaveLineBreaks(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("opsforge refuses to run as root")
	}
	base, _ := filepath.EvalSymlinks(t.TempDir())
	home, bin := filepath.Join(base, "home"), filepath.Join(base, "bin")
	os.MkdirAll(home, 0o700)
	os.MkdirAll(bin, 0o755)
	// claude fails to add, with two lines and an escape code; copilot has an
	// entry of another program.
	for cli, script := range map[string]string{
		"claude":  "#!/bin/sh\n[ \"$2\" = add ] && printf 'first\\033[2J\\nsecond\\n'\nexit 1\n",
		"copilot": "#!/bin/sh\necho '{\"opsforge\":{\"source\":\"user\",\"command\":\"/bin/echo\",\"args\":[\"mcp\",\"serve\"]}}'\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, cli), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	self, _ := os.Executable()
	cmd := exec.Command(self, "agent", "install")
	cmd.Dir = home
	cmd.Env = []string{"OPSFORGE_TEST_AS_MAIN=1", "HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil {
		t.Fatal("no error")
	}
	got := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	want := []string{
		`opsforge: claude: adding the MCP server failed: first\x1b[2J`,
		`opsforge: second`,
		"opsforge: copilot: an MCP server named opsforge is not the user entry for this binary; not changed. Remove it with `copilot mcp remove opsforge` and install again",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	// Removing: both entries are this binary's, and both removals fail.
	exe, _ := filepath.EvalSymlinks(self)
	for cli, entry := range map[string]string{
		"claude":  "printf 'Scope: User config\\nCommand: " + exe + "\\nArgs: mcp serve\\n'",
		"copilot": `echo '{"opsforge":{"source":"user","command":"` + exe + `","args":["mcp","serve"]}}'`,
	} {
		script := "#!/bin/sh\n[ \"$2\" = get ] && { " + entry + "; exit 0; }\necho refused\nexit 1\n"
		if err := os.WriteFile(filepath.Join(bin, cli), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd = exec.Command(self, "agent", "remove")
	cmd.Dir = home
	cmd.Env = []string{"OPSFORGE_TEST_AS_MAIN=1", "HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
	stderr.Reset()
	cmd.Stderr = &stderr
	cmd.Run()
	if got, want := stderr.String(), "opsforge: claude: refused\nopsforge: copilot: refused\n"; got != want {
		t.Errorf("remove: got %q, want %q", got, want)
	}

	var other strings.Builder
	report(&other, errors.New("no file a\nopsforge: approved"))
	if got := other.String(); got != `opsforge: no file a\nopsforge: approved`+"\n" {
		t.Errorf("a value started a line of its own: %q", got)
	}
}
