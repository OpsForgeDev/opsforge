// Package changeset validates, reviews and applies file changes inside a
// project root. Links and special files are refused.
package changeset

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

const (
	MaxFiles     = 50
	MaxFileBytes = 256 << 10
	MaxBytes     = 1 << 20
)

// Input is what a proposer sends.
type Input struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// File is one reviewed change. Original is the digest of the content being
// replaced, empty for a new file. The engine computes it, not the proposer.
type File struct {
	Path     string `json:"path"`
	Original string `json:"original"`
	Content  string `json:"content"`
}

// ErrNothing is returned for a change set that would change no file.
var ErrNothing = errors.New("nothing to change: every file already has this content")

// Unchanged reports that the proposed content is what the file already holds.
// It relies on Original, which the engine computed from the file.
func (f File) Unchanged() bool {
	return f.Original != "" && f.Original == operation.Digest([]byte(f.Content))
}

var refused = []string{".git", ".terraform", "terraform.tfstate", "terraform.tfstate.backup", "terraform.tfstate.d",
	".terraform.tfstate.lock.info"}

// flagged paths change how an assistant or CI behaves.
var flaggedNames = []string{
	// assistants
	".claude", ".clinerules", ".codex", ".cursor", ".cursorrules", ".mcp.json", ".windsurf", ".windsurfrules",
	"agents.md", "agents.override.md", "claude.local.md", "claude.md", "gemini.md",
	// editor and shell
	".devcontainer", ".envrc", ".idea", ".mise.toml", ".vscode", ".zed", "flake.nix", "mise.toml",
	// build and CI
	".circleci", ".github", ".gitlab", ".gitlab-ci.yml", ".husky", ".pre-commit-config.yaml", ".travis.yml",
	"azure-pipelines.yml", "bitbucket-pipelines.yml", "gnumakefile", "jenkinsfile", "justfile", "makefile",
	"package.json", "taskfile.yaml", "taskfile.yml",
	// Git
	".gitattributes", ".gitmodules",
}

// Flagged reports whether a change deserves a second look.
func Flagged(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if low := strings.ToLower(part); slices.Contains(flaggedNames, low) || strings.HasSuffix(low, ".mk") ||
			strings.HasSuffix(low, ".code-workspace") {
			return true
		}
	}
	return false
}

