package main

import (
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/project"
)

// A protected install does not run Docker, so it does not ask for what only
// Docker uses. Values already there are kept.
func TestTargetAsksNoDockerVariablesWhenProtected(t *testing.T) {
	c := newCLI(t)
	old := map[string]string{"DOCKER_HOST": "unix:///tmp/d.sock", "REGISTRY": "localhost:5000"}
	c.register(project.Environment{Name: "dev", Confirmed: true, Vars: old})
	c.a.protected = true
	c.answers = append([]string{"yes"}, enters(4)...)
	if err := c.a.target("demo", "dev"); err != nil || len(c.answers) != 0 {
		t.Fatal(err, c.answers, c.out.String())
	}
	if out := c.out.String(); strings.Contains(out, "DOCKER_HOST") || strings.Contains(out, "REGISTRY") {
		t.Fatal(out)
	}
	if e := c.env("dev"); e.Vars["DOCKER_HOST"] != old["DOCKER_HOST"] || e.Vars["REGISTRY"] != old["REGISTRY"] || !e.Production {
		t.Fatal(e.Vars, c.out.String())
	}
	c.a.protected = false
	c.out.Reset()
	c.answers = append([]string{""}, enters(6)...)
	if err := c.a.target("demo", "dev"); err != nil || !strings.Contains(c.out.String(), "DOCKER_HOST") || !strings.Contains(c.out.String(), "REGISTRY") {
		t.Fatal(err, c.out.String())
	}
}
