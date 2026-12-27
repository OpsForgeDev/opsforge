package console

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/sdk"
)

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func TestUseColour(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want bool
	}{
		{map[string]string{"TERM": "xterm-256color"}, true},
		{map[string]string{"TERM": "xterm", "NO_COLOR": ""}, true}, // no-color.org: set and not empty
		{map[string]string{"TERM": "xterm", "NO_COLOR": "1"}, false},
		{map[string]string{"TERM": "dumb"}, false},
		{map[string]string{}, false},
	} {
		if got := useColour(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("%v: %v", c.env, got)
		}
	}
}

// Colour adds nothing but colour: without it the same text is on screen, and
// every line ends as it began.
func TestColourOnlyColours(t *testing.T) {
	for _, w := range []int{1, 20, 40, 80, 133} {
		for h := 1; h <= 30; h++ {
			m := fixture(t, w)
			m.project = &m.projectList[1]
			m.projectList[0].Name = "a\x1b[31mb"
			m.message = "m\x1b[1m"
			m.log = []sdk.Event{event("failed", "x\x1b[0m", "p1", "", 0)}
			for _, s := range []screen{projects, requests, history, help} {
				m.screen, m.stack = s, nil
				m.colour = false
				want := m.View(h)
				if strings.Contains(want, "\x1b") {
					t.Fatalf("colour without colour: %q", want)
				}
				m.colour = true
				got := m.View(h)
				if sgr.ReplaceAllString(got, "") != want {
					t.Fatalf("%dx%d, screen %d: the text changed:\n%s", w, h, s, got)
				}
				for _, l := range strings.Split(got, "\n") {
					bold, dim, red := false, false, false
					for _, code := range sgr.FindAllString(l, -1) {
						for _, c := range strings.Split(strings.Trim(code, "\x1b[m"), ";") {
							switch c {
							case "1":
								bold = true
							case "2":
								dim = true
							case "22":
								bold, dim = false, false
							case "31":
								red = true
							case "39":
								red = false
							default:
								t.Fatalf("unexpected code %q", code)
							}
						}
					}
					if bold || dim || red {
						t.Fatalf("a style runs on after %q", l)
					}
				}
			}
		}
	}
}

func TestColourSnapshots(t *testing.T) {
	for _, w := range []int{80, 40} {
		m := fixture(t, w)
		m.choose(1)
		m.colour = true
		v := m.View(30)
		if !strings.Contains(v, "\x1b[31m"+strings.TrimSpace(m.mark())) {
			t.Error("production is not red")
		}
		snapshot(t, fmt.Sprintf("projects-colour-%d", w), strings.ReplaceAll(v, "\x1b", "\\e"))
	}
}

func TestReviewAndAlertHaveNoColour(t *testing.T) {
	m := openReview(t)
	m.colour = true
	if strings.Contains(m.View(30), "\x1b") {
		t.Error("the review has colour")
	}
	m.screen = alert
	snapshot(t, "alert", m.View(30))
}
