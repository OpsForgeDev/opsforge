// Package agent installs the instruction files and the MCP entry for Claude
// Code and Copilot CLI, for the current user. It never overwrites a file the user changed.
package agent

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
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
		{CLI: "claude", Self: self, File: "opsforge.md", Dir: filepath.Join(dir("CLAUDE_CONFIG_DIR", ".claude"), "agents"),
			Add:    []string{"mcp", "add", "--scope", "user", serverName, "--", self, "mcp", "serve"},
			Get:    []string{"mcp", "get", serverName},
			Remove: []string{"mcp", "remove", "--scope", "user", serverName}},
		{CLI: "copilot", Self: self, File: "opsforge.agent.md", Dir: filepath.Join(dir("COPILOT_HOME", ".copilot"), "agents"),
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

// Run executes an assistant CLI and returns its output.
type Run func(cli string, args ...string) (string, error)

// Locate returns a presence check and a runner that only use the CLIs find
// returns, so a project cannot supply its own "claude" or "copilot".
func Locate(find func(name string) (string, error), safePath string) (func(string) bool, Run) {
	have := func(cli string) bool { _, err := find(cli); return err == nil }
	run := func(cli string, args ...string) (string, error) {
		path, err := find(cli)
		if err != nil {
			return "", err
		}
		cmd := exec.Command(path, args...)
		// From the home folder, so a project's MCP files cannot answer for the
		// user's entry.
		if cmd.Dir, err = os.UserHomeDir(); err != nil {
			return "", err
		}
		cmd.Env = append(os.Environ(), "PATH="+safePath)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	return have, run
}

// Entry reports whether an opsforge MCP server is configured. When one is, the
// error is nil only if it is the user's entry and starts exactly this binary.
func (a Assistant) Entry(run Run) (bool, error) {
	out, err := run(a.CLI, a.Get...)
	if err != nil {
		return false, nil
	}
	var command, args, scope string
	if a.CLI == "copilot" {
		var v map[string]struct {
			Source  string   `json:"source"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
		}
		// Warnings may precede the object.
		if i := strings.Index(out, "{"); i < 0 || json.NewDecoder(strings.NewReader(out[i:])).Decode(&v) != nil {
			return true, errors.New("cannot read the existing opsforge MCP entry")
		}
		e := v[serverName]
		command, args, scope = e.Command, strings.Join(e.Args, "\x00"), e.Source
	} else {
		for _, line := range strings.Split(out, "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), ": ")
			if !ok {
				continue
			}
			switch k {
			case "Command":
				command = v
			case "Args":
				args = strings.ReplaceAll(v, " ", "\x00")
			case "Scope":
				scope, _, _ = strings.Cut(strings.ToLower(v), " ")
			}
		}
	}
	if command != a.Self || args != "mcp\x00serve" || scope != "user" {
		return true, errors.New("an MCP server named opsforge is not the user entry for this binary")
	}
	return true, nil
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
	exists, err := a.Entry(run)
	if err != nil {
		return fmt.Errorf("%w; not changed. Remove it with `%s %s` and install again", err, a.CLI, strings.Join(a.Remove, " "))
	}
	if exists {
		return nil
	}
	if msg, err := run(a.CLI, a.Add...); err != nil {
		return fmt.Errorf("adding the MCP server failed: %s", strings.TrimSpace(msg))
	}
	fmt.Fprintf(out, "%s: MCP server opsforge added\n", a.CLI)
	return nil
}

// Remove deletes unchanged agent files, and the MCP entry that is the user's
// entry for this binary. It leaves any other one.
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
		case "installed", "outdated":
			if err := os.Remove(path); err != nil {
				errs = append(errs, err)
			}
			fmt.Fprintf(out, "%s: removed %s\n", a.CLI, path)
		case "changed":
			fmt.Fprintf(out, "%s: %s was changed and is left in place\n", a.CLI, path)
		}
		if have(a.CLI) {
			switch exists, err := a.Entry(run); {
			case !exists:
			case err != nil: // not ours, or not readable: the person decides
				fmt.Fprintf(out, "%s: %v; left in place. To remove it: `%s %s`\n", a.CLI, err, a.CLI, strings.Join(a.Remove, " "))
			default:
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
