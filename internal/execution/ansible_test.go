package execution

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseInventory(t *testing.T) {
	// Older versions leave a host without variables out of _meta.
	h, err := parseInventory([]byte(`{"_meta":{"hostvars":{
		"w1":{"ansible_host":"10.0.0.4","ansible_port":2222,"ansible_user":"deploy","ansible_ssh_common_args":"-J x"},
		"w2":{"ansible_host":"10.0.0.4","ansible_port":"2222","ansible_user":"deploy"},
		"six":{"ansible_host":"fd00::1","ansible_connection":"ansible.builtin.ssh","ansible_port":22},
		"me":{"ansible_connection":"local"}}},
		"all":{"children":["web"]},"web":{"hosts":["w1","w2","bare.example.com"]},"ungrouped":{"hosts":["six","me"]}}`))
	if err != nil || h.String() != "[fd00::1]:22,bare.example.com,deploy@10.0.0.4:2222,local" || !slices.Equal(h.SSH, []string{"ansible_ssh_common_args"}) {
		t.Fatal(h, err)
	}
	for vars, want := range map[string]string{
		`"ansible_host":"{{ x }}"`:                "is a template",
		`"ansible_connection":"{{ x }}"`:          "is a template",
		`"ansible_connection":"community.docker"`: "not supported",
		`"ansible_ssh_host":"10.9.9.9"`:           "old name; use ansible_host",
		`"ansible_host":"-oProxyCommand=x"`:       "not a host name",
		`"ansible_host":"a,b"`:                    "not a host name",
		`"ansible_host":["a"]`:                    "not text",
		`"ansible_user":"-x"`:                     "not a plain user name",
		`"ansible_port":70000`:                    "port",
		`"ansible_port":"22 -o x"`:                "port",
	} {
		if _, err := parseInventory([]byte(`{"_meta":{"hostvars":{"h":{` + vars + `}}},"all":{}}`)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", vars, err)
		}
	}
	for _, text := range []string{`{"_meta":{"hostvars":{}},"all":{}}`, `[]`, `{"web":{"hosts":"a"}}`, `{"web":{"hosts":["localhost"]}}`} {
		if h, err := parseInventory([]byte(text)); err == nil {
			t.Error("accepted", text, h)
		}
	}
}

func TestParseAnsible(t *testing.T) {
	out := func(config, home string) string {
		return "ansible-playbook [core 2.22.1]\n  config file = " + config + "\n  ansible python module location = /v/site-packages/ansible\n" +
			"  ansible collection location = " + home + "/collections:/usr/share/ansible/collections\n  python version = 3.15.3 (main, Dec  8 2026) [Clang (x)] (/v/bin/python)\n"
	}
	a, err := parseAnsible(out("/h/ansible.cfg", "/h"), "/h")
	if err != nil || a != (Ansible{"/v/site-packages/ansible", "/v/bin/python"}) {
		t.Fatal(a, err)
	}
	// A version that ignores the home it is given reads the person's plugins.
	for _, text := range []string{out("/h/ansible.cfg", "/home/me/.ansible"), out("None", "/h"), out("/p/ansible.cfg", "/h"), ""} {
		if _, err := parseAnsible(text, "/h"); err == nil {
			t.Error("accepted", text)
		}
	}
}

// A root-owned .pth file can lead a real Python to a folder that root does not own.
func TestCheckAnsiblePth(t *testing.T) {
	const system = "/usr/bin/python3"
	env := filepath.Join(t.TempDir(), "env")
	if out, err := exec.Command(system, "-m", "venv", "--without-pip", env).CombinedOutput(); err != nil {
		t.Skipf("no Python that makes an environment: %v %s", err, out)
	}
	sites, _ := filepath.Glob(filepath.Join(env, "lib", "python3*", "site-packages"))
	if len(sites) != 1 {
		t.Fatal(sites)
	}
	for _, n := range []string{"ansible-playbook", "ansible-inventory"} {
		os.WriteFile(filepath.Join(env, "bin", n), []byte("#!"+filepath.Join(env, "bin", "python3")+"\n"), 0o755)
	}
	outside := t.TempDir()
	check := func(p string) error {
		if p == outside || strings.HasPrefix(p, outside+"/") {
			return errors.New("is not root's")
		}
		return nil
	}
	pth, ran := filepath.Join(sites[0], "x.pth"), filepath.Join(t.TempDir(), "ran")
	for _, c := range []struct{ text, want string }{
		{"# " + outside + "\n\nimport os; os.environ.get('A')\n", ""},
		{outside + "\n", "is not root's"},
		{outside + "/later\nimport os; open('" + ran + "', 'w')\n", "is not root's"},
		{"import sys; sys.path.insert(0, '" + outside + "')\n", "is not root's"},
		{"import __editable___ansible_core_finder\n", "--editable"},
		{"import sys; sys.meta_path.append(type('F', (), {'__module__': 'mine', 'find_spec': lambda *a: None})())\n", "finds modules"},
		{"import sys; sys.path_hooks.append(type('F', (), {'__module__': 'mine'}))\n", "finds modules"},
	} {
		os.WriteFile(pth, []byte(c.text), 0o644)
		err := CheckAnsible(filepath.Join(env, "bin", "ansible-playbook"), check)
		if (c.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v", c.text, err)
		}
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("an import line ran before the folders were checked")
	}
}

