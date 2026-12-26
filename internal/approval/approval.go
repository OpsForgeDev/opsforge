// Package approval holds the enrolled approver keys, verifies signatures and
// makes each approval single use.
package approval

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/trust"
)

// DefaultPath is the root-owned list of enrolled approvers.
const DefaultPath = "/etc/opsforge/approvers"

const header = "opsforge-approvers v1"

var reNonce = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Key is one enrolled approver.
type Key struct {
	ID     string
	Public *ecdsa.PublicKey
}

// NewKey validates a public key and derives its identifier.
func NewKey(der []byte) (Key, error) {
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return Key{}, err
	}
	ec, ok := pub.(*ecdsa.PublicKey)
	if !ok || ec.Curve != elliptic.P256() {
		return Key{}, errors.New("approver key must be ECDSA P-256")
	}
	return Key{ID: operation.Digest(der)[:16], Public: ec}, nil
}

// ParsePEM reads a PEM public key.
func ParsePEM(data []byte) (Key, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return Key{}, errors.New("not a PEM public key")
	}
	return NewKey(block.Bytes)
}

// ParseKeys reads the approvers file.
func ParseKeys(data []byte) ([]Key, error) {
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) == 0 || lines[0] != header {
		return nil, errors.New("approvers file has an unknown format; move it aside before enrolling")
	}
	var keys []Key
	for _, l := range lines[1:] {
		id, b64, ok := strings.Cut(l, " ")
		der, err := base64.StdEncoding.DecodeString(b64)
		if !ok || err != nil {
			return nil, errors.New("approvers file has a bad line")
		}
		k, err := NewKey(der)
		if err != nil || k.ID != id {
			return nil, errors.New("approvers file has a bad key")
		}
		keys = append(keys, k)
	}
	return keys, nil
}

// FormatKeys writes the approvers file.
func FormatKeys(keys []Key) ([]byte, error) {
	var b strings.Builder
	b.WriteString(header + "\n")
	for _, k := range keys {
		der, err := x509.MarshalPKIXPublicKey(k.Public)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "%s %s\n", k.ID, base64.StdEncoding.EncodeToString(der))
	}
	return []byte(b.String()), nil
}

// Load reads the approvers file after checking no unprivileged user can change
// it. A missing file is an empty list.
func Load(path string, t trust.Policy) ([]Key, error) {
	if err := t.Check(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("approvers file is not protected: %w", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseKeys(data)
}

// Verify accepts a signature over an unexpired canonical operation by any
// enrolled key and returns that key's identifier.
func Verify(opBytes, sig []byte, keys []Key, now time.Time) (string, error) {
	op, err := operation.Parse(opBytes)
	if err != nil {
		return "", err
	}
	if now.Unix() >= op.Expires || now.Unix() < op.Issued {
		return "", errors.New("approval has expired")
	}
	digest := sha256.Sum256(opBytes)
	for _, k := range keys {
		if ecdsa.VerifyASN1(k.Public, digest[:], sig) {
			return k.ID, nil
		}
	}
	return "", errors.New("signature does not match an enrolled approver")
}

// Consume uses up a nonce. The second call for one nonce fails.
func Consume(dir *state.Dir, nonce string) error {
	if !reNonce.MatchString(nonce) {
		return errors.New("bad nonce")
	}
	err := dir.CreateExclusive(nil, "used", nonce)
	if errors.Is(err, fs.ErrExist) {
		return errors.New("approval was already used")
	}
	return err
}
