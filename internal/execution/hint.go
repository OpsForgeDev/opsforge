package execution

import (
	"path/filepath"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

// toolsDir is where the advice puts a root-owned copy: its own folder, so that
// another installer's links, such as Docker Desktop's, stay as they are.
const toolsDir = "/usr/local/opsforge-tools/bin"

// HowToProtect says what to do when protected mode refuses the tool name found
// at refused. check is the trust rule. It only advises: OpsForge runs the first
// tool on PATH or nothing.
func HowToProtect(name, refused, safePath string, check func(string) error) string {
	for _, dir := range filepath.SplitList(safePath) {
		p := filepath.Join(dir, name)
		if real, err := Find(name, dir); err != nil || real == refused || check(p) != nil {
			continue
		}
		if operation.Escape(p) != p {
			break
		}
		return "A root-owned copy is later on PATH at " + p + ". If it is the one you want, put its folder first and try again: export PATH=" +
			shellQuote(dir) + `:"$PATH"`
	}
	msg := "There is no root-owned " + name + " on PATH."
	// A command is printed only for a path that reads exactly as it is.
	if operation.Escape(refused) != refused {
		return msg + " Install a root-owned copy in " + toolsDir + " and put that folder first on PATH."
	}
	return msg + " Make one from a copy you trust, since whatever is in the file now will run with your approval: " +
		"sudo install -d -o 0 -g 0 -m 755 /usr/local/opsforge-tools " + toolsDir + " && " +
		"sudo install -o 0 -g 0 -m 755 " + shellQuote(refused) + " " + toolsDir + "/" + name + " && " +
		"export PATH=" + toolsDir + `:"$PATH"`
}

// shellQuote makes one word of a POSIX shell, with nothing expanded.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
