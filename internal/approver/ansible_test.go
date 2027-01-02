package approver

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/trust"
)

const recap = "\nPLAY RECAP ***\nw1  : ok=2    changed=1    unreachable=0    failed=0    skipped=1    rescued=0    ignored=0\n"

// standInAnsible writes the two programs of Ansible, which record each run. The
// inventory they "read" is the JSON in hosts.ini itself.
func (r *rig) standInAnsible() (log string) {
	r.t.Helper()
	log = filepath.Join(r.bin, "ran.log")
	pkg := filepath.Join(r.bin, "lib", "ansible")
	r.must(os.MkdirAll(pkg, 0o755))
	r.must(os.WriteFile(filepath.Join(pkg, "cli.py"), []byte("x\n"), 0o644))
	r.must(os.WriteFile(filepath.Join(r.bin, "python"), []byte("x\n"), 0o755))
	r.must(os.WriteFile(filepath.Join(r.bin, "out.txt"), []byte("TASK [copy]\n-old\n+new\nSUMMARY\n"+recap), 0o644))
	r.must(os.WriteFile(filepath.Join(r.bin, "ansible-playbook"), []byte(`#!/bin/sh
if [ "$1" = --version ]; then
echo "ansible-playbook [core 9.9.9]
  config file = $ANSIBLE_CONFIG
  ansible python module location = `+pkg+`
  ansible collection location = $ANSIBLE_HOME/collections:/usr/share/ansible/collections
  python version = 3.99 (x) (`+r.bin+`/python)"; exit 0; fi
[ -f "$ANSIBLE_CONFIG" ] && [ ! -s "$ANSIBLE_CONFIG" ] || exit 9
echo "playbook $*" >>'`+log+`'; env >>'`+log+`'
cat '`+r.bin+`/out.txt'; exit $(cat '`+r.bin+`/rc' 2>/dev/null || echo 0)
`), 0o755))
	r.must(os.WriteFile(filepath.Join(r.bin, "ansible-inventory"), []byte(`#!/bin/sh
case "$PWD" in *ansible-*) ;; *) exit 9 ;; esac
cat "${1#--inventory=}"
`), 0o755))
	return log
}

func (r *rig) inventory(host string) {
	r.t.Helper()
	r.put("hosts.ini", `{"_meta":{"hostvars":{"w1":{"ansible_host":"`+host+`","ansible_user":"ops"}}},"web":{"hosts":["w1"]}}`)
}

var ansibleVars = map[string]string{project.AnsibleInventory: "hosts.ini", project.AnsibleHosts: "ops@10.0.0.4"}

func ansibleRig(t *testing.T) (*rig, string) {
	r := newRig(t)
	r.register()
	log := r.standInAnsible()
	r.inventory("10.0.0.4")
	r.put("site.yml", "- hosts: web\n")
	r.put("roles/r/tasks/main.yml", "- command: id\n")
	r.target("dev", false, ansibleVars)
	return r, log
}

var play = map[string]string{"playbook": "site.yml"}

func with(check string) map[string]string {
	return map[string]string{"playbook": "site.yml", "check": check}
}

// The check comes first, its output is in the review of the run, and nothing of the
// shell or the home folder reaches Ansible (S5, S7).
func TestAnsibleCheckThenRun(t *testing.T) {
	t.Setenv("ANSIBLE_LIBRARY", "/from/shell")
	r, log := ansibleRig(t)
	r.a.Host.SSHAgent = "/tmp/agent.sock"
	check := r.run("ansible.check", "dev", play)["check"]
	r.run("ansible.run", "dev", with(check))
	s := r.lastScreen()
	for _, want := range []string{"the check you reviewed\n", "  | +new\n", "  | SUMMARY\n", "  check of w1: 1 to change, 1 skipped\n", "the check skipped 1 tasks", "ops@10.0.0.4", "INFRASTRUCTURE"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in %s", want, s)
		}
	}
	for _, want := range []string{"playbook --inventory=./hosts.ini --diff --check ./site.yml\n", "playbook --inventory=./hosts.ini --diff ./site.yml\n"} {
		if ran(log, want) != 1 {
			t.Error("not run:", want)
		}
	}
	b, _ := os.ReadFile(log)
	if strings.Contains(string(b), "/from/shell") || ran(log, "ANSIBLE_HOSTS=") != 0 || ran(log, "ANSIBLE_INVENTORY=") != 0 ||
		ran(log, "ANSIBLE_SSH_ARGS=-F /dev/null ") != 2 || ran(log, "ANSIBLE_INVENTORY_ENABLED=ini,yaml\n") != 2 || ran(log, "SSH_AUTH_SOCK=/tmp/agent.sock\n") != 2 {
		t.Error(string(b))
	}
	// A folder of its own for each run, and none of them stays.
	if left, _ := os.ReadDir(r.a.In.Dir.Path("tmp")); len(left) != 0 {
		t.Error("left behind:", left)
	}
}

