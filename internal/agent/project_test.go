package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// claude reads .mcp.json in the home folder and in every folder above it, shows
// the nearest entry it accepts and skips one it does not. Its remove command
// edits only the home folder's file, so it is given only for that file's entry.
// The cases are those of claude 2.1.352.
func TestProjectEntryAdvice(t *testing.T) {
	const shown = `{"command":"/tmp/x","args":["mcp","serve"]}`
	const command = "cd ~ && claude mcp remove --scope project opsforge"
	plain := claudeEntry("project", "/tmp/x")
	noArgs := strings.Replace(plain, "\n  Args: mcp serve", "", 1)
	remote := strings.Replace(plain, "stdio\n  Command: /tmp/x\n  Args: mcp serve", "http\n  URL: http://127.0.0.1:1/x", 1)
	for _, c := range []struct {
		what, out   string
		home, above string // the opsforge entry of each file, "" for no file
		want        []string
	}{
		{"in the home folder", plain, shown, "", []string{command}},
		{"in both", plain, shown, `{"command":"/bin/cat"}`, []string{command}},
		{"no arguments", noArgs, `{"command":"/tmp/x"}`, "", []string{command}},
		{"http", remote, `{"type":"http","url":"http://127.0.0.1:1/x"}`, "", []string{command}},
		{"above only", plain, "", shown, []string{"ABOVE"}},
		{"the home file has other servers", plain, "-", shown, []string{"ABOVE"}},
		{"a number in the home file", plain, `5`, shown, []string{"ABOVE"}},
		{"arguments of the wrong type", plain, `{"command":"/tmp/x","args":"mcp serve"}`, shown, []string{"ABOVE"}},
		{"environment of the wrong type", plain, `{"command":"/tmp/x","args":["mcp","serve"],"env":"x"}`, shown, []string{"ABOVE"}},
		{"an unknown type", plain, `{"type":"foo","command":"/tmp/x","args":["mcp","serve"]}`, shown, []string{"ABOVE"}},
		{"a url without a type", remote, `{"url":"http://127.0.0.1:1/x"}`, "", []string{"HOME", "by hand"}},
		{"another entry in the home file", plain, `{"command":"/bin/cat"}`, shown, []string{"ABOVE"}},
		{"neither entry is the shown one", plain, `{"command":"/a"}`, `{"command":"/b"}`, []string{"HOME or ", "ABOVE", "by hand"}},
		{"no file holds it", plain, "", "", []string{"Edit it by hand"}},
	} {
		root, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		home := filepath.Join(root, "home")
		files := map[string]string{"HOME": filepath.Join(home, ".mcp.json"), "ABOVE": filepath.Join(root, ".mcp.json")}
		os.MkdirAll(home, 0o755)
		for where, e := range map[string]string{"HOME": c.home, "ABOVE": c.above} {
			switch e {
			case "":
				continue
			case "-":
				e = `{"mcpServers":{"other":{"command":"x"}}}`
			default:
				e = `{"mcpServers":{"opsforge":` + e + `}}`
			}
			if err := os.WriteFile(files[where], []byte(e), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("CLAUDE_CONFIG_DIR", "")
		a := Assistants(home, "/opt/opsforge")[0]
		var out bytes.Buffer
		Remove([]Assistant{a}, all, found(c.out).run, &out)
		text := out.String()
		for _, want := range c.want {
			switch want {
			case "ABOVE":
				want = files["ABOVE"]
			case "HOME", "HOME or ":
				want = files["HOME"] + strings.TrimPrefix(want, "HOME")
			}
			if !strings.Contains(text, want) {
				t.Errorf("%s: no %q in %q", c.what, want, text)
			}
		}
		if c.want[0] != command && strings.Contains(text, "mcp remove") {
			t.Errorf("%s: a command in %q", c.what, text)
		}
	}
}
