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
	"strconv"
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
	reMark   = regexp.MustCompile(`^([0-9a-f]{32})\.(run|[0-9]{1,19})$`)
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
//
// Records are never deleted, so reading them all takes longer the more an
// assistant has proposed. The empty files in open/ name the requests that are
// not closed: <id>.<expiry> one that waits, <id>.run one that was approved and
// has no outcome. Creating and recovering read those names instead.
//
// Only Create and Transition take the queue lock. A record is replaced in one
// step, so reading one needs no lock, and a change always starts from the status
// that Transition finds.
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

func waiting(r *Request) string { return fmt.Sprintf("%s.%d", r.ID, r.Expires) }
func running(id string) string  { return id + ".run" }

// mark adds a name to open/. One that a crash left there is as good.
func (s Store) mark(name string) error {
	err := s.Dir.CreateExclusive(nil, "open", name)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	return err
}

// unmark removes a name. One that stays does no harm: a waiting one counts until
// it expires, and Active drops one whose request has closed.
func (s Store) unmark(name string) { os.Remove(s.Dir.Path("open", name)) }

// marks lists open/: the expiry of each waiting request, and the running ones.
func (s Store) marks() (wait map[string]int64, run []string, err error) {
	entries, err := os.ReadDir(s.Dir.Path("open"))
	if err != nil {
		return nil, nil, err
	}
	wait = map[string]int64{}
	for _, e := range entries {
		m := reMark.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		if m[2] == "run" {
			run = append(run, m[1])
		} else if wait[e.Name()], err = strconv.ParseInt(m[2], 10, 64); err != nil {
			return nil, nil, err
		}
	}
	return wait, run, nil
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

// List returns all requests, newest first.
func (s Store) List() ([]*Request, error) {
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
		if errors.Is(err, state.ErrNotFound) {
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
		now := s.now()
		wait, _, err := s.marks()
		if err != nil {
			return err
		}
		n := 0
		for name, expires := range wait {
			if now.Unix() >= expires {
				s.unmark(name)
			} else {
				n++
			}
		}
		if n >= MaxPending {
			return ErrLimit
		}
		r.ID, r.Status = NewID(), Pending
		r.Created, r.Expires = now.Unix(), now.Add(Lifetime).Unix()
		if r.Params == nil {
			r.Params = []operation.KV{}
		}
		// Marked first: a crash in between leaves a mark that counts until it
		// expires, never a waiting request that does not count.
		if err := s.mark(waiting(r)); err != nil {
			return err
		}
		if err := record(r); err != nil {
			s.unmark(waiting(r))
			return err
		}
		return s.save(r) // if it fails the record may still be there: keep the mark
	})
}

// Get loads one request.
func (s Store) Get(id string) (*Request, error) { return s.load(id) }

// Active returns the requests that were approved and have no outcome. It opens
// no others. It does not know one that a version before 0.0.3 left behind; the
// console's figures and the approval of that request find it.
func (s Store) Active() ([]*Request, error) {
	_, run, err := s.marks()
	if err != nil {
		return nil, err
	}
	var out []*Request
	for _, id := range run {
		r, err := s.load(id)
		switch {
		case errors.Is(err, state.ErrNotFound): // the records were moved away
			s.unmark(running(id))
		case err != nil:
			return nil, err
		case r.Status == Approved || r.Status == Running:
			out = append(out, r)
		case r.Status != Pending: // closed, but a crash came before the mark went
			s.unmark(running(id))
		}
	}
	return out, nil
}

// Bounded returns the records that skip does not name, newest first. It opens
// at most count of them, of size bytes together, or returns ErrBound before it
// opens any. Up to MaxPending records that live names are not counted: the
// engine lets no more wait at once. Those that optional names are opened last,
// the latest written first, and left out where they do not fit.
func (s Store) Bounded(count int, size int64, skip, live, optional map[string]bool) ([]*Request, error) {
	entries, err := os.ReadDir(s.Dir.Path("requests"))
	if err != nil {
		return nil, err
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
			return nil, err
		}
		if optional[id] {
			rest = append(rest, fi)
			continue
		}
		if count, size = count-1, size-fi.Size(); count < 0 || size < 0 {
			return nil, ErrBound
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
	return s.loadAll(ids)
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
		// Marked before it is saved: a crash in between leaves a mark on a
		// waiting request, never an approved one that recovery does not find.
		if to == Approved {
			if err := s.mark(running(id)); err != nil {
				return err
			}
		}
		r.Status = to
		if apply != nil {
			if err := apply(r); err != nil {
				return err
			}
		}
		if err := s.save(r); err != nil {
			return err // the record may still have been replaced: keep the marks
		}
		if from == Pending {
			s.unmark(waiting(r))
		} else if len(next[to]) == 0 {
			s.unmark(running(id))
		}
		return nil
	})
	return r, err
}
