package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/state"
)

func TestCheckName(t *testing.T) {
	for _, ok := range []string{"a", "prod-1", "a_b"} {
		if CheckName(ok) != nil {
			t.Error("refused", ok)
		}
	}
	for _, bad := range []string{"", "-a", "_a", "A", "a b", "a/b", "..", "a\n", strings.Repeat("a", 64)} {
		if CheckName(bad) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestCheckVar(t *testing.T) {
	for n, v := range map[string]string{"AWS_PROFILE": "dev", "DOCKER_HOST": "ssh://user@host", RegistryVar: "localhost:5000"} {
		if err := CheckVar(n, v); err != nil {
			t.Error(n, v, err)
		}
	}
	for n, v := range map[string]string{
		"PATH": "/bin", "TF_CLI_ARGS": "-destroy", "AWS_SECRET_ACCESS_KEY": "x", "AWS_PROFILE": "",
		"AWS_REGION": " a", "TF_WORKSPACE": "a\nb", "DOCKER_HOST": "tcp://user:password@host",
	} {
		if CheckVar(n, v) == nil {
			t.Errorf("accepted %s=%q", n, v)
		}
	}
}

func TestResolveRoot(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	home, stateDir, proj := filepath.Join(base, "home"), filepath.Join(base, "home/state/opsforge"), filepath.Join(base, "home/work/proj")
	for _, d := range []string{home, stateDir, proj} {
		os.MkdirAll(d, 0o755)
	}
	t.Setenv("HOME", home)
	if got, err := ResolveRoot(proj, stateDir); err != nil || got != proj {
		t.Fatal(got, err)
	}
	link := filepath.Join(base, "link")
	os.Symlink(proj, link)
	if got, err := ResolveRoot(link, stateDir); err != nil || got != proj {
		t.Fatal("link not resolved", got, err)
	}
	os.WriteFile(filepath.Join(base, "file"), nil, 0o644)
	os.Symlink(home, filepath.Join(base, "homelink"))
	// /, home, the state directory, anything inside it or around it, a file.
	for _, bad := range []string{"/", home, filepath.Join(base, "homelink"), stateDir, filepath.Dir(stateDir),
		base, filepath.Join(base, "file"), filepath.Join(base, "missing")} {
		if _, err := ResolveRoot(bad, stateDir); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	os.Mkdir(filepath.Join(stateDir, "inner"), 0o700)
	if _, err := ResolveRoot(filepath.Join(stateDir, "inner"), stateDir); err == nil {
		t.Error("accepted a folder inside the state directory")
	}
}

func TestRegistry(t *testing.T) {
	d, err := state.Open(filepath.Join(t.TempDir(), "s"))
	if err != nil {
		t.Fatal(err)
	}
	r := Registry{Dir: d}
	for _, n := range []string{"b", "a"} {
		p := &Project{ID: "id-" + n, Name: n, Root: "/" + n}
		p.SetEnv(Environment{Name: "dev", Vars: map[string]string{"AWS_PROFILE": "one"}})
		p.SetEnv(Environment{Name: "dev", Confirmed: true, Vars: map[string]string{}})
		if err := r.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	all, err := r.List()
	if err != nil || len(all) != 2 || all[0].Name != "a" || len(all[0].Environments) != 1 {
		t.Fatal(all, err)
	}
	if e, ok := all[0].Env("dev"); !ok || !e.Confirmed || e.IsProduction() {
		t.Fatal(e)
	}
	if _, err := r.ByName("c"); err != state.ErrNotFound {
		t.Fatal(err)
	}
	if _, err := r.Get("../a"); err != state.ErrNotFound {
		t.Fatal(err)
	}
	// One unreadable record stops the list: nothing is skipped or repaired.
	os.WriteFile(d.Path("projects", "id-a.json"), []byte(`{"id":"id-b"}`), 0o600)
	if _, err := r.List(); err == nil {
		t.Fatal("listed with a record under the wrong name")
	}
}
