package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/project"
)

// standInKubectl answers the two reads of a kubeconfig.
func (c *cli) standInKubectl(server string) {
	c.t.Helper()
	bin := filepath.Join(filepath.Dir(c.root), "bin")
	os.MkdirAll(bin, 0o755)
	os.MkdirAll(filepath.Join(c.a.home, ".kube"), 0o700)
	os.WriteFile(filepath.Join(c.a.home, ".kube", "config"), []byte("x"), 0o600)
	script := `#!/bin/sh
case "$2" in
get-contexts) printf 'colima\nlive\n' ;;
view) echo '{"clusters":[{"cluster":{"server":"` + server + `"}}],"contexts":[{"context":{"user":"u","namespace":"web"}}],"users":[]}' ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755); err != nil {
		c.t.Fatal(err)
	}
	c.t.Setenv("PATH", bin+":/usr/bin:/bin")
}

// The person types the context; the server and namespace of it are then offered.
// Pressing enter throughout names no cluster.
func TestTargetAsksForTheCluster(t *testing.T) {
	c := newCLI(t)
	c.register()
	c.standInKubectl("https://127.0.0.1:6443")
	c.answers = append([]string{"no"}, enters(7)...)
	if err := c.a.target("demo", "dev"); err != nil || len(c.answers) != 0 {
		t.Fatal(err, c.answers, c.out.String())
	}
	c.has("colima, live", "KUBE_CONTEXT []")
	if e := c.env("dev"); len(e.Vars) != 0 || strings.Contains(c.out.String(), "KUBE_SERVER") {
		t.Fatal(e.Vars, c.out.String())
	}

	c.out.Reset()
	// three for Terraform, the context, enter for file, server and namespace, two for Docker, Ansible
	c.answers = []string{"no", "", "", "", "colima", "", "", "", "", "", ""}
	if err := c.a.target("demo", "dev"); err != nil || len(c.answers) != 0 {
		t.Fatal(err, c.answers, c.out.String())
	}
	e := c.env("dev")
	if e.Vars[project.KubeContext] != "colima" || e.Vars[project.KubeServer] != "https://127.0.0.1:6443" || e.Vars[project.KubeNamespace] != "web" || len(e.Vars) != 3 {
		t.Fatal(e.Vars, c.out.String())
	}

	// A moved context is pointed out, and enter keeps what was confirmed.
	c.standInKubectl("https://prod.example.com")
	c.out.Reset()
	c.answers = enters(11)
	if err := c.a.target("demo", "dev"); err != nil || len(c.answers) != 0 {
		t.Fatal(err, c.answers, c.out.String())
	}
	c.has("now leads to another server: https://prod.example.com", "no change to dev")

	// Without a context the other three go too.
	c.answers = []string{"", "", "", "", "-", "", "", ""}
	if err := c.a.target("demo", "dev"); err != nil || len(c.env("dev").Vars) != 0 {
		t.Fatal(err, c.env("dev").Vars)
	}
}
