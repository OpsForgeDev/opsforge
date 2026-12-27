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
		"claude": "#!/bin/sh\n[ \"$2\" = add ] && { printf 'first\\033[2J\\nsecond\\n'; exit 1; }\n" +
			"echo 'No MCP server named \"opsforge\". Run `claude mcp add` to add one.' >&2\nexit 1\n",
		"copilot": "#!/bin/sh\necho '" + copilotJSON("/bin/echo") + "'\n",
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
		"opsforge: copilot: an MCP server named opsforge is not the user entry for this binary; not changed. Remove it with `copilot mcp remove opsforge`, then install again",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	// Removing: both entries are this binary's, and both removals fail.
	exe, _ := filepath.EvalSymlinks(self)
	for cli, entry := range map[string]string{
		"claude": "printf 'opsforge:\\n  Scope: User config (available in all your projects)\\n  Status: x\\n  Type: stdio\\n" +
			"  Command: " + exe + "\\n  Args: mcp serve\\n\\nTo remove this server, run: claude mcp remove opsforge -s user\\n'",
		"copilot": "echo '" + copilotJSON(exe) + "'",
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
	const failed = ": removing the MCP server failed: refused\n"
	if got, want := stderr.String(), "opsforge: claude"+failed+"opsforge: copilot"+failed; got != want {
		t.Errorf("remove: got %q, want %q", got, want)
	}

	var other strings.Builder
	report(&other, errors.New("no file a\nopsforge: approved"))
	if got := other.String(); got != `opsforge: no file a\nopsforge: approved`+"\n" {
		t.Errorf("a value started a line of its own: %q", got)
	}
}

func copilotJSON(command string) string {
	return `{"opsforge":{"tools":["*"],"source":"user","command":"` + command + `","args":["mcp","serve"],"enabled":true}}`
}

// Without an assistant's CLI its MCP entry is not looked at. That matters only
// if it left an agent file or a config behind.
func TestAgentEntriesNotChecked(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("opsforge refuses to run as root")
	}
	home, _ := filepath.EvalSymlinks(t.TempDir())
	self, _ := os.Executable()
	run := func(args ...string) (string, string, error) {
		cmd := exec.Command(self, args...)
		cmd.Dir = home
		cmd.Env = []string{"OPSFORGE_TEST_AS_MAIN=1", "HOME=" + home, "PATH=/usr/bin:/bin"}
		var out, errOut strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &errOut
		err := cmd.Run()
		return out.String(), errOut.String(), err
	}
	if out, stderr, err := run("agent", "remove"); err != nil || out+stderr != "" {
		t.Errorf("remove, nothing there: %v %q %q", err, out, stderr)
	}
	out, _, _ := run("doctor")
	if !strings.Contains(out, "claude: not installed\n") || strings.Contains(out, "not checked") {
		t.Errorf("doctor, nothing there: %q", out)
	}

	os.WriteFile(filepath.Join(home, ".claude.json"), []byte("{}"), 0o600)
	_, stderr, err := run("agent", "remove")
	if err == nil || stderr != "opsforge: claude: not on PATH; MCP entry not checked\n" {
		t.Errorf("remove, a claude config: %v %q", err, stderr)
	}
	out, _, _ = run("doctor")
	if !strings.Contains(out, "WARN claude: not installed; MCP entry not checked\n") ||
		!strings.Contains(out, "ok   copilot: not installed\n") {
		t.Errorf("doctor, a claude config: %q", out)
	}
}
