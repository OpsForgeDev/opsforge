package approver

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/sdk"
)

func (r *rig) write(path, content string) {
	r.t.Helper()
	r.must(os.WriteFile(filepath.Join(r.root, path), []byte(content), 0o644))
}

func (r *rig) propose(files ...changeset.Input) (string, error) {
	return r.a.In.ProposeChange("s1", r.projectName, files)
}

func TestIdenticalChangeSetIsRefused(t *testing.T) {
	r := newRig(t)
	r.register()
	r.write("a", "one\n")
	r.write("empty", "")
	before, _ := r.a.In.Requests.List()
	_, err := r.propose(changeset.Input{Path: "a", Content: "one\n"}, changeset.Input{Path: "empty"})
	if err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Fatal(err)
	}
	if after, _ := r.a.In.Requests.List(); len(after) != len(before) {
		t.Fatal("a request was saved")
	}
	// A new empty file is a change.
	if _, err := r.propose(changeset.Input{Path: "new"}); err != nil {
		t.Fatal(err)
	}
}

func TestMixedChangeSetListsUnchanged(t *testing.T) {
	r := newRig(t)
	r.register()
	r.write("same", "one\n")
	r.write("edited", "one\n")
	old := time.Unix(1000, 0)
	r.must(os.Chtimes(filepath.Join(r.root, "same"), old, old))
	id, err := r.propose(changeset.Input{Path: "same", Content: "one\n"}, changeset.Input{Path: "edited", Content: "two\n"})
	r.must(err)

	// The console sees the same.
	c := sdk.New(r.a.In)
	q, err := r.a.In.Requests.Get(id)
	r.must(err)
	diffs, err := c.Changes(q)
	r.must(err)
	if diffs[0] != "--- same (unchanged)" || diffs[1] != "" || diffs[2] != "--- edited" {
		t.Fatalf("%q", diffs)
	}

	r.must(r.a.Approve(id))
	screen := r.ui.screens[len(r.ui.screens)-1]
	if !strings.Contains(screen, "--- same (unchanged)") || strings.Contains(screen, "same (modify)") || !strings.Contains(screen, "edited (modify)") {
		t.Fatal(screen)
	}
	if fi, _ := os.Stat(filepath.Join(r.root, "same")); !fi.ModTime().Equal(old) {
		t.Fatal("an unchanged file was rewritten")
	}
	if b, _ := os.ReadFile(filepath.Join(r.root, "edited")); string(b) != "two\n" || r.status(id) != request.Applied {
		t.Fatal(string(b))
	}
}

// The file can be given the proposed content after the proposal.
func TestNothingLeftToChangeAtApproval(t *testing.T) {
	r := newRig(t)
	r.register()
	r.write("a", "one\n")
	for _, early := range []bool{true, false} {
		r.write("a", "one\n")
		id, err := r.propose(changeset.Input{Path: "a", Content: "two\n"})
		r.must(err)
		write := func() { r.write("a", "two\n") }
		screens := len(r.ui.screens)
		if early { // before the review
			write()
		} else { // between review and signature
			r.signer.before = write
		}
		err = r.a.Approve(id)
		r.signer.before = nil
		if err == nil || r.status(id) == request.Applied {
			t.Fatal(early, err)
		}
		if early && (!errors.Is(err, changeset.ErrNothing) || len(r.ui.screens) != screens) {
			t.Fatal("asked to approve nothing", err)
		}
	}
}
