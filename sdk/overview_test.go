package sdk

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/audit"
	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

// Local time two hours ahead of UTC: 00:30 here is still yesterday in UTC.
var now = time.Date(2026, 12, 27, 0, 30, 0, 0, time.FixedZone("x", 2*3600))

func ev(kind, id, op string, ago time.Duration) Event {
	return Event{Kind: kind, RequestID: id, Project: "p1", Operation: op, Time: now.Add(-ago).UTC().Format(time.RFC3339Nano)}
}

func req(id string, s request.Status, op, env string, ago time.Duration) *Request {
	c := now.Add(-ago)
	return &Request{ID: id, ProjectID: "p1", ProjectName: "web", Environment: env, Operation: op, Status: s,
		Created: c.Unix(), Expires: c.Add(request.Lifetime).Unix()}
}

var web = []Project{{ID: "p1", Name: "web", Environments: []project.Environment{{Name: "prod"}, {Name: "dev", Confirmed: true}}}}

func kinds(o *Overview) string {
	var s []string
	for _, a := range o.Alerts {
		s = append(s, a.Kind+":"+a.Operation)
	}
	return strings.Join(s, " ")
}

func TestTodayIsLocalAndRefusedIsFailed(t *testing.T) {
	o, err := overview(now, web, nil, []Event{
		ev("applied", "a", "x", 10*time.Minute), ev("applied", "b", "x", 40*time.Minute),
		ev("failed", "c", "x", 29*time.Minute), ev("refused", "d", "x", time.Minute), ev("failed", "e", "x", 31*time.Minute),
		ev("proposed", "f", "x", time.Minute),
	})
	if err != nil || o.AppliedToday != 1 || o.FailedToday != 2 {
		t.Fatal(o, err)
	}
	if _, err := overview(now, web, nil, []Event{{Kind: "failed", Time: "noon"}}); err == nil {
		t.Fatal("an unreadable time was counted")
	}
}

func TestAlerts(t *testing.T) {
	for name, c := range map[string]struct {
		rs   []*Request
		evs  []Event
		want string
	}{
		"failed for 24 hours":  {nil, []Event{ev("failed", "a", "new", 24*time.Hour-time.Second), ev("refused", "b", "old", 24*time.Hour)}, "failed:new"},
		"expires within 5 min": {[]*Request{req("a", request.Pending, "now", "", 10*time.Minute), req("b", request.Pending, "later", "", 10*time.Minute-time.Second)}, nil, "expiring:now"},
		"unknown":              {[]*Request{req("a", request.Unknown, "x", "dev", 48*time.Hour)}, nil, "unknown:x"},
		// Nothing that happens later clears an unknown outcome: not a change
		// proposed after it and applied, in any files or folder.
		"unknown, applied later": {[]*Request{req("b", request.Applied, "x", "dev", time.Hour), req("a", request.Unknown, "x", "dev", 48*time.Hour)}, nil, "unknown:x"},
		"unknown for 7 days":     {[]*Request{req("a", request.Unknown, "young", "", 7*24*time.Hour-time.Second), req("b", request.Unknown, "old", "", 7*24*time.Hour)}, nil, "unknown:young"},
		"unknown by the log":     {[]*Request{req("a", request.Unknown, "x", "", 30*24*time.Hour)}, []Event{ev("unknown", "a", "x", time.Hour)}, "unknown:x"},
		"order":                  {[]*Request{req("a", request.Pending, "p", "", 14*time.Minute), req("b", request.Unknown, "u", "", time.Hour)}, []Event{ev("failed", "c", "f", time.Hour)}, "unknown:u expiring:p failed:f"},
	} {
		o, err := overview(now, web, c.rs, c.evs)
		if err != nil || kinds(o) != c.want {
			t.Errorf("%s: %q, want %q (%v)", name, kinds(o), c.want, err)
		}
	}
}

