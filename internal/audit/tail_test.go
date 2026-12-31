package audit

import (
	"os"
	"strings"
	"testing"
)

func edit(t *testing.T, l Log, f func(string) string) {
	t.Helper()
	p := l.Dir.Path(file)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(f(string(b))), 0o600); err != nil {
		t.Fatal(err)
	}
}

func three(t *testing.T) Log {
	t.Helper()
	l := open(t)
	for _, k := range []string{"a", "b", "c"} {
		if err := l.Append(Event{Kind: k}); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

var fromAssistant = map[string]func(Log) error{
	"proposal": func(l Log) error { return l.AppendAssistant(Event{Kind: "proposed"}) },
	"cancel":   func(l Log) error { return l.AppendCancel(Event{Kind: "cancelled"}) },
}

// An assistant's entry checks the entry it follows, and gives the same chain.
func TestAssistantEntryFollowsTheLast(t *testing.T) {
	for name, add := range fromAssistant {
		l := three(t)
		if err := add(l); err != nil {
			t.Fatal(name, err)
		}
		if ev, err := l.Read(); err != nil || len(ev) != 4 || ev[3].Seq != 4 {
			t.Fatal(name, len(ev), err)
		}
		for what, f := range map[string]func(string) string{
			"edited":    func(s string) string { return strings.Replace(s, `"seq":4,`, `"seq":5,`, 1) },
			"partial":   func(s string) string { return s[:len(s)-4] },
			"truncated": func(string) string { return "" },
			"spacing":   func(s string) string { return strings.Replace(s, `"seq":4,`, `"seq": 4,`, 1) },
			"blank":     func(s string) string { return s + "\n" },
		} {
			l := three(t)
			if err := add(l); err != nil {
				t.Fatal(err)
			}
			edit(t, l, f)
			if err := add(l); err == nil {
				t.Errorf("%s added after a last entry that is %s", name, what)
			}
		}
		if err := add(open(t)); err != nil {
			t.Error(name, "as the first entry:", err)
		}
	}
}

// S8: what an assistant adds does not hide damage further up. The next decision
// of a person checks the whole chain, is refused, and so nothing runs.
func TestS8DamageStopsPeopleAfterAnAssistant(t *testing.T) {
	for name, add := range fromAssistant {
		l := three(t)
		edit(t, l, func(s string) string { return strings.Replace(s, `"kind":"a"`, `"kind":"z"`, 1) })
		add(l)
		if err := l.Append(Event{Kind: "approved"}); err == nil {
			t.Errorf("%s: a decision was added to a broken log", name)
		}
		if _, err := l.Read(); err == nil {
			t.Errorf("%s: not detected", name)
		}
	}
}

// A last entry longer than what is read at first is still checked whole.
func TestLongLastEntry(t *testing.T) {
	for name, add := range fromAssistant {
		l := three(t)
		if err := l.Append(Event{Kind: "x", Detail: strings.Repeat("x", 3*tailRoom)}); err != nil {
			t.Fatal(err)
		}
		if err := add(l); err != nil {
			t.Fatal(name, err)
		}
		if ev, err := l.Read(); err != nil || len(ev) != 5 {
			t.Fatal(name, len(ev), err)
		}
	}
}
