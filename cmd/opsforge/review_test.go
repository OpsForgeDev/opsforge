package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/approver"
)

// terminal answers each question and records what was on screen when it was asked.
type terminal struct {
	out     bytes.Buffer
	answers []string
	seen    []string
}

func (t *terminal) ask(q string) (string, error) {
	t.seen = append(t.seen, t.out.String())
	t.out.Reset()
	t.out.WriteString(q + "\n")
	if len(t.answers) == 0 {
		return "a", nil // the worst case: the person keeps answering "a"
	}
	a := t.answers[0]
	t.answers = t.answers[1:]
	return a, nil
}

func size() (int, int) { return 80, 24 }

func long() string {
	var b strings.Builder
	for i := range 100 {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

// Nothing can be approved before the end of the review has been shown.
func TestReviewCannotBeApprovedUnseen(t *testing.T) {
	term := &terminal{}
	d, _, err := review(long(), false, size, term.ask, &term.out)
	if err != nil || d == approver.Approve {
		t.Fatalf("approved after %d questions, err %v", len(term.seen), err)
	}
	for _, s := range term.seen {
		if strings.Contains(s, "line 99") {
			t.Fatal("answering a at a page break showed the rest")
		}
	}
}

func TestReviewPagesThenApproves(t *testing.T) {
	term := &terminal{answers: []string{"", "", "", ""}}
	d, _, err := review(long(), false, size, term.ask, &term.out)
	if err != nil || d != approver.Approve {
		t.Fatal(d, err, len(term.seen))
	}
	all := ""
	for _, s := range term.seen {
		if n := strings.Count(s, "\n"); n > 24 {
			t.Errorf("%d rows between two questions", n)
		}
		all += s
	}
	for i := range 100 {
		if !strings.Contains(all, fmt.Sprintf("line %d\n", i)) {
			t.Fatal("never shown: line", i)
		}
	}
}

func TestReviewRejectAndLeaveFromAPage(t *testing.T) {
	term := &terminal{answers: []string{"r", "too long"}}
	if d, reason, _ := review(long(), false, size, term.ask, &term.out); d != approver.Reject || reason != "too long" {
		t.Fatal(d, reason)
	}
	term = &terminal{answers: []string{"q"}}
	if d, _, _ := review(long(), false, size, term.ask, &term.out); d != approver.Quit || len(term.seen) != 1 {
		t.Fatal(d, len(term.seen))
	}
}

// A long line must not push rows off the screen, nor start a row that looks
// like it was written by OpsForge.
func TestReviewWrapsLongLines(t *testing.T) {
	screen := "+ " + strings.Repeat(" ", 78) + "SUMMARY nothing to see" + strings.Repeat("界", 2000) + "\n"
	term := &terminal{answers: []string{"", "", "", "", "", "", "", ""}}
	review(screen, false, size, term.ask, &term.out)
	if len(term.seen) < 2 {
		t.Fatal("a line of 4000 columns was not paged")
	}
	for _, s := range term.seen {
		for _, row := range strings.Split(s, "\n") {
			if strings.HasPrefix(row, "SUMMARY") {
				t.Fatal("content reached the first column")
			}
		}
	}
}

func TestReviewShortScreenAsksOnce(t *testing.T) {
	term := &terminal{}
	if d, _, _ := review("  one\n  two\n", true, size, term.ask, &term.out); d != approver.Approve || len(term.seen) != 1 ||
		!strings.Contains(term.seen[0], "UNPROTECTED") {
		t.Fatal(d, term.seen)
	}
}

// A long review opens with its summary, so what it covers is seen before the
// first page break, and ends with it next to the question.
func TestReviewLongScreenStartsWithSummary(t *testing.T) {
	term := &terminal{answers: []string{"", "", "", "", ""}}
	review(long()+"\nSUMMARY\n  evil.tf (new file) +1 -0\n", false, size, term.ask, &term.out)
	if len(term.seen) < 2 || !strings.Contains(term.seen[0], "evil.tf") || !strings.Contains(term.seen[len(term.seen)-1], "evil.tf") {
		t.Fatal(term.seen)
	}
}
