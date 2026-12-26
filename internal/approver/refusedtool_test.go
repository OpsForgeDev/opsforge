package approver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/trust"
)

// Protected mode refuses a tool the user can change. It says whether a
// root-owned copy is later on PATH and how to fix it, and never runs another
// binary than the first one.
func TestRefusedToolSaysHowToFix(t *testing.T) {
	r := newRig(t)
	r.register()
	log := r.fakeTerraform("")
	base := filepath.Dir(r.bin)
	good := filepath.Join(base, "good dir")
	r.must(os.Mkdir(good, 0o755))
	r.must(os.Chmod(r.bin, 0o775)) // stands for "can be changed without root"
	r.a.Protected, r.a.Trust = true, trust.Policy{UID: uint32(os.Getuid()), Base: base}
	id := r.op("terraform.validate", "", nil)
	approve := func(path string) string {
		t.Helper()
		r.a.Host.Path = path
		err := r.a.Approve(id)
		if err == nil || !strings.Contains(err.Error(), "can be changed without root") {
			t.Fatal(err)
		}
		return err.Error()
	}

	// None: how to make one. A folder that fails the same check is not offered.
	msg := approve(r.bin + ":/usr/bin:/bin")
	for _, want := range []string{"no root-owned terraform on PATH", "sudo install -o 0 -g 0 -m 755 '" + filepath.Join(r.bin, "terraform") + "' /usr/local/opsforge-tools/bin/terraform", "you trust"} {
		if !strings.Contains(msg, want) && !strings.Contains(msg, strings.ReplaceAll(want, r.bin, resolve(t, r.bin))) {
			t.Errorf("missing %q in %s", want, msg)
		}
	}

	// One later on PATH: named, with the PATH to set.
	r.must(os.WriteFile(filepath.Join(good, "terraform"), []byte("#!/bin/sh\necho ran >>'"+log+"'\n"), 0o755))
	msg = approve(r.bin + ":" + good + ":/usr/bin:/bin")
	for _, want := range []string{filepath.Join(good, "terraform"), "export PATH='" + good + "':\"$PATH\""} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing %q in %s", want, msg)
		}
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("a tool ran")
	}
	if r.status(id) != "pending" || len(r.ui.screens) != 1 {
		t.Fatal("the request was not left as it was", r.status(id), len(r.ui.screens))
	}
}

func resolve(t *testing.T, p string) string {
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return real
}
