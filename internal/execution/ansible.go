package execution

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

// AnsibleTool is the program that checks and runs a playbook.
const AnsibleTool = "ansible-playbook"

// ansibleFixed are settings of every run. Together with an empty configuration
// and an empty Ansible home they leave the project and Ansible itself as the only
// places that say what happens.
var ansibleFixed = []operation.KV{
	// Other inventory plugins run programs, or ask a service for the hosts.
	{Name: "ANSIBLE_INVENTORY_ENABLED", Value: "ini,yaml"},
	{Name: "ANSIBLE_INVENTORY_ANY_UNPARSED_IS_FAILED", Value: "true"},
	// ~/.ssh/config can lead a name to another machine and start programs. A
	// shared connection would outlive the run.
	{Name: "ANSIBLE_SSH_ARGS", Value: "-F /dev/null -C -o ControlMaster=no -o ControlPath=none"},
	// Ansible starts cowsay when it finds one.
	{Name: "ANSIBLE_NOCOWS", Value: "1"},
	// Bytecode of the project's plugins would change the files that are bound.
	{Name: "PYTHONDONTWRITEBYTECODE", Value: "1"},
}

// MakeAnsibleHome fills dir, which must be empty, and returns the variables that
// make it the only home and configuration of Ansible.
func MakeAnsibleHome(dir string) ([]operation.KV, error) {
	return AnsibleHome(dir), os.WriteFile(filepath.Join(dir, "ansible.cfg"), nil, 0o600)
}

// AnsibleHome names the variables only. Without the file in it, Ansible would
// look for a configuration in the working directory and the home folder.
func AnsibleHome(dir string) []operation.KV {
	return []operation.KV{{Name: "ANSIBLE_CONFIG", Value: filepath.Join(dir, "ansible.cfg")}, {Name: "ANSIBLE_HOME", Value: dir}}
}

// Ansible is the installation behind the small script ansible-playbook.
type Ansible struct {
	Package string // folder of the Python package
	Python  string // the interpreter
}

// ReadAnsible asks ansible-playbook what it is made of, and makes sure that it
// took home, made by MakeAnsibleHome, for its only home and configuration.
func ReadAnsible(tool string, env []string, home string) (Ansible, error) {
	out, err := Output(tool, []string{"--version"}, "/", env)
	if err != nil {
		return Ansible{}, fmt.Errorf("cannot read the version of %s", tool)
	}
	return parseAnsible(string(out), home)
}

