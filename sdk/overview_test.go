package sdk

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/audit"
	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/intake"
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
		"failed for 24 hours":     {nil, []Event{ev("failed", "a", "new", 24*time.Hour-time.Second), ev("refused", "b", "old", 24*time.Hour)}, "failed:new"},
		"expires within 5 min":    {[]*Request{req("a", request.Pending, "now", "", 10*time.Minute), req("b", request.Pending, "later", "", 10*time.Minute-time.Second)}, nil, "expiring:now"},
		"unknown":                 {[]*Request{req("a", request.Unknown, "x", "dev", 48*time.Hour)}, nil, "unknown:x"},
		"unknown, applied later":  {[]*Request{req("b", request.Applied, "x", "dev", time.Hour), req("a", request.Unknown, "x", "dev", 48*time.Hour)}, nil, ""},
		"unknown, applied before": {[]*Request{req("a", request.Unknown, "x", "dev", time.Hour), req("b", request.Applied, "x", "dev", 48*time.Hour)}, nil, "unknown:x"},
		"unknown, same second":    {[]*Request{req("a", request.Unknown, "x", "dev", time.Hour), req("b", request.Applied, "x", "dev", time.Hour)}, nil, "unknown:x"},
		"unknown, other target":   {[]*Request{req("b", request.Applied, "x", "prod", 0), req("c", request.Applied, "y", "dev", 0), req("d", request.Failed, "x", "dev", 0), req("a", request.Unknown, "x", "dev", time.Hour)}, nil, "unknown:x"},
		"order":                   {[]*Request{req("a", request.Pending, "p", "", 14*time.Minute), req("b", request.Unknown, "u", "", time.Hour)}, []Event{ev("failed", "c", "f", time.Hour)}, "unknown:u expiring:p failed:f"},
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

func change(id string, s request.Status, ago time.Duration, paths ...string) *Request {
	r := req(id, s, catalog.FileChange, "", ago)
	for _, p := range paths {
		r.Changes = append(r.Changes, changeset.File{Path: p})
	}
	return r
}

// An unknown file change is settled only by one later applied change to all of
// its files.
func TestUnknownFileChange(t *testing.T) {
	const applied, hour = request.Applied, time.Hour
	other := change("b", applied, 0, "a", "b")
	other.ProjectID = "p2"
	env := change("b", applied, 0, "a", "b")
	env.Environment = "dev"
	for name, c := range map[string]struct {
		later []*Request
		clear bool
	}{
		"same files":            {[]*Request{change("b", applied, 0, "b", "a")}, true},
		"more files":            {[]*Request{change("b", applied, 0, "a", "c", "b")}, true},
		"partial overlap":       {[]*Request{change("b", applied, 0, "a", "c")}, false},
		"one of the files":      {[]*Request{change("b", applied, 0, "b")}, false},
		"other files":           {[]*Request{change("b", applied, 0, "c", "d")}, false},
		"half each":             {[]*Request{change("b", applied, 0, "a"), change("c", applied, 0, "b")}, false},
		"other case":            {[]*Request{change("b", applied, 0, "A", "b")}, false},
		"not applied":           {[]*Request{change("b", request.Failed, 0, "a", "b"), change("c", request.Pending, 0, "a", "b")}, false},
		"other project":         {[]*Request{other}, false},
		"other environment":     {[]*Request{env}, false},
		"same second":           {[]*Request{change("b", applied, hour, "a", "b")}, false},
		"earlier":               {[]*Request{change("b", applied, 2*hour, "a", "b")}, false},
		"partial, then in full": {[]*Request{change("c", applied, 0, "a"), change("b", applied, time.Minute, "a", "b")}, true},
	} {
		o, err := overview(now, web, append(c.later, change("u", request.Unknown, hour, "a", "b")), nil)
		if err != nil || strings.Contains(kinds(o), "unknown") == c.clear {
			t.Errorf("%s: alerts %q (%v)", name, kinds(o), err)
		}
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

	// The bound still holds for the rest.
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
	skip, live, closed := fromAudit(now, []Event{
		ev("proposed", "expired", "x", request.Lifetime), ev("proposed", "live", "x", request.Lifetime-time.Second),
		ev("proposed", "cancelled", "x", 2*time.Minute), ev("cancelled", "cancelled", "x", time.Minute),
		ev("proposed", "started", "x", time.Hour), ev("approved", "started", "x", time.Hour), ev("started", "started", "x", time.Hour),
		{Kind: "proposed", RequestID: "odd", Time: "noon"},
	})
	if len(skip) != 2 || !skip["expired"] || !skip["cancelled"] || len(live) != 1 || !live["live"] || len(closed) != 2 {
		t.Fatal(skip, live, closed)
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
