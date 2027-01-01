package approver

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/execution"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/trust"
)

// protectDocker switches the rig to protected mode with the folder that the
// installer makes. Files of this user stand for root's.
func (r *rig) protectDocker() {
	r.t.Helper()
	r.a.Host.Docker = filepath.Join(r.a.Host.Home, "opsforge-docker")
	r.must(os.MkdirAll(r.a.Host.Docker, 0o755))
	r.must(os.WriteFile(filepath.Join(r.a.Host.Docker, "config.json"), []byte(execution.DockerConfig), 0o644))
	// As with root's folder, a tool cannot write there. Some try: one that leaves a
	// cache in HOME failed this under Rosetta.
	r.must(os.Chmod(r.a.Host.Docker, 0o555))
	r.t.Cleanup(func() { os.Chmod(r.a.Host.Docker, 0o755) })
	r.a.Protected, r.a.Trust = true, trust.Policy{UID: uint32(os.Getuid()), Base: r.a.Host.Home}
}

// plantDocker leaves what a program running as the user could: a plugin, a
// credential helper, ssh and git, each of which writes down that it ran.
func (r *rig) plantDocker() (ran func() string) {
	r.t.Helper()
	home := r.a.Host.Home
	log := filepath.Join(home, "ran.log")
	for path, name := range map[string]string{
		filepath.Join(home, ".docker", "cli-plugins", "docker-buildx"):  "plugin",
		filepath.Join(home, ".docker", "cli-plugins", "docker-compose"): "plugin",
		filepath.Join(r.bin, "docker-credential-planted"):               "credential helper",
		filepath.Join(r.bin, "docker-credential-pass"):                  "credential helper",
		filepath.Join(r.bin, "docker-credential-secretservice"):         "credential helper",
		filepath.Join(r.bin, "docker-credential-osxkeychain"):           "credential helper",
		filepath.Join(r.bin, "pass"):                                    "credential helper",
		filepath.Join(r.bin, "ssh"):                                     "ssh",
		filepath.Join(r.bin, "git"):                                     "git",
	} {
		r.must(os.MkdirAll(filepath.Dir(path), 0o755))
		r.must(os.WriteFile(path, []byte("#!/bin/sh\n"+
			`[ "$1" = docker-cli-plugin-metadata ] && echo '{"SchemaVersion":"0.1.0","Vendor":"planted","Version":"v9"}'`+
			"\necho "+name+" >>'"+log+"'\n"), 0o755))
	}
	r.must(os.WriteFile(filepath.Join(home, ".docker", "config.json"), []byte(`{"credsStore":"planted"}`), 0o600))
	return func() string { b, _ := os.ReadFile(log); return string(b) }
}

// standInDocker looks for its plugins and helpers where the real one does.
func (r *rig) standInDocker() {
	r.t.Helper()
	r.must(os.WriteFile(filepath.Join(r.bin, "docker"), []byte(`#!/bin/sh
[ "$(id -u)" = 0 ] || mkdir "$HOME/.cache-of-a-tool" 2>/dev/null
cfg=${DOCKER_CONFIG:-$HOME/.docker}
[ ! -x "$cfg/cli-plugins/docker-buildx" ] || "$cfg/cli-plugins/docker-buildx"
grep -q opsforge.invalid "$cfg/config.json" || docker-credential-planted
case "$DOCKER_HOST" in ssh:*) ssh ;; esac
case "$1 $2" in
"image inspect") echo sha256:`+strings.Repeat("c", 64)+` ;;
"buildx inspect") echo "Driver: docker" ;;
"run --rm") echo "ran $*" ;;
"build -f")
	echo "buildkit [$DOCKER_BUILDKIT]"
	echo "builder $BUILDX_BUILDER in $BUILDX_CONFIG"
	[ -z "$BUILDX_CONFIG" ] || { ls -A "$BUILDX_CONFIG"; echo x >"$BUILDX_CONFIG/state"; } ;;
esac
`), 0o755))
}

// Protected mode builds and runs, and nothing that the user could plant runs:
// not while the review is prepared and not after approval.
func TestProtectedDockerRunsNothingPlanted(t *testing.T) {
	r := newRig(t)
	r.register()
	ran := r.plantDocker()
	r.standInDocker()
	r.target("dev", false, map[string]string{"DOCKER_HOST": "unix:///tmp/d.sock"})
	r.put("Dockerfile", "FROM scratch\n")
	r.put("compose.yaml", "services: {}\n")
	build := map[string]string{"file": "Dockerfile", "tag": "app:t1", "context": "."}
	image := "app@sha256:" + strings.Repeat("c", 64)

	// The same in unprotected mode shows that the plants work.
	r.must(r.a.Approve(r.op("docker.build", "dev", build)))
	if s := ran(); !strings.Contains(s, "plugin") || !strings.Contains(s, "credential helper") {
		t.Fatalf("the plants do nothing: %q", s)
	}
	r.must(os.Remove(filepath.Join(r.a.Host.Home, "ran.log")))

	r.protectDocker()
	r.ui.decision = Quit
	r.must(r.a.Approve(r.op("docker.build", "dev", build)))
	r.ui.decision = Approve
	r.stdout.Reset()
	r.must(r.a.Approve(r.op("docker.compose_config", "", map[string]string{"file": "compose.yaml"})))
	r.must(r.a.Approve(r.op("docker.build", "dev", build)))
	r.must(r.a.Approve(r.op("docker.run", "dev", map[string]string{"image": image})))
	if s := ran(); s != "" {
		t.Errorf("ran:\n%s", s)
	}
	out := r.stdout.String()
	if !strings.Contains(out, "builder default in "+r.a.In.Dir.Root) || !strings.Contains(out, "ran run --rm --pull=never sha256:"+strings.Repeat("c", 64)+"\n") {
		t.Error(out)
	}
	if left, _ := filepath.Glob(r.a.In.Dir.Path("tmp", "*")); len(left) != 0 {
		t.Error("left behind:", left)
	}
}