func TestOverviewPerProject(t *testing.T) {
	reg := req("r", request.Pending, "project.register", "", 0)
	reg.ProjectID, reg.ProjectName = "p2", "new"
	o, err := overview(now, web, []*Request{
		reg, req("a", request.Rejected, "terraform.plan", "dev", time.Minute), req("b", request.Pending, "terraform.apply", "prod", 12*time.Minute),
	}, nil)
	if err != nil || o.Waiting != 2 || o.Activity["p1"].Waiting != 1 || o.Activity["p2"].Waiting != 1 || o.Activity["p1"].Last.ID != "a" {
		t.Fatal(o, err)
	}
	if a := o.Alerts[0]; !a.Production || a.Project != "web" || !a.At.Equal(now.Add(3*time.Minute)) {
		t.Fatal(a)
	}
	if !IsProduction(&web[0], "prod") || IsProduction(&web[0], "dev") || !IsProduction(&web[0], "gone") || !HasProduction(&web[0]) {
		t.Fatal("production")
	}
}

// Nothing is counted when a source cannot be read in full.
func TestOverviewUnreadable(t *testing.T) {
	open := func(t *testing.T) *intake.Intake {
		d, err := state.Open(filepath.Join(t.TempDir(), "state"))
		if err != nil {
			t.Fatal(err)
		}
		in := intake.New(d)
		if _, err := in.ProposeRegister("s", "demo", t.TempDir()); err != nil {
			t.Fatal(err)
		}
		if o, err := New(in).Overview(time.Now()); err != nil || o.Waiting != 1 {
			t.Fatal(o, err)
		}
		return in
	}
	check := func(t *testing.T, in *intake.Intake, want string) error {
		t.Helper()
		o, err := New(in).Overview(time.Now())
		if o != nil || err == nil || !strings.Contains(err.Error(), want) {
			t.Fatal(o, err)
		}
		return err
	}
	t.Run("audit", func(t *testing.T) {
		in := open(t)
		os.WriteFile(in.Dir.Path("audit.log"), []byte("{}\n"), 0o600)
		check(t, in, "the audit log could not be read")
	})
	t.Run("request", func(t *testing.T) {
		in := open(t)
		os.WriteFile(in.Dir.Path("requests", request.NewID()+".json"), []byte("{"), 0o600)
		check(t, in, "the saved requests could not be read")
	})
}

// A later applied change to the same files does not say what the unknown one
// did.
func TestUnknownFileChangeIsNotCleared(t *testing.T) {
	change := func(id string, st request.Status, ago time.Duration) *Request {
		r := req(id, st, catalog.FileChange, "", ago)
		r.Changes = []changeset.File{{Path: "a"}, {Path: "b"}}
		return r
	}
	o, err := overview(now, web, []*Request{change("b", request.Applied, 0), change("u", request.Unknown, time.Hour)}, nil)
	if err != nil || kinds(o) != "unknown:file.change" {
		t.Fatal(kinds(o), err)
	}
}

