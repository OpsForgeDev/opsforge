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
	run := func(cli string, args ...string) (string, error) {
		switch args[1] {
		case "get":
			if _, ok := entries[cli]; ok {
				return entryOutput(cli, "/opt/opsforge", "user"), nil
			}
			return "", errors.New("none")
		case "add":
			entries[cli] = strings.Join(args, " ")
		case "remove":
			delete(entries, cli)
		}
		return "", nil
	}
	all := func(string) bool { return true }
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

func entryOutput(cli, command, scope string) string {
	if cli == "copilot" {
		return `{"opsforge":{"source":"` + scope + `","command":"` + command + `","args":["mcp","serve"]}}`
	}
	s := map[string]string{"user": "User config (available in all your projects)", "project": "Project config"}[scope]
	return "opsforge:\n  Scope: " + s + "\n  Command: " + command + "\n  Args: mcp serve\n"
}

// The entry must be the user's and start exactly this binary.
func TestEntry(t *testing.T) {
	for _, a := range Assistants(t.TempDir(), "/opt/opsforge") {
		check := func(out string) error {
			_, err := a.Entry(func(string, ...string) (string, error) { return out, nil })
			return err
		}
		if err := check(entryOutput(a.CLI, "/opt/opsforge", "user")); err != nil {
			t.Fatal(a.CLI, err)
		}
		for _, bad := range []string{
			entryOutput(a.CLI, "/opt/opsforge-evil", "user"),
			entryOutput(a.CLI, "/tmp/x", "user") + " /opt/opsforge",
			entryOutput(a.CLI, "/opt/opsforge", "project"),
			strings.Replace(entryOutput(a.CLI, "/opt/opsforge", "user"), "serve", "serve --x", 1),
			"/opt/opsforge",
		} {
			if check(bad) == nil {
				t.Errorf("%s accepted %q", a.CLI, bad)
			}
		}
	}
}

// Only the found binary is run; an unfound one is reported absent.
func TestLocate(t *testing.T) {
	have, run := Locate(func(string) (string, error) { return "", errors.New("not safe") }, "")
	if have("claude") {
		t.Fatal("present")
	}
	if _, err := run("claude", "mcp", "list"); err == nil {
		t.Fatal("ran")
	}
}

// Remove leaves an MCP entry that is not the user's for this binary, and says so.
func TestRemoveLeavesOtherEntry(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("COPILOT_HOME", "")
	for _, a := range Assistants(t.TempDir(), "/opt/opsforge") {
		for what, entry := range map[string]string{
			"another binary": entryOutput(a.CLI, "/usr/local/bin/other", "user"),
			"other args":     strings.Replace(entryOutput(a.CLI, "/opt/opsforge", "user"), "serve", "serve --x", 1),
			"not the user's": entryOutput(a.CLI, "/opt/opsforge", "project"),
			"unreadable":     "something else entirely",
		} {
			var changed []string
			run := func(_ string, args ...string) (string, error) {
				if args[1] == "get" {
					return entry, nil
				}
				changed = append(changed, strings.Join(args, " "))
				return "", nil
			}
			var out bytes.Buffer
			if err := Remove([]Assistant{a}, func(string) bool { return true }, run, &out); err != nil {
				t.Fatal(a.CLI, what, err)
			}
			if changed != nil {
				t.Errorf("%s, %s: ran %v", a.CLI, what, changed)
			}
			for _, want := range []string{a.CLI + ": ", "left in place", a.CLI + " " + strings.Join(a.Remove, " ")} {
				if !strings.Contains(out.String(), want) {
					t.Errorf("%s, %s: no %q in %q", a.CLI, what, want, out.String())
				}
			}
		}
	}
}
