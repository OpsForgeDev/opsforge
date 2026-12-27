package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The warnings are copilot 1.0.129's with a setting of the wrong type, and claude
// 2.1.352 colours its errors when FORCE_COLOR is set.
const warned = `echo 'Warning: could not confirm live Browser ownership; omitting the bundled Browser.' >&2
echo 'Warning: Settings config error: model: Expected string, received number' >&2
`

// script is a CLI that answers on both streams as the real ones do, run the way
// opsforge runs them.
func script(t *testing.T, body string) Run {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cli")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	_, run := Locate(func(string) (string, error) { return path, nil }, "/usr/bin:/bin")
	return run
}

func heredoc(s string) string { return "cat <<'END'\n" + s + "END\n" }

func TestOtherOutputOfTheCLI(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")
	notFound := "cat >&2 <<'END'\n" + absent("copilot") + "END\nexit 1\n"
	colour := "if [ \"$FORCE_COLOR\" = 0 ]; then c= r=; else c=$(printf '\\033[31m') r=$(printf '\\033[39m'); fi\n" +
		"echo \"${c}No MCP server named \\\"opsforge\\\". Run \\`claude mcp add\\` to add one.${r}\" >&2\nexit 1\n"
	for _, c := range []struct {
		cli, what, body string
		exists          bool
		err             string // "" for none
	}{
		{"claude", "coloured not found", colour, false, ""},
		{"claude", "ours, a warning", warned + heredoc(claudeEntry("user", "/opt/opsforge")), true, ""},
		{"copilot", "ours, warnings", warned + heredoc(copilotEntry("user", "/opt/opsforge")), true, ""},
		{"copilot", "not found, warnings", warned + notFound, false, ""},
		{"copilot", "foreign, warnings", warned + heredoc(copilotEntry("user", "/tmp/x")), true, "not the user entry"},
		{"claude", "foreign, a warning", warned + heredoc(claudeEntry("user", "/tmp/x")), true, "not the user entry"},
		{"copilot", "failed, warnings", warned + "echo 'Error: broken' >&2\nexit 1\n", false, "not checked"},
		{"copilot", "a warning about the entry", `echo 'Warning: MCP config "/x": Skipping invalid MCP server "opsforge": bad' >&2` +
			"\n" + notFound, false, "not checked"},
		{"copilot", "not found and something on stdout", "echo '{}'\n" + notFound, false, "not checked"},
	} {
		exists, err := assistant(t, c.cli).Entry(script(t, c.body))
		ok := c.err == "" && err == nil || c.err != "" && err != nil && strings.Contains(err.Error(), c.err)
		if exists != c.exists || !ok {
			t.Errorf("%s, %s: exists %v, %v", c.cli, c.what, exists, err)
		}
	}
}

// A CLI that is not there matters only if its assistant left something behind.
func TestRemoveWithoutTheCLI(t *testing.T) {
	missing := func(string) bool { return false }
	for _, cli := range []string{"claude", "copilot"} {
		for what, c := range map[string]struct {
			file    func(a Assistant) string
			content []byte
			checked bool
		}{
			"nothing":              {nil, nil, true},
			"the agent file":       {func(a Assistant) string { return filepath.Join(a.Dir, a.File) }, nil, false},
			"a changed agent file": {func(a Assistant) string { return filepath.Join(a.Dir, a.File) }, []byte("mine"), false},
			"an MCP config": {func(a Assistant) string {
				home := filepath.Dir(filepath.Dir(a.Dir))
				if a.CLI == "copilot" {
					return filepath.Join(home, ".copilot", "mcp-config.json")
				}
				return filepath.Join(home, ".claude.json")
			}, []byte(`{}`), false},
		} {
			a := assistant(t, cli)
			if c.file != nil {
				content := c.content
				if content == nil {
					content = shipped(a.File)
				}
				path := c.file(a)
				os.MkdirAll(filepath.Dir(path), 0o755)
				if err := os.WriteFile(path, content, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			err := Remove([]Assistant{a}, missing, nil, &out)
			if (err == nil) != c.checked || err != nil && !strings.Contains(err.Error(), "not checked") {
				t.Errorf("%s, %s: %v", cli, what, err)
			}
			if c.checked && out.Len() != 0 {
				t.Errorf("%s, %s: said %q", cli, what, out.String())
			}
		}
	}
}
