package approval

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/trust"
)

func newKey(t *testing.T) (*ecdsa.PrivateKey, Key) {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	k, err := NewKey(der)
	if err != nil {
		t.Fatal(err)
	}
	return priv, k
}

// S2: a signature covers one operation and stops working when it expires.
func TestS2Verify(t *testing.T) {
	priv, key := newKey(t)
	_, other := newKey(t)
	now := time.Unix(1000, 0)
	op := &operation.Operation{Format: 1, RequestID: "r", Name: "x", Class: 2, Nonce: "n", Issued: 1000, Expires: 1300}
	b, _ := op.Encode()
	d := sha256.Sum256(b)
	sig, _ := ecdsa.SignASN1(rand.Reader, priv, d[:])
	if id, err := Verify(b, sig, []Key{other, key}, now); err != nil || id != key.ID {
		t.Fatal(id, err)
	}
	changed := []byte(strings.Replace(string(b), `"class":2`, `"class":4`, 1))
	cases := map[string]error{}
	_, cases["changed operation"] = Verify(changed, sig, []Key{key}, now)
	_, cases["not enrolled"] = Verify(b, sig, []Key{other}, now)
	_, cases["no approvers"] = Verify(b, sig, nil, now)
	_, cases["expired"] = Verify(b, sig, []Key{key}, time.Unix(1300, 0))
	_, cases["from the future"] = Verify(b, sig, []Key{key}, time.Unix(999, 0))
	_, cases["garbage"] = Verify(b, []byte("x"), []Key{key}, now)
	for name, err := range cases {
		if err == nil {
			t.Errorf("accepted: %s", name)
		}
	}
}

// S2: single use.
func TestS2Consume(t *testing.T) {
	d, err := state.Open(filepath.Join(t.TempDir(), "s"))
	if err != nil {
		t.Fatal(err)
	}
	n := strings.Repeat("a", 32)
	if err := Consume(d, n); err != nil {
		t.Fatal(err)
	}
	if Consume(d, n) == nil || Consume(d, "../x") == nil {
		t.Fatal("reused or bad nonce accepted")
	}
}

func TestLoad(t *testing.T) {
	_, key := newKey(t)
	base, _ := filepath.EvalSymlinks(t.TempDir())
	p := filepath.Join(base, "approvers")
	pol := trust.Policy{UID: uint32(os.Getuid()), Base: base}
	if k, err := Load(p, pol); err != nil || len(k) != 0 {
		t.Fatal(k, err)
	}
	data, _ := FormatKeys([]Key{key})
	os.WriteFile(p, data, 0o644)
	if k, err := Load(p, pol); err != nil || len(k) != 1 {
		t.Fatal(k, err)
	}
	os.Chmod(p, 0o666)
	if _, err := Load(p, pol); err == nil {
		t.Fatal("loaded a writable approvers file")
	}
	os.Chmod(p, 0o644)
	os.WriteFile(p, []byte("some other format\n"), 0o644)
	if _, err := Load(p, pol); err == nil {
		t.Fatal("accepted a foreign file")
	}
}
