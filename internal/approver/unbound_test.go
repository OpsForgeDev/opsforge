package approver

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/request"
)

func put(t *testing.T, path string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte("# x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The tree digest leaves some folders out. A module could be sourced from one,
// so none of them may hold configuration.
func TestUnboundFoldersHoldNoConfiguration(t *testing.T) {
	for _, p := range []string{".git/m/main.tf", ".git/main.tf.json", ".terraform/providers/m/main.tf",
		".terraform/modules/x/.git/m/main.tf", "infra/.terraform/providers/h/n/t/1/os_arch/main.tf"} {
		r := newRig(t)
		r.register()
		put(t, filepath.Join(r.root, "infra", "main.tf"))
		put(t, filepath.Join(r.root, p))
		log := r.fakeTerraform("")
		dir := "."
		if p[0] == 'i' {
			dir = "infra"
		}
		id := r.op("terraform.validate", "", map[string]string{"directory": dir})
		if err := r.a.Approve(id); err == nil {
			t.Error("accepted", p)
		}
		if _, err := os.Stat(log); err == nil {
			t.Error("ran with", p)
		}
	}
}

// Configuration added there after the review stops the run.
func TestUnboundFolderChangedAfterReview(t *testing.T) {
	r := newRig(t)
	r.register()
	put(t, filepath.Join(r.root, "main.tf"))
	put(t, filepath.Join(r.root, ".git", "HEAD"))
	log := r.fakeTerraform("")
	id := r.op("terraform.validate", "", nil)
	r.signer.before = func() { put(t, filepath.Join(r.root, ".git", "m", "main.tf")) }
	if err := r.a.Approve(id); err == nil {
		t.Fatal("ran", r.status(id))
	}
	if _, err := os.Stat(log); err == nil {
		t.Fatal("terraform ran")
	}
}

// What these folders normally hold is accepted, and so is a provider cache link.
func TestUnboundFoldersNormalContent(t *testing.T) {
	r := newRig(t)
	r.register()
	put(t, filepath.Join(r.root, "main.tf"))
	put(t, filepath.Join(r.root, ".git", "objects", "ab", "cdef"))
	put(t, filepath.Join(r.root, ".terraform", "providers", "h", "n", "t", "1", "os_arch", "terraform-provider-t"))
	cache := filepath.Join(t.TempDir(), "os_arch")
	put(t, filepath.Join(cache, "terraform-provider-u"))
	link := filepath.Join(r.root, ".terraform", "providers", "h", "n", "u", "1", "os_arch")
	os.MkdirAll(filepath.Dir(link), 0o755)
	if err := os.Symlink(cache, link); err != nil {
		t.Fatal(err)
	}
	r.fakeTerraform("")
	id := r.op("terraform.validate", "", nil)
	r.must(r.a.Approve(id))
	if r.status(id) != request.Applied {
		t.Fatal(r.status(id))
	}
	// A link that leads to configuration is not.
	put(t, filepath.Join(cache, "main.tf"))
	id = r.op("terraform.validate", "", nil)
	if err := r.a.Approve(id); err == nil {
		t.Fatal("accepted a link to configuration")
	}
}

// A module that appears in an unbound folder while planning discards the plan.
func TestUnboundFolderChangedDuringPlan(t *testing.T) {
	for _, during := range []bool{false, true} {
		r := newRig(t)
		r.register()
		r.target("dev", false, map[string]string{"AWS_PROFILE": "dev"})
		put(t, filepath.Join(r.root, "main.tf"))
		put(t, filepath.Join(r.root, ".git", "HEAD"))
		script := `for a in "$@"; do case "$a" in -out=*) echo plan >"${a#-out=}";; esac; done` + "\n"
		if during {
			script += "mkdir -p .git/m && echo '# late' >.git/m/main.tf\n"
		}
		r.fakeTerraform(script)
		id := r.op("terraform.plan", "dev", nil)
		err := r.a.Approve(id)
		if during != (err != nil) {
			t.Errorf("changed during plan %v: err %v, status %s", during, err, r.status(id))
		}
	}
}
