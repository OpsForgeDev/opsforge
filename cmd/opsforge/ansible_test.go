package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

// init reads an inventory only with an Ansible that a step would accept. An old one
// takes plugins from the home folder whatever it is told.
func TestInventoryNeedsAnsibleThatKeepsToItsHome(t *testing.T) {
	d, err := state.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	bin, root := t.TempDir(), t.TempDir()
	ran := filepath.Join(bin, "ran")
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("ansible-inventory", "echo ran >'"+ran+"'\n"+`echo '{"_meta":{"hostvars":{"w1":{"ansible_host":"10.0.0.4"}}},"web":{"hosts":["w1"]}}'`+"\n")
	version := func(config string) {
		write("ansible-playbook", `echo "ansible-playbook [core 2.13.13]
  config file = `+config+`
  ansible python module location = /x/ansible
  ansible collection location = $ANSIBLE_HOME/collections:/usr/share/ansible/collections
  python version = 3.9 (x) (/x/python)"`+"\n")
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	a := &app{in: intake.New(d), home: t.TempDir()}

	version("None")
	if _, err := a.inventoryHosts(root, "hosts.ini"); err == nil || !strings.Contains(err.Error(), "does not keep to the home") {
		t.Error("accepted:", err)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("the inventory was read with it")
	}
	version("$ANSIBLE_CONFIG")
	hosts, err := a.inventoryHosts(root, "hosts.ini")
	if err != nil || hosts.String() != "10.0.0.4" {
		t.Error(hosts, err)
	}

	// doctor asks for the version while that home is still there.
	write("ansible-playbook", `[ -f "$ANSIBLE_CONFIG" ] && cfg=$ANSIBLE_CONFIG || { echo gone >>'`+ran+`.cfg'; cfg=None; }
echo "ansible-playbook [core 9.9.9]
  config file = $cfg
  ansible python module location = /x/ansible
  ansible collection location = $ANSIBLE_HOME/collections:/x
  python version = 3.9 (x) (/x/python)"`+"\n")
	var out strings.Builder
	a.doctor(&out)
	if !strings.Contains(out.String(), "core 9.9.9") {
		t.Error(out.String())
	}
	if _, err := os.Stat(ran + ".cfg"); err == nil {
		t.Error("Ansible was started without its configuration")
	}
}