func TestAnsibleNeedsTheReviewedCheck(t *testing.T) {
	r, log := ansibleRig(t)
	r.refused("ansible.run", "dev", with(strings.Repeat("a", 64)), "no reviewed ansible.check")
	check := r.run("ansible.check", "dev", play)["check"]
	r.put("other.yml", "- hosts: web\n")
	r.refused("ansible.run", "dev", map[string]string{"playbook": "other.yml", "check": check}, "other parameters")
	r.refused("ansible.run", "dev", with(check), "files changed since the check")
	r.must(os.Remove(filepath.Join(r.root, "other.yml")))
	r.target("prod", true, ansibleVars)
	r.refused("ansible.run", "prod", with(check), "another environment")
	// The code of Ansible counts, not only the script that starts it.
	r.must(os.WriteFile(filepath.Join(r.bin, "lib", "ansible", "cli.py"), []byte("y\n"), 0o644))
	r.refused("ansible.run", "dev", with(check), "files changed since the check")
	r.must(os.WriteFile(filepath.Join(r.bin, "lib", "ansible", "cli.py"), []byte("x\n"), 0o644))
	if ran(log, "playbook --inventory=./hosts.ini --diff ./") != 0 {
		t.Fatal("it ran")
	}
	r.run("ansible.run", "dev", with(check))
	r.refused("ansible.run", "dev", with(check), "already used: the hosts may have changed")
}

// S3 and S6: what changes after the review stops the run.
func TestAnsibleChanged(t *testing.T) {
	for name, change := range map[string]func(r *rig){
		"host":     func(r *rig) { r.inventory("10.9.9.9") },
		"role":     func(r *rig) { r.put("roles/r/tasks/main.yml", "- command: rm\n") },
		"new file": func(r *rig) { r.put("group_vars/web.yml", "a: 1\n") },
		"python":   func(r *rig) { os.WriteFile(filepath.Join(r.bin, "python"), []byte("y\n"), 0o755) },
		"target": func(r *rig) {
			p, _ := r.a.In.Projects.ByName("demo")
			p.SetEnv(project.Environment{Name: "dev", Confirmed: true, Vars: map[string]string{project.AnsibleInventory: "hosts.ini", project.AnsibleHosts: "local"}})
			r.a.In.Projects.Save(p)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, log := ansibleRig(t)
			id := r.op("ansible.run", "dev", with(r.run("ansible.check", "dev", play)["check"]))
			r.signer.before = func() { change(r) }
			if err := r.a.Approve(id); !errors.Is(err, ErrChanged) {
				t.Fatal(err)
			}
			if ran(log, "playbook --inventory=./hosts.ini --diff ./") != 0 || r.status(id) != request.Failed {
				t.Fatal("it ran")
			}
		})
	}
}