func TestSSHSetting(t *testing.T) {
	for _, n := range []string{"ansible_ssh_args", "ansible_ssh_common_args", "ansible_ssh_extra_args", "ansible_ssh_executable", "ansible_sftp_extra_args",
		"ansible_scp_extra_args", "ansible_sftp_executable", "ansible_scp_executable", "ansible_ssh_pkcs11_provider", "ansible_control_path",
		"ansible_host_key_checking", "ansible_ssh_host_key_checking", "ansible_ssh_something_new"} {
		if !sshSetting(n) || !reElsewhere.MatchString(n+": x") {
			t.Error("no warning for", n)
		}
	}
	for _, n := range []string{"ansible_host", "ansible_ssh_private_key_file", "ansible_python_interpreter", "ansible_become_user", "motd"} {
		if sshSetting(n) {
			t.Error("a warning for", n)
		}
	}
}

func TestReadPlaybooks(t *testing.T) {
	root := t.TempDir()
	for p, text := range map[string]string{
		"hosts.ini":              "a ansible_host=10.0.0.1 ansible_connection=ssh note=\"{{ lookup('pipe', 'id') }}\"\n",
		"json.yml":               "{\"a\": \"{{ lookup(\\\"ansible.builtin.lines\\\", 'id') }}\"}\n",
		"plain.yml":              "- hosts: web\n  tasks:\n  - copy: {src: a, dest: /b}\n    check_mode: true\n  # the connection is fine\n",
		"a.yml":                  "- hosts: localhost\n",
		"b.yml":                  "  - ansible.builtin.add_host: {name: x}\n  - {shell: id, delegate_to: 10.0.0.9}\n",
		"c.yml":                  "- hosts: web\n  connection: local\n  vars: {\"ansible_host\": x}\n",
		"roles/r/tasks/main.yml": "- command: id\n  check_mode: false\n- debug: {msg: \"{{ lookup('pipe', 'id') }}\"}\n",
		"roles/r/vars/main":      "ansible_ssh_common_args: -o ProxyCommand=x\n",
		"library/m.py":           "x = 1\n",
		"legacy.yml":             "- ansible.legacy.add_host: {name: x}\n- debug: {msg: \"{{ q('ansible.legacy.pipe', 'id') }}\"}\n- debug:\n  with_ansible.legacy.lines: id\n",
		"quoted.yml":             "- debug: {msg: '{{ lookup(''pipe'', ''id'') }}'}\n- debug: {msg: '{{ q( ''ansible.builtin.lines'', ''id'') }}'}\n- debug: {msg: \"{{ lookup('pipeline', 'x') }}\"}\n",
		"git.yml":                "- include_tasks: .git/x.yml\n",
		"roles/r/tasks/git.yml":  "- copy: {src: \"{{ playbook_dir }}/.GIT/x\", dest: /x}\n",
		"gitdir.yml":             "- include_vars:\n    dir: '.git'\n",
		"nogit.yml":              "- git: {repo: https://example.com/a.git, dest: /a}\n- copy: {src: .gitignore, dest: /a}\n",
		"ansible.cfg":            "[defaults]\n",
		".git/x.yml":             "- hosts: localhost\n",
	} {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		if err := os.WriteFile(filepath.Join(root, p), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	n, err := ReadPlaybooks(root, "hosts.ini")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ansible.builtin.add_host in b.yml", "ansible.legacy.add_host in legacy.yml", "ansible_host in c.yml", "ansible_ssh_common_args in roles/r/vars/main", "connection in c.yml", "delegate_to in b.yml", "localhost in a.yml"}; !slices.Equal(n.Elsewhere, want) {
		t.Error(n.Elsewhere)
	}
	if want := []string{"a lines lookup in json.yml", "a lines lookup in legacy.yml", "a lines lookup in quoted.yml", "a pipe lookup in hosts.ini", "a pipe lookup in legacy.yml", "a pipe lookup in quoted.yml", "a pipe lookup in roles/r/tasks/main.yml", "check_mode in roles/r/tasks/main.yml"}; !slices.Equal(n.InCheck, want) {
		t.Error(n.InCheck)
	}
	if want := []string{"git.yml", "gitdir.yml", "roles/r/tasks/git.yml"}; !slices.Equal(n.Git, want) {
		t.Error(n.Git)
	}
	if !slices.Equal(n.Code, []string{"library/m.py"}) || !n.Config {
		t.Error(n.Code, n.Config)
	}
}

func TestReadRecap(t *testing.T) {
	line := "w1                         : ok=2    changed=1    unreachable=0    failed=0    skipped=3    rescued=0    ignored=0\n"
	// The text of a task that looks like the end is not taken for it.
	got := ReadRecap("TASK\n+PLAY RECAP ***\n\nPLAY RECAP ***\nfake : ok=9 changed=9 unreachable=0 failed=0 skipped=9\n\nPLAY RECAP *****\n" + line)
	if len(got) != 1 || got[0] != (Recap{"w1", 1, 0, 0, 3}) {
		t.Fatal(got)
	}
	for _, text := range []string{"", "\nPLAY RECAP ***\n\n", line} {
		if got := ReadRecap(text); len(got) != 0 {
			t.Error(text, got)
		}
	}
}

// Only a script that names its Python in full can be checked, and everything that
// this Python loads is.
func TestCheckAnsible(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "ansible-playbook")
	all := func(string) error { return nil }
	for _, first := range []string{"#!/usr/bin/env python3\n", "#!/bin/sh\n", "#!python3\n", "#!/usr/bin/python3 -E\n", "import sys\n", ""} {
		os.WriteFile(script, []byte(first+"x\n"), 0o755)
		if err := CheckAnsible(script, all); err == nil || !strings.Contains(err.Error(), "cannot be checked") {
			t.Errorf("%q: %v", first, err)
		}
	}
	// A stand-in for Python that prints its folders.
	modules := filepath.Join(dir, "lib", "site-packages")
	os.MkdirAll(filepath.Join(modules, "ansible"), 0o755)
	deep := filepath.Join(modules, "ansible", "x.py")
	os.WriteFile(deep, nil, 0o644)
	elsewhere := filepath.Join(dir, "elsewhere")
	os.MkdirAll(elsewhere, 0o755)
	os.WriteFile(filepath.Join(elsewhere, "y.py"), nil, 0o644)
	os.Symlink(elsewhere, filepath.Join(modules, "linked"))
	python := filepath.Join(dir, "python3")
	started := filepath.Join(dir, "started")
	os.WriteFile(python, []byte("#!/bin/sh\necho >'"+started+"'\necho '[\""+modules+"\",\""+dir+"/lib/none/deeper\"]'\n"), 0o755)
	os.WriteFile(script, []byte("#!"+python+"\n"), 0o755)
	reader := filepath.Join(dir, "ansible-inventory")
	if err := CheckAnsible(script, all); err == nil {
		t.Error("accepted without ansible-inventory")
	}
	os.WriteFile(reader, []byte("#!/usr/bin/python3\n"), 0o755)
	if err := CheckAnsible(script, all); err == nil || !strings.Contains(err.Error(), "only one Python") {
		t.Errorf("ansible-inventory with another Python: %v", err)
	}
	if _, err := os.Stat(started); err == nil {
		t.Error("Python was started before ansible-inventory was checked")
	}
	os.WriteFile(reader, []byte("#!"+python+"\n"), 0o755)
	if err := CheckAnsible(script, all); err != nil {
		t.Fatal(err)
	}
	real, _ := filepath.EvalSymlinks(elsewhere)
	for _, bad := range []string{reader, deep, modules, filepath.Join(real, "y.py"), filepath.Join(dir, "lib")} {
		err := CheckAnsible(script, func(p string) error {
			if p == bad {
				return errors.New("is not root's")
			}
			return nil
		})
		if err == nil {
			t.Error("not checked:", bad)
		}
	}
	os.Remove(started)
	if CheckAnsible(script, func(p string) error { return errors.New("no") }) == nil {
		t.Error("accepted")
	}
	if _, err := os.Stat(started); err == nil {
		t.Error("Python was started before it was checked")
	}
}
