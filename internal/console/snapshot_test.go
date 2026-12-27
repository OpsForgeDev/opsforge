package console

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/sdk"
)

var update = flag.Bool("update", false, "rewrite the snapshots in testdata")

func snapshot(t *testing.T, name, got string) {
	t.Helper()
	file := filepath.Join("testdata", name+".txt")
	if *update {
		if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("%s changed.\ngot:\n%s\nwant:\n%s", name, got, want)
	}
}

// The review and the unprotected alert were recorded before the 0.0.2 layout.
// They must not change with it.
func TestReviewAndAlertUnchanged(t *testing.T) {
	in, _ := setup(t)
	m := NewModel(sdk.New(in), true, "/")
	snapshot(t, "alert", m.View(30))
	keys(m, "x")
	r := &sdk.Request{ID: "0123456789abcdef0123456789abcdef", ProjectID: "p1", ProjectName: "demo",
		Environment: "prod", Operation: "terraform.apply", Status: "pending",
		Params: []operation.KV{{Name: "plan", Value: "a\x1b[2J"}, {Name: "summary", Value: "b"}}}
	m.show(r)
	snapshot(t, "review", m.View(30))
	snapshot(t, "review-short", m.View(8))
	keys(m, "r", "n", "o")
	snapshot(t, "review-reject", m.View(30))
	keys(m, "esc", "h")
	files, err := changeset.Prepare(m.projectList[0].Root, []changeset.Input{{Path: ".github/x", Content: "one\ntwo\n"}, {Path: "main.tf", Content: "x\n"}})
	if err != nil {
		t.Fatal(err)
	}
	m.show(&sdk.Request{ID: r.ID, ProjectID: "p1", Operation: "file.change", Status: "rejected", Reason: "no", Changes: files})
	snapshot(t, "review-files", m.View(30))
}
