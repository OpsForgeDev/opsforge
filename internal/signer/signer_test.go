package signer

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/approval"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/trust"
)

func TestSigner(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	os.Chmod(base, 0o755)
	s := Signer{KeyDir: base + "/etc/keys", Approvers: base + "/etc/approvers", UID: 1000,
		Trust: trust.Policy{UID: uint32(os.Getuid()), Base: base}, Now: func() time.Time { return time.Unix(1000, 0) }}
	k, err := s.Create()
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{base + "/etc": 0o755, s.KeyDir: 0o700, s.keyPath(): 0o600} {
		fi, err := os.Stat(path)
		if err != nil || fi.Mode().Perm() != want {
			t.Fatal(path, fi.Mode().Perm(), err)
		}
	}
	if _, err := s.Create(); err == nil {
		t.Fatal("overwrote a key")
	}
	if _, err := s.Enroll(); err != nil {
		t.Fatal(err)
	}
	keys, err := approval.Load(s.Approvers, s.Trust)
	if err != nil || len(keys) != 1 || keys[0].ID != k.ID {
		t.Fatal(keys, err)
	}
	op := &operation.Operation{Format: 1, RequestID: "r", Name: "x", Class: 4, Nonce: "n", Issued: 1000, Expires: 1300,
		Argv: []string{"\x1b[8m"}}
	b, _ := op.Encode()
	yes := func(string) (string, error) { return "yes\n", nil }
	var shown bytes.Buffer
	sig, err := s.Sign(b, &shown, yes)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := approval.Verify(b, sig, keys, s.Now()); err != nil {
		t.Fatal(err)
	}
	// The question goes through ask, which drops earlier input before showing it.
	if strings.Contains(shown.String(), "Type yes") {
		t.Fatal("the question is shown before earlier input is dropped")
	}
	if strings.Contains(shown.String(), "\x1b") {
		t.Fatal("unescaped render")
	}
	for name, f := range map[string]func() ([]byte, error){
		"not confirmed": func() ([]byte, error) { return s.Sign(b, &shown, func(string) (string, error) { return "y", nil }) },
		"not canonical": func() ([]byte, error) { return s.Sign(append([]byte(" "), b...), &shown, yes) },
		"expired": func() ([]byte, error) {
			late := s
			late.Now = func() time.Time { return time.Unix(1300, 0) }
			return late.Sign(b, &shown, yes)
		},
		"other user": func() ([]byte, error) {
			o := s
			o.UID = 1001
			return o.Sign(b, &shown, yes)
		},
		// S10: a key others can read or replace is not used.
		"loose key": func() ([]byte, error) {
			os.Chmod(s.keyPath(), 0o644)
			defer os.Chmod(s.keyPath(), 0o600)
			return s.Sign(b, &shown, yes)
		},
		"loose key dir": func() ([]byte, error) {
			os.Chmod(s.KeyDir, 0o777)
			defer os.Chmod(s.KeyDir, 0o700)
			return s.Sign(b, &shown, yes)
		},
	} {
		if _, err := f(); err == nil {
			t.Errorf("signed: %s", name)
		}
	}
	if err := s.Remove(k.ID); err != nil {
		t.Fatal(err)
	}
	if keys, _ := approval.Load(s.Approvers, s.Trust); len(keys) != 0 {
		t.Fatal("still enrolled")
	}
}
