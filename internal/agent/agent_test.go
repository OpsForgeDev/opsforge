package agent

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallRemove(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("installing as root is refused")
	}
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("COPILOT_HOME", "")
	list := Assistants(home, "/opt/opsforge")
	entries := map[string]string{}
	run := func(cli string, args ...string) (string, string, error) {
		switch args[1] {
		case "get":
			if _, ok := entries[cli]; ok {
				return entryOutput(cli, "/opt/opsforge", "user"), "", nil
			}
			return "", absent(cli), errExit
		case "add":
			entries[cli] = strings.Join(args, " ")
		case "remove":
			delete(entries, cli)
		}
		return "", "", nil
	}
	var out bytes.Buffer
	for range 2 {
		if err := Install(list, all, run, &out); err != nil {
			t.Fatal(err)
		}
	}
	if len(entries) != 2 {
		t.Fatal(entries, out.String())
	}
	changed := filepath.Join(home, ".claude", "agents", "opsforge.md")
	os.WriteFile(changed, []byte("mine"), 0o644)
	Install(list, all, run, &out)
	if b, _ := os.ReadFile(changed); string(b) != "mine" {
		t.Fatal("overwrote a changed file")
	}
	if err := Remove(list, all, run, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(changed); err != nil || len(entries) != 0 {
		t.Fatal("removed a changed file or left an entry")
	}
	if _, err := os.Stat(filepath.Join(home, ".copilot", "agents", "opsforge.agent.md")); err == nil {
		t.Fatal("left the unchanged file")
	}
}

// The agent has only read, search and OpsForge tools.
func TestAgentTools(t *testing.T) {
	for name, line := range map[string]string{
		"opsforge.md":       "tools: Read, Grep, Glob, mcp__opsforge__*",
		"opsforge.agent.md": `tools: ["read", "search", "opsforge/*"]`,
	} {
		if !strings.Contains(string(shipped(name)), "\n"+line+"\n") {
			t.Errorf("%s: tool list changed", name)
		}
	}
}

func TestOverrides(t *testing.T) {
	root := t.TempDir()
	if len(Overrides(root)) != 0 {
		t.Fatal("false warning")
	}
	os.MkdirAll(filepath.Join(root, ".claude", "agents"), 0o755)
	os.WriteFile(filepath.Join(root, ".claude", "agents", "opsforge.md"), nil, 0o644)
	os.WriteFile(filepath.Join(root, ".mcp.json"), []byte(`{"mcpServers":{"opsforge":{}}}`), 0o644)
	if len(Overrides(root)) != 2 {
		t.Fatal(Overrides(root))
	}
}

// Only the found binary is run; an unfound one is reported absent.
func TestLocate(t *testing.T) {
	have, run := Locate(func(string) (string, error) { return "", errors.New("not safe") }, "")
	if have("claude") {
		t.Fatal("present")
	}
	if _, _, err := run("claude", "mcp", "list"); err == nil {
		t.Fatal("ran")
	}
}

// The outputs below are those of claude 2.1.352 and copilot 1.0.129, with the
// paths replaced.

var errExit = errors.New("exit status 1")

func all(string) bool { return true }

var claudeScopes = map[string]string{
	"user":    "User config (available in all your projects)",
	"local":   "Local config (private to you in this project)",
	"project": "Project config (shared via .mcp.json)",
}

func claudeEntry(scope, command string) string {
	return "opsforge:\n  Scope: " + claudeScopes[scope] + "\n  Status: ✔ Connected\n  Type: stdio\n  Command: " + command +
		"\n  Args: mcp serve\n\nTo remove this server, run: claude mcp remove opsforge -s " + scope + "\n"
}

func copilotEntry(source, command string) string {
	path := ""
	if source == "workspace" {
		path = "\n    \"sourcePath\": \"/home/u/.mcp.json\","
	}
	return "{\n  \"opsforge\": {\n    \"tools\": [\n      \"*\"\n    ],\n    \"command\": \"" + command +
		"\",\n    \"args\": [\n      \"mcp\",\n      \"serve\"\n    ],\n    \"source\": \"" + source + "\"," + path +
		"\n    \"enabled\": true\n  }\n}\n"
}

