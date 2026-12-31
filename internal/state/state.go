// Package state owns the private state directory: locks and atomic writes.
// Anything unexpected is an error. Nothing is repaired.
package state

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"

	"golang.org/x/sys/unix"
)

// MaxFile bounds any record read from the state directory.
const MaxFile = 64 << 20

var (
	ErrNotFound = errors.New("record not found")
	ErrLocked   = errors.New("locked by another process")
)

var subdirs = []string{"projects", "requests", "open", "used", "artifacts", "tmp", "keys"}

// Dir is an opened, verified state directory.
type Dir struct{ Root string }

// DefaultRoot returns the platform state directory.
func DefaultRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "Application Support", "opsforge"), nil
	}
	if x := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "opsforge"), nil
	}
	return filepath.Join(home, ".local", "state", "opsforge"), nil
}

// Open creates the directory tree if missing and verifies ownership and mode.
func Open(root string) (*Dir, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("state directory must be absolute")
	}
	if err := os.MkdirAll(filepath.Dir(root), 0o700); err != nil {
		return nil, err
	}
	for _, p := range append([]string{""}, subdirs...) {
		dir := filepath.Join(root, p)
		if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if err := checkPrivate(dir, true); err != nil {
			return nil, err
		}
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	return &Dir{Root: real}, nil
}

func checkPrivate(path string, dir bool) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if dir != fi.IsDir() || (!dir && !fi.Mode().IsRegular()) {
		return fmt.Errorf("%s: unexpected file type", path)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s: must not be accessible to group or others", path)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Geteuid() {
		return fmt.Errorf("%s: owned by another user", path)
	}
	return nil
}

// Path joins elements under the state root.
func (d *Dir) Path(elem ...string) string {
	return filepath.Join(append([]string{d.Root}, elem...)...)
}

// open opens a private regular file. Links are refused.
func (d *Dir) open(elem ...string) (*os.File, error) {
	path := d.Path(elem...)
	if err := checkPrivate(path, false); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
}

// Read returns a private regular file.
func (d *Dir) Read(elem ...string) ([]byte, error) {
	f, err := d.open(elem...)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxFile+1))
	if err == nil && len(b) > MaxFile {
		err = fmt.Errorf("%s: record too large", f.Name())
	}
	return b, err
}

// ReadTail returns the last n bytes of a private regular file, or all of a
// shorter one, and the size of the file.
func (d *Dir) ReadTail(n int64, elem ...string) ([]byte, int64, error) {
	f, err := d.open(elem...)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	size := fi.Size()
	if size > MaxFile {
		return nil, 0, fmt.Errorf("%s: record too large", f.Name())
	}
	n = min(n, size)
	b := make([]byte, n)
	_, err = io.ReadFull(io.NewSectionReader(f, size-n, n), b)
	return b, size, err
}

// Write replaces a record: temp file, fsync, rename, fsync of the directory.
func (d *Dir) Write(data []byte, elem ...string) error {
	return AtomicWrite(d.Path(elem...), data, 0o600)
}

// AtomicWrite writes data to path so a reader sees the old or the new content.
func AtomicWrite(path string, data []byte, mode fs.FileMode) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Chmod(mode); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	return SyncDir(filepath.Dir(path))
}

// SyncDir makes a directory entry durable.
func SyncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// CreateExclusive creates a marker exactly once; a second call fails with fs.ErrExist.
func (d *Dir) CreateExclusive(data []byte, elem ...string) error {
	path := d.Path(elem...)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err // the marker stays: a half-written marker still blocks reuse
	}
	return SyncDir(filepath.Dir(path))
}

// Lock takes an exclusive flock on name. With wait false it returns ErrLocked
// when held. The returned function releases the lock.
func (d *Dir) Lock(name string, wait bool) (func(), error) {
	f, err := os.OpenFile(d.Path(name+".lock"), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	how := unix.LOCK_EX
	if !wait {
		how |= unix.LOCK_NB
	}
	for {
		err = unix.Flock(int(f.Fd()), how)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}
