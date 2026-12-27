package console

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/sdk"
)

func event(kind, op, project, detail string, ago time.Duration) sdk.Event {
	return sdk.Event{Kind: kind, Operation: op, Project: project, Detail: detail, Time: noon.Add(-ago).UTC().Format(time.RFC3339Nano)}
}

func TestOtherScreens(t *testing.T) {
	for _, w := range []int{80, 40} {
		m := fixture(t, w)
		m.project = &m.projectList[1]
		m.requestList = []*sdk.Request{m.figures.Activity["p2"].Last,
			{ID: "r9", ProjectID: "p2", ProjectName: "website", Operation: "file.change", Status: "pending", Changes: make([]changeset.File, 3), Expires: noon.Add(30 * time.Second).Unix()}}
		m.enter(requests)
		m.choose(0)
		snapshot(t, fmt.Sprintf("requests-%d", w), m.View(30))
		m.requestList = nil
		snapshot(t, fmt.Sprintf("requests-empty-%d", w), m.View(30))

		m.log = []sdk.Event{
			event("failed", "terraform.apply", "p2", "see the terminal", 118*time.Minute),
			event("applied", "file.change", "p1", "", 2*time.Hour),
			event("rejected", "terraform.validate", "p2", "", 18*time.Hour),
			event("approved", "terraform.plan", "p1", "approver 0123456789abcdef", 19*time.Hour),
		}
		m.enter(history)
		snapshot(t, fmt.Sprintf("history-%d", w), m.View(30))
		m.enter(help)
		snapshot(t, fmt.Sprintf("help-%d", w), m.View(30))
	}
}

func TestHistoryFitsAndScrolls(t *testing.T) {
	for _, w := range []int{1, 20, 40, 80, 133} {
		m := fixture(t, w)
		for i := range 60 {
			m.log = append(m.log, event("applied", fmt.Sprintf("op-%02d", i), "p1", "\x1b[2Jé", 0))
		}
		m.enter(history)
		for h := 1; h <= 45; h++ {
			m.scroll = 0
			if v := checkFits(t, m, w, h); w >= 20 && !strings.Contains(v, "op-00") {
				t.Fatalf("%dx%d: not at the top:\n%s", w, h, v)
			}
			for range 80 {
				keys(m, "j")
			}
			if v := checkFits(t, m, w, h); w >= 20 && !strings.Contains(v, "op-59") {
				t.Fatalf("%dx%d: the end is not reached:\n%s", w, h, v)
			}
		}
		m.enter(help)
		for h := 1; h <= 30; h++ {
			checkFits(t, m, w, h)
		}
	}
}

// A redraw must not move the text under a reader.
func TestHistoryKeepsItsPlace(t *testing.T) {
	in, _ := setup(t)
	for i := range 5 {
		if err := in.Audit.Append(sdk.Event{Kind: "applied", Operation: fmt.Sprintf("op-%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	m := NewModel(sdk.New(in), false, "/")
	keys(m, "H", "j", "j")
	first := m.log[m.scroll].Operation
	if err := in.Audit.Append(sdk.Event{Kind: "applied", Operation: "new"}); err != nil {
		t.Fatal(err)
	}
	if m.Tick(); len(m.log) != 6 || m.log[m.scroll].Operation != first {
		t.Fatal(m.log[m.scroll].Operation, "instead of", first)
	}
	keys(m, "k", "k", "k")
	in.Audit.Append(sdk.Event{Kind: "applied", Operation: "newest"})
	if m.Tick(); m.scroll != 0 {
		t.Fatal("the top does not show the newest")
	}
}

// An unreadable log is not an empty one.
func TestUnreadableHistory(t *testing.T) {
	in, _ := setup(t)
	if err := os.WriteFile(in.Dir.Path("audit.log"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := NewModel(sdk.New(in), false, "/")
	keys(m, "H")
	for range 2 {
		if v := m.View(30); !strings.Contains(v, "The audit log could not be read") || strings.Contains(v, "nothing recorded") {
			t.Fatal(v)
		}
		keys(m, "j")
	}
}
