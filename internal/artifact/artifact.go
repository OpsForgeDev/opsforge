// Package artifact stores content-addressed records: plans, summaries and build
// records. The directory is user-writable, so a stored record proves nothing by
// itself; the audit log says which step produced it.
package artifact

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"

	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/strictjson"
)

var reSHA = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Store is artifacts/<sha256>.
type Store struct{ Dir *state.Dir }

// Put saves data and returns its digest.
func (s Store) Put(data []byte) (string, error) {
	sha := operation.Digest(data)
	return sha, s.Dir.Write(data, "artifacts", sha)
}

// Get returns the content only if it still matches its name.
func (s Store) Get(sha string) ([]byte, error) {
	if !reSHA.MatchString(sha) {
		return nil, errors.New("bad reference")
	}
	b, err := s.Dir.Read("artifacts", sha)
	if err != nil {
		return nil, err
	}
	if operation.Digest(b) != sha {
		return nil, errors.New("stored artifact does not match its reference")
	}
	return b, nil
}

// Path returns where a verified artifact is.
func (s Store) Path(sha string) (string, error) {
	if _, err := s.Get(sha); err != nil {
		return "", err
	}
	return s.Dir.Path("artifacts", sha), nil
}

// Adopt moves a finished temporary file into the store.
func (s Store) Adopt(path string) (string, error) {
	if err := os.Chmod(path, 0o600); err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sha, err := s.Put(data)
	if err != nil {
		return "", err
	}
	return sha, os.Remove(path)
}

// PutJSON saves a record.
func (s Store) PutJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return s.Put(b)
}

// GetJSON loads a record strictly.
func (s Store) GetJSON(sha string, v any) error {
	b, err := s.Get(sha)
	if err != nil {
		return err
	}
	return strictjson.Unmarshal(b, v)
}
