// Package agent installs the instruction files and the MCP entry for Claude
// Code and Copilot CLI, for the current user. It never overwrites a changed file.
package agent

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed files
var files embed.FS

const serverName = "opsforge"

// Assistant is one supported CLI.
type Assistant struct {
	CLI    string // binary name
	File   string // embedded file name
	Dir    string // agents directory
	Add    []string
	Get    []string
	Remove []string
}

// Assistants returns both, for a user home. The config directory variables are
// the ones each CLI documents.
func Assistants(home, self string) []Assistant {
	dir := func(env, def string) string {
		if v := os.Getenv(env); filepath.IsAbs(v) {
			return v
		}
		return filepath.Join(home, def)
	}
	return []Assistant{
		{CLI: "claude", File: "opsforge.md", Dir: filepath.Join(dir("CLAUDE_CONFIG_DIR", ".claude"), "agents"),
			Add:    []string{"mcp", "add", "--scope", "user", serverName, "--", self, "mcp", "serve"},
			Get:    []string{"mcp", "get", serverName},
			Remove: []string{"mcp", "remove", "--scope", "user", serverName}},
		{CLI: "copilot", File: "opsforge.agent.md", Dir: filepath.Join(dir("COPILOT_HOME", ".copilot"), "agents"),
			Add:    []string{"mcp", "add", serverName, "--", self, "mcp", "serve"},
			Get:    []string{"mcp", "get", serverName},
			Remove: []string{"mcp", "remove", serverName}},
	}
}

// Run executes an assistant CLI and returns its output.
type Run func(cli string, args ...string) (string, error)

// Exec runs the CLI found on PATH.
func Exec(cli string, args ...string) (string, error) {
	out, err := exec.Command(cli, args...).CombinedOutput()
	return string(out), err
}

// Installed reports whether the CLI is on PATH.
func Installed(cli string) bool { _, err := exec.LookPath(cli); return err == nil }

func shipped(name string) []byte {
	b, err := files.ReadFile("files/" + name)
	if err != nil {
		panic(err) // embedded at build time
	}
	return b
}

// State of an installed agent file: "installed", "changed" or "missing".
func (a Assistant) State() (string, error) {
	got, err := os.ReadFile(filepath.Join(a.Dir, a.File))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "missing", nil
	case err != nil:
		return "", err
	case bytes.Equal(got, shipped(a.File)):
		return "installed", nil
	}
	return "changed", nil
}

// Install writes the agent file and adds the MCP server.
func Install(list []Assistant, have func(string) bool, run Run, out io.Writer) error {
	if os.Geteuid() == 0 {
		return errors.New("agents are installed for your user, never as root")
	}
	var errs []error
	for _, a := range list {
		if !have(a.CLI) {
			fmt.Fprintf(out, "%s: not on PATH, skipped\n", a.CLI)
			continue
		}
		if err := a.install(run, out); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.CLI, err))
		}
	}
	return errors.Join(errs...)
}

func (a Assistant) install(run Run, out io.Writer) error {
	path := filepath.Join(a.Dir, a.File)
	state, err := a.State()
	if err != nil {
		return err
	}
	if state == "changed" {
		fmt.Fprintf(out, "%s: %s was changed and is not overwritten\n", a.CLI, path)
	}
	if state == "missing" {
		if err := os.MkdirAll(a.Dir, 0o755); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, err = f.Write(shipped(a.File))
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s: agent written to %s\n", a.CLI, path)
	}
	self := a.Add[len(a.Add)-3]
	if current, err := run(a.CLI, a.Get...); err == nil {
		if !strings.Contains(current, self) {
			fmt.Fprintf(out, "%s: an MCP server named opsforge already points elsewhere; not changed. Remove it with `%s %s` and install again\n",
				a.CLI, a.CLI, strings.Join(a.Remove, " "))
		}
		return nil
	}
	if msg, err := run(a.CLI, a.Add...); err != nil {
		return fmt.Errorf("adding the MCP server failed: %s", strings.TrimSpace(msg))
	}
	fmt.Fprintf(out, "%s: MCP server opsforge added\n", a.CLI)
	return nil
}

// Remove deletes unchanged agent files and the MCP entry.
func Remove(list []Assistant, have func(string) bool, run Run, out io.Writer) error {
	var errs []error
	for _, a := range list {
		state, err := a.State()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		path := filepath.Join(a.Dir, a.File)
		switch state {
		case "installed":
			if err := os.Remove(path); err != nil {
				errs = append(errs, err)
			}
			fmt.Fprintf(out, "%s: removed %s\n", a.CLI, path)
		case "changed":
			fmt.Fprintf(out, "%s: %s was changed and is left in place\n", a.CLI, path)
		}
		if have(a.CLI) {
			if _, err := run(a.CLI, a.Get...); err == nil {
				if msg, err := run(a.CLI, a.Remove...); err != nil {
					errs = append(errs, fmt.Errorf("%s: %s", a.CLI, strings.TrimSpace(msg)))
				} else {
					fmt.Fprintf(out, "%s: MCP server opsforge removed\n", a.CLI)
				}
			}
		}
	}
	return errors.Join(errs...)
}

// Overrides lists project files that can replace the user's agent or MCP entry.
func Overrides(root string) []string {
	var out []string
	for _, p := range []string{".claude/agents/opsforge.md", ".github/agents/opsforge.agent.md", ".github/agents/opsforge.md"} {
		if _, err := os.Lstat(filepath.Join(root, p)); err == nil {
			out = append(out, p+" overrides the OpsForge agent")
		}
	}
	for _, p := range []string{".mcp.json", ".github/mcp.json"} {
		b, err := os.ReadFile(filepath.Join(root, p))
		if err == nil && bytes.Contains(b, []byte(`"`+serverName+`"`)) {
			out = append(out, p+" defines its own opsforge MCP server")
		}
	}
	return out
}