func checkPath(p string) error {
	if p == "" || len(p) > 512 || !fs.ValidPath(p) || p == "." || path.Clean(p) != p ||
		strings.Contains(p, `\`) || operation.Escape(p) != p {
		return errors.New("path must be a clean relative path without non-printing characters")
	}
	// A case-insensitive filesystem treats some other letters and ligatures as
	// ASCII ones, so only ASCII names can be compared reliably.
	if strings.IndexFunc(p, func(r rune) bool { return r > unicode.MaxASCII }) >= 0 {
		return errors.New("only ASCII paths can be changed")
	}
	for _, part := range strings.Split(p, "/") {
		// Writing here would plant code that a later tool runs unreviewed, or
		// replace state.
		if low := strings.ToLower(part); slices.Contains(refused, low) || strings.HasSuffix(low, ".tfstate") ||
			strings.Contains(low, ".tfstate.") {
			return fmt.Errorf("changes to %s are refused", strings.ToLower(part))
		}
	}
	return nil
}

// Validate checks format and limits without reading the project.
func Validate(in []Input) error {
	if len(in) == 0 || len(in) > MaxFiles {
		return fmt.Errorf("a change set has 1 to %d files", MaxFiles)
	}
	total := 0
	var seen []string
	for i, f := range in {
		if err := checkPath(f.Path); err != nil {
			return fmt.Errorf("file %d: %w", i+1, err)
		}
		for _, s := range seen {
			a, b := strings.ToLower(f.Path), strings.ToLower(s)
			if a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/") {
				return fmt.Errorf("file %d: path repeats or nests another", i+1)
			}
		}
		seen = append(seen, f.Path)
		if len(f.Content) > MaxFileBytes {
			return fmt.Errorf("file %d: larger than %d bytes", i+1, MaxFileBytes)
		}
		if !utf8.ValidString(f.Content) || strings.ContainsRune(f.Content, 0) {
			return fmt.Errorf("file %d: only text files can be reviewed", i+1)
		}
		total += len(f.Content)
	}
	if total > MaxBytes {
		return fmt.Errorf("change set larger than %d bytes", MaxBytes)
	}
	return nil
}

// current reads a file inside root. exists is false for a missing file.
func current(root *os.Root, p string) (data []byte, mode fs.FileMode, exists bool, err error) {
	parts := strings.Split(p, "/")
	for i := range parts {
		sub := strings.Join(parts[:i+1], "/")
		fi, err := root.Lstat(sub)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, 0o644, false, nil
		}
		if err != nil {
			return nil, 0, false, err
		}
		last := i == len(parts)-1
		if fi.Mode()&fs.ModeSymlink != 0 || last && !fi.Mode().IsRegular() || !last && !fi.IsDir() {
			return nil, 0, false, fmt.Errorf("%s: links and special files are refused", p)
		}
		if last {
			if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Nlink > 1 {
				return nil, 0, false, fmt.Errorf("%s: hard-linked files are refused", p)
			}
			mode = fi.Mode().Perm()
		}
	}
	f, err := root.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, 0, false, err
	}
	defer f.Close()
	data, err = io.ReadAll(io.LimitReader(f, MaxFileBytes*4+1))
	if err == nil && len(data) > MaxFileBytes*4 {
		err = fmt.Errorf("%s: existing file too large to review", p)
	}
	return data, mode, true, err
}

// Prepare records the digest of every original.
func Prepare(rootDir string, in []Input) ([]File, error) {
	if err := Validate(in); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	out := make([]File, len(in))
	for i, f := range in {
		data, _, exists, err := current(root, f.Path)
		if err != nil {
			return nil, err
		}
		out[i] = File{Path: f.Path, Content: f.Content}
		if exists {
			out[i].Original = operation.Digest(data)
		}
	}
	return out, nil
}

// Originals returns the current content of each file. It fails if any differs
// from what was recorded, or if nothing is left to change.
func Originals(rootDir string, files []File) ([]string, error) {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	out := make([]string, len(files))
	var changed error
	nothing := true
	for i, f := range files {
		if err := checkPath(f.Path); err != nil {
			return nil, err
		}
		data, _, exists, err := current(root, f.Path)
		if err != nil {
			return nil, err
		}
		if changed == nil && (exists != (f.Original != "") || exists && operation.Digest(data) != f.Original) {
			changed = fmt.Errorf("%s changed since the proposal", f.Path)
		}
		nothing = nothing && exists && string(data) == f.Content
		out[i] = string(data)
	}
	// Said first: the files may have been given this content by other means.
	if nothing {
		return nil, ErrNothing
	}
	if changed != nil {
		return nil, changed
	}
	return out, nil
}

// Apply checks every original first, then writes each file atomically. On a
// partial failure it returns the files already written.
func Apply(rootDir string, files []File) (written []string, err error) {
	if _, err := Originals(rootDir, files); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, f := range files {
		if f.Unchanged() {
			continue
		}
		if err := writeOne(root, f); err != nil {
			return written, fmt.Errorf("%s: %w", f.Path, err)
		}
		written = append(written, f.Path)
	}
	return written, nil
}

func writeOne(root *os.Root, f File) (err error) {
	// Checked again per file: an earlier write takes time.
	data, mode, exists, err := current(root, f.Path)
	if err != nil {
		return err
	}
	if exists != (f.Original != "") || exists && operation.Digest(data) != f.Original {
		return errors.New("changed while applying")
	}
	dir := path.Dir(f.Path)
	if dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := path.Join(dir, ".opsforge-tmp-"+operation.Digest([]byte(f.Path))[:16])
	out, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() {
		out.Close()
		if err != nil {
			root.Remove(tmp)
		}
	}()
	if _, err = out.WriteString(f.Content); err != nil {
		return err
	}
	if err = out.Chmod(mode); err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	if err = root.Rename(tmp, f.Path); err != nil {
		return err
	}
	d, err := root.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
