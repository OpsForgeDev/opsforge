package changeset

import (
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

// maxCells bounds the diff table; above it the whole file is shown as replaced.
const maxCells = 4_000_000

// Diff renders old to new with 3 lines of context. Every changed line is shown.
// A line holding anything invisible is escaped and marked; other lines are
// shown exactly as written, so backslashes in code stay readable.
func Diff(old, new string) string {
	a, b := lines(old), lines(new)
	var ops []string // prefix byte + line
	if len(a)*len(b) > maxCells {
		for _, l := range a {
			ops = append(ops, "-"+l)
		}
		for _, l := range b {
			ops = append(ops, "+"+l)
		}
	} else {
		lcs := make([][]int32, len(a)+1)
		for i := range lcs {
			lcs[i] = make([]int32, len(b)+1)
		}
		for i := len(a) - 1; i >= 0; i-- {
			for j := len(b) - 1; j >= 0; j-- {
				if a[i] == b[j] {
					lcs[i][j] = lcs[i+1][j+1] + 1
				} else {
					lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
				}
			}
		}
		i, j := 0, 0
		for i < len(a) || j < len(b) {
			switch {
			case i < len(a) && j < len(b) && a[i] == b[j]:
				ops = append(ops, " "+a[i])
				i, j = i+1, j+1
			case i < len(a) && (j == len(b) || lcs[i+1][j] >= lcs[i][j+1]):
				ops = append(ops, "-"+a[i])
				i++
			default:
				ops = append(ops, "+"+b[j])
				j++
			}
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
	return out.String()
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
