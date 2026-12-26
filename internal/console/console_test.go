package console

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/sdk"
)

func setup(t *testing.T) (*intake.Intake, string) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	d, err := state.Open(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	in := intake.New(d)
	root := filepath.Join(base, "proj")
	os.Mkdir(root, 0o755)
	in.Projects.Save(&project.Project{ID: "p1", Name: "demo", Root: root,
		Environments: []project.Environment{{Name: "prod"}}})
	return in, root
}

func keys(m *Model, k ...string) (a Action) {
	for _, x := range k {
		a = m.Key(x)
	}
	return a
}

// M4: the whole flow with no ID typed.
func TestReviewApproveReject(t *testing.T) {
	in, _ := setup(t)
	id, err := in.ProposeChange("s", "demo", []changeset.Input{{Path: ".github/x", Content: "evil\x1b[2J\n"}})
	if err != nil {
		t.Fatal(err)
	}
	m := NewModel(sdk.New(in), true, "/")
	if !strings.Contains(m.View(30), "UNPROTECTED") {
		t.Fatal("no alert first")
	}
	keys(m, "x")
	if a := keys(m, "a"); a.Approve != "" {
		t.Fatal("approved from the project list")
	}
	keys(m, "enter")
	if a := keys(m, "a"); a.Approve != "" {
		t.Fatal("approved from the request list")
	}
	keys(m, "l")
	v := m.View(40)
	if !strings.Contains(v, "+ evil") || strings.Contains(v, "\x1b") || !strings.Contains(v, "behave") {
		t.Fatal(v)
	}
	// Vim movement keys never approve.
	for _, k := range []string{"h", "l", "j", "k", "enter", "down", "right", "A", "y"} {
		if a := m.Key(k); a.Approve != "" {
			t.Fatal(k, "approved")
		}
		if m.screen != review {
			keys(m, "l")
		}
	}
	if a := keys(m, "a"); a.Approve != id {
		t.Fatal(a)
	}
	keys(m, "r", "n", "o", "enter")
	r, err := in.Requests.Get(id)
	if err != nil || r.Status != request.Rejected || r.Reason != "no" {
		t.Fatal(r, err)
	}
	keys(m, "H")
	if !strings.Contains(m.View(40), "rejected") {
		t.Fatal(m.View(40))
	}
}

func TestProductionMarkAndRegister(t *testing.T) {
	in, root := setup(t)
	if _, err := in.ProposeOperation("s", "demo", "terraform.plan", nil, nil, "prod"); err != nil {
		t.Fatal(err)
	}
	m := NewModel(sdk.New(in), false, root)
	keys(m, "enter")
	if !strings.Contains(m.View(30), "PRODUCTION") {
		t.Fatal(m.View(30))
	}
	other := filepath.Join(filepath.Dir(root), "Other")
	os.Mkdir(other, 0o755)
	m = NewModel(sdk.New(in), false, other)
	a := keys(m, "n", "enter", "enter")
	r, err := in.Requests.Get(a.Approve)
	if err != nil || r.ProjectName != "other" {
		t.Fatal(a, r, err)
	}
}

func TestKeys(t *testing.T) {
	if Keys([]byte("aaa"), false) != nil || len(Keys([]byte("aaa"), true)) != 3 || Keys([]byte("\x1b[A"), false)[0] != "up" {
		t.Fatal("key parsing")
	}
}
