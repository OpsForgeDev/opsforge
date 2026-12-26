package audit

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/state"
)

func open(t *testing.T) Log {
	d, err := state.Open(filepath.Join(t.TempDir(), "s"))
	if err != nil {
		t.Fatal(err)
	}
	return Log{Dir: d}
}

// S8: concurrent writers keep one chain.
func TestS8Concurrent(t *testing.T) {
	l := open(t)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if err := l.Append(Event{Kind: "x"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if ev, err := l.Read(); err != nil || len(ev) != 20 {
		t.Fatal(len(ev), err)
	}
}

// S8: tampering is detected and blocks further records.
func TestS8Tamper(t *testing.T) {
	tamper := map[string]func(string) string{
		"edit":        func(s string) string { return strings.Replace(s, `"kind":"a"`, `"kind":"z"`, 1) },
		"delete line": func(s string) string { _, rest, _ := strings.Cut(s, "\n"); return rest },
		"reorder": func(s string) string {
			l := strings.SplitAfter(s, "\n")
			return l[1] + l[0] + l[2]
		},
		"partial":  func(s string) string { return s[:len(s)-4] },
		"truncate": func(string) string { return "" },
		"spacing":  func(s string) string { return strings.Replace(s, `"seq":1,`, `"seq": 1,`, 1) },
	}
	for name, f := range tamper {
		l := open(t)
		for _, k := range []string{"a", "b", "c"} {
			if err := l.Append(Event{Kind: k}); err != nil {
				t.Fatal(err)
			}
		}
		p := l.Dir.Path(file)
		b, _ := os.ReadFile(p)
		if err := os.WriteFile(p, []byte(f(string(b))), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := l.Read(); err == nil {
			t.Errorf("%s not detected", name)
		}
		if err := l.Append(Event{Kind: "d"}); err == nil {
			t.Errorf("%s: appended to a broken log", name)
		}
	}
}