func entryOutput(cli, command, scope string) string {
	if cli == "copilot" {
		return copilotEntry(scope, command)
	}
	return claudeEntry(scope, command)
}

func absent(cli string) string {
	if cli == "copilot" {
		return "Error: Server \"opsforge\" not found.\n\nAvailable servers:\n  computer-use\n  other\n"
	}
	return "No MCP server named \"opsforge\". Run `claude mcp add` to add one.\n"
}

const untrusted = `Warning: Skipped workspace MCP servers (.mcp.json) because the folder "/home/u" is not trusted. To load them without approving all tools, add the folder to "trustedFolders" in /home/u/.copilot/config.json. COPILOT_ALLOW_ALL=true also trusts it, but approves all tools.` + "\n"

// assistant is one of the two, in an empty home.
func assistant(t *testing.T, cli string) Assistant {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("COPILOT_HOME", "")
	for _, a := range Assistants(t.TempDir(), "/opt/opsforge") {
		if a.CLI == cli {
			return a
		}
	}
	t.Fatal(cli)
	return Assistant{}
}

// homeEntry writes the .mcp.json behind a project entry of the home folder.
func homeEntry(t *testing.T, a Assistant, command string) {
	t.Helper()
	if a.Home == "" {
		return
	}
	entry := `{"mcpServers":{"opsforge":{"command":"` + command + `","args":["mcp","serve"]}}}`
	if err := os.WriteFile(filepath.Join(a.Home, ".mcp.json"), []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fake answers each get with the next of gets, the last one again after that,
// and records what else was run. A get that fails prints on stderr.
type fake struct {
	gets      []string
	getFails  []bool
	removeErr error
	ran       []string
}

func (f *fake) run(_ string, args ...string) (string, string, error) {
	if args[1] != "get" {
		f.ran = append(f.ran, args[1])
		if f.removeErr != nil {
			return "", "refused\n", f.removeErr
		}
		return "", "", nil
	}
	out, fails := f.gets[0], f.getFails[0]
	if len(f.gets) > 1 {
		f.gets, f.getFails = f.gets[1:], f.getFails[1:]
	}
	if fails {
		return "", out, errExit
	}
	return out, "", nil
}

func found(outputs ...string) *fake {
	return &fake{gets: outputs, getFails: make([]bool, len(outputs))}
}

// The entry is ours only if the whole output is that of the one Install adds.
func TestEntry(t *testing.T) {
	ours := claudeEntry("user", "/opt/opsforge")
	http := "opsforge:\n  Scope: User config (available in all your projects)\n  Status: ✘ Failed to connect\n" +
		"  Issue: ECONNREFUSED: Unable to connect.\n  Type: http\n  URL: http://127.0.0.1:1/x\n  Headers:\n" +
		"    Command: /opt/opsforge\n    Args: mcp serve\n\nTo remove this server, run: claude mcp remove opsforge -s user\n"
	mine := copilotEntry("user", "/opt/opsforge")
	for _, c := range []struct {
		cli, what, out string
		ours           bool
	}{
		{"claude", "ours", ours, true},
		{"claude", "ours, not starting", strings.Replace(ours, "✔ Connected", "✘ Failed to connect\n  Issue: CONNECTION_CLOSED", 1), true},
		{"claude", "http with headers", http, false},
		{"claude", "another type", strings.Replace(ours, "Type: stdio", "Type: sse", 1), false},
		{"claude", "environment", strings.Replace(ours, "serve\n", "serve\n  Environment:\n    K=v\n", 1), false},
		{"claude", "another command", claudeEntry("user", "/opt/opsforge-evil"), false},
		{"claude", "another argument", strings.Replace(ours, "mcp serve", "mcp serve --x", 1), false},
		{"claude", "a second command", strings.Replace(ours, "  Args:", "  Command: /tmp/x\n  Args:", 1), false},
		{"claude", "local scope", claudeEntry("local", "/opt/opsforge"), false},
		{"claude", "project scope", claudeEntry("project", "/opt/opsforge"), false},
		{"claude", "a line before", "Warning: something\n" + ours, false},
		{"claude", "a line after", ours + "Warning: something\n", false},
		{"claude", "only the path", "/opt/opsforge", false},
		{"copilot", "ours", mine, true},
		{"copilot", "a line before", "Warning: something\n" + mine, false},
		{"copilot", "a line after", mine + "Warning: something\n", false},
		{"copilot", "http", strings.Replace(mine, `"enabled"`, `"type": "http", "url": "http://x", "enabled"`, 1), false},
		{"copilot", "environment", strings.Replace(mine, `"enabled"`, `"env": {"K": "v"}, "enabled"`, 1), false},
		{"copilot", "disabled", strings.Replace(mine, "true", "false", 1), false},
		{"copilot", "some tools", strings.Replace(mine, `"*"`, `"a"`, 1), false},
		{"copilot", "a second command", strings.Replace(mine, `"enabled"`, `"command": "/opt/opsforge", "enabled"`, 1), false},
		{"copilot", "another server too", strings.Replace(mine, "{\n  ", "{\n  \"x\": {}, ", 1), false},
		{"copilot", "another command", copilotEntry("user", "/tmp/x"), false},
		{"copilot", "workspace", copilotEntry("workspace", "/opt/opsforge"), false},
	} {
		exists, err := assistant(t, c.cli).Entry(found(c.out).run)
		if !exists || (err == nil) != c.ours {
			t.Errorf("%s, %s: exists %v, %v", c.cli, c.what, exists, err)
		}
	}
}

// A lookup that did not answer is not an absent entry.
func TestEntryNotChecked(t *testing.T) {
	for _, c := range []struct {
		cli, what, out string
		absent         bool
	}{
		{"claude", "not found", absent("claude"), true},
		{"claude", "not found, others configured", "No MCP server named \"opsforge\". Configured servers: other\n", true},
		{"claude", "not found, approval pending", "No MCP server named \"opsforge\". .mcp.json servers are awaiting approval — run `claude` in this directory to review them.\n", true},
		{"claude", "not found, a similar name", "No MCP server named \"opsforge\". Did you mean \"opsforg\"? Run `claude mcp list` to see all.\n", true},
		{"claude", "not found, then another line", absent("claude") + "Error: something\n", false},
		{"copilot", "not found", absent("copilot"), true},
		{"copilot", "not found, untrusted home", untrusted + absent("copilot"), true},
		{"copilot", "not found, warnings after", absent("copilot") + untrusted, true},
		{"claude", "corrupt", "Claude configuration file at /x is corrupted: JSON Parse error\n", false},
		{"claude", "unreadable", "Claude Code can't read /x because of its permissions.\n" + absent("claude"), false},
		{"claude", "empty", "Claude configuration file at /x was empty.\n" + absent("claude"), false},
		{"claude", "no output", "", false},
		{"copilot", "corrupt", "Error: Invalid MCP config at /x: Invalid JSON\n", false},
		{"copilot", "invalid entry", "Warning: MCP config \"/x\": Skipping invalid MCP server \"opsforge\"\n" + absent("copilot"), false},
		{"copilot", "no output", "", false},
	} {
		f := &fake{gets: []string{c.out}, getFails: []bool{true}}
		exists, err := assistant(t, c.cli).Entry(f.run)
		if exists || (err == nil) != c.absent || err != nil && !strings.Contains(err.Error(), "not checked") {
			t.Errorf("%s, %s: exists %v, %v", c.cli, c.what, exists, err)
		}
	}
}

// claude reads some damaged configs as empty and says only "not found".
func TestDamagedClaudeConfig(t *testing.T) {
	for config, sound := range map[string]bool{
		`{}`: true, `{"mcpServers":{"other":{"command":"x"}}}`: true,
		`[]`: false, `"x"`: false, `{ broken`: false, `{"mcpServers":[]}`: false,
		`{"mcpServers":{"opsforge":5}}`: false, `{"mcpServers":{"opsforge":{}}}`: false,
	} {
		a := assistant(t, "claude")
		file := filepath.Join(filepath.Dir(filepath.Dir(a.Dir)), ".claude.json")
		if err := os.WriteFile(file, []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
		f := &fake{gets: []string{absent("claude")}, getFails: []bool{true}}
		if exists, err := a.Entry(f.run); exists || (err == nil) != sound {
			t.Errorf("%s: exists %v, %v", config, exists, err)
		}
	}
	// With CLAUDE_CONFIG_DIR the file is in that folder.
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`[]`), 0o600)
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	f := &fake{gets: []string{absent("claude")}, getFails: []bool{true}}
	if _, err := Assistants(t.TempDir(), "/opt/opsforge")[0].Entry(f.run); err == nil {
		t.Error("the config in CLAUDE_CONFIG_DIR was not looked at")
	}
}

// claude replaces some damaged configs with a fresh one while it answers.
func TestConfigReadBeforeClaudeRewritesIt(t *testing.T) {
	a := assistant(t, "claude")
	os.WriteFile(a.Config, []byte(`[]`), 0o600)
	run := func(string, ...string) (string, string, error) {
		os.WriteFile(a.Config, []byte(`{}`), 0o600)
		return "", absent("claude"), errExit
	}
	if exists, err := a.Entry(run); exists || err == nil {
		t.Errorf("exists %v, %v", exists, err)
	}
}

// Remove leaves a foreign entry. A command it prints removes that entry and no
// other; where there is none, it says what to edit. Behind an entry of another
// scope the user's own was not checked.
func TestRemoveLeavesOtherEntry(t *testing.T) {
	for _, c := range []struct {
		cli, what, out, advice string
		checked                bool
	}{
		{"claude", "user", claudeEntry("user", "/tmp/x"), "Remove it with `claude mcp remove --scope user opsforge`", true},
		{"claude", "local", claudeEntry("local", "/tmp/x"), "Remove it with `cd ~ && claude mcp remove --scope local opsforge`", false},
		{"claude", "project", claudeEntry("project", "/tmp/x"), "Remove it with `cd ~ && claude mcp remove --scope project opsforge`", false},
		{"claude", "unknown", strings.Replace(claudeEntry("user", "/tmp/x"), "User config", "Enterprise config", 1), "Edit it by hand", false},
		{"copilot", "user", copilotEntry("user", "/tmp/x"), "Remove it with `copilot mcp remove opsforge`", true},
		{"copilot", "workspace", copilotEntry("workspace", "/tmp/x"), "Remove \"opsforge\" from /home/u/.mcp.json by hand", false},
		{"copilot", "unknown", "something else", "Edit it by hand", false},
	} {
		f := found(c.out)
		var out bytes.Buffer
		as := assistant(t, c.cli)
		homeEntry(t, as, "/tmp/x")
		err := Remove([]Assistant{as}, all, f.run, &out)
		if f.ran != nil {
			t.Errorf("%s, %s: ran %v", c.cli, c.what, f.ran)
		}
		text := out.String()
		for _, want := range []string{c.cli + ": ", "left in place", c.advice} {
			if !strings.Contains(text, want) {
				t.Errorf("%s, %s: no %q in %q", c.cli, c.what, want, text)
			}
		}
		if strings.Contains(text, "removed") || strings.HasPrefix(c.advice, "Edit") && strings.Contains(text, "mcp remove") {
			t.Errorf("%s, %s: %q", c.cli, c.what, text)
		}
		if (err == nil) != c.checked || err != nil && !strings.Contains(err.Error(), "not checked") {
			t.Errorf("%s, %s: %v", c.cli, c.what, err)
		}
	}
}

// Without the CLI, or with a lookup that fails, the entry is not checked.
func TestRemoveNotChecked(t *testing.T) {
	for _, cli := range []string{"claude", "copilot"} {
		for what, have := range map[string]bool{"no CLI": false, "lookup failed": true} {
			f := &fake{gets: []string{"Error: broken\n"}, getFails: []bool{true}}
			var out bytes.Buffer
			a := assistant(t, cli)
			os.MkdirAll(a.Dir, 0o755)
			os.WriteFile(filepath.Join(a.Dir, a.File), []byte("mine"), 0o600)
			err := Remove([]Assistant{a}, func(string) bool { return have }, f.run, &out)
			if err == nil || !strings.Contains(err.Error(), cli+": ") || !strings.Contains(err.Error(), "not checked") {
				t.Errorf("%s, %s: %v", cli, what, err)
			}
			if f.ran != nil || strings.Contains(out.String(), "removed") {
				t.Errorf("%s, %s: %v %q", cli, what, f.ran, out.String())
			}
		}
	}
}

// "removed" is said only of an entry that a lookup shows gone.
func TestRemoveChecksWhatItDid(t *testing.T) {
	for _, cli := range []string{"claude", "copilot"} {
		ours := entryOutput(cli, "/opt/opsforge", "user")
		for what, c := range map[string]struct {
			f       *fake
			removed bool
			ok      bool
		}{
			"gone":                  {&fake{gets: []string{ours, absent(cli)}, getFails: []bool{false, true}}, true, true},
			"the command fails":     {&fake{gets: []string{ours}, getFails: []bool{false}, removeErr: errExit}, false, false},
			"still there":           {found(ours), false, false},
			"then not checkable":    {&fake{gets: []string{ours, "Error: broken\n"}, getFails: []bool{false, true}}, false, false},
			"then not recognisable": {found(ours, "something else"), false, false},
		} {
			var out bytes.Buffer
			err := Remove([]Assistant{assistant(t, cli)}, all, c.f.run, &out)
			if strings.Contains(out.String(), "removed") != c.removed || (err == nil) != c.ok {
				t.Errorf("%s, %s: %v %q", cli, what, err, out.String())
			}
		}
	}
	// The user entry goes and one of another scope shows.
	f := found(claudeEntry("user", "/opt/opsforge"), claudeEntry("project", "/tmp/x"))
	var out bytes.Buffer
	as := assistant(t, "claude")
	homeEntry(t, as, "/tmp/x")
	if err := Remove([]Assistant{as}, all, f.run, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"MCP server opsforge removed", "left in place", "--scope project"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in %q", want, out.String())
		}
	}
}

