package request

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/state"
)

func store(t *testing.T) (Store, *time.Time) {
	t.Helper()
	d, err := state.Open(filepath.Join(t.TempDir(), "s"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1000, 0)
	return Store{Dir: d, Now: func() time.Time { return now }}, &now
}

func none(*Request) error { return nil }

func create(t *testing.T, s Store) *Request {
	t.Helper()
	r := &Request{Operation: "x"}
	if err := s.Create(r, none); err != nil {
		t.Fatal(err)
	}
	return r
}

// Every pair of states: only the listed transitions happen.
func TestStateMachine(t *testing.T) {
	all := []Status{Pending, Approved, Running, Applied, Failed, Unknown, Rejected, Cancelled, Expired}
	allowed := map[Status][]Status{
		Pending:  {Approved, Rejected, Cancelled, Expired},
		Approved: {Running, Failed, Unknown},
		Running:  {Applied, Failed, Unknown},
	}
	for _, from := range all {
		for _, to := range all {
			s, _ := store(t)
			r := create(t, s)
			r.Status = from
			if err := s.save(r); err != nil {
				t.Fatal(err)
			}
			_, err := s.Transition(r.ID, from, to, nil)
			if ok := slices.Contains(allowed[from], to); ok != (err == nil) {
				t.Errorf("%s -> %s: %v", from, to, err)
			}
		}
	}
}

func TestTransitionOnce(t *testing.T) {
	s, _ := store(t)
	r := create(t, s)
	var wg sync.WaitGroup
	results := make(chan error, 10)
	for range 10 {
		wg.Go(func() {
			_, err := s.Transition(r.ID, Pending, Approved, nil)
			results <- err
		})
	}
	wg.Wait()
	won := 0
	for range 10 {
		if <-results == nil {
			won++
		}
	}
	if won != 1 {
		t.Fatal(won)
	}
}

// If the record callback fails, nothing is saved or changed.
func TestCallbackFailureChangesNothing(t *testing.T) {
	s, _ := store(t)
	boom := errors.New("boom")
	if err := s.Create(&Request{}, func(*Request) error { return boom }); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if all, _ := s.List(); len(all) != 0 {
		t.Fatal("saved", len(all))
	}
	r := create(t, s)
	if _, err := s.Transition(r.ID, Pending, Approved, func(*Request) error { return boom }); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if got, _ := s.Get(r.ID); got.Status != Pending {
		t.Fatal(got.Status)
	}
}

func TestExpiryAndLimit(t *testing.T) {
	s, now := store(t)
	r := create(t, s)
	for range MaxPending - 1 {
		create(t, s)
	}
	if err := s.Create(&Request{}, none); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	*now = now.Add(Lifetime - time.Second)
	if got, _ := s.Get(r.ID); got.Status != Pending {
		t.Fatal(got.Status)
	}
	*now = now.Add(time.Second)
	if got, _ := s.Get(r.ID); got.Status != Expired {
		t.Fatal(got.Status)
	}
	if _, err := s.Transition(r.ID, Pending, Approved, nil); !errors.Is(err, ErrState) {
		t.Fatal("approved an expired request", err)
	}
	create(t, s) // expired requests free the queue
}

func TestPublicStatus(t *testing.T) {
	want := map[Status]string{Pending: "pending", Approved: "pending", Running: "pending", Applied: "applied",
		Expired: "expired", Failed: "closed", Unknown: "closed", Rejected: "closed", Cancelled: "closed"}
	for s, w := range want {
		if got := (&Request{Status: s}).Public(); got != w {
			t.Errorf("%s shows as %s", s, got)
		}
	}
}

// Bad identifiers and unreadable records stop the operation.
func TestBadRecords(t *testing.T) {
	s, _ := store(t)
	for _, id := range []string{"", "../x", "A0000000000000000000000000000000"} {
		if _, err := s.Get(id); !errors.Is(err, state.ErrNotFound) {
			t.Errorf("%q: %v", id, err)
		}
	}
	r := create(t, s)
	path := s.Dir.Path("requests", r.ID+".json")
	good, _ := os.ReadFile(path)
	for _, bad := range []string{"{", `{"id":"other"}`, `{"extra":1,` + string(good[1:])} {
		os.WriteFile(path, []byte(bad), 0o600)
		if _, err := s.Get(r.ID); err == nil {
			t.Errorf("accepted %.20s", bad)
		}
		if _, err := s.List(); err == nil {
			t.Errorf("listed with %.20s", bad)
		}
		if err := s.Create(&Request{}, none); err == nil {
			t.Error("created beside an unreadable record")
		}
	}
}
