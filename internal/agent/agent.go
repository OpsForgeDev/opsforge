// Package agent installs the instruction files and the MCP entry for Claude
// Code and Copilot CLI, for the current user. It never overwrites a file the user changed.
package agent

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	Self   string // the opsforge binary the MCP entry must start
	Config string // the file that holds the user's MCP servers
	Home   string // the folder the CLI is asked from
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
	self = stable(self)
	return []Assistant{
		{CLI: "claude", Home: home, Self: self, File: "opsforge.md", Dir: filepath.Join(dir("CLAUDE_CONFIG_DIR", ".claude"), "agents"),
			Config: filepath.Join(dir("CLAUDE_CONFIG_DIR", ""), ".claude.json"),
			Add:    []string{"mcp", "add", "--scope", "user", serverName, "--", self, "mcp", "serve"},
			Get:    []string{"mcp", "get", serverName},
			Remove: []string{"mcp", "remove", "--scope", "user", serverName}},
		{CLI: "copilot", Self: self, File: "opsforge.agent.md", Dir: filepath.Join(dir("COPILOT_HOME", ".copilot"), "agents"),
			Config: filepath.Join(dir("COPILOT_HOME", ".copilot"), "mcp-config.json"),
			Add:    []string{"mcp", "add", serverName, "--", self, "mcp", "serve"},
			Get:    []string{"mcp", "get", serverName, "--json"},
			Remove: []string{"mcp", "remove", serverName}},
	}
}

// stable maps a Homebrew keg, <prefix>/Cellar/<formula>/<version>/bin/<name>,
// to <prefix>/opt/<formula>/bin/<name>, which an upgrade moves to the new
// version. Only while that path leads to this same binary.
func stable(self string) string {
	bin := filepath.Dir(self)
	formula := filepath.Dir(filepath.Dir(bin))
	cellar := filepath.Dir(formula)
	if filepath.Base(bin) != "bin" || filepath.Base(cellar) != "Cellar" {
		return self
	}
	opt := filepath.Join(filepath.Dir(cellar), "opt", filepath.Base(formula), "bin", filepath.Base(self))
	if real, err := filepath.EvalSymlinks(opt); err != nil || real != self {
		return self
	}
	return opt
}

// Run executes an assistant CLI and returns what it wrote to each stream.
type Run func(cli string, args ...string) (stdout, stderr string, err error)

// Locate returns a presence check and a runner that only use the CLIs find
// returns, so a project cannot supply its own "claude" or "copilot".
func Locate(find func(name string) (string, error), safePath string) (func(string) bool, Run) {
	have := func(cli string) bool { _, err := find(cli); return err == nil }
	run := func(cli string, args ...string) (string, string, error) {
		path, err := find(cli)
		if err != nil {
			return "", "", err
		}
		cmd := exec.Command(path, args...)
		// From the home folder, so a project's MCP files cannot answer for the
		// user's entry.
		if cmd.Dir, err = os.UserHomeDir(); err != nil {
			return "", "", err
		}
		// The answers are read as text, so without colour codes.
		cmd.Env = append(os.Environ(), "PATH="+safePath, "FORCE_COLOR=0")
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err = cmd.Run()
		return stdout.String(), stderr.String(), err
	}
	return have, run
}

// printed is everything a CLI wrote, to show why a command failed.
func printed(stdout, stderr string) string {
	return strings.TrimSpace(strings.TrimSpace(stdout) + "\n" + strings.TrimSpace(stderr))
}

// Present reports whether the assistant has an agent file or an MCP config,
// which is what is left to look after without its CLI. What cannot be looked at
// counts as there.
func (a Assistant) Present() bool {
	for _, path := range []string{filepath.Join(a.Dir, a.File), a.Config} {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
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

// State of an installed agent file: "installed", "outdated" (an earlier version,
// unedited), "changed" or "missing".
func (a Assistant) State() (string, error) {
	path := filepath.Join(a.Dir, a.File)
	got, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "missing", nil
	case err != nil:
		return "", err
	case bytes.Equal(got, shipped(a.File)):
		return "installed", nil
	}
	// Only a plain file is replaced: a link is the user's arrangement.
	fi, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(got)
	if fi.Mode().IsRegular() && slices.Contains(versions[a.File], hex.EncodeToString(sum[:])) {
		return "outdated", nil
	}
	return "changed", nil
}

// replace puts content at path in one step.
func replace(path string, content []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".opsforge-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	_, err = f.Write(content)
	if err = errors.Join(err, f.Chmod(0o644), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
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
	if state == "outdated" {
		if err := replace(path, shipped(a.File)); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s: %s was an earlier version and is updated\n", a.CLI, path)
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
	e, err := a.lookup(run)
	if err != nil {
		return fmt.Errorf("MCP entry %w; not added", err)
	}
	if e.exists && !e.ours {
		return fmt.Errorf("%w; not changed. %s, then install again", errOther, a.advice(e))
	}
	if e.exists {
		return nil
	}
	if stdout, stderr, err := run(a.CLI, a.Add...); err != nil {
		return fmt.Errorf("adding the MCP server failed: %s", printed(stdout, stderr))
	}
	fmt.Fprintf(out, "%s: MCP server opsforge added\n", a.CLI)
	return nil
}

// Remove deletes unchanged agent files, and the MCP entry that is the one
// Install adds. It leaves any other one. What it could not look at is an error,
// except for an assistant that left nothing behind and has no CLI.
func Remove(list []Assistant, have func(string) bool, run Run, out io.Writer) error {
	var errs []error
	for _, a := range list {
		present := a.Present() // before the agent file goes
		if err := a.removeFile(out); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.CLI, err))
		}
		if !have(a.CLI) {
			if present {
				errs = append(errs, fmt.Errorf("%s: not on PATH; MCP entry not checked", a.CLI))
			}
			continue
		}
		if err := a.removeEntry(run, out); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", a.CLI, err))
		}
	}
	return errors.Join(errs...)
}

func (a Assistant) removeFile(out io.Writer) error {
	path := filepath.Join(a.Dir, a.File)
	state, err := a.State()
	if err != nil {
		return err
	}
	switch state {
	case "installed", "outdated":
		if err := os.Remove(path); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s: removed %s\n", a.CLI, path)
	case "changed":
		fmt.Fprintf(out, "%s: %s was changed and is left in place\n", a.CLI, path)
	}
	return nil
}

// removeEntry says "removed" only after a second lookup shows the entry gone.
func (a Assistant) removeEntry(run Run, out io.Writer) error {
	e, err := a.lookup(run)
	if err != nil {
		return fmt.Errorf("MCP entry %w", err)
	}
	// Whether the user's own entry was seen.
	seen := !e.exists || e.scope == "user"
	if e.ours {
		command := a.CLI + " " + strings.Join(a.Remove, " ")
		if stdout, stderr, err := run(a.CLI, a.Remove...); err != nil {
			return fmt.Errorf("removing the MCP server failed: %s", printed(stdout, stderr))
		}
		if e, err = a.lookup(run); err != nil {
			return fmt.Errorf("ran `%s`; MCP entry %w", command, err)
		}
		if e.exists && (e.scope == "user" || e.scope == "") {
			return fmt.Errorf("ran `%s`, but an opsforge entry is still shown", command)
		}
		fmt.Fprintf(out, "%s: MCP server opsforge removed\n", a.CLI)
	}
	if !e.exists {
		return nil
	}
	fmt.Fprintf(out, "%s: %v; left in place. %s\n", a.CLI, errOther, a.advice(e))
	if !seen {
		return errors.New("your user MCP entry is not checked: another entry hides it, or the output is not recognised")
	}
	return nil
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
