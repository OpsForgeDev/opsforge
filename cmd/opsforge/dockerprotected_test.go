package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/project"
)

// doctor in protected mode does not start a docker that others can change, and
// says so. Unprotected, it shows the version.
func TestDoctorAndDocker(t *testing.T) {
	c := newCLI(t)
	bin := t.TempDir()
	os.Chmod(bin, 0o777) // whoever runs the tests, this is not root's alone
	ran := filepath.Join(bin, "ran")
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\necho x >>'"+ran+"'\necho Docker version 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, protected := range []bool{true, false} {
		c.a.protected = protected
		c.out.Reset()
		c.a.doctor(&c.out)
		_, err := os.Stat(ran)
		if said := strings.Contains(c.out.String(), "protected mode will not run it"); protected && (err == nil || !said) {
			t.Fatalf("protected: docker started %v\n%s", err == nil, c.out.String())
		}
		if !protected && (err != nil || !strings.Contains(c.out.String(), "docker Docker version 1")) {
			t.Fatalf("unprotected: %v\n%s", err, c.out.String())
		}
	}
}

// Both kinds of install run Docker, so both ask for what it uses.
func TestTargetAsksForDocker(t *testing.T) {
	for _, protected := range []bool{true, false} {
		c := newCLI(t)
		c.register()
		c.a.protected = protected
		c.answers = []string{"no", "", "", "", "", "unix:///tmp/d.sock", "localhost:5000", ""}
		if err := c.a.target("demo", "dev"); err != nil || len(c.answers) != 0 {
			t.Fatal(err, c.answers, c.out.String())
		}
		if e := c.env("dev"); e.Vars["DOCKER_HOST"] != "unix:///tmp/d.sock" || e.Vars[project.RegistryVar] != "localhost:5000" {
			t.Fatal(e.Vars)
		}
	}
}
