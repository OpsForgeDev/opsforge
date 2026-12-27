package console

import (
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/sdk"
)

// openReview returns a model on the review of a change of many lines.
func openReview(t *testing.T) *Model {
	t.Helper()
	in, _ := setup(t)
	if _, err := in.ProposeChange("s", "demo", []changeset.Input{{Path: "x", Content: strings.Repeat("line\n", 50)}}); err != nil {
		t.Fatal(err)
	}
	m := NewModel(sdk.New(in), false, "/")
	keys(m, "enter", "enter")
	if m.screen != review {
		t.Fatal("no review")
	}
	return m
}

func TestBackFromReviewAfterHelpOrHistory(t *testing.T) {
	for _, via := range [][]string{{"?"}, {"H"}, {"?", "H"}, {"H", "?"}, {"H", "?", "H", "?"}} {
		m := openReview(t)
		before := m.View(30)
		keys(m, via...)
		for i := 0; m.screen != review; i++ {
			if i > len(via) {
				t.Fatalf("%v: back never reaches the review", via)
			}
			keys(m, "h")
		}
		if got := m.View(30); got != before {
			t.Errorf("%v: the review shows something else:\n%s", via, got)
		}
		if keys(m, "h"); m.screen != requests {
			t.Errorf("%v: back from the review leads to screen %d", via, m.screen)
		}
		if keys(m, "h"); m.screen != projects {
			t.Errorf("%v: back from the requests leads to screen %d", via, m.screen)
		}
	}
}

func TestHelpOpensAtTheTop(t *testing.T) {
	m := openReview(t)
	keys(m, "j", "j", "j", "?")
	if v := m.View(30); !strings.Contains(v, helpText[0]) {
		t.Fatalf("help opened scrolled:\n%s", v)
	}
	// Help scrolls by its own length, not by that of the screen before it.
	for range 100 {
		keys(m, "j")
	}
	if v := m.View(30); !strings.Contains(v, helpText[len(helpText)-1]) {
		t.Fatalf("help scrolled past its end:\n%s", v)
	}
}
