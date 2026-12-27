package console

import (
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
		for _, n := range []int{1, 3, 16} {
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
