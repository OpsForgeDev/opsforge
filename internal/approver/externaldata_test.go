package approver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/execution"
)

// The review of a Terraform step says that it runs programs.
func TestReviewWarnsOfExternalData(t *testing.T) {
	r := newRig(t)
	r.register()
	r.must(os.WriteFile(filepath.Join(r.bin, "terraform"), []byte("#!/bin/sh\necho '{\"terraform_version\":\"1.17.3\"}'\n"), 0o755))
	r.target("dev", false, map[string]string{})
	r.must(os.WriteFile(filepath.Join(r.root, "main.tf"), []byte("data \"external\" \"a\" {\n  program = [\"x\"]\n}\n"), 0o644))
	r.ui.decision = Quit
	r.must(r.a.Approve(r.op("terraform.plan", "dev", map[string]string{})))
	if s := r.ui.screens[len(r.ui.screens)-1]; !strings.Contains(s, "external data sources in main.tf") {
		t.Fatal(s)
	}
}

// At apply the reviewed plan is counted too.
func TestSummaryWarnings(t *testing.T) {
	got := strings.Join(summaryWarnings(execution.Summary{Provisioners: []string{"a"}, Externals: []string{"b", "c"}}), "\n")
	for _, want := range []string{"1 provisioner(s)", "2 external data source(s)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}