func parseAnsible(out, home string) (Ansible, error) {
	facts := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(line, " = "); ok {
			facts[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	first, _, _ := strings.Cut(facts["ansible collection location"], ":")
	if facts["config file"] != filepath.Join(home, "ansible.cfg") || first != filepath.Join(home, "collections") {
		return Ansible{}, errors.New("this Ansible does not keep to the home and configuration it is given; ansible-core 2.14 or later is needed")
	}
	a := Ansible{Package: facts["ansible python module location"]}
	python := facts["python version"]
	if i := strings.LastIndex(python, " ("); i >= 0 {
		a.Python = strings.TrimSuffix(python[i+2:], ")")
	}
	if !filepath.IsAbs(a.Package) || !filepath.IsAbs(a.Python) {
		return Ansible{}, errors.New("unexpected output from ansible-playbook --version")
	}
	return a, nil
}

// Check applies the trust rule to the package that was really loaded.
func (a Ansible) Check(check func(string) error) error { return checkTree(a.Package, check) }

// Inputs binds the code of Ansible: the file ansible-playbook only starts it.
func (a Ansible) Inputs() ([]operation.Input, error) {
	sum, n, err := Tree(a.Package, ".", func(p string, dir bool) bool { return dir && filepath.Base(p) == "__pycache__" })
	if err != nil {
		return nil, fmt.Errorf("the Ansible package: %w", err)
	}
	python, err := HashFile(a.Python)
	if err != nil {
		return nil, err
	}
	return []operation.Input{{Path: a.Package + "/", SHA256: sum, Files: n}, {Path: a.Python, SHA256: python, Files: 1}}, nil
}

// pythonFolders prints where a Python, started with -I -S, would load code from
// without them. -S keeps it from running what the folders hold to find out.
const pythonFolders = `import json, os, site, sys
home = os.path.dirname(os.path.dirname(os.path.abspath(sys.executable)))
found = [p for p in sys.path if p]
bases = {sys.base_prefix, sys.base_exec_prefix, sys.prefix, sys.exec_prefix}
try:
    with open(os.path.join(home, "pyvenv.cfg"), encoding="utf-8") as f:
        kept = [line for line in f if line.partition("=")[0].strip().lower() == "include-system-site-packages"]
    sys.prefix = sys.exec_prefix = home
    found += site.getsitepackages([home])
    if not any(line.partition("=")[2].strip().lower() == "true" for line in kept):
        bases = set()
except FileNotFoundError:
    pass
for base in sorted(bases):
    sys.prefix = sys.exec_prefix = base
    found += site.getsitepackages([base])
# A .pth file adds folders, and its import lines run at every start.
for folder in list(found):
    for name in os.listdir(folder) if os.path.isdir(folder) else []:
        if name.endswith(".pth"):
            with open(os.path.join(folder, name), encoding="utf-8-sig") as f:
                for line in f:
                    if line.startswith(("import ", "import\t")):
                        if "__editable__" in line:
                            sys.exit("editable")
                    elif line.strip() and not line.startswith("#"):
                        found.append(os.path.join(folder, line.rstrip()))
print(json.dumps(sorted(set(found))))
`

// pythonPath is the same from a full start, once what that runs was checked: an import
// line can add folders too, or something else that finds modules, which is refused. The
// one exception comes with setuptools and serves distutils from its own folder.
const pythonPath = `import json, sys
for finder in sys.meta_path + sys.path_hooks:
    if finder.__module__ not in ("_frozen_importlib", "_frozen_importlib_external", "zipimport", "_distutils_hack"):
        sys.exit("finder")
print(json.dumps([p for p in sys.path if p]))
`

// ansibleSystem are folders of the system that Ansible reads besides its home.
var ansibleSystem = []string{"/etc/ansible", "/usr/share/ansible"}

// inventoryTool is the program that reads the inventory, next to ansible-playbook.
func inventoryTool(tool string) string { return filepath.Join(filepath.Dir(tool), "ansible-inventory") }

// CheckAnsible makes sure that nothing Ansible starts with can be changed without
// root: the program that reads the inventory, the interpreter and every folder that
// loads modules. The caller checked tool itself. check is the trust rule. Nothing is
// started before it was checked.
func CheckAnsible(tool string, check func(string) error) error {
	python, err := interpreter(tool)
	if err != nil {
		return err
	}
	reader := inventoryTool(tool)
	if err := check(reader); err != nil {
		return fmt.Errorf("the program that reads the inventory can be changed without root: %v", err)
	}
	if other, err := interpreter(reader); err != nil {
		return err
	} else if other != python {
		return fmt.Errorf("%s starts %s, and %s starts %s: only one Python is checked", tool, python, reader, other)
	}
	if err := check(python); err != nil {
		return fmt.Errorf("the Python of Ansible can be changed without root: %v", err)
	}
	// A file next to the interpreter says which folders count.
	for _, cfg := range []string{filepath.Join(filepath.Dir(python), "pyvenv.cfg"), filepath.Join(filepath.Dir(filepath.Dir(python)), "pyvenv.cfg")} {
		if _, err := os.Lstat(cfg); err == nil {
			if err := check(cfg); err != nil {
				return err
			}
		}
	}
	checked := map[string]bool{}
	for _, ask := range [][]string{{"-I", "-S", "-c", pythonFolders}, {"-I", "-c", pythonPath}} {
		out, err := Output(python, ask, "/", []string{"PATH=" + SystemPath})
		var dirs []string
		if err != nil || json.Unmarshal(out, &dirs) != nil || len(dirs) == 0 {
			return fmt.Errorf("cannot tell where %s loads modules from. A package installed with pip install --editable, or one that changes how Python finds modules, is not accepted", python)
		}
		for _, dir := range append(dirs, ansibleSystem...) {
			if checked[dir] {
				continue
			}
			checked[dir] = true
			if err := checkTree(dir, check); err != nil {
				return fmt.Errorf("Ansible loads code from %s, and %v", dir, err)
			}
		}
	}
	return nil
}

// interpreter reads the first line of a script. Only a plain absolute path is
// accepted: env would search PATH.
func interpreter(script string) (string, error) {
	f, err := os.Open(script)
	if err != nil {
		return "", err
	}
	defer f.Close()
	line, err := bufio.NewReader(io.LimitReader(f, 4096)).ReadString('\n')
	path, ok := strings.CutPrefix(strings.TrimSpace(line), "#!")
	path = strings.TrimSpace(path)
	if err != nil || !ok || !filepath.IsAbs(path) || strings.ContainsAny(path, " \t") || !strings.HasPrefix(filepath.Base(path), "python") {
		return "", fmt.Errorf("%s does not start with the absolute path of a Python, so what it runs cannot be checked", script)
	}
	return path, nil
}

// checkTree applies check to a folder and everything in it, or, where it does not
// exist, to the nearest folder that does: whoever can change that can make it.
func checkTree(dir string, check func(string) error) error {
	top := dir
	for {
		if _, err := os.Lstat(top); !errors.Is(err, fs.ErrNotExist) {
			break
		}
		top = filepath.Dir(top)
	}
	if top != dir {
		return check(top)
	}
	return checkAll(dir, check, map[string]bool{})
}

func checkAll(dir string, check func(string) error, seen map[string]bool) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := check(p); err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		// The link and where it leads were checked; what is in there was not.
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			return err
		}
		if fi, err := os.Stat(real); err != nil || !fi.IsDir() || seen[real] {
			return err
		}
		seen[real] = true
		return checkAll(real, check, seen)
	})
}

