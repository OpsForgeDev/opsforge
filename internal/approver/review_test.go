package approver

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/execution"
	"github.com/OpsForgeDev/opsforge/internal/operation"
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
	if s := r.ui.screens[len(r.ui.screens)-1]; !strings.Contains(s, `profile = "prod" at main.tf:1`) {
		t.Fatal(s)
	}
}

// N3: the resources that a plan deletes or replaces are named next to the
// question, whatever comes before them in the plan.
func TestReviewNamesDeletionsAtTheEnd(t *testing.T) {
	s := &execution.Summary{Counts: execution.Counts{Create: 300, Delete: 1, Replace: 25}}
	add := func(action, address string) {
		s.Changes = append(s.Changes, execution.Change{Action: action, Address: address})
	}
	for i := range 300 {
		add("create", fmt.Sprintf("null_resource.n[%d]", i))
	}
	for i := range 25 {
		add("replace", fmt.Sprintf("aws_instance.i[%d]", i))
	}
	add("delete", "aws_db_instance.main\x1b[2J")
	r := newRig(t)
	screen := r.a.screen(&prepared{op: &operation.Operation{Name: "terraform.apply"}, summary: s})
	end := screen[strings.LastIndex(screen, "\nSUMMARY\n"):]
	for _, want := range []string{"DELETES  aws_db_instance.main\\x1b[2J\n", "REPLACES aws_instance.i[0]\n", "and 6 more to delete or replace, listed in the plan above"} {
		if !strings.Contains(end, want) {
			t.Errorf("the end lacks %q:\n%s", want, end)
		}
	}
	if strings.Contains(end, "null_resource") || strings.Index(end, "DELETES") > strings.Index(end, "REPLACES") {
		t.Error(end)
	}
}

// N1: blank lines that push a change apart are counted next to the question.
func TestReviewFlagsPadding(t *testing.T) {
	r := newRig(t)
	r.register()
	r.ui.decision = Quit
	for content, want := range map[string]bool{
		strings.Repeat("\n", 100_000) + "evil\n" + strings.Repeat(" \t\n", 60): true,
		strings.Repeat("a\n\n", 500): false,
	} {
		id := r.change("a.txt", content)
		r.must(r.a.Approve(id))
		s := r.ui.screens[len(r.ui.screens)-1]
		if got := strings.Contains(s[strings.LastIndex(s, "\nSUMMARY\n"):], "<- 100000 blank lines in a row"); got != want {
			t.Errorf("flagged %v, want %v", got, want)
		}
		r.a.In.Cancel("s1", id)
	}
}
