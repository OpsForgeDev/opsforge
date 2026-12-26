// Package trust checks that a file cannot be replaced by an unprivileged user.
package trust

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Policy says who must own trusted files. The zero value requires root and
// checks every directory from /. Tests narrow Base and change UID.
type Policy struct {
	UID  uint32
	Base string
}

// Check verifies path and every parent, following symlinks, are owned by the
// trusted user and not writable by group or others.
func (p Policy) Check(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("trusted path must be absolute")
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	// Both the written path (which holds the links) and the target are checked.
	for _, cur := range []string{filepath.Clean(path), real} {
		for {
			if p.Base != "" && !within(p.Base, cur) {
				break
			}
			fi, err := os.Lstat(cur)
			if err != nil {
				return err
			}
			st, ok := fi.Sys().(*syscall.Stat_t)
			if !ok || st.Uid != p.UID && st.Uid != 0 {
				return fmt.Errorf("%s is not owned by the trusted user", cur)
			}
			if fi.Mode()&fs.ModeSymlink == 0 && fi.Mode().Perm()&0o022 != 0 {
				return fmt.Errorf("%s is writable by group or others", cur)
			}
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}
	return nil
}

func within(base, path string) bool {
	rel, err := filepath.Rel(base, path)
	return err == nil && !strings.HasPrefix(rel, "..")
}
