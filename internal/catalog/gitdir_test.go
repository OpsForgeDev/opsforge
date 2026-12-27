package catalog

import "testing"

// The tree digest leaves .git out, so nothing may run from there.
func TestRelPathRefusesGit(t *testing.T) {
	for _, p := range []string{".git", ".git/x", ".GIT", "a/.Git/b", ".git/main.tf"} {
		if relPath(p) == nil {
			t.Error("accepted", p)
		}
	}
	for _, p := range []string{".", "infra", ".github", "a.git", ".gitignore"} {
		if err := relPath(p); err != nil {
			t.Error(p, err)
		}
	}
}
