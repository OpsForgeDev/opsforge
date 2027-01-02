// Package execution identifies tools, builds the child environment and runs
// argument lists. There is no shell anywhere. Only the approver imports it.
package execution

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

const (
	maxCapture   = 32 << 20
	maxTreeFiles = 50_000
	maxTreeBytes = 2 << 30
)

// Host is what the engine takes from its own environment.
type Host struct {
	Path string
	Home string
	// Docker is the home of docker in protected mode, usually DockerHome.
	Docker string
	// DockerPlugins are the system's plugin folders, usually DockerPlugins.
	DockerPlugins []string
	// SSHAgent is the socket of the person's ssh agent, for Ansible only, or "".
	SSHAgent string
}

// For returns what one tool gets of it. In protected mode the tools that start
// other programs by name find those of the system only, and docker does not see
// the person's home folder.
func (h Host) For(tool, safePath string, protected bool) (Host, string) {
	if !protected || tool == "terraform" {
		return h, safePath
	}
	if tool == "docker" {
		h.Home = h.Docker
	}
	return h, SystemPath
}

func inside(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// SafePath drops empty and relative PATH entries and entries inside any of the
// excluded directories, so a project cannot plant a binary.
func SafePath(path string, exclude ...string) string {
	var out []string
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			continue
		}
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		if !slices.ContainsFunc(exclude, func(x string) bool { return inside(x, real) || inside(x, dir) }) {
			out = append(out, dir)
		}
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

// Find resolves a tool name on a safe PATH to its real file.
func Find(name, safePath string, exclude ...string) (string, error) {
	for _, dir := range filepath.SplitList(safePath) {
		p := filepath.Join(dir, name)
		fi, err := os.Stat(p)
		if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o111 == 0 {
			continue
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			return "", err
		}
		for _, x := range exclude {
			if inside(x, real) {
				return "", fmt.Errorf("%s resolves inside the project", name)
			}
		}
		return real, nil
	}
	return "", fmt.Errorf("%s was not found on PATH", name)
}

// HashFile returns the SHA-256 of a regular file.
func HashFile(path string) (string, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Identify binds a tool's path, content and version. Asking the version runs
// the binary, with a minimal environment and update checks off.
func Identify(name, path string, env []string) (operation.Tool, error) {
	sha, err := HashFile(path)
	if err != nil {
		return operation.Tool{}, err
	}
	args := []string{"--version"}
	switch name {
	case "terraform":
		args = []string{"version", "-json"}
	case "kubectl":
		args = []string{"version", "--client", "-o", "json"}
	case "helm":
		args = []string{"version", "--short"}
	}
	out, err := Output(path, args, "/", append(slices.Clone(env), "CHECKPOINT_DISABLE=1"))
	if err != nil {
		return operation.Tool{}, fmt.Errorf("cannot read the version of %s", path)
	}
	version, _, _ := strings.Cut(string(out), "\n")
	switch name {
	case "kubectl":
		var v struct {
			Client struct {
				Version string `json:"gitVersion"`
			} `json:"clientVersion"`
		}
		if err := json.Unmarshal(out, &v); err != nil || v.Client.Version == "" {
			return operation.Tool{}, errors.New("unexpected output from kubectl version --client -o json")
		}
		version = v.Client.Version
	case "terraform":
		var v struct {
			Version string `json:"terraform_version"`
		}
		if err := json.Unmarshal(out, &v); err != nil || v.Version == "" {
			return operation.Tool{}, errors.New("unexpected output from terraform version -json")
		}
		version = v.Version
	}
	return operation.Tool{Path: path, SHA256: sha, Version: strings.TrimSpace(version)}, nil
}

// Env is the whole child environment: PATH, HOME and the target variables.
func Env(h Host, safePath string, vars []operation.KV) []string {
	env := []string{"PATH=" + safePath, "HOME=" + h.Home}
	for _, kv := range vars {
		env = append(env, kv.Name+"="+kv.Value)
	}
	slices.Sort(env)
	return env
}

// EnvDigests binds names and values without showing values.
func EnvDigests(env []string) []operation.KV {
	out := make([]operation.KV, len(env))
	for i, e := range env {
		name, value, _ := strings.Cut(e, "=")
		out[i] = operation.KV{Name: name, Value: operation.Digest([]byte(value))}
	}
	return out
}

type limited struct {
	buf bytes.Buffer
}

func (l *limited) Write(p []byte) (int, error) {
	if l.buf.Len()+len(p) > maxCapture {
		return 0, errors.New("tool output too large")
	}
	return l.buf.Write(p)
}

// Output runs a tool and captures stdout. stderr is discarded.
func Output(path string, args []string, dir string, env []string) ([]byte, error) {
	cmd := exec.Command(path, args...)
	cmd.Dir, cmd.Env = dir, env
	var out limited
	cmd.Stdout = &out
	err := cmd.Run()
	return out.buf.Bytes(), err
}

// Run runs a tool on the person's terminal. With capture, stdout is returned
// instead of shown. Ctrl-C reaches the child through the terminal; the parent
// stays alive to record the outcome.
func Run(path string, args []string, dir string, env []string, capture bool, stdout, stderr io.Writer) ([]byte, error) {
	cmd := exec.Command(path, args...)
	cmd.Dir, cmd.Env = dir, env
	var out limited
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if capture {
		cmd.Stdout = &out
	}
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(sigs)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case s := <-sigs:
				if s != syscall.SIGINT {
					cmd.Process.Signal(s)
				}
			case <-done:
				return
			}
		}
	}()
	err := cmd.Wait()
	return out.buf.Bytes(), err
}

