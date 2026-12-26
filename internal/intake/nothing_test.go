package intake

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

// "nothing to change" says that the content matches. It may be said only about
// a path that change_propose is allowed to write: any other path is refused for
// what it is, whatever the content.
func TestNothingToChangeOnlyForWritablePaths(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	d, err := state.Open(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "proj")
	const secret = "guess"
	for _, p := range []string{"proj/ok", "proj/.git/config", "proj/.terraform/x", "proj/terraform.tfstate", "proj/dir/f", "outside", "proj/linked"} {
		os.MkdirAll(filepath.Dir(filepath.Join(base, p)), 0o755)
		os.WriteFile(filepath.Join(base, p), []byte(secret), 0o644)
	}
	os.Symlink(filepath.Join(base, "outside"), filepath.Join(root, "symlink"))
	os.Symlink(base, filepath.Join(root, "dirlink"))
	os.Link(filepath.Join(root, "linked"), filepath.Join(root, "hardlink"))
	in := New(d)
	if err := in.Projects.Save(&project.Project{ID: "p1", Name: "demo", Root: root}); err != nil {
		t.Fatal(err)
	}
	propose := func(path, content string) error {
		_, err := in.ProposeChange("s", "demo", []changeset.Input{{Path: path, Content: content}})
		return err
	}
	if err := propose("ok", secret); err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Fatal("control:", err)
	}
	for _, path := range []string{".git/config", ".GIT/config", ".terraform/x", "terraform.tfstate", "../outside",
		filepath.Join(base, "outside"), "symlink", "dirlink/outside", "hardlink", "linked", "dir"} {
		right, wrong := propose(path, secret), propose(path, "other")
		if right == nil || wrong == nil || right.Error() != wrong.Error() || strings.Contains(right.Error(), "nothing to change") {
			t.Errorf("%s: the answer depends on the content: %v / %v", path, right, wrong)
		}
	}
}
