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

func TestCheckKubernetesVars(t *testing.T) {
	good := map[string][]string{
		KubeContext:   {"colima", "arn:aws:eks:eu-west-1:1:cluster/a", "user@host"},
		KubeConfig:    {"/home/a/.kube/config"},
		KubeServer:    {"https://127.0.0.1:6443", "https://a.example.com/k8s/clusters/c-1", "https://[::1]:6443"},
		KubeNamespace: {"default", "a", "a-1"},
	}
	bad := map[string][]string{
		KubeContext:   {"-x", "a b", "--context", ""},
		KubeConfig:    {"config", "/a:/b", "/a/../b", "~/x", "/"},
		KubeServer:    {"http://127.0.0.1", "https://", "https://u@h", "https://h?x", "127.0.0.1:6443", "https://h:0", "https://h:"},
		KubeNamespace: {"A", "a.b", "-a", "a-", strings.Repeat("a", 64)},
	}
	for name, values := range good {
		for _, v := range values {
			if err := CheckVar(name, v); err != nil {
				t.Error(err, v)
			}
		}
	}
	for name, values := range bad {
		for _, v := range values {
			if CheckVar(name, v) == nil {
				t.Errorf("accepted %s=%q", name, v)
			}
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

// What each variable accepts and refuses.
func TestCheckVarFormats(t *testing.T) {
	for name, c := range map[string]struct{ ok, bad []string }{
		RegistryVar: {
			[]string{"localhost", "localhost:5000", "127.0.0.1:5055", "registry:5000", "ghcr.io", "docker.io", "registry.example.invalid", "a-b.example.com:443"},
			[]string{"0", "registry", "0:5000", "999.1.1.1", "https://ghcr.io", "ghcr.io/org", "ghcr.io/", "GHCR.io", "a_b.io", "x.io:0", "x.io:65536", ":5000", "x.io.", "-x.io", "[::1]:5000", "u@x.io"},
		},
		"DOCKER_HOST": {
			[]string{"unix:///var/run/docker.sock", "unix:///Users/a b/.colima/x/docker.sock", "tcp://127.0.0.1:2375", "tcp://docker.internal", "tcp://[::1]:2376", "ssh://host", "ssh://user@host:22", "ssh://user@host/run/docker.sock"},
			[]string{"0", "/var/run/docker.sock", "unix://", "unix:///", "unix://relative/sock", "unix:///a/../b", "unix:///s?x=1", "unix:///s#x", "tcp://", "tcp://:2375", "tcp://h:0", "tcp://h/path", "tcp://u@h:2375", "ssh://", "fd://", "npipe:////./pipe/docker_engine", "http://h:2375", "UNIX:///s"},
		},
		"AWS_REGION": {
			[]string{"us-east-1", "eu-central-1", "ap-southeast-2", "us-gov-west-1", "cn-north-1", "us-isob-east-1", "eusc-de-east-1", "mx-central-1"},
			[]string{"0", "us-east", "useast1", "US-EAST-1", "us-east-1a", "us_east_1", "auto", "-us-east-1"},
		},
		"AWS_PROFILE": {
			[]string{"default", "dev", "0", "my-org.prod_1", "AdministratorAccess-123456789012", "me@corp", "team/dev", "a+b=c,d:e"},
			[]string{"-x", "--profile", "a b", "a;b", "$(id)", "`id`", "a\\b", "a\"b", "[x]", ".hidden", strings.Repeat("a", 129)},
		},
		"TF_WORKSPACE": {
			// As Terraform 1.17.3 itself, less ".", ".." and a leading "-".
			[]string{"default", "dev", "0", "a.b", "a_b", "a:b", "a@b", "a+b", "a=b", "a$b", "a&b", "a~b"},
			[]string{".", "..", "-x", "a b", "a/b", "a%b", "a,b", "a?b", "a#b", "\u00fc"},
		},
	} {
		for _, v := range c.ok {
			if err := CheckVar(name, v); err != nil {
				t.Errorf("%s refused %q: %v", name, v, err)
			}
		}
		for _, v := range c.bad {
			if CheckVar(name, v) == nil {
				t.Errorf("%s accepted %q", name, v)
			}
		}
	}
}

func TestCheckAnsibleVars(t *testing.T) {
	for name, values := range map[string][2][]string{
		AnsibleInventory: {{"hosts.ini", "inventories/dev/hosts.yml"}, {".", "/etc/ansible/hosts", "../hosts", "./hosts", "a,b", "a,", "-x", ".git/hosts", "a/.GIT/b", "a:b", "x@y"}},
		AnsibleHosts:     {{"local", "ops@10.0.0.4:22,web.example.com", "[fd00::1]:22", strings.Repeat("host.example.com,", 200) + "a"}, {"a, b", "a,", ",a", "a;b", "a/b", "{{ x }}", strings.Repeat("a", 4097)}},
	} {
		for _, v := range values[0] {
			if err := CheckVar(name, v); err != nil {
				t.Error(err)
			}
		}
		for _, v := range values[1] {
			if CheckVar(name, v) == nil {
				t.Errorf("%s accepts %q", name, v)
			}
		}
	}
}
