package changeset

import (
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

// Compared is the difference between two versions of a file.
type Compared struct {
	Text           string
	Added, Removed int
	// Whole means the file was too different to compare line by line, so it is
	// shown as removed and added whole.
	Whole bool
	// Blank is the longest run of added lines that show nothing.
	Blank int
}

// Diff renders old to new with 3 lines of context. Every changed line is shown.
// A line holding anything invisible is escaped and marked; other lines are
// shown exactly as written, so backslashes in code stay readable.
func Diff(old, new string) string { return Compare(old, new).Text }

// Compare is Diff with the line counts.
func Compare(old, new string) Compared {
	ops, complete := edits(lines(old), lines(new))
	c := Compared{Whole: !complete}
	run := 0
	for _, o := range ops {
		if o[0] == '+' && strings.TrimSpace(o[1:]) == "" {
			run++
			c.Blank = max(c.Blank, run)
		} else {
			run = 0
		}
		switch o[0] {
		case '+':
			c.Added++
		case '-':
			c.Removed++
		}
	}
	show := make([]bool, len(ops))
	for i, o := range ops {
		if o[0] != ' ' {
			for k := max(0, i-3); k < min(len(ops), i+4); k++ {
				show[k] = true
			}
		}
	}
	var out strings.Builder
	if c.Whole {
		out.WriteString("  (too different to compare line by line: all old lines, then all new lines)\n")
	}
	skipped := false
	for i, o := range ops {
		if !show[i] {
			skipped = true
			continue
		}
		if skipped {
			out.WriteString("  ...\n")
			skipped = false
		}
		// Tabs are common in source; show them as spaces.
		line, ended := strings.CutSuffix(o[1:], "\n")
		text := strings.ReplaceAll(line, "\t", "    ")
		if !operation.Printable(text) {
			text = operation.Escape(text) + "   <- escaped: has non-printing characters"
		}
		out.WriteString(o[:1] + " " + text + "\n")
		// At the start of a row, where no content line can begin.
		if !ended {
			out.WriteString("\\ No newline at end of file\n")
		}
	}
	c.Text = out.String()
	return c
}

// lines splits after each newline, so a last line without one differs from the
// same line with one.
func lines(s string) []string {
	l := strings.SplitAfter(s, "\n")
	if l[len(l)-1] == "" {
		return l[:len(l)-1]
	}
	return l
}
