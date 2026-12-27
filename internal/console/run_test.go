package console

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/sdk"
	"golang.org/x/sys/unix"
)

const (
	showCursor = "\x1b[?25h"
	hideCursor = "\x1b[?25l"
	leaveAlt   = "\x1b[?1049l"
	enterAlt   = "\x1b[?1049h"
)

// TestConsoleProcess is not a test: it is the console, started by the tests
// below on a terminal of its own.
func TestConsoleProcess(t *testing.T) {
	dir := os.Getenv("CONSOLE_TEST_STATE")
	if dir == "" {
		t.Skip("started by the other tests")
	}
	d, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("CONSOLE_TEST_FAST") != "" {
		redrawEvery = 40 * time.Millisecond
	}
	if os.Getenv("CONSOLE_TEST_ERROR") != "" {
		waitInput = func(int, int, time.Duration) (ready, error) { return 0, errors.New("broken terminal") }
	}
	err = Run(sdk.New(intake.New(d)), false, os.Getenv("CONSOLE_TEST_SELF"))
	if err != nil {
		os.Stderr.WriteString("RUN: " + err.Error() + "\n")
		os.Exit(3)
	}
	os.Exit(0)
}

type session struct {
	t             *testing.T
	cmd           *exec.Cmd
	master, slave *os.File
	before        *unix.Termios
	mu            sync.Mutex
	out           strings.Builder
	in            *intake.Intake
	stderr        strings.Builder
}

func start(t *testing.T, self string, env ...string) *session {
	t.Helper()
	in, _ := setup(t)
	s := &session{t: t, in: in}
	s.master, s.slave = openPTY(t)
	t.Cleanup(func() { s.master.Close(); s.slave.Close() })
	if err := unix.IoctlSetWinsize(int(s.master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 30, Col: 80}); err != nil {
		t.Fatal(err)
	}
	s.before = s.termios()
	s.cmd = exec.Command(os.Args[0], "-test.run=^TestConsoleProcess$")
	s.cmd.Env = append(append(os.Environ(), "CONSOLE_TEST_STATE="+in.Dir.Root, "CONSOLE_TEST_SELF="+self, "NO_COLOR=1"), env...) // the tests match plain text
	s.cmd.Stdin, s.cmd.Stdout, s.cmd.Stderr = s.slave, s.slave, &s.stderr
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := s.master.Read(b)
			s.mu.Lock()
			s.out.Write(b[:n])
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s
}

func (s *session) run() {
	s.t.Helper()
	if err := s.cmd.Start(); err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { s.cmd.Process.Kill() })
}

func (s *session) termios() *unix.Termios {
	s.t.Helper()
	v, err := unix.IoctlGetTermios(int(s.slave.Fd()), getTermios)
	if err != nil {
		s.t.Fatal(err)
	}
	return v
}

func (s *session) text() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out.String()
}

// until waits for text after position from, and returns where it ends.
func (s *session) until(from int, want string) int {
	s.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if i := strings.Index(s.text()[from:], want); i >= 0 {
			return from + i + len(want)
		}
	}
	s.t.Fatalf("no %q in %q", want, s.text()[from:])
	return 0
}

func (s *session) send(k string) {
	s.t.Helper()
	if _, err := s.master.WriteString(k); err != nil {
		s.t.Fatal(err)
	}
}

// restored checks the terminal after the console ended.
func (s *session) restored(code int) {
	s.t.Helper()
	done := make(chan struct{})
	go func() { s.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		s.t.Fatal("the console did not end")
	}
	if c := s.cmd.ProcessState.ExitCode(); c != code {
		s.t.Errorf("exit code %d, want %d: %s", c, code, s.stderr.String())
	}
	s.until(0, leaveAlt)
	if *s.termios() != *s.before {
		s.t.Error("the terminal mode was not restored")
	}
	v := s.text()
	if strings.LastIndex(v, showCursor) < strings.LastIndex(v, hideCursor) || strings.LastIndex(v, leaveAlt) < strings.LastIndex(v, enterAlt) {
		s.t.Errorf("the cursor or the screen was not restored: %q", v[max(0, len(v)-80):])
	}
}

func TestTerminalRestored(t *testing.T) {
	for name, c := range map[string]struct {
		end  func(*session)
		code int
		env  string
	}{
		"quit":   {func(s *session) { s.send("q") }, 0, ""},
		"ctrl-c": {func(s *session) { s.send("\x03") }, 0, ""},
		"term":   {func(s *session) { s.cmd.Process.Signal(syscall.SIGTERM) }, 3, ""},
		"hup":    {func(s *session) { s.cmd.Process.Signal(syscall.SIGHUP) }, 3, ""},
		"int":    {func(s *session) { s.cmd.Process.Signal(syscall.SIGINT) }, 3, ""},
		"error":  {func(*session) {}, 3, "CONSOLE_TEST_ERROR=1"},
		"prompt": {func(s *session) { s.send("n"); s.until(0, "folder to register"); s.cmd.Process.Signal(syscall.SIGTERM) }, 3, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := start(t, "/nonexistent", c.env)
			s.run()
			at := s.until(0, "q quit")
			if c.env == "" {
				if !strings.Contains(s.text()[:at], hideCursor) {
					t.Error("the cursor is not hidden")
				}
				if *s.termios() == *s.before {
					t.Error("not in raw mode")
				}
			}
			c.end(s)
			s.restored(c.code)
		})
	}
}