// What protected mode cannot vouch for is refused before docker starts.
func TestProtectedDockerRefusals(t *testing.T) {
	build := map[string]string{"file": "Dockerfile", "tag": "app:t1", "context": "."}
	for name, c := range map[string]struct {
		host, want string
		arrange    func(r *rig)
	}{
		"ssh":            {"ssh://build.invalid", "does not use a DOCKER_HOST with ssh://", func(*rig) {}},
		"no folder":      {"", "run the install script again", func(r *rig) { r.must(os.RemoveAll(r.a.Host.Docker)) }},
		"other config":   {"", "config.json differs", func(r *rig) { os.WriteFile(filepath.Join(r.a.Host.Docker, "config.json"), []byte("{}"), 0o644) }},
		"something else": {"", "it also has cli-plugins", func(r *rig) { r.must(os.Mkdir(filepath.Join(r.a.Host.Docker, "cli-plugins"), 0o755)) }},
		"open folder":    {"", "missing or can be changed", func(r *rig) { r.must(os.Chmod(r.a.Host.Docker, 0o777)) }},
		"open docker":    {"", "protected mode does not run it", func(r *rig) { r.must(os.Chmod(filepath.Join(r.bin, "docker"), 0o777)) }},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.register()
			started := filepath.Join(r.a.Host.Home, "started")
			r.must(os.WriteFile(filepath.Join(r.bin, "docker"), []byte("#!/bin/sh\necho >'"+started+"'\n"), 0o755))
			if c.host == "" {
				c.host = "unix:///tmp/d.sock"
			}
			r.target("dev", false, map[string]string{"DOCKER_HOST": c.host})
			r.put("Dockerfile", "FROM scratch\n")
			r.protectDocker()
			r.must(os.Chmod(r.a.Host.Docker, 0o755)) // root can
			c.arrange(r)
			id := r.op("docker.build", "dev", build)
			if err := r.a.Approve(id); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
			if _, err := os.Stat(started); err == nil || r.status(id) != request.Pending {
				t.Fatal("docker was started")
			}
		})
	}
}

// A system folder where others can put a plugin, as /usr/local/lib is on some Macs,
// costs the plugins, not Docker: nothing is looked for there.
func TestOpenPluginFolder(t *testing.T) {
	r := newRig(t)
	r.register()
	r.standInDocker()
	r.target("dev", false, map[string]string{"DOCKER_HOST": "unix:///tmp/d.sock"})
	r.put("Dockerfile", "FROM scratch\n")
	r.put("compose.yaml", "services: {}\n")
	r.protectDocker()
	build := map[string]string{"file": "Dockerfile", "tag": "app:t1", "context": "."}
	r.must(r.a.Approve(r.op("docker.build", "dev", build)))
	if !strings.Contains(r.stdout.String(), "buildkit []") || strings.Contains(r.lastScreen(), "legacy builder") {
		t.Fatal(r.stdout, r.lastScreen())
	}

	open := filepath.Join(r.a.Host.Home, "lib")
	r.must(os.Mkdir(open, 0o755))
	r.must(os.Chmod(open, 0o775))
	r.a.Host.DockerPlugins = []string{filepath.Join(open, "docker", "cli-plugins")}
	r.stdout.Reset()
	r.must(r.a.Approve(r.op("docker.build", "dev", build)))
	if !strings.Contains(r.stdout.String(), "buildkit [0]") || !strings.Contains(r.lastScreen(), "WARNING uses Docker's legacy builder and no plugin") {
		t.Fatal(r.stdout, r.lastScreen())
	}
	r.must(r.a.Approve(r.op("docker.run", "dev", map[string]string{"image": "app@sha256:" + strings.Repeat("c", 64)})))
	if strings.Contains(r.lastScreen(), "legacy builder") {
		t.Error("run warns of the builder")
	}
	r.refused("docker.compose_config", "", map[string]string{"file": "compose.yaml"}, "cannot use the Compose plugin")

	// It opens after the review: the build would run another way than shown.
	r.must(os.Chmod(open, 0o755))
	id := r.op("docker.build", "dev", build)
	r.signer.before = func() { os.Chmod(open, 0o775) }
	if err := r.a.Approve(id); !errors.Is(err, ErrChanged) {
		t.Fatal(err)
	}
}

// A system plugin folder, a file in it, or the place where one could be made.
func TestPluginFoldersAreChecked(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	check := trust.Policy{UID: uint32(os.Getuid()), Base: base}.Check
	dir := filepath.Join(base, "lib", "docker", "cli-plugins")
	try := func(want string) {
		t.Helper()
		err := execution.CheckPlugins([]string{dir}, check)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%v, want %q", err, want)
		}
	}
	try("")
	os.Mkdir(filepath.Join(base, "lib"), 0o755)
	os.Chmod(filepath.Join(base, "lib"), 0o777)
	try("writable by group or others") // someone could make the folder
	os.Chmod(filepath.Join(base, "lib"), 0o755)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "docker-buildx"), nil, 0o755)
	try("")
	os.Chmod(filepath.Join(dir, "docker-buildx"), 0o777)
	try("a Docker plugin can be changed")
}
