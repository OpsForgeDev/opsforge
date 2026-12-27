package audit

import (
	"errors"
	"io"
	"os"
	"os/exec"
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

// An assistant's entry needs room below its limit; a person's does not. Full
// says the same as the next refusal.
func TestAssistantLimit(t *testing.T) {
	const limit = 64 << 10
	size := func(l Log) int64 {
		fi, err := os.Stat(l.Dir.Path(file))
		if err != nil {
			t.Fatal(err)
		}
		return fi.Size()
	}
	check := func(l Log, full bool) {
		t.Helper()
		if got, err := l.Full(); err != nil || got != full {
			t.Fatalf("full is %v, want %v (%v)", got, full, err)
		}
		before := size(l)
		err := l.AppendAssistant(Event{Kind: "proposed"})
		if full && (!errors.Is(err, ErrFull) || size(l) != before) || !full && err != nil {
			t.Fatalf("full %v: %v, %d bytes added", full, err, size(l)-before)
		}
		if size(l) > limit {
			t.Fatal("over the limit")
		}
	}
	l := open(t)
	l.Limit = limit
	if full, err := l.Full(); full || err != nil {
		t.Fatal("no log yet:", full, err)
	}
	if err := l.AppendAssistant(Event{Kind: "proposed"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Append(Event{Kind: "x", Detail: strings.Repeat("x", limit-1800)}); err != nil {
		t.Fatal(err)
	}
	for size(l)+entryRoom <= limit {
		check(l, false)
	}
	check(l, true)
	// An entry larger than the room kept for one is measured, not assumed.
	big := open(t)
	big.Limit = limit
	if err := big.Append(Event{Kind: "x", Detail: strings.Repeat("x", limit-1800)}); err != nil {
		t.Fatal(err)
	}
	if err := big.AppendAssistant(Event{Kind: "proposed", Detail: strings.Repeat("x", 1700)}); !errors.Is(err, ErrFull) {
		t.Fatal(err)
	}
	// People go on, over the limit too.
	for range 4 {
		if err := l.Append(Event{Kind: "rejected"}); err != nil {
			t.Fatal(err)
		}
	}
	if size(l) <= limit {
		t.Fatal("not over the limit")
	}
	full, err := l.Full()
	if _, rerr := l.Read(); !full || err != nil || rerr != nil {
		t.Fatal(full, err, rerr)
	}
	if err := l.AppendAssistant(Event{Kind: "proposed"}); !errors.Is(err, ErrFull) {
		t.Fatal(err)
	}
}

// The limit that is used when nothing sets one leaves 16 MiB for people.
func TestAssistantLimitDefault(t *testing.T) {
	if AssistantLimit != 48<<20 || state.MaxFile-AssistantLimit != 16<<20 {
		t.Fatal(AssistantLimit, state.MaxFile)
	}
	l := open(t)
	if err := l.Append(Event{Kind: "x", Detail: strings.Repeat("x", AssistantLimit-1000)}); err != nil {
		t.Fatal(err)
	}
	if err := l.AppendAssistant(Event{Kind: "proposed"}); err != nil {
		t.Fatal("below the limit:", err)
	}
	if err := l.AppendAssistant(Event{Kind: "proposed"}); !errors.Is(err, ErrFull) {
		t.Fatal("at the limit:", err)
	}
	if err := l.Append(Event{Kind: "rejected"}); err != nil {
		t.Fatal("a person at the limit:", err)
	}
}

// TestAppendProcess is not a test: it adds entries from a process of its own,
// started by the test below.
func TestAppendProcess(t *testing.T) {
	dir := os.Getenv("AUDIT_TEST_STATE")
	if dir == "" {
		t.Skip("started by the other test")
	}
	d, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	l := Log{Dir: d, Limit: 16 << 10}
	os.Stdout.WriteString("ready\n")
	os.Stdin.Read(make([]byte, 1)) // until every process is ready
	for {
		if err := l.AppendAssistant(Event{Kind: "proposed"}); errors.Is(err, ErrFull) {
			os.Exit(0)
		} else if err != nil {
			t.Fatal(err)
		}
	}
}

// The size is checked under the lock of the write. Nothing but that lock keeps
// these processes apart: requests also hold the lock of the queue.
func TestAssistantLimitAcrossProcesses(t *testing.T) {
	for range 5 {
		l := open(t)
		if err := l.Append(Event{Kind: "x", Detail: strings.Repeat("x", 14<<10)}); err != nil {
			t.Fatal(err)
		}
		var wait []func() error
		var start []io.Closer
		for range 6 {
			cmd := exec.Command(os.Args[0], "-test.run=^TestAppendProcess$")
			cmd.Env = append(os.Environ(), "AUDIT_TEST_STATE="+l.Dir.Root)
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadFull(out, make([]byte, len("ready\n"))); err != nil {
				t.Fatal(err)
			}
			start, wait = append(start, in), append(wait, cmd.Wait)
		}
		for _, in := range start {
			in.Close()
		}
		for _, w := range wait {
			if err := w(); err != nil {
				t.Fatal(err)
			}
		}
		_, size, err := l.read()
		if err != nil || size > 16<<10 || size+entryRoom <= 16<<10 {
			t.Fatal(size, err)
		}
	}
}
