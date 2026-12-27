package console

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/sdk"
)

// withAlerts is the mockup with one unknown, one failed and n expiring.
func withAlerts(t *testing.T, width, n int) *Model {
	m := fixture(t, width)
	m.figures.Alerts = []sdk.Alert{{Kind: "unknown", Operation: "terraform.apply", Project: "website"}}
	for i := range n {
		m.figures.Alerts = append(m.figures.Alerts, sdk.Alert{Kind: "expiring", Operation: "file.change", Project: "shop-infra", At: noon.Add(time.Duration(i+1) * time.Second)})
	}
	m.figures.Alerts = append(m.figures.Alerts, sdk.Alert{Kind: "failed", Operation: "terraform.init", Project: "billing", At: noon})
	return m
}

func TestExpiringTakesOneLine(t *testing.T) {
	for _, w := range []int{40, 80} {
		for _, n := range []int{2, 3, 16} {
			m := withAlerts(t, w, n)
			m.figures.Alerts[1].Production = true
			v := checkFits(t, m, w, 40)
			lines := 0
			for _, l := range strings.Split(v, "\n") {
				if strings.Contains(l, "expir") {
					lines++
					if !strings.Contains(l, fmt.Sprint(" ", n, " ")) || !strings.Contains(l, strings.TrimSpace(m.mark())) || !strings.Contains(l, "5 min") {
						t.Errorf("%d columns, %d expiring: %q", w, n, l)
					}
				}
			}
			if lines != 1 || !strings.Contains(v, "outcome") || !strings.Contains(v, "failed") || strings.Contains(v, "more") {
				t.Errorf("%d columns, %d expiring:\n%s", w, n, v)
			}
		}
	}
}

// One request about to expire is named, in words that fit one line.
func TestOneExpiringIsNamed(t *testing.T) {
	long := strings.Repeat("a", 63) // the longest project name
	for _, c := range []struct {
		width       int
		op, project string
		production  bool
		want        string
	}{
		{80, "terraform.plan", "shop-infra", false, "! terraform.plan in shop-infra expires in 4 min "},
		{80, "terraform.apply", "website", true, "! PRODUCTION terraform.apply in website expires in 4 min "},
		{80, "terraform.apply", long, true, "! 4m: PRODUCTION terraform.apply " + long[:42] + "… "},
		{40, "file.change", "x", false, "! file.change in x expires in 4 min "},
		{40, "terraform.plan", "shop-infra", false, "! expires: terraform.plan shop-infra "},
		{40, "terraform.apply", "website", true, "! 4m: PROD terraform.apply website "},
		{40, "terraform.apply", long, true, "! 4m: PROD terraform.apply " + long[:8] + "… "},
	} {
		m := fixture(t, c.width)
		strip := func() (out []string) {
			for _, l := range strings.Split(checkFits(t, m, c.width, 40), "\n") {
				if strings.HasPrefix(l, "┃") {
					out = append(out, l)
				}
			}
			return out
		}
		m.figures.Alerts = nil
		without := len(strip())
		m.figures.Alerts = []sdk.Alert{ // one that has just expired does not count
			{Kind: "expiring", Operation: "file.change", Project: "gone", At: noon},
			{Kind: "expiring", Operation: c.op, Project: c.project, Production: c.production, At: noon.Add(4 * time.Minute)},
		}
		if got := strip(); len(got) != without+1 || !strings.Contains(got[0], c.want) {
			t.Errorf("%d columns, want %q:\n%s", c.width, c.want, strings.Join(got, "\n"))
		}
	}
}

// Proposals cannot take the unknown and failed alerts off the screen: in a
// window too small for the strip, one line counts all three.
func TestAlertsInSmallWindows(t *testing.T) {
	for _, size := range [][2]int{{80, 9}, {80, 11}, {40, 11}, {40, 15}} {
		for _, n := range []int{0, 3, 16} {
			w, h := size[0], size[1]
			v := checkFits(t, withAlerts(t, w, n), w, h)
			full := strings.Contains(v, "outcome") && strings.Contains(v, "failed")
			if !full && !strings.Contains(v, fmt.Sprintf("! unknown 1, failed 1, expiring %d", n)) {
				t.Errorf("%dx%d, %d expiring:\n%s", w, h, n, v)
			}
			if !strings.Contains(v, "> ") {
				t.Errorf("%dx%d: the selection is gone:\n%s", w, h, v)
			}
		}
	}
	for _, w := range []int{40, 80} { // and at every height with a line to spare
		for h := 2; h <= 40; h++ {
			v := checkFits(t, withAlerts(t, w, 16), w, h)
			if !(strings.Contains(v, "outcome") && strings.Contains(v, "failed")) && !strings.Contains(v, "unknown 1, failed 1, expiring 16") {
				t.Errorf("%dx%d:\n%s", w, h, v)
			}
		}
	}
}

// Without figures there are no alerts. Every window with a line to spare says
// both, also one too small for the reason.
func TestUnreadableFiguresInSmallWindows(t *testing.T) {
	err := errors.New("the saved requests could not be read: request record 0123456789abcdef0123456789abcdef is unreadable")
	for _, w := range []int{40, 79, 80, 100} {
		for _, listed := range []bool{true, false} {
			m := fixture(t, w)
			m.figures, m.figuresErr = nil, err
			if !listed {
				m.projectList, m.requestList = nil, nil
			}
			var silent []int
			for h := 2; h <= 40; h++ {
				v := checkFits(t, m, w, h)
				if !strings.Contains(v, "igures and alerts not available") {
					silent = append(silent, h)
				}
				if listed && !strings.Contains(v, "> ") {
					t.Errorf("%dx%d: the selection is gone:\n%s", w, h, v)
				}
			}
			if silent != nil {
				t.Errorf("%d columns, projects listed %v: nothing says so at heights %v", w, listed, silent)
			}
		}
	}
}

// The keys and a message, a theme's name too, take only what the named alerts
// leave: they never turn them into a count.
func TestFooterLeavesNamedAlerts(t *testing.T) {
	for _, w := range []int{20, 30, 40, 50, 55, 58, 80, 120} {
		for _, message := range []string{"", "theme: solarized-light", strings.Repeat("something went wrong ", 9)} {
			m := fixture(t, w)
			m.message = message
			named := m.strip()
			// The alerts, and the table with its three rows.
			least := len(named) + 4 + len(m.projectsPage().rows)
			for h := least; h <= 40; h++ {
				v := checkFits(t, m, w, h)
				for _, l := range named {
					if !strings.Contains(v, l) {
						t.Fatalf("%dx%d, message %q: an alert is not named:\n%s", w, h, message, v)
					}
				}
				// A message takes rows from the table before it is left out.
				if message != "" && !strings.Contains(v, wrap(message, w-1)[0]) {
					t.Fatalf("%dx%d: the message %q is gone:\n%s", w, h, message, v)
				}
				if !strings.Contains(v, "> ") {
					t.Fatalf("%dx%d: the selection is gone:\n%s", w, h, v)
				}
			}
		}
	}
}

// t is listed in the help, not in the footer.
func TestThemeKeyIsInHelpOnly(t *testing.T) {
	for _, w := range []int{40, 80} {
		m := fixture(t, w)
		if v := m.View(40); strings.Contains(v, "theme") {
			t.Errorf("%d columns, a theme hint in the footer:\n%s", w, v)
		}
		if keys(m, "?"); !strings.Contains(m.View(40), "next colour theme") {
			t.Errorf("%d columns, no theme key in the help", w)
		}
	}
}
