package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// doctor in protected mode does not start docker, and says why it is unused.
func TestDoctorProtectedLeavesDockerAlone(t *testing.T) {
	c := newCLI(t)
	bin := t.TempDir()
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
		said := strings.Contains(c.out.String(), "only in unprotected mode")
		if protected && (err == nil || !said || strings.Contains(c.out.String(), "docker /usr/local")) {
			t.Fatalf("protected: docker started %v\n%s", err == nil, c.out.String())
		}
		if !protected && (err != nil || said) {
			t.Fatalf("unprotected: %v\n%s", err, c.out.String())
		}
	}
}
