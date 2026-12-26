package approver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/trust"
)

// Protected mode does not start docker at all, so nothing a program running as
// the user planted for it can run: not while the review is prepared and not
// after approval. The stand-in docker does what the real one does with them.
func TestDockerRefusedInProtectedMode(t *testing.T) {
	r := newRig(t)
	r.register()
	home := r.a.Host.Home
	ran := filepath.Join(home, "ran.log")
	planted := func(path, name string) {
		r.must(os.MkdirAll(filepath.Dir(path), 0o755))
		r.must(os.WriteFile(path, []byte("#!/bin/sh\necho "+name+" >>'"+ran+"'\n"), 0o755))
	}
	planted(filepath.Join(home, ".docker", "cli-plugins", "docker-buildx"), "plugin")
	planted(filepath.Join(r.bin, "docker-credential-planted"), "credential-helper")
	planted(filepath.Join(r.bin, "ssh"), "ssh")
	r.must(os.WriteFile(filepath.Join(r.bin, "docker"), []byte("#!/bin/sh\necho docker >>'"+ran+`'
"$HOME/.docker/cli-plugins/docker-buildx"; docker-credential-planted; ssh
echo "Driver: docker"
`), 0o755))
	r.target("dev", false, map[string]string{"DOCKER_HOST": "ssh://build.invalid"})
	r.must(os.WriteFile(filepath.Join(r.root, "Dockerfile"), []byte("FROM scratch\n"), 0o644))
	r.must(os.WriteFile(filepath.Join(r.root, "compose.yaml"), []byte("services: {}\n"), 0o644))

	ops := []struct {
		name, env string
		params    map[string]string
	}{
		{"docker.compose_config", "", map[string]string{"file": "compose.yaml"}},
		{"docker.build", "dev", map[string]string{"file": "Dockerfile", "tag": "planted:test", "context": "."}},
		{"docker.run", "dev", map[string]string{"image": "alpine@sha256:" + strings.Repeat("0", 64)}},
		{"docker.push", "dev", map[string]string{"image": "localhost:5000/a:v1", "build": strings.Repeat("0", 64)}},
	}
	// Saved as an unprotected install would, then approved in protected mode.
	var ids []string
	for _, o := range ops {
		ids = append(ids, r.op(o.name, o.env, o.params))
	}
	r.a.Protected = true
	r.a.Trust = trust.Policy{UID: uint32(os.Getuid()), Base: home}
	signed := false
	r.signer.before = func() { signed = true }
	screens := len(r.ui.screens)

	for i, id := range ids {
		for _, d := range []Decision{Quit, Approve} {
			r.ui.decision = d
			err := r.a.Approve(id)
			if err == nil || !strings.Contains(err.Error(), "only in unprotected mode") || strings.Contains(err.Error(), "sudo install") {
				t.Errorf("%s: %v", ops[i].name, err)
			}
		}
		if got := r.status(id); got == request.Applied {
			t.Errorf("%s applied", ops[i].name)
		}
	}
	if b, _ := os.ReadFile(ran); len(b) > 0 {
		t.Errorf("ran:\n%s", b)
	}
	if signed || len(r.ui.screens) != screens {
		t.Errorf("signed %v, review screens %d", signed, len(r.ui.screens)-screens)
	}
}
