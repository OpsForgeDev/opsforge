package console

import (
	"errors"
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
					bold, dim, red, green := false, false, false, false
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
							case "7", "27": // the block of the mark
							case "32":
								green = true
							case "39":
								red, green = false, false
							default:
								t.Fatalf("unexpected code %q", code)
							}
						}
					}
					if bold || dim || red || green {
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

// Every screen of the shared layout carries the website's mark and the name: the
// prompt in a block, and the green spark beside it.
func TestBrand(t *testing.T) {
	for _, w := range []int{40, 80} {
		m := fixture(t, w)
		m.project = &m.projectList[0]
		for _, s := range []screen{projects, requests, history, help} {
			m.screen, m.colour = s, false
			if lines := strings.Split(m.View(30), "\n"); !strings.HasPrefix(lines[1], "│ >_▘ OPSFORGE 0.0.1 [") {
				t.Errorf("%d columns, screen %d: %q", w, s, lines[1])
			}
			m.colour = true
			if v := m.View(30); !strings.Contains(v, "\x1b[7m>_\x1b[27m\x1b[32m▘ OPSFORGE\x1b[39m") {
				t.Errorf("%d columns, screen %d, no mark: %q", w, s, strings.Split(v, "\n")[1])
			}
		}
	}
}

// The longer mark does not cut the header of a narrow window.
func TestNarrowHeaderIsWhole(t *testing.T) {
	m := fixture(t, 40)
	m.version = "0.0.2-dev"
	m.figures, m.figuresErr = nil, errors.New("x")
	if v := m.View(30); !strings.Contains(v, "│ >_▘ OPSFORGE 0.0.2-dev [waiting n/a] │") {
		t.Error(v)
	}
}
