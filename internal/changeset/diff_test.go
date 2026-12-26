package changeset

import (
	"slices"
	"strings"
	"testing"
)

const noEOL = `\ No newline at end of file`

func TestDiffMissingFinalNewline(t *testing.T) {
	for _, c := range []struct{ old, new, want string }{
		{"a\n", "a", "- a\n+ a\n" + noEOL + "\n"},
		{"a", "a\n", "- a\n" + noEOL + "\n+ a\n"},
		{"", "a", "+ a\n" + noEOL + "\n"},
		{"x\na", "y\na", "- x\n+ y\n  a\n" + noEOL + "\n"},
	} {
		if got := Diff(c.old, c.new); got != c.want {
			t.Errorf("%q -> %q:\n%s", c.old, c.new, got)
		}
	}
}

// Every content line has a prefix, so only the engine writes the marker.
func TestDiffMarkerCannotBeFaked(t *testing.T) {
	got := Diff("", noEOL+"\n\r"+noEOL+"\n\x00\n")
	if slices.Contains(strings.Split(got, "\n"), noEOL) {
		t.Fatal(got)
	}
	if !strings.Contains(got, `+ \x00   <- escaped`) {
		t.Fatal("a real NUL is no longer marked", got)
	}
}
