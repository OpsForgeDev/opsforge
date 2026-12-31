// Package signer is the root side of Linux approval. It renders what it
// receives, asks, and signs its digest. It never executes anything.
package signer

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/approval"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/trust"
)

// Signer holds the root-owned locations. UID is the user who ran sudo.
type Signer struct {
	KeyDir    string
	Approvers string
	UID       int
	Trust     trust.Policy
	Now       func() time.Time
}

func (s Signer) keyPath() string { return filepath.Join(s.KeyDir, strconv.Itoa(s.UID)+".key") }

func (s Signer) key() (*ecdsa.PrivateKey, approval.Key, error) {
	var none approval.Key
	path := s.keyPath()
	if err := s.Trust.Check(path); err != nil {
		return nil, none, fmt.Errorf("no usable approver key: %w", err)
	}
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode().Perm()&0o077 != 0 {
		return nil, none, errors.New("approver key must be readable by root only")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, none, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, none, errors.New("approver key is unreadable")
	}
	priv, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		return nil, none, errors.New("approver key is unreadable")
	}
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, none, err
	}
	k, err := approval.NewKey(der)
	return priv, k, err
}

// Sign shows the operation on out and signs it only after ask returns "yes". ask
// drops what was typed before, then shows the question: an answer to a question that
// is on screen is never dropped.
func (s Signer) Sign(opBytes []byte, out io.Writer, ask func(question string) (string, error)) ([]byte, error) {
	op, err := operation.Parse(opBytes)
	if err != nil {
		return nil, err
	}
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	if t := now().Unix(); t >= op.Expires || t < op.Issued {
		return nil, errors.New("operation has expired")
	}
	priv, _, err := s.key()
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(out, "\nOpsForge signer: you are about to approve:\n%s\n", op.Render())
	answer, err := ask("Type yes to sign: ")
	if err != nil || strings.TrimSpace(answer) != "yes" {
		return nil, errors.New("not confirmed")
	}
	if now().Unix() >= op.Expires {
		return nil, errors.New("operation has expired")
	}
	d := sha256.Sum256(opBytes)
	return ecdsa.SignASN1(rand.Reader, priv, d[:])
}

// Create generates this user's key. It never overwrites one.
func (s Signer) Create() (approval.Key, error) {
	var none approval.Key
	// The parent holds the public approvers file, which the user must read; only
	// the key directory is private.
	if err := publicDir(filepath.Dir(s.KeyDir)); err != nil {
		return none, err
	}
	if err := os.Mkdir(s.KeyDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return none, err
	}
	if err := s.Trust.Check(s.KeyDir); err != nil {
		return none, err
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return none, err
	}
	der, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return none, err
	}
	f, err := os.OpenFile(s.keyPath(), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return none, errors.New("a key already exists; remove it first")
	}
	if err != nil {
		return none, err
	}
	defer f.Close()
	if err := pem.Encode(f, &pem.Block{Type: "EC PRIVATE KEY", Bytes: der}); err != nil {
		return none, err
	}
	if err := f.Sync(); err != nil {
		return none, err
	}
	_, k, err := s.key()
	return k, err
}

// Enroll adds this user's public key to the approvers file.
func (s Signer) Enroll() (approval.Key, error) {
	_, k, err := s.key()
	if err != nil {
		return k, err
	}
	keys, err := approval.Load(s.Approvers, s.Trust)
	if err != nil {
		return k, err
	}
	if slices.ContainsFunc(keys, func(o approval.Key) bool { return o.ID == k.ID }) {
		return k, nil
	}
	return k, s.save(append(keys, k))
}

// Remove unenrolls a key and deletes it if it is this user's.
func (s Signer) Remove(id string) error {
	keys, err := approval.Load(s.Approvers, s.Trust)
	if err != nil {
		return err
	}
	rest := slices.DeleteFunc(slices.Clone(keys), func(k approval.Key) bool { return k.ID == id })
	_, mine, kerr := s.key()
	own := kerr == nil && mine.ID == id
	if len(rest) == len(keys) && !own {
		return errors.New("no such approver")
	}
	if err := s.save(rest); err != nil {
		return err
	}
	if own {
		return os.Remove(s.keyPath())
	}
	return nil
}

func (s Signer) save(keys []approval.Key) error {
	dir := filepath.Dir(s.Approvers)
	if err := publicDir(dir); err != nil {
		return err
	}
	if err := s.Trust.Check(dir); err != nil {
		return err
	}
	data, err := approval.FormatKeys(keys)
	if err != nil {
		return err
	}
	return state.AtomicWrite(s.Approvers, data, 0o644)
}

// publicDir creates a directory everyone can read, whatever the umask.
func publicDir(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	return os.Chmod(path, 0o755)
}
