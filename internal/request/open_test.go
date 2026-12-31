package request

import (
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/state"
)

// soon fails the test if f waits.
func soon(t *testing.T, what string, f func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- f() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("%s: %v", what, err)
		}
	case <-time.After(5 * time.Second):
		t.Errorf("%s waits for the queue lock", what)
	}
}

// M3: a read never waits for another process that holds the queue. Records are
// replaced in one step, so a reader sees the old or the new one.
func TestReadsDoNotWaitForTheQueue(t *testing.T) {
	s, _ := store(t)
	r := create(t, s)
	unlock, err := s.Dir.Lock("queue", true)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	soon(t, "Get", func() error { _, err := s.Get(r.ID); return err })
	soon(t, "List", func() error { _, err := s.List(); return err })
	soon(t, "Bounded", func() error { _, err := s.Bounded(10, 1<<20, nil, nil, nil); return err })
	soon(t, "Active", func() error { _, err := s.Active(); return err })
}

// M3: neither a proposal nor a recovery opens closed requests, however many an
// assistant has left. An unreadable one shows whether it was opened.
func TestClosedRequestsAreNotOpened(t *testing.T) {
	s, _ := store(t)
	closed := create(t, s)
	if _, err := s.Transition(closed.ID, Pending, Cancelled, nil); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(s.Dir.Path("requests", closed.ID+".json"), []byte("{"), 0o600)
	create(t, s)
	if out, err := s.Active(); err != nil || len(out) != 0 {
		t.Fatal(out, err)
	}
	if _, err := s.Get(closed.ID); err == nil {
		t.Fatal("an unreadable record was read")
	}
}

func (s Store) markers(t *testing.T) (names []string) {
	t.Helper()
	entries, err := os.ReadDir(s.Dir.Path("open"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// A request is in Active from its approval to its outcome, and nothing is left
// behind when it closes.
func TestActive(t *testing.T) {
	ends := map[string][]Status{
		"applied": {Approved, Running, Applied}, "failed": {Approved, Running, Failed}, "unknown": {Approved, Running, Unknown},
		"refused": {Approved, Failed}, "rejected": {Rejected}, "cancelled": {Cancelled},
	}
	for name, path := range ends {
		t.Run(name, func(t *testing.T) {
			s, _ := store(t)
			r := create(t, s)
			from := Pending
			for _, to := range path {
				if _, err := s.Transition(r.ID, from, to, nil); err != nil {
					t.Fatal(err)
				}
				from = to
				out, err := s.Active()
				want := to == Approved || to == Running
				if err != nil || (len(out) == 1) != want {
					t.Fatalf("%s: %d active, %v", to, len(out), err)
				}
			}
			if left := s.markers(t); len(left) != 0 {
				t.Fatal("left behind:", left)
			}
		})
	}
}

// What a crash can leave: a mark without its record, or a mark that outlived its
// request. Neither blocks proposals for longer than a request waits, and neither
// is reported as running.
func TestMarksLeftByACrash(t *testing.T) {
	s, now := store(t)
	r := create(t, s)
	if _, err := s.Transition(r.ID, Pending, Cancelled, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.mark(waiting(r)); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{running(r.ID), running(NewID())} {
		if err := s.mark(m); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := s.Active(); err != nil || len(out) != 0 {
		t.Fatal(out, err)
	}
	for range MaxPending - 1 {
		create(t, s)
	}
	if err := s.Create(&Request{}, none); !errors.Is(err, ErrLimit) {
		t.Fatal("fail closed: the mark counts until it expires:", err)
	}
	*now = now.Add(Lifetime)
	create(t, s)
	if left := s.markers(t); len(left) != 1 {
		t.Fatal("expired marks are left:", left)
	}
}

// A failed approval keeps the request waiting, and out of Active.
func TestFailedApprovalStaysWaiting(t *testing.T) {
	s, _ := store(t)
	r := create(t, s)
	if _, err := s.Transition(r.ID, Pending, Approved, func(*Request) error { return errors.New("boom") }); err == nil {
		t.Fatal("approved")
	}
	if out, err := s.Active(); err != nil || len(out) != 0 {
		t.Fatal(out, err)
	}
	if _, err := s.Transition(r.ID, Pending, Rejected, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Active(); err != nil {
		t.Fatal(err)
	}
	if left := s.markers(t); len(left) != 0 {
		t.Fatal(left)
	}
}

// A failed callback leaves no mark that would count.
func TestFailedCreateLeavesNoMark(t *testing.T) {
	s, _ := store(t)
	if err := s.Create(&Request{}, func(*Request) error { return errors.New("boom") }); err == nil {
		t.Fatal("saved")
	}
	if left := s.markers(t); len(left) != 0 {
		t.Fatal(left)
	}
}

// Records saved by 0.0.2 have no marks. They are read, listed and closed as
// before.
func TestRecordsOfAnEarlierVersion(t *testing.T) {
	s, _ := store(t)
	r := create(t, s)
	for _, m := range s.markers(t) {
		os.Remove(s.Dir.Path("open", m))
	}
	if all, err := s.List(); err != nil || len(all) != 1 {
		t.Fatal(all, err)
	}
	if _, err := s.Transition(r.ID, Pending, Approved, nil); err != nil {
		t.Fatal(err)
	}
	if out, err := s.Active(); err != nil || !slices.ContainsFunc(out, func(a *Request) bool { return a.ID == r.ID }) {
		t.Fatal(out, err)
	}
	if _, err := s.Get(NewID()); !errors.Is(err, state.ErrNotFound) {
		t.Fatal(err)
	}
}
