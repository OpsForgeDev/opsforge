package sdk

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	t.Run("bound", func(t *testing.T) {
		in := open(t)
		defer func(n int, b int64) { maxRequests, maxRequestBytes = n, b }(maxRequests, maxRequestBytes)
		maxRequests = 0
		if err := check(t, in, "the saved requests"); !errors.Is(err, ErrBound) {
			t.Fatal(err)
		}
		maxRequests, maxRequestBytes = 1, 10
		if err := check(t, in, "the saved requests"); !errors.Is(err, ErrBound) {
			t.Fatal(err)
		}
	})
}
