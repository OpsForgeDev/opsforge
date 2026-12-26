package changeset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRefusedPaths(t *testing.T) {
	for _, p := range []string{"", ".", "/etc/x", "../x", "a/../../x", "a//b", `a\b`, ".git/hooks/pre-commit",
		".GIT/config", "m/.terraform/x", "a\nb", "a\u202eb",
		"terraform.tfstate", "env/Terraform.tfstate", "terraform.tfstate.d/w/x",
		"terraform.tf\u017ftate"} {
		if Validate([]Input{{Path: p}}) == nil {
			t.Errorf("accepted %q", p)
		}
	}
	if Validate([]Input{{Path: "a"}, {Path: "A"}}) == nil || Validate([]Input{{Path: "a"}, {Path: "a/b"}}) == nil {
		t.Error("accepted colliding paths")
	}
	if Validate([]Input{{Path: "a", Content: "x\x00"}}) == nil {
		t.Error("accepted binary content")
	}
}

func TestLinksRefused(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	write(t, filepath.Join(outside, "secret"), "s")
	os.Symlink(outside, filepath.Join(root, "dir"))
	os.Symlink(filepath.Join(outside, "secret"), filepath.Join(root, "file"))
	os.Link(filepath.Join(outside, "secret"), filepath.Join(root, "hard"))
	for _, p := range []string{"dir/x", "file", "hard", "dir"} {
		if _, err := Prepare(root, []Input{{Path: p, Content: "new"}}); err == nil {
			t.Errorf("accepted %s", p)
		}
	}
}

func TestApplyAndChangedOriginal(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a"), "one\n")
	files, err := Prepare(root, []Input{{Path: "a", Content: "two\n"}, {Path: "n/b", Content: "b"}})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "a"), "edited\n")
	if w, err := Apply(root, files); err == nil || len(w) != 0 {
		t.Fatal("applied over a changed original", w, err)
	}
	if _, err := os.Stat(filepath.Join(root, "n")); err == nil {
		t.Fatal("wrote before checking every original")
	}
	write(t, filepath.Join(root, "a"), "one\n")
	if w, err := Apply(root, files); err != nil || len(w) != 2 {
		t.Fatal(w, err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "a"))
	if string(b) != "two\n" {
		t.Fatal(string(b))
	}
}

func TestDiffEscapes(t *testing.T) {
	d := Diff("a\nb\n", "a\n\x1b[31mc\n")
	if strings.Contains(d, "\x1b") || !strings.Contains(d, `+ \x1b[31mc`) || !strings.Contains(d, "- b") {
		t.Fatalf("%q", d)
	}
}

func TestFolding(t *testing.T) {
	if !Flagged(".git\u017f") && !Flagged(".CLAUDE/x") {
		t.Error("folded spelling not flagged")
	}
	if Validate([]Input{{Path: "s"}, {Path: "\u017f"}}) == nil || Validate([]Input{{Path: "k/a"}, {Path: "\u212a"}}) == nil {
		t.Error("two spellings of one file accepted")
	}
}