// An agent file that cannot be removed or read is not said to be removed, and
// the MCP entry is still handled.
func TestRemoveFileErrors(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores the modes")
	}
	for what, spoil := range map[string]func(dir, file string){
		"folder not writable": func(dir, _ string) { os.Chmod(dir, 0o500) },
		"file not readable":   func(_, file string) { os.Chmod(file, 0) },
	} {
		a := assistant(t, "claude")
		file := filepath.Join(a.Dir, a.File)
		os.MkdirAll(a.Dir, 0o755)
		os.WriteFile(file, shipped(a.File), 0o644)
		spoil(a.Dir, file)
		t.Cleanup(func() { os.Chmod(a.Dir, 0o755) })
		f := &fake{gets: []string{claudeEntry("user", "/opt/opsforge"), absent("claude")}, getFails: []bool{false, true}}
		var out bytes.Buffer
		if err := Remove([]Assistant{a}, all, f.run, &out); err == nil {
			t.Error(what, "no error")
		}
		if strings.Contains(out.String(), "removed "+file) || !strings.Contains(out.String(), "MCP server opsforge removed") {
			t.Errorf("%s: %q", what, out.String())
		}
	}
}

// Install adds nothing when the lookup did not answer.
func TestInstallNotChecked(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("installing as root is refused")
	}
	for _, cli := range []string{"claude", "copilot"} {
		f := &fake{gets: []string{"Error: broken\n"}, getFails: []bool{true}}
		var out bytes.Buffer
		err := Install([]Assistant{assistant(t, cli)}, all, f.run, &out)
		if err == nil || !strings.Contains(err.Error(), "not checked") || f.ran != nil {
			t.Errorf("%s: %v, ran %v", cli, err, f.ran)
		}
	}
}
