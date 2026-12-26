package mcp

import (
	"os/exec"
	"strings"
	"testing"
)

// S1: only the approver links the execution packages.
func TestS1ImportBoundary(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("needs the Go toolchain; runs on the host")
	}
	const m = "github.com/OpsForgeDev/opsforge/"
	for _, pkg := range []string{"internal/mcp", "internal/intake", "internal/console", "sdk"} {
		out, err := exec.Command("go", "list", "-deps", m+pkg).Output()
		if err != nil {
			t.Fatalf("%s: %v", pkg, err)
		}
		for _, dep := range strings.Fields(string(out)) {
			for _, banned := range []string{"internal/approver", "internal/execution", "internal/signing", "internal/signer", "internal/approval"} {
				if dep == m+banned {
					t.Errorf("%s imports %s", pkg, banned)
				}
			}
			if dep == "os/exec" && pkg != "internal/console" {
				t.Errorf("%s can start processes", pkg)
			}
		}
	}
}
