package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

// cli is an app with a scripted person. The approval step is a stand-in: it
// saves what the request asks for, or leaves or rejects it. The real approver is
// tested in internal/approver.
type cli struct {
	t       *testing.T
	a       *app
	root    string
	out     bytes.Buffer // output and questions, in order
	answers []string
	verdict string // "approve" (default), "leave", "reject"
}

func newCLI(t *testing.T) *cli {
	t.Helper()
	base, _ := filepath.EvalSymlinks(t.TempDir())
	root := filepath.Join(base, "demo")
	os.MkdirAll(root, 0o755)
	os.MkdirAll(filepath.Join(base, "home"), 0o700)
	t.Setenv("HOME", filepath.Join(base, "home"))
	d, err := state.Open(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	c := &cli{t: t, root: root}
	c.a = &app{in: intake.New(d), home: filepath.Join(base, "home"), out: &c.out,
		terminal: func() error { return nil }, decide: c.decide,
		ask: func(q string) (string, error) {
			c.out.WriteString(q + "\n")
			if len(c.answers) == 0 {
				return "", io.EOF
			}
			v := c.answers[0]
			c.answers = c.answers[1:]
			return v, nil
		}}
	return c
}

func (c *cli) decide(id string) error {
	in := c.a.in
	switch c.verdict {
	case "leave":
		return nil
	case "reject":
		return in.Reject(id, "no")
	}
	r, err := in.Requests.Get(id)
	if err != nil {
		return err
	}
	switch r.Operation {
	case catalog.ProjectRegister:
		err = in.Projects.Save(&project.Project{ID: r.ProjectID, Name: r.ProjectName, Root: catalog.Value(r.Params, "root")})
	case catalog.ProjectTarget:
		var p *project.Project
		if p, err = in.Projects.Get(r.ProjectID); err != nil {
			return err
		}
		e := project.Environment{Name: catalog.Value(r.Params, "environment"), Confirmed: true,
			Production: catalog.Value(r.Params, "production") == "true", Vars: map[string]string{}, Places: catalog.Value(r.Params, "places")}
		for _, kv := range r.Params {
			if n, ok := strings.CutPrefix(kv.Name, "var."); ok {
				e.Vars[n] = kv.Value
			}
		}
		p.SetEnv(e)
		err = in.Projects.Save(p)
	}
	for _, step := range [][2]request.Status{{request.Pending, request.Approved}, {request.Approved, request.Running}, {request.Running, request.Applied}} {
		if err == nil {
			_, err = in.Requests.Transition(id, step[0], step[1], nil)
		}
	}
	return err
}

func (c *cli) register(envs ...project.Environment) {
	c.t.Helper()
	if err := c.a.in.Projects.Save(&project.Project{ID: "p1", Name: "demo", Root: c.root, Environments: envs}); err != nil {
		c.t.Fatal(err)
	}
}

func (c *cli) env(name string) project.Environment {
	c.t.Helper()
	p, err := c.a.in.Projects.ByName("demo")
	if err != nil {
		c.t.Fatal(err)
	}
	e, _ := p.Env(name)
	return e
}

func (c *cli) requests() int {
	all, _ := c.a.in.Requests.List()
	return len(all)
}

func (c *cli) has(want ...string) {
	c.t.Helper()
	for _, w := range want {
		if !strings.Contains(c.out.String(), w) {
			c.t.Errorf("missing %q in:\n%s", w, c.out.String())
		}
	}
}

// enters is n presses of enter; there are seven questions about target variables
// when no cluster is named.
func enters(n int) []string { return make([]string, n) }

func TestInitRegisteredFolder(t *testing.T) {
	c := newCLI(t)
	c.register()
	c.answers = []string{""}
	if err := c.a.init(); err != nil {
		t.Fatal(err, c.out.String())
	}
	c.has("already registered as demo", "enter to finish")
	if c.requests() != 0 || strings.Contains(c.out.String(), "project name") {
		t.Fatal("asked to register again", c.out.String())
	}
}

func TestInitListsEnvironmentsAndAsksBeforeEditing(t *testing.T) {
	c := newCLI(t)
	c.register(project.Environment{Name: "dev", Confirmed: true, Vars: map[string]string{}},
		project.Environment{Name: "live", Confirmed: true, Production: true, Vars: map[string]string{}})
	c.answers = []string{"dev", "", ""} // pick an existing one, do not confirm the edit, finish
	if err := c.a.init(); err != nil {
		t.Fatal(err, c.out.String())
	}
	c.has("dev  not production", "live  PRODUCTION", "enter to finish", "dev is already set", "edit")
	if c.requests() != 0 || len(c.answers) != 0 {
		t.Fatal("an existing environment was edited without being asked", c.requests(), c.answers)
	}
	c.answers = append(append([]string{"dev", "edit", "yes"}, enters(7)...), "")
	if err := c.a.init(); err != nil || !c.env("dev").Production {
		t.Fatal(err, c.out.String())
	}
}

func TestTargetNoChange(t *testing.T) {
	c := newCLI(t)
	c.register(project.Environment{Name: "dev", Confirmed: true, Vars: map[string]string{"AWS_PROFILE": "dev"}})
	c.answers = append([]string{""}, enters(7)...)
	c.answers[0] = "no"
	if err := c.a.target("demo", "dev"); err != nil || c.requests() != 0 {
		t.Fatal(err, c.requests(), c.out.String())
	}
	c.has("no change")
	// An unconfirmed environment is confirmed by a request even if nothing differs.
	c.register(project.Environment{Name: "dev", Production: true, Vars: map[string]string{}})
	c.answers = append([]string{""}, enters(7)...)
	if err := c.a.target("demo", "dev"); err != nil || c.requests() != 1 {
		t.Fatal(err, c.requests(), c.out.String())
	}
}

func TestTargetProductionValue(t *testing.T) {
	prod := &project.Environment{Name: "dev", Confirmed: true, Production: true}
	not := &project.Environment{Name: "dev", Confirmed: true}
	unconfirmed := &project.Environment{Name: "dev"}
	for _, x := range []struct {
		name   string
		was    *project.Environment
		answer string
		want   bool // production afterwards
		shown  string
	}{
		{"new, enter", nil, "", true, "[yes]"},
		{"new, no", nil, "no", false, "[yes]"},
		{"new, other", nil, "n", true, "[yes]"},
		{"unconfirmed, enter", unconfirmed, "", true, "[yes]"},
		{"confirmed production, enter", prod, "", true, "now yes"},
		{"confirmed production, no", prod, "no", false, "now yes"},
		{"confirmed not, enter", not, "", false, "now no"},
		{"confirmed not, yes", not, "yes", true, "now no"},
		{"confirmed not, other", not, "nope", true, "now no"},
	} {
		c := newCLI(t)
		if x.was != nil {
			c.register(*x.was)
		} else {
			c.register()
		}
		// A profile is added so that every case is a change.
		c.answers = append([]string{x.answer, "p"}, enters(6)...)
		if err := c.a.target("demo", "dev"); err != nil {
			t.Fatal(x.name, err)
		}
		if got := c.env("dev").Production; got != x.want || !strings.Contains(c.out.String(), x.shown) {
			t.Errorf("%s: production=%v\n%s", x.name, got, c.out.String())
		}
	}
}

func TestEachAnswerIsCheckedWhenTyped(t *testing.T) {
	c := newCLI(t)
	c.register()
	if err := c.a.target("demo", "Bad Name"); err == nil || strings.Contains(c.out.String(), "production") {
		t.Fatal("asked questions for a bad environment name", err, c.out.String())
	}
	c.out.Reset()
	// init: a bad name is asked again; a bad value is asked again.
	c.answers = append([]string{"Bad Name", "dev", "no", "user:\x01", "dev"}, append(enters(6), "")...)
	if err := c.a.init(); err != nil {
		t.Fatal(err, c.out.String())
	}
	c.has("name must be", "AWS_PROFILE:")
	if e := c.env("dev"); e.Vars["AWS_PROFILE"] != "dev" || strings.Count(c.out.String(), "  AWS_PROFILE [") != 2 {
		t.Fatal(e, c.out.String())
	}
	// A saved value that is no longer valid cannot be kept by pressing enter.
	c.register(project.Environment{Name: "dev", Confirmed: true, Vars: map[string]string{"AWS_PROFILE": "a\x01"}})
	c.out.Reset()
	c.answers = append([]string{"", "", "-"}, enters(6)...)
	if err := c.a.target("demo", "dev"); err != nil || len(c.env("dev").Vars) != 0 {
		t.Fatal(err, c.out.String())
	}
	c.has("saved value", "- removes it")
}

func TestInitReportsUnsettledRegistration(t *testing.T) {
	for verdict, state := range map[string]string{"leave": "pending", "reject": "rejected"} {
		c := newCLI(t)
		c.verdict, c.answers = verdict, []string{""}
		err := c.a.init()
		all, _ := c.a.in.Requests.List()
		if err == nil || len(all) != 1 || !strings.Contains(err.Error(), all[0].ID) || !strings.Contains(err.Error(), state) {
			t.Fatal(verdict, err)
		}
	}
	// An approval that fails still names the request.
	c := newCLI(t)
	c.answers = []string{""}
	c.a.decide = func(string) error { return errors.New("no approver is enrolled") }
	err := c.a.init()
	all, _ := c.a.in.Requests.List()
	if err == nil || !strings.Contains(err.Error(), all[0].ID) || !strings.Contains(err.Error(), "no approver is enrolled") {
		t.Fatal(err)
	}
}

func TestTargetKeepsLookupError(t *testing.T) {
	c := newCLI(t)
	if err := c.a.target("nope", "dev"); err == nil || !strings.Contains(err.Error(), "unknown project nope") {
		t.Fatal(err)
	}
	c.register()
	os.WriteFile(c.a.in.Dir.Path("projects", "p1.json"), []byte("{"), 0o600)
	err := c.a.target("demo", "dev")
	if err == nil || strings.Contains(err.Error(), "unknown project") || !strings.Contains(err.Error(), "unreadable") {
		t.Fatal(err)
	}
}

func TestProjectListSortsVariables(t *testing.T) {
	c := newCLI(t)
	c.register(project.Environment{Name: "dev", Confirmed: true, Vars: map[string]string{
		"TF_WORKSPACE": "w", "REGISTRY": "ghcr.io", "AWS_REGION": "eu-central-1", "DOCKER_HOST": "ssh://h", "AWS_PROFILE": "p"}})
	for range 20 {
		c.out.Reset()
		if err := c.a.projects(); err != nil {
			t.Fatal(err)
		}
		c.has("  AWS_PROFILE=p  AWS_REGION=eu-central-1  DOCKER_HOST=ssh://h  REGISTRY=ghcr.io  TF_WORKSPACE=w\n")
		if t.Failed() {
			return
		}
	}
}
