package approver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Real Docker operations. Runs only when a daemon is named for the test:
//
//	OPSFORGE_TEST_DOCKER_HOST=unix:///path/docker.sock \
//	OPSFORGE_TEST_PLUGINS=/opt/homebrew/lib/docker/cli-plugins \
//	OPSFORGE_TEST_REGISTRY=localhost:5055 go test -run Docker -v ./internal/approver
//
// It needs alpine:3.24 on the daemon and a registry at OPSFORGE_TEST_REGISTRY.
func TestDockerFlow(t *testing.T) {
	host := os.Getenv("OPSFORGE_TEST_DOCKER_HOST")
	if host == "" {
		t.Skip("no test daemon named: Docker operations were not tested")
	}
	registry := os.Getenv("OPSFORGE_TEST_REGISTRY")
	r := newRig(t)
	if dir := os.Getenv("OPSFORGE_TEST_PLUGINS"); dir != "" {
		config := filepath.Join(r.a.Host.Home, ".docker")
		os.MkdirAll(config, 0o700)
		os.WriteFile(filepath.Join(config, "config.json"), []byte(`{"cliPluginsExtraDirs":["`+dir+`"]}`), 0o600)
	}
	r.register()
	r.target("dev", false, map[string]string{"DOCKER_HOST": host, "REGISTRY": registry})
	tag := registry + "/opsforge-test/app:t1"
	docker := func(args ...string) ([]byte, error) {
		cmd := exec.Command("docker", args...)
		cmd.Env = append(os.Environ(), "DOCKER_HOST="+host)
		return cmd.CombinedOutput()
	}
	t.Cleanup(func() { docker("image", "rm", "-f", tag) })
	r.must(r.a.Approve(r.change("Dockerfile", "FROM alpine:3.24\nUSER 65534\nCMD [\"echo\", \"hello-from-opsforge\"]\n")))
	r.must(r.a.Approve(r.change("compose.yaml", "services:\n  app:\n    image: alpine:3.24\n")))

	run := func(name, env string, params map[string]string) map[string]string {
		t.Helper()
		id := r.op(name, env, params)
		r.must(r.a.Approve(id))
		_, refs, err := r.a.In.Status("s1", id)
		r.must(err)
		m := map[string]string{}
		for _, kv := range refs {
			m[kv.Name] = kv.Value
		}
		return m
	}
	refused := func(name string, params map[string]string, want string) {
		t.Helper()
		id := r.op(name, "dev", params)
		if err := r.a.Approve(id); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v, want %q\n%s", name, err, want, r.stdout)
		}
		r.a.In.Cancel("s1", id)
	}

	if os.Getenv("OPSFORGE_TEST_PLUGINS") != "" {
		run("docker.compose_config", "", map[string]string{"file": "compose.yaml"})
		if !strings.Contains(r.stdout.String(), "services:") {
			t.Fatal("no compose output")
		}
	}
	r.stdout.Reset()
	build := run("docker.build", "dev", map[string]string{"file": "Dockerfile", "tag": tag, "context": "."})
	_, image, ok := strings.Cut(r.stdout.String(), "image: ")
	if !ok || build["build"] == "" {
		t.Fatal("no image reference\n" + r.stdout.String())
	}
	image, _, _ = strings.Cut(image, "\n")

	// Another builder driver could send the context elsewhere. The definition
	// lives in the test's home; no builder container is started.
	if os.Getenv("OPSFORGE_TEST_PLUGINS") != "" {
		buildx := exec.Command("docker", "buildx", "create", "--name", "opsforge-test", "--driver", "docker-container", "--use")
		buildx.Env = append(os.Environ(), "DOCKER_HOST="+host, "HOME="+r.a.Host.Home, "DOCKER_CONFIG=", "BUILDX_CONFIG=")
		if out, err := buildx.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
		refused("docker.build", map[string]string{"file": "Dockerfile", "tag": tag, "context": "."}, "driver docker")
		reset := exec.Command("docker", "buildx", "use", "default")
		reset.Env = buildx.Env
		if out, err := reset.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}

	// S7: only an image built through OpsForge runs or is pushed.
	other := strings.Split(image, "@")[0] + "@sha256:" + strings.Repeat("a", 64)
	refused("docker.run", map[string]string{"image": other}, "no reviewed build")
	refused("docker.push", map[string]string{"image": tag, "build": strings.Repeat("a", 64)}, "no reviewed build")

	r.stdout.Reset()
	run("docker.run", "dev", map[string]string{"image": image})
	if !strings.Contains(r.stdout.String(), "hello-from-opsforge") {
		t.Fatal("container did not run\n" + r.stdout.String())
	}
	run("docker.push", "dev", map[string]string{"image": tag, "build": build["build"]})

	// A tag moved after the review is refused.
	if out, err := docker("tag", "alpine:3.24", tag); err != nil {
		t.Fatal(string(out))
	}
	refused("docker.push", map[string]string{"image": tag, "build": build["build"]}, "changed since it was built")
}