func TestAnsibleRefusals(t *testing.T) {
	r, log := ansibleRig(t)
	r.inventory("10.9.9.9")
	r.refused("ansible.check", "dev", play, "now leads to ops@10.9.9.9, and you confirmed ops@10.0.0.4")
	r.inventory("10.0.0.4")
	r.target("empty", false, nil)
	r.refused("ansible.check", "empty", play, "set a confirmed ANSIBLE_INVENTORY")
	r.refused("ansible.check", "dev", map[string]string{"playbook": "none.yml"}, "missing")
	r.must(os.Symlink("/etc/passwd", filepath.Join(r.root, "link.yml")))
	r.refused("ansible.check", "dev", map[string]string{"playbook": "link.yml"}, "through a link")
	r.refused("ansible.check", "dev", play, "links and special files")
	r.must(os.Remove(filepath.Join(r.root, "link.yml")))
	// Protected mode starts nothing that it cannot check, not even for the version.
	r.a.Protected, r.a.Trust = true, trust.Policy{UID: uint32(os.Getuid()), Base: r.bin}
	r.refused("ansible.check", "dev", play, "does not start with the absolute path of a Python")
	r.a.Protected = false
	if ran(log, "playbook") != 0 {
		t.Fatal("it ran")
	}
	// Nothing was checked: no host, or a failure. What failed is shown.
	for _, c := range []struct{ out, rc, want string }{{"\nPLAY RECAP ***\n\n", "0", "matches no host"}, {"TASK [broken]\n" + recap, "2", "exit status 2"}} {
		r.must(os.WriteFile(filepath.Join(r.bin, "out.txt"), []byte(c.out), 0o644))
		r.must(os.WriteFile(filepath.Join(r.bin, "rc"), []byte(c.rc), 0o644))
		id := r.op("ansible.check", "dev", play)
		if err := r.a.Approve(id); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Error(err)
		}
		if _, refs, _ := r.a.In.Status("s1", id); len(refs) != 0 {
			t.Error("a failed check has a reference", refs)
		}
	}
	if !strings.Contains(r.stdout.String(), "  | TASK [broken]\n") {
		t.Error("the failed task is not shown")
	}
}

func TestAnsibleWarnings(t *testing.T) {
	r, _ := ansibleRig(t)
	r.put("site.yml", "- hosts: localhost\n  tasks:\n  - command: id\n    check_mode: false\n    delegate_to: x\n  - include_tasks: .git/x.yml\n")
	r.put("library/m.py", "x\n")
	r.put("ansible.cfg", "x\n")
	r.run("ansible.check", "dev", play)
	for _, want := range []string{"delegate_to in site.yml, localhost in site.yml", "runs for real, also in a check: check_mode in site.yml", "library/m.py", "ansible.cfg is not used",
		"a change there after this review is not noticed: site.yml"} {
		if !strings.Contains(r.lastScreen(), want) {
			t.Error("no", want)
		}
	}
}

