package trust

import (
	"os"
	"path/filepath"
	"testing"
)

// S10: a path another user could replace is refused.
func TestS10Check(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	os.Chmod(base, 0o755)
	dir := filepath.Join(base, "d")
	os.Mkdir(dir, 0o755)
	f := filepath.Join(dir, "f")
	os.WriteFile(f, nil, 0o644)
	p := Policy{UID: uint32(os.Getuid()), Base: base}
	if err := p.Check(f); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		path string
		mode os.FileMode
	}{{f, 0o664}, {f, 0o646}, {dir, 0o777}} {
		os.Chmod(c.path, c.mode)
		if p.Check(f) == nil {
			t.Errorf("accepted %s with %o", c.path, c.mode)
		}
		os.Chmod(f, 0o644)
		os.Chmod(dir, 0o755)
	}
	// A link from a trusted place to a writable one is refused.
	loose := filepath.Join(base, "loose")
	os.Mkdir(loose, 0o777)
	os.Chmod(loose, 0o777)
	os.WriteFile(filepath.Join(loose, "g"), nil, 0o644)
	os.Symlink(filepath.Join(loose, "g"), filepath.Join(dir, "link"))
	if p.Check(filepath.Join(dir, "link")) == nil {
		t.Error("accepted a link into a writable directory")
	}
	if os.Getuid() != 0 && (Policy{Base: base}).Check(f) == nil {
		t.Error("accepted a user-owned file where root is required")
	}
}
