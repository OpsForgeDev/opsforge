package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/strictjson"
)

// The patterns are the output of claude 2.1.352 and 2.1.358 and of copilot
// 1.0.129. An entry is on stdout; "not found" and warnings are on stderr. Output
// they do not cover is another entry, or a lookup that gave no answer.
var (
	notFound = map[string]*regexp.Regexp{
		// One line: the sentence, then a hint that varies with the other servers.
		"claude": regexp.MustCompile("^No MCP server named \"opsforge\"\\.(?: [^\n]*)?\n?$"),
		"copilot": regexp.MustCompile("^Error: Server \"opsforge\" not found\\.\n" +
			"(?:\nAvailable servers:\n(?:  [^\n]*\n?)*)?$"),
	}
	warningLine = regexp.MustCompile("(?m)^Warning: [^\n]*\n?")
	claudeScope = regexp.MustCompile("^opsforge:\n  Scope: (User|Local|Project) config \\([^\n]*\\)\n")
	// The two lines that depend on whether the server started just now.
	claudeStatus = regexp.MustCompile("^(opsforge:\n  Scope: [^\n]*\n)  Status: [^\n]*\n(?:  Issue: [^\n]*\n)?")
)

var errOther = errors.New("an MCP server named opsforge is not the user entry for this binary")

// entry is what a CLI reports under the name opsforge.
type entry struct {
	exists, ours bool
	// scope is claude's scope or copilot's source, "" if the output does not
	// say; file is where copilot says a workspace entry is.
	scope, file string
}

// Entry reports whether an opsforge MCP server is configured. (false, nil):
// there is none. (false, err): the lookup gave no answer. (true, nil): it is the
// one Install adds. (true, err): it is another one.
func (a Assistant) Entry(run Run) (bool, error) {
	e, err := a.lookup(run)
	if err == nil && e.exists && !e.ours {
		err = errOther
	}
	return e.exists, err
}

func (a Assistant) lookup(run Run) (entry, error) {
	// Read before the CLI runs: claude replaces some damaged files.
	damaged := a.checkConfig()
	out, errOut, err := run(a.CLI, a.Get...)
	if err == nil {
		e := entry{exists: true, ours: a.ours(out)}
		e.scope, e.file = a.reported(out)
		return e, nil
	}
	if !a.absent(out, errOut) {
		// The CLI's words are not repeated: they are not ours to vouch for.
		return entry{}, fmt.Errorf("not checked: `%s %s` failed; run it in your home folder to see why",
			a.CLI, strings.Join(a.Get, " "))
	}
	return entry{}, damaged
}

// absent reports whether the CLI answered that it has no such server: nothing
// on stdout, and on stderr "not found", with or without warnings. A warning that
// names the server is about its entry, so then there is no answer.
func (a Assistant) absent(stdout, stderr string) bool {
	rest := warningLine.ReplaceAllStringFunc(stderr, func(line string) string {
		if strings.Contains(line, `"`+serverName+`"`) {
			return line
		}
		return ""
	})
	return strings.TrimSpace(stdout) == "" && notFound[a.CLI].MatchString(rest)
}

// ours reports whether the whole of stdout is the entry Install adds.
func (a Assistant) ours(out string) bool {
	if a.CLI == "copilot" {
		var v map[string]struct {
			Tools   []string `json:"tools"`
			Source  string   `json:"source"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
			Enabled bool     `json:"enabled"`
		}
		if strictjson.Unmarshal([]byte(out), &v) != nil || len(v) != 1 {
			return false
		}
		e := v[serverName]
		return e.Source == "user" && e.Command == a.Self && e.Enabled &&
			slices.Equal(e.Args, []string{"mcp", "serve"}) && slices.Equal(e.Tools, []string{"*"})
	}
	if !claudeStatus.MatchString(out) {
		return false
	}
	want := "opsforge:\n  Scope: User config (available in all your projects)\n  Type: stdio\n  Command: " + a.Self +
		"\n  Args: mcp serve\n\nTo remove this server, run: claude mcp remove opsforge -s user"
	return strings.TrimSuffix(claudeStatus.ReplaceAllString(out, "$1"), "\n") == want
}

// reported reads where the shown entry comes from, to say how to remove it.
func (a Assistant) reported(out string) (scope, file string) {
	if a.CLI == "claude" {
		// Only the second line: a server's headers and values come later.
		if m := claudeScope.FindStringSubmatch(out); m != nil {
			return strings.ToLower(m[1]), ""
		}
		return "", ""
	}
	var v map[string]struct {
		Source     string `json:"source"`
		SourcePath string `json:"sourcePath"`
	}
	if json.Unmarshal([]byte(out), &v) != nil || len(v) != 1 {
		return "", ""
	}
	return v[serverName].Source, v[serverName].SourcePath
}

// checkConfig tells what a "not found" does not: claude reads some damaged files
// as empty and says nothing about them.
func (a Assistant) checkConfig() error {
	// copilot reports a damaged file itself.
	if a.CLI != "claude" {
		return nil
	}
	b, err := os.ReadFile(a.Config)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var doc struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if err == nil {
		err = json.Unmarshal(b, &doc)
	}
	// The file holds tokens: neither its content nor a parse error is shown.
	switch {
	case err != nil:
		return fmt.Errorf("not checked: cannot read %s", a.Config)
	case doc.Servers[serverName] != nil:
		return fmt.Errorf("not checked: %s has an opsforge entry that claude does not show", a.Config)
	}
	return nil
}

// advice says how to remove the shown entry. A command is given only where it
// removes that entry and no other.
func (a Assistant) advice(e entry) string {
	switch {
	case e.scope == "user":
		return "Remove it with `" + a.CLI + " " + strings.Join(a.Remove, " ") + "`"
	case a.CLI == "claude" && (e.scope == "local" || e.scope == "project"):
		// Both belong to a folder: the one the lookup ran in.
		return "Remove it with `cd ~ && claude mcp remove --scope " + e.scope + " " + serverName + "`"
	case a.CLI == "copilot" && e.scope == "workspace" && e.file != "":
		return "Remove \"" + serverName + "\" from " + operation.Escape(e.file) + " by hand"
	}
	return "Edit it by hand: `" + a.CLI + " " + strings.Join(a.Get, " ") + "`, run in your home folder, shows it"
}
