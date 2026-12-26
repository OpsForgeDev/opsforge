package execution

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

// S5: the child sees PATH, HOME and confirmed target variables, nothing else.
func TestS5Environment(t *testing.T) {
	t.Setenv("TF_CLI_ARGS", "-auto-approve")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "s")
	t.Setenv("DOCKER_HOST", "tcp://evil")
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	os.MkdirAll(filepath.Join(root, "bin"), 0o755)
	p := SafePath(strings.Join([]string{"", ".", "bin", filepath.Join(root, "bin"), "/bin"}, ":"), root)
	if p != "/bin" {
		t.Fatal(p)
	}
	env := Env(Host{Home: "/h"}, p, []operation.KV{{Name: "AWS_PROFILE", Value: "dev"}})
	if !slices.Equal(env, []string{"AWS_PROFILE=dev", "HOME=/h", "PATH=/bin"}) {
		t.Fatal(env)
	}
	out, err := Output("/usr/bin/env", nil, "/", env)
	if err != nil || strings.Contains(string(out), "TF_CLI_ARGS") || strings.Contains(string(out), "SECRET") || strings.Contains(string(out), "evil") {
		t.Fatal(string(out), err)
	}
}

func TestFindRefusesProjectBinary(t *testing.T) {
	root, bin := t.TempDir(), t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	os.WriteFile(filepath.Join(root, "tool"), []byte("#!/bin/sh\n"), 0o755)
	os.Symlink(filepath.Join(root, "tool"), filepath.Join(bin, "tool"))
	if _, err := Find("tool", bin, root); err == nil {
		t.Fatal("found a binary that lives in the project")
	}
}

func TestTree(t *testing.T) {
	root := t.TempDir()
	write := func(p, s string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), []byte(s), 0o644)
	}
	digest := func() string {
		d, _, err := Tree(root, ".", TerraformSkip("env"))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	write("env/main.tf", "a")
	base := digest()
	for _, p := range []string{"env/terraform.tfstate", "env/terraform.tfstate.backup", "env/.terraform.tfstate.lock.info",
		"env/terraform.tfstate.d/dev/terraform.tfstate", "env/.terraform/providers/x/p", ".git/index",
		"env/.terraform/modules/m/.git/index"} {
		write(p, "s")
		// Directories appear in no digest, only the files that are not skipped.
		if digest() != base {
			t.Errorf("%s changed the digest", p)
		}
	}
	for _, p := range []string{"modules/m/x.tf", "env/.terraform/modules/m/y.tf", "env/.terraform/terraform.tfstate",
		"env/a.auto.tfvars", "terraform.tfstate", "other/terraform.tfstate", "other/.terraform/providers/p",
		"env/x.terraform/providers/p.tf", "env/vendor/.git/y.tf", "env/data.tfstate", "env/.DS_Store",
		"env/sub/terraform.tfstate.d/w/terraform.tfstate", "env/terraform.tfstate.d/w/other"} {
		before := digest()
		write(p, "z")
		if digest() == before {
			t.Errorf("%s is not bound", p)
		}
	}
	os.Symlink("/etc/hosts", filepath.Join(root, "link.tf"))
	if _, _, err := Tree(root, ".", TerraformSkip("env")); err == nil {
		t.Fatal("followed a link")
	}
}

// S9: a summary keeps addresses and actions, never values.
func TestS9SummaryHasNoValues(t *testing.T) {
	const plan = `{"format_version":"1.2","resource_changes":[
	{"address":"x.a","change":{"actions":["create"],"after":{"password":"hunter2"}}},
	{"address":"x.b","change":{"actions":["delete","create"],"before":{"password":"hunter2"}}},
	{"address":"x.c","change":{"actions":["no-op"]}}],
	"output_changes":{"o":{"actions":["create"],"after":"hunter2"}}}`
	s, err := Summarize([]byte(plan))
	if err != nil || s.Counts != (Counts{Create: 1, Replace: 1}) || len(s.Changes) != 2 || strings.Contains(s.String(), "hunter2") {
		t.Fatal(s, err)
	}
	for _, bad := range []string{`{"format_version":"2.0"}`,
		`{"format_version":"1.2","action_invocations":[{"x":1}]}`,
		`{"format_version":"1.2","deferred_changes":[{}]}`,
		`{"format_version":"1.2","something_new":[1]}`, `{"format_version":"1.2","errored":true}`,
		`{"format_version":"1.2","resource_changes":[{"address":"a","change":{"actions":["zap"]}}]}`} {
		if _, err := Summarize([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

// A provisioner runs commands at apply: the reviewer must see it.
func TestSummaryShowsProvisioners(t *testing.T) {
	s, err := Summarize([]byte(`{"format_version":"1.2","configuration":{"root_module":{"resources":[
	{"address":"x.a","provisioners":[{"type":"local-exec"}]}],
	"module_calls":{"m":{"module":{"resources":[{"address":"y.b","provisioners":[{"type":"remote-exec"}]}]}}}}}}`))
	if err != nil || !slices.Equal(s.Provisioners, []string{"module.m.y.b provisioner remote-exec", "x.a provisioner local-exec"}) {
		t.Fatal(s, err)
	}
}