// Hosts is where an inventory leads.
type Hosts struct {
	// List is "[user@]host[:port]" or "local" for each, sorted, without repeats.
	List []string
	// SSH names settings in it that change how ssh connects.
	SSH []string
}

func (h Hosts) String() string { return strings.Join(h.List, ",") }

// ReadInventory resolves the hosts of an inventory file. Ansible only reads files:
// it connects nowhere, and the working directory is kept away from the project,
// whose plugins could run.
func ReadInventory(tool string, env []string, file, home string) (Hosts, error) {
	// The project could not plant it: it is next to the program that was found.
	path := inventoryTool(tool)
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return Hosts{}, fmt.Errorf("%s is missing: it reads the inventory", path)
	}
	out, err := Output(path, []string{"--inventory=" + file, "--playbook-dir=" + home, "--list"}, home, env)
	if err != nil {
		return Hosts{}, fmt.Errorf("Ansible cannot read the inventory %s as an INI or YAML file", file)
	}
	return parseInventory(out)
}

// sshSetting says whether a variable of a host can change how ssh connects or what it
// starts here. A setting that is not known to be harmless counts.
func sshSetting(name string) bool {
	return reSSHSetting.MatchString(name) && !slices.Contains(sshHarmless, name)
}

var (
	reSSHSetting = regexp.MustCompile(`^ansible_(ssh|sftp|scp|sshpass|control|host_key|paramiko)_`)
	sshHarmless  = []string{"ansible_ssh_private_key_file", "ansible_ssh_private_key", "ansible_ssh_private_key_passphrase",
		"ansible_ssh_pass", "ansible_ssh_password", "ansible_ssh_pipelining", "ansible_ssh_retries", "ansible_ssh_timeout",
		"ansible_ssh_transfer_method", "ansible_ssh_use_tty", "ansible_ssh_verbosity", "ansible_sftp_batch_mode", "ansible_sshpass_prompt"}
)

var (
	reSSHHost = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)
	reSSHUser = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
)

