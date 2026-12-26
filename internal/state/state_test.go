package state

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func open(t *testing.T) *Dir {
	t.Helper()
	d, err := Open(filepath.Join(t.TempDir(), "s"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestOpenModes(t *testing.T) {
	d := open(t)
	for _, p := range append([]string{""}, subdirs...) {
		fi, err := os.Stat(d.Path(p))
		if err != nil || fi.Mode().Perm() != 0o700 {
			t.Fatal(p, err, fi.Mode())
		}
	}
	if _, err := Open("relative"); err == nil {
		t.Error("accepted a relative path")
	}
}

// An existing directory that others can read, or that is a link, is refused and
// not repaired.
func TestOpenRefuses(t *testing.T) {
	d := open(t)
	os.Chmod(d.Path("used"), 0o755)
	if _, err := Open(d.Root); err == nil {
		t.Error("accepted a shared subdirectory")
	}
	if fi, _ := os.Stat(d.Path("used")); fi.Mode().Perm() != 0o755 {
		t.Error("repaired the mode")
	}
	link := filepath.Join(t.TempDir(), "link")
	os.Symlink(open(t).Root, link)
	if _, err := Open(link); err == nil {
		t.Error("accepted a linked root")
	}
}

func TestReadWrite(t *testing.T) {
	d := open(t)
	if _, err := d.Read("requests", "none"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	for _, v := range []string{"one", "two"} {
		if err := d.Write([]byte(v), "requests", "a"); err != nil {
			t.Fatal(err)
		}
		if b, err := d.Read("requests", "a"); err != nil || string(b) != v {
			t.Fatal(string(b), err)
		}
	}
	entries, _ := os.ReadDir(d.Path("requests"))
	if fi, _ := entries[0].Info(); len(entries) != 1 || fi.Mode().Perm() != 0o600 {
		t.Fatal("temporary file left, or wrong mode", entries)
	}
	os.Chmod(d.Path("requests", "a"), 0o644)
	if _, err := d.Read("requests", "a"); err == nil {
		t.Error("read a shared record")
	}
	os.Symlink(d.Path("requests", "a"), d.Path("requests", "link"))
	if _, err := d.Read("requests", "link"); err == nil {
		t.Error("followed a link")
	}
}

// A failed write leaves the old content and no temporary file.
func TestWriteFailureKeepsOld(t *testing.T) {
	d := open(t)
	os.Mkdir(d.Path("requests", "dir"), 0o700)
	os.WriteFile(d.Path("requests", "dir", "x"), nil, 0o600)
	if err := d.Write([]byte("v"), "requests", "dir"); err == nil {
		t.Fatal("replaced a directory")
	}
	left, _ := filepath.Glob(d.Path("requests", ".tmp-*"))
	if len(left) != 0 {
		t.Fatal(left)
	}
}

// Readers see one whole version or the other.
func TestWriteIsAtomic(t *testing.T) {
	d := open(t)
	a, b := []byte(strings.Repeat("a", 1<<16)), []byte(strings.Repeat("b", 1<<16))
	d.Write(a, "requests", "f")
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 50 {
			if err := d.Write([][]byte{a, b}[i%2], "requests", "f"); err != nil {
				t.Error(err)
			}
		}
	})
	for range 200 {
		got, err := d.Read("requests", "f")
		if err != nil || string(got) != string(a) && string(got) != string(b) {
			t.Fatal("torn read", len(got), err)
		}
	}
	wg.Wait()
}

func TestCreateExclusive(t *testing.T) {
	d := open(t)
	var wg sync.WaitGroup
	results := make(chan error, 20)
	for range 20 {
		wg.Go(func() { results <- d.CreateExclusive(nil, "used", "n") })
	}
	wg.Wait()
	won := 0
	for range 20 {
		if err := <-results; err == nil {
			won++
		} else if !errors.Is(err, fs.ErrExist) {
			t.Error(err)
		}
	}
	if won != 1 {
		t.Fatal("created", won, "times")
	}
}

func TestLock(t *testing.T) {
	d := open(t)
	unlock, err := d.Lock("p", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Lock("p", false); !errors.Is(err, ErrLocked) {
		t.Fatal(err)
	}
	other, err := d.Lock("q", false)
	if err != nil {
		t.Fatal(err)
	}
	other()
	unlock()
	again, err := d.Lock("p", false)
	if err != nil {
		t.Fatal(err)
	}
	again()
}
