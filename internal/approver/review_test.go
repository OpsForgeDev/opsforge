package approver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/changeset"
)

// The end of the screen, next to the prompt, names every file with its line
// counts and repeats every warning.
func TestReviewEndsWithSummary(t *testing.T) {
	r := newRig(t)
	r.register()
	os.WriteFile(filepath.Join(r.root, "main.tf"), []byte("a\nb\n"), 0o644)
	id, err := r.a.In.ProposeChange("s1", "demo", []changeset.Input{
		{Path: ".github/x.yml", Content: "run\n"},
		{Path: "main.tf", Content: "a\nc\nd\n"},
		{Path: "notes.txt", Content: strings.Repeat("\n", 500)},
	})
	r.must(err)
	r.ui.decision = Quit
	r.must(r.a.Approve(id))
	s := r.ui.screens[len(r.ui.screens)-1]
	i := strings.LastIndex(s, "\nSUMMARY")
	if i < 0 {
		t.Fatal("no summary")
	}
	end := s[i:]
	for _, want := range []string{".github/x.yml (new file) +1 -0", "main.tf (modify) +2 -1", "notes.txt (new file) +500 -0",
		"WARNING .github/x.yml changes how assistants or CI behave", "WARNING UNPROTECTED"} {
		if !strings.Contains(end, want) {
			t.Errorf("summary lacks %q:\n%s", want, end)
		}
	}
}

// A configuration that chooses its own account or place is named, because the
// production banner comes from the confirmed target only.
func TestReviewWarnsOfOwnTarget(t *testing.T) {
	r := newRig(t)
	r.register()
	os.WriteFile(filepath.Join(r.root, "main.tf"), []byte(`provider "aws" { profile = "prod" }`+"\n"), 0o644)
	r.fakeTerraform("")
	id := r.op("terraform.validate", "", map[string]string{"directory": "."})
	r.ui.decision = Quit
	r.must(r.a.Approve(id))
	if s := r.ui.screens[len(r.ui.screens)-1]; !strings.Contains(s, "profile in main.tf") {
		t.Fatal(s)
	}
}