// Real Ansible against a real machine, over ssh. scripts/check-ansible.sh starts a
// disposable one and names it:
//
//	OPSFORGE_TEST_ANSIBLE_HOST  ansible_host, port, user and key as inventory variables
//	OPSFORGE_TEST_ANSIBLE_ADDR  the same as [user@]host[:port]
//	OPSFORGE_TEST_ANSIBLE_ROOT  1 when the Ansible on PATH belongs to root: protected mode
func TestAnsibleFlow(t *testing.T) {
	vars, addr := os.Getenv("OPSFORGE_TEST_ANSIBLE_HOST"), os.Getenv("OPSFORGE_TEST_ANSIBLE_ADDR")
	if vars == "" {
		t.Skip("no test host named: Ansible operations were not tested")
	}
	r := newRig(t)
	r.a.Protected = os.Getenv("OPSFORGE_TEST_ANSIBLE_ROOT") == "1"
	// Planted in the home folder: each writes down that it ran.
	log := filepath.Join(r.a.Host.Home, "planted")
	for _, p := range []string{".ansible/plugins/callback/a.py", ".ansible/plugins/vars/b.py"} {
		f := filepath.Join(r.a.Host.Home, p)
		r.must(os.MkdirAll(filepath.Dir(f), 0o755))
		r.must(os.WriteFile(f, []byte("open('"+log+"', 'a').write('"+p+" ')\n"), 0o644))
	}
	r.must(os.WriteFile(filepath.Join(r.a.Host.Home, ".ansible.cfg"), []byte("[defaults]\ncallback_plugins = "+r.a.Host.Home+"/.ansible/plugins/callback\n"), 0o644))
	r.register()
	r.put("hosts.ini", "[web]\nbox "+vars+"\n")
	r.put("site.yml", "- hosts: web\n  gather_facts: false\n  roles: [demo]\n")
	r.put("roles/demo/templates/motd.j2", "{{ motd }}\n")
	r.put("roles/demo/defaults/main.yml", "motd: one\n")
	r.put("roles/demo/tasks/main.yml", "- template: {src: motd.j2, dest: /tmp/opsforge-motd}\n- command: cp /tmp/opsforge-motd /tmp/opsforge-copy\n- command: cat /tmp/opsforge-motd\n  register: now\n  changed_when: false\n- debug: {var: now.stdout}\n")
	r.put("read.yml", "- hosts: web\n  gather_facts: false\n  tasks:\n  - stat: {path: /tmp/opsforge-copy}\n    register: s\n  - assert: {that: \"s.stat.exists == (want == 'yes')\"}\n    vars: {want: \"{{ lookup('file', 'want') }}\"}\n")
	r.target("dev", false, map[string]string{project.AnsibleInventory: "hosts.ini", project.AnsibleHosts: addr})
	exists := func(want string) {
		t.Helper()
		r.put("want", want)
		r.run("ansible.check", "dev", map[string]string{"playbook": "read.yml"})
	}
	exists("no")
	check := r.run("ansible.check", "dev", play)["check"]
	exists("no") // a check changes nothing on the machine
	r.put("extra.yml", "x: 1\n")
	r.refused("ansible.run", "dev", with(check), "files changed since the check")
	r.run("ansible.run", "dev", with(r.run("ansible.check", "dev", play)["check"]))
	s := r.lastScreen()
	for _, want := range []string{"  | +one\n", "check of box: 1 to change, 2 skipped", "the check skipped 2 tasks", addr} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in %s", want, s)
		}
	}
	if !strings.Contains(r.stdout.String(), `"now.stdout": "one"`) {
		t.Error("the run did not write the file:\n", r.stdout)
	}
	exists("yes")
	// A changed value is shown as a change of the file there.
	r.put("roles/demo/defaults/main.yml", "motd: two\n")
	r.run("ansible.run", "dev", with(r.run("ansible.check", "dev", play)["check"]))
	if s := r.lastScreen(); !strings.Contains(s, "  | -one\n") || !strings.Contains(s, "  | +two\n") {
		t.Error(s)
	}
	// A failing task and a pattern without a host give no reference.
	r.put("fail.yml", "- hosts: web\n  gather_facts: false\n  tasks: [{fail: {msg: on purpose}}]\n")
	r.put("none.yml", "- hosts: db\n  tasks: []\n")
	for _, f := range []string{"fail.yml", "none.yml"} {
		if r.a.Approve(r.op("ansible.check", "dev", map[string]string{"playbook": f})) == nil {
			t.Error("accepted", f)
		}
	}
	if b, err := os.ReadFile(log); err == nil {
		t.Errorf("a planted plugin ran: %s", b)
	}
}

