package console

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/OpsForgeDev/opsforge/internal/buildinfo"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/sdk"
)

var noon = time.Date(2026, 12, 27, 12, 0, 0, 0, time.FixedZone("x", 3600))

// fixture is the approved mockup, held in memory.
func fixture(t *testing.T, width int) *Model {
	t.Helper()
	in, _ := setup(t)
	m := NewModel(sdk.New(in), false, "/")
	m.now = func() time.Time { return noon }
	m.width = width
	if m.version != buildinfo.Version {
		t.Fatal("the header would show another version")
	}
	m.version = "0.0.1" // the snapshots do not change with each release
	plan := &sdk.Request{ID: "r1", ProjectID: "p1", ProjectName: "shop-infra", Operation: "terraform.plan", Environment: "dev", Status: "pending", Expires: noon.Add(4 * time.Minute).Unix()}
	apply := &sdk.Request{ID: "r2", ProjectID: "p2", ProjectName: "website", Operation: "terraform.apply", Environment: "prod", Status: "pending", Expires: noon.Add(11 * time.Minute).Unix()}
	reg := &sdk.Request{ID: "r3", ProjectID: "p3", ProjectName: "billing", Operation: "project.register", Status: "pending", Expires: noon.Add(11 * time.Minute).Unix()}
	m.projectList = []sdk.Project{
		{ID: "p1", Name: "shop-infra", Environments: []project.Environment{{Name: "dev", Confirmed: true}}},
		{ID: "p2", Name: "website", Environments: []project.Environment{{Name: "prod", Confirmed: true, Production: true}}},
	}
	m.requestList = []*sdk.Request{reg}
	m.figuresErr = nil
	m.figures = &sdk.Overview{Waiting: 3, AppliedToday: 1, FailedToday: 1,
		Activity: map[string]sdk.Activity{"p1": {Waiting: 1, Last: plan}, "p2": {Waiting: 1, Last: apply}, "p3": {Waiting: 1, Last: reg}},
		Alerts: []sdk.Alert{
			{Kind: "expiring", Operation: "terraform.plan", Project: "shop-infra", At: noon.Add(4 * time.Minute)},
			{Kind: "failed", Operation: "terraform.apply", Project: "website", Production: true, At: noon.Add(-118 * time.Minute)},
		}}
	m.choose(0)
	return m
}

func TestProjectsScreen(t *testing.T) {
	for _, w := range []int{80, 40} {
		m := fixture(t, w)
		snapshot(t, fmt.Sprintf("projects-%d", w), m.View(30))

		m.figures.Alerts = append(m.figures.Alerts,
			sdk.Alert{Kind: "unknown", Operation: "terraform.apply", Project: "website"},
			sdk.Alert{Kind: "failed", Operation: "terraform.init", Project: "website", At: noon.Add(-20 * time.Hour)},
			sdk.Alert{Kind: "failed", Operation: "hidden", Project: "website", At: noon})
		v := m.View(30)
		snapshot(t, fmt.Sprintf("projects-alerts-%d", w), v)
		if !strings.Contains(v, "and 1 more") || strings.Contains(v, "hidden") {
			t.Error("more than three alerts are shown")
		}

		// The full log takes no alert's place, and none takes its.
		m.figures.AssistantsStopped = true
		v = m.View(30)
		snapshot(t, fmt.Sprintf("projects-log-full-%d", w), v)
		if !strings.Contains(v, "and 1 more") || !strings.Contains(v, "the audit log is nearly full") {
			t.Error("the full log and three alerts are not shown together")
		}
		for h := 1; h <= 30; h++ { // it goes before the alerts do
			m.figures.AssistantsStopped = false
			without := m.View(h)
			m.figures.AssistantsStopped = true
			with := m.View(h)
			// By name, or counted in the line that stands for the strip.
			lost := func(s string) bool { return strings.Contains(without, s) && !strings.Contains(with, s) }
			if lost("outcome unknown") || lost("! unknown 1,") {
				t.Errorf("%d by %d: the full log hides the alerts", w, h)
			}
		}
		m.figures.Alerts = nil
		if v = m.View(30); !strings.Contains(v, "! the audit log is nearly full") {
			t.Error("the full log is not shown alone")
		}

		m.figures, m.figuresErr = nil, errors.New("the audit log could not be read: audit chain broken at line 3")
		v = m.View(30)
		snapshot(t, fmt.Sprintf("projects-unreadable-%d", w), v)
		if strings.ContainsAny(strings.NewReplacer("0.0.1", "", "line 3", "").Replace(v), "0123456789") {
			t.Errorf("a number is shown:\n%s", v)
		}

		m.projectList, m.requestList, m.figures, m.figuresErr = nil, nil, &sdk.Overview{}, nil
		snapshot(t, fmt.Sprintf("projects-empty-%d", w), m.View(30))
	}
}

func checkFits(t *testing.T, m *Model, w, h int) string {
	t.Helper()
	v := strings.TrimSuffix(m.View(h), "\n")
	lines := strings.Split(v, "\n")
	if len(lines) > h {
		t.Fatalf("%dx%d: %d lines:\n%s", w, h, len(lines), v)
	}
	for _, l := range lines {
		if utf8.RuneCountInString(l) > w {
			t.Fatalf("%dx%d: too wide: %q", w, h, l)
		}
	}
	return v
}

