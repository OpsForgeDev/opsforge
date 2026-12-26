// Package signing is the approver's side of the platform signer. Only the
// approver imports it.
package signing

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/approval"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/trust"
)

const (
	// SignerPath is where the root-owned Linux signer must be.
	SignerPath = "/usr/local/libexec/opsforge-signer"
	// HelperName is the macOS Secure Enclave helper.
	HelperName = "opsforge-helper"
	sudoPath   = "/usr/bin/sudo"
)

// Signer signs a canonical operation after proving a person is present.
type Signer interface {
	Sign(opBytes []byte) ([]byte, error)
}

func cleanEnv() []string {
	env := []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
	for _, k := range []string{"HOME", "TERM", "LANG"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// run executes a fixed program on the terminal, capturing stdout.
func run(stdin []byte, path string, args ...string) ([]byte, error) {
	cmd := exec.Command(path, args...)
	cmd.Env = cleanEnv()
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	} else {
		cmd.Stdin = os.Stdin
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, os.Stderr
	err := cmd.Run()
	return out.Bytes(), err
}

// Sudo signs through the root-owned Linux signer.
type Sudo struct{ Trust trust.Policy }

// PasswordlessSudo reports whether sudo would start the signer without asking.
// It runs the exact command used to sign, with no input, non-interactively: if
// the signer itself answers, no password was needed.
func PasswordlessSudo() (bool, error) {
	cmd := exec.Command(sudoPath, "-k", "-n", SignerPath, "sign")
	cmd.Env = cleanEnv()
	out, err := cmd.CombinedOutput()
	if bytes.Contains(out, []byte("opsforge-signer:")) {
		return true, nil
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return false, err
	}
	return false, nil
}

// Sign asks sudo for a password every time (-k).
func (s Sudo) Sign(opBytes []byte) ([]byte, error) {
	if err := s.Trust.Check(SignerPath); err != nil {
		return nil, fmt.Errorf("the signer is not installed as root: %w", err)
	}
	if open, err := PasswordlessSudo(); err != nil {
		return nil, err
	} else if open {
		return nil, errors.New("sudo does not ask for a password (NOPASSWD), so it cannot prove a person approved; approval refused")
	}
	out, err := run(opBytes, sudoPath, "-k", SignerPath, "sign")
	if err != nil {
		return nil, errors.New("the signer did not sign")
	}
	return base64.StdEncoding.DecodeString(strings.TrimSpace(string(out)))
}

// Enclave signs with a Secure Enclave key through the Swift helper.
type Enclave struct {
	Helper string
	Blob   string
}

// Sign shows the system presence prompt.
func (e Enclave) Sign(opBytes []byte) ([]byte, error) {
	out, err := run(opBytes, e.Helper, "sign", e.Blob)
	if err != nil {
		return nil, errors.New("Touch ID signing did not complete")
	}
	return base64.StdEncoding.DecodeString(strings.TrimSpace(string(out)))
}

// Manager creates, enrolls and removes approvers on this platform.
type Manager struct {
	Dir    *state.Dir
	Helper string
	Path   string // approvers file
	Trust  trust.Policy
}

func (m Manager) blob(id string) string { return m.Dir.Path("keys", id+".blob") }

// LocalBlob returns the Secure Enclave key of an enrolled approver.
func (m Manager) LocalBlob() (string, error) {
	keys, err := approval.Load(m.Path, m.Trust)
	if err != nil {
		return "", err
	}
	for _, k := range keys {
		if _, err := os.Stat(m.blob(k.ID)); err == nil {
			return m.blob(k.ID), nil
		}
	}
	return "", errors.New("no enrolled approver on this machine; run `opsforge approver create` then `enroll`")
}

func sudo(stdin []byte, args ...string) error {
	_, err := run(stdin, sudoPath, args...)
	return err
}

// signerAsRoot runs a signer subcommand, only if no one but root can have
// replaced the signer.
func (m Manager) signerAsRoot(args ...string) error {
	if err := m.Trust.Check(SignerPath); err != nil {
		return fmt.Errorf("install the signer as root first: %w", err)
	}
	return sudo(nil, append([]string{"-k", SignerPath}, args...)...)
}

// Create makes a new key. It is not trusted until enrolled.
func (m Manager) Create() (string, error) {
	if runtime.GOOS == "linux" {
		return "", m.signerAsRoot("create")
	}
	tmp := m.Dir.Path("tmp", "new.blob")
	os.Remove(tmp)
	out, err := run(nil, m.Helper, "create", tmp)
	if err != nil {
		return "", errors.New("the helper could not create a Secure Enclave key")
	}
	k, err := approval.ParsePEM(out)
	if err != nil {
		return "", err
	}
	if err := os.Rename(tmp, m.blob(k.ID)); err != nil {
		return "", err
	}
	return k.ID, m.Dir.Write(out, "keys", k.ID+".pub")
}

// Enroll writes the public key to the root-owned approvers file.
func (m Manager) Enroll(id string) error {
	if runtime.GOOS == "linux" {
		return m.signerAsRoot("enroll")
	}
	data, err := m.Dir.Read("keys", filepath.Base(id)+".pub")
	if err != nil {
		return fmt.Errorf("no local key %s", id)
	}
	k, err := approval.ParsePEM(data)
	if err != nil || k.ID != id {
		return errors.New("local public key does not match its name")
	}
	keys, err := approval.Load(m.Path, m.Trust)
	if err != nil {
		return err
	}
	for _, o := range keys {
		if o.ID == id {
			return nil
		}
	}
	return m.write(append(keys, k))
}

// Remove unenrolls an approver.
func (m Manager) Remove(id string) error {
	if runtime.GOOS == "linux" {
		return m.signerAsRoot("remove", id)
	}
	keys, err := approval.Load(m.Path, m.Trust)
	if err != nil {
		return err
	}
	var rest []approval.Key
	for _, k := range keys {
		if k.ID != id {
			rest = append(rest, k)
		}
	}
	if len(rest) == len(keys) {
		return errors.New("no such approver")
	}
	if err := m.write(rest); err != nil {
		return err
	}
	os.Remove(m.blob(filepath.Base(id)))
	os.Remove(m.Dir.Path("keys", filepath.Base(id)+".pub"))
	return nil
}

// write sends the content to sudo tee on stdin, so there is no user-writable
// temporary file that could be swapped before root copies it.
func (m Manager) write(keys []approval.Key) error {
	data, err := approval.FormatKeys(keys)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "sudo is needed to write %s\n", m.Path)
	if err := sudo(nil, "-k", "/usr/bin/install", "-d", "-m", "755", "-o", "root", filepath.Dir(m.Path)); err != nil {
		return err
	}
	// sudo reads the password from the terminal, not from stdin.
	return sudo(data, "-k", "/usr/bin/tee", m.Path)
}