// Records whose outcome the audit log holds give way when there are more than
// are read, so that any number of them cannot switch the figures off.
func TestClosedRequestsCannotHideAlerts(t *testing.T) {
	d, err := state.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	in := intake.New(d)
	if err := in.Projects.Save(&project.Project{ID: "p1", Name: "demo", Root: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	// finish proposes a change and records the outcome as the approver does.
	finish := func(st request.Status, logged string) string {
		t.Helper()
		id, err := in.ProposeChange("s", "demo", []changeset.Input{{Path: "x", Content: strings.Repeat("<", 1<<10)}})
		if err != nil {
			t.Fatal(err)
		}
		for _, to := range []request.Status{request.Approved, request.Running, st} {
			from := map[request.Status]request.Status{request.Approved: request.Pending, request.Running: request.Approved}[to]
			kind := map[request.Status]string{request.Approved: "approved", request.Running: "started"}[to]
			if to == st {
				from, kind = request.Running, logged
			}
			if _, err := in.Requests.Transition(id, from, to, func(r *request.Request) error {
				if kind == "" {
					return nil
				}
				return in.Audit.Append(intake.Event(kind, r))
			}); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	defer func(n int, b int64) { maxRequests, maxRequestBytes = n, b }(maxRequests, maxRequestBytes)
	maxRequestBytes = 20 << 10 // room for two of them

	for range 4 {
		finish(request.Applied, "applied")
		finish(request.Failed, "failed")
		finish(request.Unknown, "unknown")
	}
	o, err := New(in).Overview(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if o.AppliedToday != 4 || o.FailedToday != 4 || len(o.Alerts) != 8 {
		t.Fatal(o.AppliedToday, o.FailedToday, kinds(o))
	}
	for _, a := range o.Alerts {
		if a.Project != "demo" || a.Operation != catalog.FileChange {
			t.Fatal(a)
		}
	}
	if l := o.Activity["p1"].Last; l == nil || l.Status == request.Pending {
		t.Fatal(l)
	}

	// The log got "applied" but the record could not be saved: the record is
	// read while there is room, newest first, and its word counts.
	time.Sleep(10 * time.Millisecond)
	lost := finish(request.Unknown, "")
	r, err := in.Requests.Get(lost)
	if err != nil {
		t.Fatal(err)
	}
	if err := in.Audit.Append(intake.Event("applied", r)); err != nil {
		t.Fatal(err)
	}
	o, err = New(in).Overview(time.Now())
	if err != nil || len(o.Alerts) != 9 {
		t.Fatal(kinds(o), err)
	}
}

// An unknown outcome that the log does not record yet is found, and shown, at
// once, however long ago the run started.
func TestRecoveredRequestIsShownAtOnce(t *testing.T) {
	d, err := state.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	in := intake.New(d)
	if err := in.Projects.Save(&project.Project{ID: "p1", Name: "demo", Root: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	id, err := in.ProposeChange("s", "demo", []changeset.Input{{Path: "x", Content: "x\n"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := in.Requests.Transition(id, request.Pending, request.Approved, nil); err != nil {
		t.Fatal(err)
	}
	// A log written a month ago: the run was approved then and never ended.
	var log []byte
	prev := ""
	for i, kind := range []string{"proposed", "approved"} {
		e := Event{Seq: i + 1, Time: time.Now().Add(-30 * 24 * time.Hour).UTC().Format(time.RFC3339Nano), Kind: kind,
			RequestID: id, Project: "p1", Operation: catalog.FileChange, Refs: []operation.KV{}, Prev: prev}
		b, _ := json.Marshal(e)
		e.Hash = operation.Digest(b)
		prev = e.Hash
		b, _ = json.Marshal(e)
		log = append(log, append(b, '\n')...)
	}
	if err := os.WriteFile(d.Path("audit.log"), log, 0o600); err != nil {
		t.Fatal(err)
	}
	o, err := New(in).Overview(time.Now())
	if err != nil || kinds(o) != "unknown:file.change" {
		t.Fatal(kinds(o), err)
	}
	if o, err = New(in).Overview(time.Now().Add(8 * 24 * time.Hour)); err != nil || len(o.Alerts) != 0 {
		t.Fatal(kinds(o), err)
	}
}

// What an assistant can do alone must not use up what the alerts are read from.
func TestBulkRequestsCannotHideAlerts(t *testing.T) {
	d, err := state.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	in := intake.New(d)
	if err := in.Projects.Save(&project.Project{ID: "p1", Name: "demo", Root: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	propose := func(content string) string {
		t.Helper()
		id, err := in.ProposeChange("s", "demo", []changeset.Input{{Path: "x", Content: content}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	// Approved, and its process is gone: the overview marks it unknown.
	lost := propose("lost\n")
	if _, err := in.Requests.Transition(lost, request.Pending, request.Approved, func(r *request.Request) error {
		return in.Audit.Append(intake.Event("approved", r))
	}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(in.Dir.Path("requests", lost+".json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func(n int, b int64) { maxRequests, maxRequestBytes = n, b }(maxRequests, maxRequestBytes)
	maxRequests, maxRequestBytes = 1, fi.Size()+16 // room for that one, "unknown" is a letter shorter

	check := func(what string, at time.Time, waiting int, last request.Status) {
		t.Helper()
		o, err := New(in).Overview(at)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if !strings.HasPrefix(kinds(o), "unknown:file.change") || o.Waiting != waiting || o.Activity["p1"].Last.Status != last {
			t.Fatalf("%s: alerts %q, %d waiting, last %s", what, kinds(o), o.Waiting, o.Activity["p1"].Last.Status)
		}
	}
	check("alone", time.Now(), 0, request.Unknown)
	big := strings.Repeat("<", 1<<10)                                         // six bytes each in the record
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second))) // "last" goes by the second
	for i := range 20 {
		if _, err := in.Cancel("s", propose(fmt.Sprint(big, i))); err != nil {
			t.Fatal(err)
		}
	}
	check("cancelled", time.Now(), 0, request.Cancelled)
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	for i := range 3 {
		if err := in.Reject(propose(fmt.Sprint(big, i)), "no"); err != nil {
			t.Fatal(err)
		}
	}
	check("rejected", time.Now(), 0, request.Rejected)
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	for i := range request.MaxPending {
		propose(fmt.Sprint(big, i))
	}
	check("pending", time.Now(), request.MaxPending, request.Pending)
	check("expired", time.Now().Add(request.Lifetime+time.Second), 0, request.Expired)

	// The bound still holds for the rest: a run whose outcome is not in the log.
	maxRequestBytes = 64 << 20
	waiting, err := in.Requests.List()
	if err != nil {
		t.Fatal(err)
	}
	open := waiting[slices.IndexFunc(waiting, func(r *request.Request) bool { return r.Status == request.Pending })]
	if _, err := in.Requests.Transition(open.ID, request.Pending, request.Approved, func(r *request.Request) error {
		return in.Audit.Append(intake.Event("approved", r))
	}); err != nil {
		t.Fatal(err)
	}
	maxRequests = 0
	if o, err := New(in).Overview(time.Now()); o != nil || !errors.Is(err, ErrBound) {
		t.Fatal("count:", o, err)
	}
	maxRequests, maxRequestBytes = 1, 10
	if o, err := New(in).Overview(time.Now()); o != nil || !errors.Is(err, ErrBound) {
		t.Fatal("size:", o, err)
	}
}

// Records the audit log does not know are read, and counted.
func TestUnrecordedRequestsCount(t *testing.T) {
	skip, live, closed, settled := fromAudit(now, []Event{
		ev("proposed", "expired", "x", request.Lifetime), ev("proposed", "live", "x", request.Lifetime-time.Second),
		ev("proposed", "cancelled", "x", 2*time.Minute), ev("cancelled", "cancelled", "x", time.Minute),
		ev("proposed", "started", "x", time.Hour), ev("approved", "started", "x", time.Hour), ev("started", "started", "x", time.Hour),
		{Kind: "proposed", RequestID: "odd", Time: "noon"},
	})
	if len(skip) != 2 || !skip["expired"] || !skip["cancelled"] || len(live) != 1 || !live["live"] || len(closed) != 2 || len(settled) != 0 {
		t.Fatal(skip, live, closed, settled)
	}
}

// The figures say when assistants can no longer propose. Moving the log and the
// requests away, as the guide says, starts both again.
func TestAssistantsStopped(t *testing.T) {
	d, err := state.Open(filepath.Join(t.TempDir(), "state"))
	if err != nil {
		t.Fatal(err)
	}
	in := intake.New(d)
	if err := in.Projects.Save(&project.Project{ID: "p1", Name: "demo", Root: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	propose := func() error {
		_, err := in.ProposeChange("s", "demo", []changeset.Input{{Path: "x", Content: "x\n"}})
		return err
	}
	check := func(want bool) {
		t.Helper()
		if o, err := New(in).Overview(time.Now()); err != nil || o.AssistantsStopped != want {
			t.Fatal(o, err)
		}
		if err := propose(); (err != nil) != want {
			t.Fatal(err)
		}
	}
	check(false)
	if err := in.Audit.Append(Event{Kind: "filler", Detail: strings.Repeat("x", audit.AssistantLimit-700)}); err != nil {
		t.Fatal(err)
	}
	check(true)
	for _, name := range []string{"audit.log", "requests"} {
		if err := os.Rename(d.Path(name), d.Path(name+".old")); err != nil {
			t.Fatal(err)
		}
	}
	if d, err = state.Open(d.Root); err != nil {
		t.Fatal(err)
	}
	in = intake.New(d)
	check(false)
}