// The approver gets a normal terminal, every key typed for it, and no output
// from the console, however often the console redraws.
func TestApprovalHandoff(t *testing.T) {
	t.Parallel()
	self := filepath.Join(t.TempDir(), "self")
	script := "#!/bin/sh\necho \"CHILD $1 $2\"\nstty -a\necho READY\nread x\necho \"GOT<$x>\"\nread y\necho \"END<$y>\"\n"
	if err := os.WriteFile(self, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s := start(t, self, "CONSOLE_TEST_FAST=1")
	id, err := s.in.ProposeChange("s", "demo", []changeset.Input{{Path: "a", Content: "x\n"}})
	if err != nil {
		t.Fatal(err)
	}
	s.run()
	at := s.until(0, "> PRODUCTION demo")
	s.send("l")
	at = s.until(at, "pending requests")
	s.send("l")
	at = s.until(at, "a approve")
	time.Sleep(200 * time.Millisecond) // five redraws, if there were any
	if v := s.text()[at:]; strings.Contains(v, "\x1b[2J") {
		t.Fatalf("the review was redrawn: %q", v)
	}
	s.send("a")
	child := s.until(at, "CHILD approve "+id)
	if v := s.text()[at:child]; !strings.Contains(v, showCursor) || !strings.Contains(v, leaveAlt) {
		t.Fatalf("the approver started before the screen was restored: %q", v)
	}
	ready := s.until(child, "READY")
	if v := s.text()[child:ready]; strings.Contains(v, "-icanon") || strings.Contains(v, "-echo ") || strings.Contains(v, "-isig") {
		t.Fatalf("the approver got a raw terminal: %s", v)
	}
	time.Sleep(200 * time.Millisecond)
	s.send("first line\r")
	time.Sleep(200 * time.Millisecond)
	s.until(ready, "GOT<first line>")
	s.send("second\r")
	s.until(ready, "END<second>")
	back := s.until(ready, "press enter to return")
	time.Sleep(200 * time.Millisecond)
	if v := s.text()[child:]; strings.Contains(v, "\x1b") {
		t.Fatalf("the console wrote during the approval: %q", v)
	}
	s.send("\r")
	at = s.until(back, "Last operation")
	if v := s.text()[back:at]; !strings.Contains(v, enterAlt) || !strings.Contains(v, hideCursor) {
		t.Fatalf("the console did not come back: %q", v)
	}
	s.send("q")
	s.restored(0)
}

func TestCtrlCAmongOtherKeys(t *testing.T) {
	for _, s := range []string{"\x03\x03", "j\x03", "\x1b[B\x03", "\x03q"} {
		for _, typing := range []bool{false, true} {
			if k := Keys([]byte(s), typing); len(k) != 1 || k[0] != "ctrl-c" {
				t.Errorf("%q: %q", s, k)
			}
		}
	}
}

// A child that leaves the terminal changed does not change what the console
// gives back.
func TestChildLeavesTerminalChanged(t *testing.T) {
	t.Parallel()
	self := filepath.Join(t.TempDir(), "self")
	if err := os.WriteFile(self, []byte("#!/bin/sh\nstty -echo\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := start(t, self)
	if _, err := s.in.ProposeChange("s", "demo", []changeset.Input{{Path: "a", Content: "x\n"}}); err != nil {
		t.Fatal(err)
	}
	s.run()
	at := s.until(0, "> PRODUCTION demo")
	s.send("l")
	at = s.until(at, "pending requests")
	s.send("l")
	at = s.until(at, "a approve")
	s.send("a")
	at = s.until(at, "press enter to return")
	if *s.termios() != *s.before {
		t.Error("the terminal was not restored after the approver")
	}
	s.send("\r")
	s.until(at, "Last operation")
	s.send("q")
	s.restored(0)
}

// A request that arrives shows without a key; a prompt is left alone.
func TestRedraw(t *testing.T) {
	t.Parallel()
	s := start(t, "/nonexistent", "CONSOLE_TEST_FAST=1")
	s.run()
	at := s.until(0, "[0 waiting]")
	if _, err := s.in.ProposeChange("s", "demo", []changeset.Input{{Path: "a", Content: "x\n"}}); err != nil {
		t.Fatal(err)
	}
	at = s.until(at, "[1 waiting]")
	s.send("n")
	at = s.until(at, "folder to register")
	at = s.until(at, "): "+showCursor) // typing needs a cursor
	time.Sleep(200 * time.Millisecond)
	if v := s.text()[at:]; v != "" {
		t.Fatalf("redrawn during a prompt: %q", v)
	}
	s.send("\x03")
	s.restored(0)
}

// A signal that arrives just before the approver starts is not lost.
func TestSignalAtTheHandoff(t *testing.T) {
	master, slave := openPTY(t)
	defer master.Close()
	defer slave.Close()
	for range 50 {
		s, err := enterScreen(int(slave.Fd()))
		if err != nil {
			t.Fatal(err)
		}
		s.signals <- syscall.SIGTERM
		if err := s.leave(); err != nil {
			t.Fatal(err)
		}
		if s.stopped() == nil {
			t.Fatal("the signal was lost")
		}
		if err := s.leave(); err != nil {
			t.Fatal("a second leave:", err)
		}
	}
}
