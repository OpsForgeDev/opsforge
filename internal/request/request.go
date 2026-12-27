// Package request stores saved requests and enforces their state machine.
package request

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/strictjson"
)

// Status of a request.
type Status string

const (
	Pending   Status = "pending"
	Approved  Status = "approved"
	Running   Status = "running"
	Applied   Status = "applied"
	Failed    Status = "failed"
	Unknown   Status = "unknown"
	Rejected  Status = "rejected"
	Cancelled Status = "cancelled"
	Expired   Status = "expired"
)

const (
	// Lifetime of a proposal.
	Lifetime = 15 * time.Minute
	// MaxPending requests may wait at once.
	MaxPending = 16
)

var next = map[Status][]Status{
	Pending:  {Approved, Rejected, Cancelled, Expired},
	Approved: {Running, Failed, Unknown},
	Running:  {Applied, Failed, Unknown},
}

var (
	ErrLimit = errors.New("limit: too many requests are waiting")
	ErrBound = errors.New("there are more saved requests than are read for this")
	ErrState = errors.New("request is not in a state that allows this")
	reID     = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// Request is what was asked. It carries no authority: the approver rebuilds the
// operation from current facts.
type Request struct {
	ID          string           `json:"id"`
	ProjectID   string           `json:"project_id"`
	ProjectName string           `json:"project_name"`
	Environment string           `json:"environment"`
	Operation   string           `json:"operation"`
	Params      []operation.KV   `json:"params"`
	Changes     []changeset.File `json:"changes"`
	Status      Status           `json:"status"`
	Reason      string           `json:"reason"`
	Origin      string           `json:"origin"`
	Created     int64            `json:"created"`
	Expires     int64            `json:"expires"`
	Refs        []operation.KV   `json:"refs"`
	Written     []string         `json:"written"`
}

// Public is the only status an assistant sees.
func (r *Request) Public() string {
	switch r.Status {
	case Pending, Applied, Expired:
		return string(r.Status)
	case Approved, Running:
		return string(Pending)
	}
	return "closed"
}

// NewID returns 16 random bytes in hex.
func NewID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Store keeps requests/<id>.json. Now is replaceable for tests.
type Store struct {
	Dir *state.Dir
	Now func() time.Time
}

func (s Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s Store) save(r *Request) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return s.Dir.Write(b, "requests", r.ID+".json")
}

func (s Store) load(id string) (*Request, error) {
	if !reID.MatchString(id) {
		return nil, state.ErrNotFound
	}
	b, err := s.Dir.Read("requests", id+".json")
	if err != nil {
		return nil, err
	}
	var r Request
	if err := strictjson.Unmarshal(b, &r); err != nil || r.ID != id {
		return nil, fmt.Errorf("request record %s is unreadable", id)
	}
	if r.Status == Pending && s.now().Unix() >= r.Expires {
		r.Status = Expired
	}
	return &r, nil
}

func (s Store) list() ([]*Request, error) {
	entries, err := os.ReadDir(s.Dir.Path("requests"))
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if id, ok := strings.CutSuffix(e.Name(), ".json"); ok {
			ids = append(ids, id)
		}
	}
	return s.loadAll(ids)
}

// loadAll loads records, newest first. One that is gone is left out.
func (s Store) loadAll(ids []string) ([]*Request, error) {
	var out []*Request
	for _, id := range ids {
		r, err := s.load(id)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b *Request) int {
		if a.Created != b.Created {
			return int(b.Created - a.Created)
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out, nil
}

func (s Store) locked(f func() error) error {
	unlock, err := s.Dir.Lock("queue", true)
	if err != nil {
		return err
	}
	defer unlock()
	return f()
}

// Create saves a new pending request. record runs under the queue lock before
// the request is written; if it fails nothing is saved.
func (s Store) Create(r *Request, record func(*Request) error) error {
	return s.locked(func() error {
		all, err := s.list()
		if err != nil {
			return err
		}
		n := 0
		for _, o := range all {
			if o.Status == Pending {
				n++
			}
		}
		if n >= MaxPending {
			return ErrLimit
		}
		now := s.now()
		r.ID, r.Status = NewID(), Pending
		r.Created, r.Expires = now.Unix(), now.Add(Lifetime).Unix()
		if r.Params == nil {
			r.Params = []operation.KV{}
		}
		if err := record(r); err != nil {
			return err
		}
		return s.save(r)
	})
}

// Get loads one request.
func (s Store) Get(id string) (r *Request, err error) {
	err = s.locked(func() error { r, err = s.load(id); return err })
	return r, err
}

// List returns all requests, newest first.
func (s Store) List() (out []*Request, err error) {
	err = s.locked(func() error { out, err = s.list(); return err })
	return out, err
}

// Bounded returns the records that skip does not name, newest first. It opens
// at most count of them, of size bytes together, or returns ErrBound before it
// opens any. Up to MaxPending records that live names are not counted: the
// engine lets no more wait at once. Those that optional names are opened last,
// the latest written first, and left out where they do not fit.
func (s Store) Bounded(count int, size int64, skip, live, optional map[string]bool) (out []*Request, err error) {
	err = s.locked(func() error {
		entries, err := os.ReadDir(s.Dir.Path("requests"))
		if err != nil {
			return err
		}
		var ids []string
		var rest []fs.FileInfo
		free := MaxPending
		for _, e := range entries {
			id, ok := strings.CutSuffix(e.Name(), ".json")
			if !ok || skip[id] {
				continue
			}
			if live[id] && free > 0 {
				free--
				ids = append(ids, id)
				continue
			}
			fi, err := e.Info()
			if err != nil {
				return err
			}
			if optional[id] {
				rest = append(rest, fi)
				continue
			}
			if count, size = count-1, size-fi.Size(); count < 0 || size < 0 {
				return ErrBound
			}
			ids = append(ids, id)
		}
		slices.SortFunc(rest, func(a, b fs.FileInfo) int { return b.ModTime().Compare(a.ModTime()) })
		for _, fi := range rest {
			if count > 0 && fi.Size() <= size {
				count, size = count-1, size-fi.Size()
				ids = append(ids, strings.TrimSuffix(fi.Name(), ".json"))
			}
		}
		out, err = s.loadAll(ids)
		return err
	})
	return out, err
}

// Transition moves a request from one status to another under the queue lock.
// apply runs before the record is saved; if it fails nothing changes.
func (s Store) Transition(id string, from, to Status, apply func(*Request) error) (r *Request, err error) {
	err = s.locked(func() error {
		if r, err = s.load(id); err != nil {
			return err
		}
		if r.Status != from || !slices.Contains(next[from], to) {
			return fmt.Errorf("%w (status is %s)", ErrState, r.Status)
		}
		r.Status = to
		if apply != nil {
			if err := apply(r); err != nil {
				return err
			}
		}
		return s.save(r)
	})
	return r, err
}
