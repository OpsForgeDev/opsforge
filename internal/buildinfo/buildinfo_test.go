package buildinfo

import (
	"os"
	"regexp"
	"testing"
)

// The installer looks for the archive of its own version.
func TestInstallerHasThisVersion(t *testing.T) {
	b, err := os.ReadFile("../../scripts/install.sh")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^version=(.*)$`).FindSubmatch(b)
	if m == nil || string(m[1]) != Version {
		t.Fatalf("scripts/install.sh has version %q, the binary %q", m, Version)
	}
}
