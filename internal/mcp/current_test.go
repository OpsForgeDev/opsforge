package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/project"
)

// current returns the names project_list marks, for a server started in dir.
func current(t *testing.T, s *Server, dir string) string {
	t.Helper()
	s.Dir = dir
	r := run(t, s, call("project_list", `{}`))
	var names []string
	for _, p := range strings.Split(r[0][strings.Index(r[0], `"structuredContent"`):], `"name":"`)[1:] {
		name := p[:strings.Index(p, `"`)]
		if name != "dev" && strings.Contains(p, `"current":true`) {
			names = append(names, name)
		}
	}
	return strings.Join(names, " ")
}

func TestProjectListMarksTheFolder(t *testing.T) {
	s, root := server(t)
	base := filepath.Dir(root)
	add := func(name, dir string) {
		os.MkdirAll(dir, 0o755)
		if err := s.In.Projects.Save(&project.Project{ID: "id-" + name, Name: name, Root: dir}); err != nil {
			t.Fatal(err)
		}
	}
	add("other", filepath.Join(base, "other"))
	add("projx", root+"x") // shares a prefix, not a folder
	add("inner", filepath.Join(root, "inner"))
	os.MkdirAll(filepath.Join(root, "sub/deep"), 0o755)
	os.Symlink(filepath.Join(root, "sub"), filepath.Join(base, "link"))
	for dir, want := range map[string]string{
		root:                            "demo",
		filepath.Join(root, "sub/deep"): "demo",
		filepath.Join(base, "link"):     "demo",
		filepath.Join(root, "inner"):    "demo inner", // several: the agent asks
		base:                            "",           // above every project
		filepath.Join(base, "missing"):  "",
		"":                              "",
	} {
		if got := current(t, s, dir); got != want {
			t.Errorf("%q: marked %q, want %q", dir, got, want)
		}
	}
	// No path is returned.
	s.Dir = root
	if r := run(t, s, call("project_list", `{}`)); strings.Contains(r[0], base) {
		t.Fatal(r[0])
	}
}