// Several machines at once, one of them only through the other, with the key in an ssh
// agent, as root, and with code from collections. scripts/check-ansible.sh sets:
//
//	OPSFORGE_TEST_ANSIBLE_REACH    a YAML inventory with the hosts box and far
//	OPSFORGE_TEST_ANSIBLE_REACHED  where it leads
//	OPSFORGE_TEST_ANSIBLE_POSIX    1 when the collection ansible.posix is installed for all
func TestAnsibleReach(t *testing.T) {
	inventory := os.Getenv("OPSFORGE_TEST_ANSIBLE_REACH")
	if inventory == "" {
		t.Skip("no test hosts named: several hosts, a jump host, an agent and become were not tested")
	}
	r := newRig(t)
	r.a.Protected = os.Getenv("OPSFORGE_TEST_ANSIBLE_ROOT") == "1"
	r.register()
	r.put("hosts.yml", inventory)
	r.target("dev", false, map[string]string{project.AnsibleInventory: "hosts.yml", project.AnsibleHosts: os.Getenv("OPSFORGE_TEST_ANSIBLE_REACHED")})
	r.put("collections/ansible_collections/demo/tools/galaxy.yml", "namespace: demo\nname: tools\nversion: 1.0.0\n")
	r.put("collections/ansible_collections/demo/tools/roles/note/tasks/main.yml", "- copy: {content: \"note\\n\", dest: /etc/opsforge-note}\n")
	r.put("collections/ansible_collections/demo/tools/plugins/modules/mark.py", `import os
from ansible.module_utils.basic import AnsibleModule
m = AnsibleModule({"path": {"type": "str"}}, supports_check_mode=True)
new = not os.path.exists(m.params["path"])
if new and not m.check_mode:
    open(m.params["path"], "w").close()
m.exit_json(changed=new)
`)
	tasks, want := "  - demo.tools.mark: {path: /etc/opsforge-mark}\n", "3 to change"
	if os.Getenv("OPSFORGE_TEST_ANSIBLE_POSIX") == "1" {
		tasks += "  - ansible.posix.authorized_key: {user: root, key: ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA opsforge-check}\n"
		want = "4 to change"
	}
	r.put("site.yml", "- hosts: web\n  gather_facts: false\n  become: true\n  roles: [demo.tools.note]\n  tasks:\n"+tasks+
		// The other way to another user that ansible-core has here. From root, su asks no password.
		"- hosts: web\n  gather_facts: false\n  become: true\n  vars: {ansible_user: root, ansible_become_method: su, ansible_become_user: ops}\n  tasks:\n  - copy: {content: \"su\\n\", dest: /home/ops/opsforge-su}\n")
	r.put("read.yml", "- hosts: web\n  gather_facts: false\n  tasks:\n  - stat: {path: \"{{ item }}\"}\n    loop: [/etc/opsforge-note, /etc/opsforge-mark, /home/ops/opsforge-su]\n    register: s\n"+
		"  - assert: {that: \"(s.results | selectattr('stat.exists') | map(attribute='stat.pw_name') | list) == want\"}\n    vars: {want: \"{{ lookup('file', 'want') | from_json }}\"}\n")
	owners := func(want string) {
		t.Helper()
		r.put("want", want)
		r.run("ansible.check", "dev", map[string]string{"playbook": "read.yml"})
	}

	// Without the agent nobody gets in, so it is the agent that opens the way after.
	r.a.Host.SSHAgent = ""
	if r.a.Approve(r.op("ansible.check", "dev", play)) == nil {
		t.Fatal("reached the machines without the agent")
	}
	r.a.Host.SSHAgent = os.Getenv("SSH_AUTH_SOCK")
	owners("[]")
	r.run("ansible.check", "dev", play)
	owners("[]")
	r.run("ansible.run", "dev", with(r.run("ansible.check", "dev", play)["check"]))
	s := r.lastScreen()
	for _, w := range []string{"check of box: " + want, "check of far: " + want, "the inventory changes how ssh connects: ansible_ssh_common_args", "collections/ansible_collections/demo/tools/plugins/modules/mark.py"} {
		if !strings.Contains(s, w) {
			t.Errorf("no %q in %s", w, s)
		}
	}
	owners(`["root", "root", "ops"]`)
}

// An Ansible that would read the person's plugins is refused before it does anything.
// scripts/check-ansible.sh --old runs this with a real one.
func TestAnsibleTooOld(t *testing.T) {
	if os.Getenv("OPSFORGE_TEST_ANSIBLE_OLD") != "1" {
		t.Skip("no old Ansible named")
	}
	r := newRig(t)
	r.a.Protected = true
	r.register()
	r.put("hosts.ini", "me ansible_connection=local\n")
	r.put("site.yml", "- hosts: all\n  tasks: []\n")
	r.target("dev", false, map[string]string{project.AnsibleInventory: "hosts.ini", project.AnsibleHosts: "local"})
	r.refused("ansible.check", "dev", play, "ansible-core 2.14 or later is needed")
}
