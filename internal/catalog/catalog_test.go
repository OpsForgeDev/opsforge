package catalog

import (
	"strings"
	"testing"
)

// S4: unknown operations, parameters and flags are refused.
func TestS4Refusals(t *testing.T) {
	for _, n := range []string{"terraform.destroy", "kubernetes.delete", "helm.uninstall", "helm.rollback", "shell.exec", "terraform.apply ", FileChange, ProjectTarget, ""} {
		if _, ok := Lookup(n); ok {
			t.Errorf("%q is proposable", n)
		}
	}
	d := strings.Repeat("a", 64)
	bad := []struct {
		op     string
		params map[string]string
		flags  []string
	}{
		{"terraform.plan", nil, []string{"-destroy"}},
		{"terraform.plan", map[string]string{"var": "a=b"}, nil},
		{"terraform.plan", map[string]string{"directory": "../x"}, nil},
		{"terraform.plan", map[string]string{"directory": "/etc"}, nil},
		{"terraform.plan", map[string]string{"directory": "-chdir=x"}, nil},
		{"terraform.apply", map[string]string{"plan": d}, nil},
		{"terraform.apply", map[string]string{"plan": "-auto-approve", "summary": d}, nil},
		{"docker.build", map[string]string{"file": "Dockerfile", "tag": "--privileged", "context": "."}, nil},
		{"docker.run", map[string]string{"image": "alpine:latest"}, nil},
		{"docker.build", map[string]string{"file": "Dockerfile", "tag": "a:1", "context": "git@github.com:o/r"}, nil},
		{"docker.build", map[string]string{"file": "https://x/Dockerfile", "tag": "a:1", "context": "."}, nil},
		{"kubernetes.apply", map[string]string{"path": "k8s"}, nil},
		{"kubernetes.diff", map[string]string{"path": "https://x/a.yaml"}, nil},
		{"kubernetes.diff", map[string]string{"path": "a.yaml"}, []string{"--force"}},
		{"helm.template", map[string]string{"release": "a", "chart": "oci://x/y", "action": "install"}, nil},
		{"helm.template", map[string]string{"release": "--post-renderer=x", "chart": "c", "action": "install"}, nil},
		{"helm.template", map[string]string{"release": "a", "chart": "c", "action": "uninstall"}, nil},
		{"helm.install", map[string]string{"release": "a", "chart": "c", "manifest": d, "values": "https://x/v.yaml"}, nil},
		{"helm.install", map[string]string{"release": strings.Repeat("a", 54), "chart": "c", "manifest": d}, nil},
		{"docker.run", map[string]string{"image": "-v/:/h@sha256:" + d}, nil},
	}
	for _, c := range bad {
		s, _ := Lookup(c.op)
		if _, err := s.Check(c.params, c.flags); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}

// S4: the argument list is exactly the template; values stay one argument.
func TestS4Argv(t *testing.T) {
	s, _ := Lookup("docker.build")
	p, err := s.Check(map[string]string{"file": "a b;rm -rf x", "tag": "app:1", "context": "."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	argv, _ := Argv(s.Name, p, "", nil)
	if len(argv) != 6 || argv[2] != "./a b;rm -rf x" {
		t.Fatalf("%q", argv)
	}
}

// A local image runs by ID, and is never pulled.
func TestRunNeverPulls(t *testing.T) {
	id := "sha256:" + strings.Repeat("a", 64)
	s, _ := Lookup("docker.run")
	p, err := s.Check(map[string]string{"image": "localhost:5000/a/b@" + id}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if argv, _ := Argv(s.Name, p, "", nil); strings.Join(argv, " ") != "run --rm --pull=never "+id {
		t.Fatalf("%q", argv)
	}
}

// A relative path that looks like a repository stays a local path.
func TestS4LocalContext(t *testing.T) {
	s, _ := Lookup("docker.build")
	p, err := s.Check(map[string]string{"file": "Dockerfile", "tag": "a:1", "context": "github.com/org/repo"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if argv, _ := Argv(s.Name, p, "", nil); argv[5] != "./github.com/org/repo" || argv[2] != "./Dockerfile" {
		t.Fatalf("%q", argv)
	}
}
