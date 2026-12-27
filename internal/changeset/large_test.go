package changeset

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func count(diff string) (added, removed int) {
	for _, l := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(l, "+ "):
			added++
		case strings.HasPrefix(l, "- "):
			removed++
		}
	}
	return
}

// A small edit stays small however long the file is.
func TestDiffLargeFile(t *testing.T) {
	for _, n := range []int{2001, 10000, 100000} {
		lines := make([]string, n)
		for i := range lines {
			lines[i] = "x = 1\n"
		}
		old := strings.Join(lines, "")
		lines[n/2] = "x = \"EVIL\"\n"
		got := Diff(old, strings.Join(lines, ""))
		if a, r := count(got); a != 1 || r != 1 || !strings.Contains(got, `+ x = "EVIL"`) {
			t.Errorf("%d lines: +%d -%d", n, a, r)
		}
	}
}

// Edits at both ends of a large file, with many lines added between.
func TestDiffLargeInsertions(t *testing.T) {
	var old, new strings.Builder
	new.WriteString("first changed\n")
	old.WriteString("first\n")
	for i := range 3000 {
		old.WriteString("same\n")
		new.WriteString("same\n")
		if i%2 == 0 {
			new.WriteString("\n")
		}
	}
	old.WriteString("last\n")
	new.WriteString("last changed\n")
	if a, r := count(Diff(old.String(), new.String())); a != 1502 || r != 2 {
		t.Errorf("+%d -%d", a, r)
	}
}

// The diff is minimal and loses no line, checked against a plain LCS table.
func TestDiffMatchesLCS(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	text := func() []string {
		l := make([]string, rng.IntN(30))
		for i := range l {
			l[i] = string(rune('a'+rng.IntN(4))) + "\n"
		}
		return l
	}
	for range 3000 {
		a, b := text(), text()
		table := make([][]int, len(a)+1)
		for i := range table {
			table[i] = make([]int, len(b)+1)
		}
		for i := len(a) - 1; i >= 0; i-- {
			for j := len(b) - 1; j >= 0; j-- {
				if a[i] == b[j] {
					table[i][j] = table[i+1][j+1] + 1
				} else {
					table[i][j] = max(table[i+1][j], table[i][j+1])
				}
			}
		}
		var oldSide, newSide []string
		changed := 0
		ops, complete := edits(a, b)
		if !complete {
			t.Fatal("gave up")
		}
		for _, op := range ops {
			if op[0] != '+' {
				oldSide = append(oldSide, op[1:])
			}
			if op[0] != '-' {
				newSide = append(newSide, op[1:])
			}
			if op[0] != ' ' {
				changed++
			}
		}
		if strings.Join(oldSide, "") != strings.Join(a, "") || strings.Join(newSide, "") != strings.Join(b, "") ||
			changed != len(a)+len(b)-2*table[0][0] {
			t.Fatalf("%q -> %q: %q", a, b, ops)
		}
	}
}

// Past the bound nothing is left out, and the screen says what happened.
func TestDiffGivesUpLoudly(t *testing.T) {
	defer func(n int) { maxSteps = n }(maxSteps)
	maxSteps = 4
	c := Compare("a\nb\nc\nd\n", "b\nx\nd\ny\n")
	if !c.Whole || c.Added != 4 || c.Removed != 4 || !strings.Contains(c.Text, "too different") {
		t.Fatalf("%+v", c)
	}
}