// Tree digests every file under root/rel. skip decides which relative paths are
// left out. Links and special files are refused.
func Tree(rootDir, rel string, skip func(path string, dir bool) bool) (string, int, error) {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return "", 0, err
	}
	defer root.Close()
	h := sha256.New()
	files, total := 0, int64(0)
	err = fs.WalkDir(root.FS(), rel, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != rel && skip != nil && skip(p, d.IsDir()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s: links and special files are refused", p)
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		files++
		if total += fi.Size(); files > maxTreeFiles || total > maxTreeBytes {
			return errors.New("too many or too large files to bind to an approval")
		}
		f, err := root.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		one := sha256.New()
		if _, err := io.Copy(one, f); err != nil {
			return err
		}
		fmt.Fprintf(h, "%q %o %x\n", p, fi.Mode().Perm()&0o111, one.Sum(nil))
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), files, nil
}

// CheckSkipped refuses configuration in a folder that skip leaves out of the
// tree digest: a module could be sourced from it and changed after the review.
func CheckSkipped(rootDir string, skip func(string, bool) bool) error {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return err
	}
	defer root.Close()
	refuse := func(p string) error {
		return fmt.Errorf("%s: a folder left out of the approval may not hold Terraform configuration", p)
	}
	unbound := func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir():
			return nil
		case configName(p):
			return refuse(p)
		case d.Type()&fs.ModeSymlink != 0:
			// A link to a folder, such as a provider cache, must lead to none.
			full := filepath.Join(rootDir, p)
			if fi, err := os.Stat(full); err == nil && fi.IsDir() && !binariesOnly(full) {
				return refuse(p)
			}
		}
		return nil
	}
	return fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == "." || !skip(p, true) {
			return err
		}
		if err := fs.WalkDir(root.FS(), p, unbound); err != nil {
			return err
		}
		return fs.SkipDir
	})
}

// TerraformSkip leaves out only what Terraform and git write, at the places
// they write them for the working directory work: the project's .git (and those
// inside fetched modules), work's provider binaries (checked against the lock
// file) and work's state, which apply changes. The same names anywhere else are
// bound: a configuration could read them.
func TerraformSkip(work string) func(string, bool) bool {
	return func(p string, dir bool) bool {
		if dir {
			return p == ".git" || path.Base(p) == ".git" && strings.Contains("/"+p, "/.terraform/modules/") ||
				p == path.Join(work, ".terraform/providers")
		}
		switch p {
		case path.Join(work, "terraform.tfstate"), path.Join(work, "terraform.tfstate.backup"),
			path.Join(work, ".terraform.tfstate.lock.info"):
			return true
		}
		ws, ok := strings.CutPrefix(p, path.Join(work, "terraform.tfstate.d")+"/")
		if !ok {
			return false
		}
		_, name, ok := strings.Cut(ws, "/")
		return ok && (name == "terraform.tfstate" || name == "terraform.tfstate.backup")
	}
}
