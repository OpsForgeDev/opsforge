package main

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/OpsForgeDev/opsforge/internal/approver"
)

// review shows the screen a terminal page at a time and returns the person's
// decision. Approval is offered only after the last page. That shows the text
// was on the screen, not that it was read.
func review(screen string, unprotected bool, size func() (int, int), ask func(string) (string, error), out io.Writer) (approver.Decision, string, error) {
	text := "\n" + screen + "\n"
	// Repeat what matters most next to the question.
	if unprotected {
		text += "  UNPROTECTED MODE\n"
	}
	if strings.Contains(screen, "PRODUCTION TARGET") {
		text += "  THIS IS A PRODUCTION TARGET\n"
	}
	width, height := size()
	if width <= 0 || height <= 0 {
		width, height = 80, 24
	}
	rows := wrap(text, width)
	// Room for the question, which may itself wrap, and the answer.
	page := max(height-3, 1)
	// A long review also starts with its summary.
	if i := strings.LastIndex(screen, "\nSUMMARY\n"); i >= 0 && len(rows) > page {
		rows = append(wrap(screen[i:]+"\nFULL REVIEW\n", width), rows...)
	}

	reject := func() (approver.Decision, string, error) {
		reason, err := ask("reason: ")
		return approver.Reject, reason, err
	}
	for shown := 0; ; {
		next := min(shown+page, len(rows))
		for _, row := range rows[shown:next] {
			fmt.Fprintln(out, row)
		}
		shown = next
		if shown == len(rows) {
			break
		}
		answer, err := ask(fmt.Sprintf("-- %d of %d rows. Enter: more, r: reject, q: leave pending: ", shown, len(rows)))
		switch {
		case err != nil:
			return approver.Quit, "", err
		case answer == "r":
			return reject()
		case answer != "":
			fmt.Fprintln(out, "Not approved: approval is offered after the last row. The request stays pending.")
			return approver.Quit, "", nil
		}
	}
	answer, err := ask("a approve, r reject, anything else leaves it pending: ")
	switch {
	case err != nil:
		return approver.Quit, "", err
	case answer == "a":
		return approver.Approve, "", nil
	case answer == "r":
		return reject()
	}
	return approver.Quit, "", nil
}

// wrap breaks text into rows no wider than the terminal, so rows can be counted
// and no content starts a row unmarked. Characters outside ASCII count as two
// columns: some are that wide, and too early a break is harmless.
func wrap(text string, width int) []string {
	const mark = "  ~ "
	width = max(width, len(mark)+2)
	var rows []string
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		start, used, prefix := 0, 0, ""
		for i, r := range line {
			w := 1
			if r >= utf8.RuneSelf {
				w = 2
			}
			if used+w > width {
				rows = append(rows, prefix+line[start:i])
				start, used, prefix = i, len(mark), mark
			}
			used += w
		}
		rows = append(rows, prefix+line[start:])
	}
	return rows
}