func parseInventory(out []byte) (Hosts, error) {
	var groups map[string]json.RawMessage
	if err := json.Unmarshal(out, &groups); err != nil {
		return Hosts{}, errors.New("unexpected output from ansible-inventory --list")
	}
	var meta struct {
		Hostvars map[string]map[string]any `json:"hostvars"`
	}
	hosts := map[string]bool{}
	for name, raw := range groups {
		if name == "_meta" {
			if err := json.Unmarshal(raw, &meta); err != nil {
				return Hosts{}, errors.New("unexpected output from ansible-inventory --list")
			}
			continue
		}
		var g struct {
			Hosts []string `json:"hosts"`
		}
		if err := json.Unmarshal(raw, &g); err != nil {
			return Hosts{}, errors.New("unexpected output from ansible-inventory --list")
		}
		for _, h := range g.Hosts {
			hosts[h] = true
		}
	}
	for h := range meta.Hostvars {
		hosts[h] = true
	}
	if len(hosts) == 0 {
		return Hosts{}, errors.New("the inventory names no host")
	}
	var found Hosts
	for h := range hosts {
		address, err := address(h, meta.Hostvars[h])
		if err != nil {
			return Hosts{}, fmt.Errorf("the inventory, host %s: %w", h, err)
		}
		found.List = append(found.List, address)
		for n := range meta.Hostvars[h] {
			if sshSetting(n) {
				found.SSH = append(found.SSH, n)
			}
		}
	}
	slices.Sort(found.List)
	slices.Sort(found.SSH)
	found.List, found.SSH = slices.Compact(found.List), slices.Compact(found.SSH)
	return found, nil
}

// address says where a host of the inventory is. What cannot be read without
// running the playbook is refused.
func address(name string, vars map[string]any) (string, error) {
	text := func(n string) (string, error) {
		switch v := vars[n].(type) {
		case nil:
			return "", nil
		case string:
			if strings.Contains(v, "{{") || strings.Contains(v, "{%") {
				return "", fmt.Errorf("%s is a template, so where it leads is not known before the run", n)
			}
			return v, nil
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64), nil
		}
		return "", fmt.Errorf("%s is not text", n)
	}
	// Older names of the same settings, which win over the current ones.
	for _, n := range []string{"ansible_ssh_host", "ansible_ssh_port", "ansible_ssh_user"} {
		if _, ok := vars[n]; ok {
			return "", fmt.Errorf("%s is an old name; use %s", n, strings.Replace(n, "_ssh", "", 1))
		}
	}
	var v [4]string
	for i, n := range []string{"ansible_connection", "ansible_host", "ansible_port", "ansible_user"} {
		var err error
		if v[i], err = text(n); err != nil {
			return "", err
		}
	}
	connection, host, port, user := strings.TrimPrefix(v[0], "ansible.builtin."), v[1], v[2], v[3]
	switch connection {
	case "local":
		return "local", nil
	case "", "ssh", "smart":
	default:
		return "", fmt.Errorf("the connection %s is not supported, only ssh and local", connection)
	}
	if host == "" {
		if host = name; name == "localhost" {
			return "", errors.New("say ansible_connection=local, or give it an ansible_host")
		}
	}
	if ip := net.ParseIP(host); ip != nil && strings.Contains(host, ":") {
		host = "[" + host + "]"
	} else if !reSSHHost.MatchString(host) {
		return "", errors.New("its address is not a host name or an IP address")
	}
	if user != "" {
		if !reSSHUser.MatchString(user) {
			return "", errors.New("its user is not a plain user name")
		}
		host = user + "@" + host
	}
	if port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return "", errors.New("its port is not a number from 1 to 65535")
		}
		host += ":" + port
	}
	return host, nil
}

// PlaybookNotes is what the text of a project says about a run that neither the
// confirmed hosts nor the output of a check show.
type PlaybookNotes struct {
	Elsewhere []string // may act on other machines than the confirmed hosts
	InCheck   []string // runs for real in a check
	Code      []string // Python that Ansible may load on this machine
	Git       []string // name a path in .git, which is not bound to the approval
	Config    bool     // has an ansible.cfg, which is not used
}

