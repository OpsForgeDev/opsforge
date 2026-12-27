package sdk

import (
	"fmt"
	"slices"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/request"
)

// Read bound of the figures. Saved requests are never deleted. The audit log
// has its own bound, state.MaxFile.
var (
	maxRequests           = 10_000
	maxRequestBytes int64 = 64 << 20
)

// ErrBound means there are more saved requests than the figures are read from.
var ErrBound = request.ErrBound

const (
	expiringWithin = 5 * time.Minute
	failedFor      = 24 * time.Hour
)

// Alert is a request a person should look at.
type Alert struct {
	Kind       string // "unknown", "expiring" or "failed"
	Operation  string
	Project    string // name; empty if no record holds it
	Production bool
	At         time.Time // when it expires or failed; zero for "unknown"
}

// Activity is what the saved requests say about one project.
type Activity struct {
	Waiting int
	Last    *Request
}

// Overview holds the figures of the project list.
type Overview struct {
	Projects                           []Project
	Pending                            []*Request // newest first
	Waiting, AppliedToday, FailedToday int
	Activity                           map[string]Activity // by project ID
	Alerts                             []Alert             // most urgent first
}

// IsProduction reports whether an environment of p is production. One that is
// not registered is.
func IsProduction(p *Project, env string) bool {
	e, ok := p.Env(env)
	return !ok || e.IsProduction()
}

// HasProduction reports whether any environment of p is production.
func HasProduction(p *Project) bool {
	for _, e := range p.Environments {
		if e.IsProduction() {
			return true
		}
	}
	return false
}

// Overview reads the saved requests and the audit log. If either cannot be read
// in full there are no figures, only the error.
func (c *Client) Overview(now time.Time) (*Overview, error) {
	projects, err := c.Projects()
	if err != nil {
		return nil, fmt.Errorf("the projects could not be read: %w", err)
	}
	if err := c.in.Requests.Within(maxRequests, maxRequestBytes); err != nil {
		return nil, fmt.Errorf("the saved requests could not be read: %w", err)
	}
	requests, err := c.Requests()
	if err != nil {
		return nil, fmt.Errorf("the saved requests could not be read: %w", err)
	}
	events, err := c.in.Audit.Read()
	if err != nil {
		return nil, fmt.Errorf("the audit log could not be read: %w", err)
	}
	return overview(now, projects, requests, events)
}

// overview counts. requests are newest first; "today" is in now's location.
func overview(now time.Time, projects []Project, requests []*Request, events []Event) (*Overview, error) {
	o := &Overview{Projects: projects, Activity: map[string]Activity{}}
	project := map[string]*Project{}
	for i := range projects {
		project[projects[i].ID] = &projects[i]
	}
	alert := func(kind string, r *Request, at time.Time) Alert {
		a := Alert{Kind: kind, Operation: r.Operation, Project: r.ProjectName, At: at}
		p := project[r.ProjectID]
		if p != nil && a.Project == "" {
			a.Project = p.Name
		}
		a.Production = r.Environment != "" && (p == nil || IsProduction(p, r.Environment))
		return a
	}

	type target struct{ project, environment, operation string }
	byID := map[string]*Request{}
	applied := map[target]int64{} // when the newest applied request was made
	var unknown, expiring, failed []Alert
	for _, r := range requests {
		byID[r.ID] = r
		act := o.Activity[r.ProjectID]
		if act.Last == nil {
			act.Last = r
		}
		t := target{r.ProjectID, r.Environment, r.Operation}
		switch r.Status {
		case request.Pending:
			o.Pending = append(o.Pending, r)
			o.Waiting++
			act.Waiting++
			if at := time.Unix(r.Expires, 0); at.Sub(now) <= expiringWithin {
				expiring = append(expiring, alert("expiring", r, at))
			}
		case request.Applied:
			applied[t] = max(applied[t], r.Created)
		case request.Unknown:
			if r.Created >= applied[t] {
				unknown = append(unknown, alert("unknown", r, time.Time{}))
			}
		}
		o.Activity[r.ProjectID] = act
	}

	y, m, d := now.Date()
	for _, e := range slices.Backward(events) {
		bad := e.Kind == "failed" || e.Kind == "refused" // refused: approved, then not started
		if !bad && e.Kind != "applied" {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, e.Time)
		if err != nil {
			return nil, fmt.Errorf("the audit log could not be read: event %d has no valid time", e.Seq)
		}
		at = at.In(now.Location())
		if ey, em, ed := at.Date(); ey == y && em == m && ed == d {
			if bad {
				o.FailedToday++
			} else {
				o.AppliedToday++
			}
		}
		if bad && now.Sub(at) < failedFor {
			r := byID[e.RequestID]
			if r == nil {
				r = &Request{ProjectID: e.Project, Operation: e.Operation}
			}
			failed = append(failed, alert("failed", r, at))
		}
	}
	slices.SortStableFunc(expiring, func(a, b Alert) int { return a.At.Compare(b.At) })
	o.Alerts = slices.Concat(unknown, expiring, failed)
	return o, nil
}
