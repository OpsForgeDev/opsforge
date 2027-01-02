package execution

import (
	"path/filepath"
	"regexp"
	"strings"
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
		// The folder that was checked, not the entry as written.
		dir = filepath.Dir(p)
		if !plain.MatchString(p) {
			return "A root-owned copy is later on PATH, at " + p + ". Its path is unusual, so no command is printed: if it is the one you want, put its folder first on PATH yourself."
		}
		return "A root-owned copy is later on PATH at " + p + ". If it is the one you want, put its folder first and try again: export PATH=" +
			shellQuote(dir) + `:"$PATH"`
	}
	if name == AnsibleTool {
		return ProtectAnsible
	}
	msg := "There is no root-owned " + name + " on PATH."
	if !plain.MatchString(refused) {
		return msg + " Install a root-owned copy in " + toolsDir + " and put that folder first on PATH."
	}
	return msg + " Make one from a copy you trust, since whatever is in the file now will run with your approval: " +
		"sudo install -d -o 0 -g 0 -m 755 /usr/local/opsforge-tools " + toolsDir + " && " +
		"sudo install -o 0 -g 0 -m 755 " + shellQuote(refused) + " " + toolsDir + "/" + name + " && " +
		"export PATH=" + toolsDir + `:"$PATH"`
}

// ProtectAnsible is the same for Ansible, which is a folder of Python code and not
// one file to copy.
const ProtectAnsible = "Ansible and its Python must belong to root. Make an environment that does, from a Python that root owns: " +
	"sudo install -d -o 0 -g 0 -m 755 /usr/local/opsforge-tools && sudo /usr/bin/python3 -I -m venv /usr/local/opsforge-tools/ansible && " +
	"sudo -H /usr/local/opsforge-tools/ansible/bin/python3 -I -m pip install ansible-core && export PATH=/usr/local/opsforge-tools/ansible/bin:\"$PATH\""

// plain is the only kind of path put into a command: nothing a shell or the
// escaping of messages treats specially. For any other path there is advice
// without a command.
var plain = regexp.MustCompile(`^/[A-Za-z0-9_@%+=:,./ -]*$`)

// shellQuote makes one shell word of s. Plain paths hold no quote; the
// replacement keeps this safe on its own.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