var (
	reElsewhere = regexp.MustCompile(`(?m)(?:^|[\s{,"'])((?:ansible\.(?:builtin|legacy)\.)?add_host|delegate_to|local_action|connection|ansible_(?:connection|host|port|user|(?:ssh|sftp|scp|sshpass|control|host_key|paramiko)_[a-z0-9_]+))["']?[ \t]*[:=]`)
	reLocalPlay = regexp.MustCompile(`(?m)^[\s-]*["']?hosts["']?[ \t]*:.*\b(localhost|127\.0\.0\.1)\b`)
	reInCheck   = regexp.MustCompile(`(?m)(?:^|[\s{,"'])check_mode["']?[ \t]*:[ \t]*([^\s,}#]*)`)
	// A quote can be escaped, or written twice inside a single-quoted YAML text.
	rePipe = regexp.MustCompile(`\b(?:lookup|query|q)[ \t]*\(\s*(?:\\*["'])+(?:ansible\.(?:builtin|legacy)\.)?(pipe|lines)\\*["']|\bwith_(?:ansible\.(?:builtin|legacy)\.)?(pipe|lines)["']?[ \t]*:`)
	// The file system of macOS takes .GIT for the same folder.
	reGitDir = regexp.MustCompile(`(?i)(?:^|[^\w.-])\.git(?:[^\w.-]|$)`)
)

const maxPlaybook = 1 << 20

// ReadPlaybooks reads the text of every file of the project. Of the inventory, whose
// hosts a person confirmed, only what starts programs here counts. It is a search for words, not a parser: what it does
// not find may still be there.
func ReadPlaybooks(rootDir, inventory string) (PlaybookNotes, error) {
	var n PlaybookNotes
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return n, err
	}
	defer root.Close()
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil // links are refused when the files are bound
		}
		if p == "ansible.cfg" {
			n.Config = true
			return nil
		}
		if strings.HasSuffix(p, ".py") {
			n.Code = append(n.Code, p)
			return nil
		}
		f, err := root.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxPlaybook+1))
		if err != nil {
			return err
		}
		if len(data) > maxPlaybook {
			n.Elsewhere = append(n.Elsewhere, "large file, not read: "+p)
			return nil
		}
		for _, m := range rePipe.FindAllSubmatch(data, -1) {
			n.InCheck = append(n.InCheck, "a "+string(m[1])+string(m[2])+" lookup in "+p)
		}
		if reGitDir.Match(data) {
			n.Git = append(n.Git, p)
		}
		if p == inventory {
			return nil
		}
		for _, m := range reElsewhere.FindAllSubmatch(data, -1) {
			n.Elsewhere = append(n.Elsewhere, string(m[1])+" in "+p)
		}
		if reLocalPlay.Match(data) {
			n.Elsewhere = append(n.Elsewhere, "localhost in "+p)
		}
		for _, m := range reInCheck.FindAllSubmatch(data, -1) {
			if v := strings.ToLower(strings.Trim(string(m[1]), `"'`)); v != "true" && v != "yes" && v != "on" {
				n.InCheck = append(n.InCheck, "check_mode in "+p)
			}
		}
		return nil
	})
	for _, l := range []*[]string{&n.Elsewhere, &n.InCheck, &n.Code, &n.Git} {
		slices.Sort(*l)
		*l = slices.Compact(*l)
	}
	return n, err
}

// Recap is the last line of a playbook's output about one host.
type Recap struct {
	Host                                  string
	Changed, Unreachable, Failed, Skipped int
}

var reRecap = regexp.MustCompile(`^(\S+)\s+: ok=\d+\s+changed=(\d+)\s+unreachable=(\d+)\s+failed=(\d+)\s+skipped=(\d+)`)

// ReadRecap returns the counts at the end of the output of ansible-playbook. None
// means that the playbook had no host to work on.
func ReadRecap(text string) []Recap {
	i := strings.LastIndex(text, "\nPLAY RECAP ")
	if i < 0 {
		return nil
	}
	var out []Recap
	for _, line := range strings.Split(text[i+1:], "\n")[1:] {
		m := reRecap.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		r := Recap{Host: m[1]}
		for i, p := range []*int{&r.Changed, &r.Unreachable, &r.Failed, &r.Skipped} {
			*p, _ = strconv.Atoi(m[i+2])
		}
		out = append(out, r)
	}
	return out
}