// The selection is on screen in every terminal, and nothing wraps or scrolls.
func TestSelectionVisibleAtAnySize(t *testing.T) {
	for _, w := range []int{1, 9, 20, 40, 79, 80, 133} {
		m := fixture(t, w)
		m.projectList = nil
		for i := range 30 {
			m.projectList = append(m.projectList, sdk.Project{ID: fmt.Sprintf("p%d", i), Name: fmt.Sprintf("%02d", i)})
		}
		for h := 1; h <= 45; h++ {
			for _, at := range []int{0, 17, 30, 3} {
				m.choose(at)
				v := checkFits(t, m, w, h)
				want := fmt.Sprintf("> %02d", at)
				if at == 30 {
					want = "> bill"
				}
				if w >= 20 && !strings.Contains(v, want) {
					t.Fatalf("%dx%d: %q is not visible:\n%s", w, h, want, v)
				}
			}
		}
	}
}

func TestListTextIsPlain(t *testing.T) {
	m := fixture(t, 80)
	m.projectList[0].Name = "a\x1b[31mb"
	m.requestList[0].ProjectName = "\u202e界界é"
	m.figures.Alerts[0].Project = "x\r\ny"
	m.message = "bad\x1b[2J"
	v := checkFits(t, m, 80, 30)
	if strings.ContainsAny(v, "\x1b\r\u202e界é") || !strings.Contains(v, `a\x1b[31mb`) || !strings.Contains(v, `\u202e`) {
		t.Fatal(v)
	}
}

// Another project or request appearing must not move the selection to it.
func TestSelectionFollowsID(t *testing.T) {
	in, root := setup(t)
	m := NewModel(sdk.New(in), false, "/")
	add := func(id, name string) {
		if err := in.Projects.Save(&project.Project{ID: id, Name: name, Root: filepath.Join(root, name)}); err != nil {
			t.Fatal(err)
		}
	}
	add("p0", "aaa") // sorts before demo
	if !m.Tick() || len(m.projectList) != 2 || m.selected != "p1" || !strings.Contains(m.View(30), "> PRODUCTION demo") {
		t.Fatal(m.selected, m.View(30))
	}
	keys(m, "enter")
	if m.project.Name != "demo" {
		t.Fatal("opened", m.project.Name)
	}
	if keys(m, "h"); m.selected != "p1" {
		t.Fatal("back selects", m.selected)
	}

	// Gone: enter and r do nothing until the user moves.
	if err := os.Remove(in.Dir.Path("projects", "p1.json")); err != nil {
		t.Fatal(err)
	}
	m.Tick()
	if v := m.View(30); strings.Contains(v, "> ") {
		t.Fatalf("something is selected:\n%s", v)
	}
	if keys(m, "enter", "l", "right", "r"); m.screen != projects || m.input != nil {
		t.Fatal("acted on another project")
	}
	if keys(m, "j", "enter"); m.screen != requests || m.project.Name != "aaa" {
		t.Fatal("moving did not select again")
	}
}

func TestRejectNeverHitsAnotherRequest(t *testing.T) {
	in, _ := setup(t)
	propose := func(path string) string {
		id, err := in.ProposeChange("s", "demo", []changeset.Input{{Path: path, Content: "x\n"}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	a := propose("a")
	m := NewModel(sdk.New(in), false, "/")
	keys(m, "enter")
	b := propose("b")
	if m.Tick(); m.selected != a || len(m.requestList) != 2 {
		t.Fatal("the selection moved")
	}
	if _, err := in.Cancel("s", a); err != nil {
		t.Fatal(err)
	}
	m.Tick()
	if keys(m, "r"); m.input != nil {
		t.Fatal("r asks to reject another request")
	}
	if keys(m, "enter"); m.screen != requests {
		t.Fatal("enter opened another request")
	}
	if keys(m, "k", "r"); m.input == nil || !strings.Contains(m.View(30), "reason for rejecting") {
		t.Fatal("moving did not select again")
	}
	keys(m, "enter")
	if r, err := in.Requests.Get(b); err != nil || r.Status != "rejected" {
		t.Fatal(r, err)
	}
	// Nothing was selected in an empty list, so nothing is when one arrives.
	propose("c")
	m.Tick()
	if keys(m, "r"); m.input != nil {
		t.Fatal("r acts on a request that just arrived")
	}
}

func TestTickOnlyOnListsAndHistory(t *testing.T) {
	in, _ := setup(t)
	if _, err := in.ProposeChange("s", "demo", []changeset.Input{{Path: "a", Content: "x\n"}}); err != nil {
		t.Fatal(err)
	}
	m := NewModel(sdk.New(in), true, "/")
	check := func(want bool, what string) {
		t.Helper()
		if m.Tick() != want {
			t.Error(what, "redraws:", !want)
		}
	}
	check(false, "the alert")
	keys(m, "x")
	check(true, "the project list")
	keys(m, "n")
	check(false, "a prompt")
	keys(m, "esc", "?")
	check(false, "help")
	keys(m, "h", "enter")
	check(true, "the request list")
	keys(m, "r")
	check(false, "the reject prompt")
	keys(m, "esc", "enter")
	check(false, "the review")
	keys(m, "H")
	check(true, "history")
	if keys(m, "h"); m.screen != review || !strings.Contains(m.View(30), "+ x") {
		t.Error("the review changed under history")
	}
}

// More saved requests than the figures read: the list still works, without them.
func TestListWithoutFigures(t *testing.T) {
	in, _ := setup(t)
	if _, err := in.ProposeChange("s", "demo", []changeset.Input{{Path: "a", Content: "x\n"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in.Dir.Path("audit.log"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewModel(sdk.New(in), false, "/")
	if v := m.View(30); !strings.Contains(v, "Figures and alerts not available: the audit log") || !strings.Contains(v, "demo") {
		t.Fatal(v)
	}
	if keys(m, "enter", "enter"); m.screen != review {
		t.Fatal("the request cannot be opened")
	}
}
