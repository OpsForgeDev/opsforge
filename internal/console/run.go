package console

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/OpsForgeDev/opsforge/sdk"
)

// Keys splits one terminal read into key names. Several printable characters at
// once are a paste; outside a text prompt they are ignored.
func Keys(b []byte, typing bool) []string {
	// Ctrl-C leaves, also when it is read together with other keys.
	if bytes.IndexByte(b, 0x03) >= 0 {
		return []string{"ctrl-c"}
	}
	switch s := string(b); s {
	case "\x1b[A", "\x1bOA":
		return []string{"up"}
	case "\x1b[B", "\x1bOB":
		return []string{"down"}
	case "\x1b[C", "\x1bOC":
		return []string{"right"}
	case "\x1b[D", "\x1bOD":
		return []string{"left"}
	case "\r", "\n":
		return []string{"enter"}
	case "\x1b":
		return []string{"esc"}
	case "\x7f", "\b":
		return []string{"backspace"}
	default:
		if strings.HasPrefix(s, "\x1b") {
			return nil
		}
		var out []string
		for _, r := range s {
			if unicode.IsGraphic(r) {
				out = append(out, string(r))
			}
		}
		if !typing && len(out) > 1 {
			return nil
		}
		return out
	}
}

// redrawEvery is how often the lists and the history refresh by themselves.
var redrawEvery = 30 * time.Second

type ready int

const (
	timedOut ready = iota
	inputReady
	signalled
)

// waitInput waits until the terminal has input, a signal came or d passed. It
// reads nothing: the loop is the only reader, and only when there is input, so
// that no key meant for the approval prompt is taken.
var waitInput = func(in, sig int, d time.Duration) (ready, error) {
	end := time.Now().Add(d)
	for {
		var set unix.FdSet
		set.Set(in)
		set.Set(sig)
		left := unix.NsecToTimeval(max(0, time.Until(end)).Nanoseconds())
		n, err := unix.Select(max(in, sig)+1, &set, nil, nil, &left)
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case err != nil:
			return 0, err
		case n == 0:
			return timedOut, nil
		case set.IsSet(sig):
			return signalled, nil
		}
		return inputReady, nil
	}
}

// screenMode is the terminal while the console owns it: raw, on the alternate
// screen, without a cursor. leave undoes all of it.
type screenMode struct {
	fd      int
	old     *term.State
	signals chan os.Signal
	wake, w *os.File      // a byte arrives here with a signal
	got     atomic.Value  // the first signal
	done    chan struct{} // closed when no signal is left to handle
}

func enterScreen(fd int) (*screenMode, error) {
	s := &screenMode{fd: fd, signals: make(chan os.Signal, 1), done: make(chan struct{})}
	var err error
	if s.wake, s.w, err = os.Pipe(); err != nil {
		return nil, err
	}
	// Before the terminal changes, so that no signal finds it changed and
	// ends the process. An ignored signal (nohup) stays ignored.
	for _, sig := range []os.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT} {
		if !signal.Ignored(sig) {
			signal.Notify(s.signals, sig)
		}
	}
	go func() {
		defer close(s.done)
		defer s.w.Close()
		for sig := range s.signals {
			s.got.CompareAndSwap(nil, sig.String())
			s.w.Write([]byte{0})
		}
	}()
	if s.old, err = term.MakeRaw(fd); err != nil {
		s.stop()
		return nil, err
	}
	fmt.Print("\x1b[?1049h\x1b[?25l")
	return s, nil
}

func (s *screenMode) stop() {
	signal.Stop(s.signals) // from here a signal ends the process, as usual
	close(s.signals)
	<-s.done
	s.wake.Close()
}

// leave gives the terminal back as it was found. A second call does nothing.
func (s *screenMode) leave() error {
	if s.old == nil {
		return nil
	}
	fmt.Print("\x1b[0m\x1b[?25h\x1b[?1049l")
	err := term.Restore(s.fd, s.old)
	s.old = nil
	s.stop()
	return err
}

// stopped is the error for a signal that arrived, or nil.
func (s *screenMode) stopped() error {
	if sig := s.got.Load(); sig != nil {
		return fmt.Errorf("stopped: %v", sig)
	}
	return nil
}

// Run drives the model on the terminal. self is the opsforge binary.
func Run(c *sdk.Client, unprotected bool, self string) error {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("the console needs a terminal")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	m := NewModel(c, unprotected, cwd)
	m.loadTheme(os.Getenv)
	s, err := enterScreen(fd)
	if err != nil {
		return err
	}
	defer func() { s.leave() }() // s changes after each approval

	buf := make([]byte, 1024)
	next := time.Now().Add(redrawEvery)
	for draw := true; ; {
		if draw {
			m.draw()
		}
		draw = true
		what, err := waitInput(fd, int(s.wake.Fd()), time.Until(next))
		if err != nil {
			return err
		}
		switch what {
		case signalled:
			return s.stopped()
		case timedOut:
			draw = m.Tick()
			next = time.Now().Add(redrawEvery)
			continue
		}
		n, err := os.Stdin.Read(buf)
		if err != nil {
			return err
		}
		for _, k := range Keys(buf[:n], m.input != nil) {
			a := m.Key(k)
			if a.Quit {
				return nil
			}
			if a.Approve == "" {
				continue
			}
			// The approver must find the terminal as the console found it.
			found := s.old
			if err := s.leave(); err != nil {
				return fmt.Errorf("the terminal could not be restored; nothing was approved: %w", err)
			}
			if err := s.stopped(); err != nil {
				return err // it came too late for the wait above
			}
			if err := approve(self, a.Approve, fd, found); err != nil {
				return err
			}
			if s, err = enterScreen(fd); err != nil {
				s = &screenMode{} // nothing to undo
				return err
			}
			m.Home()
			next = time.Now().Add(redrawEvery)
			break
		}
	}
}

func (m *Model) draw() {
	width, height, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 || height <= 0 {
		width, height = wide, 24
	}
	m.width = width
	m.cursorRow, m.cursorCol = 0, 0
	view := strings.ReplaceAll(strings.TrimSuffix(m.View(height), "\n"), "\n", "\r\n")
	cursor := ""
	if m.input != nil {
		cursor = "\x1b[?25h" // at the end of the text being typed
		if m.cursorRow > 0 {
			cursor = fmt.Sprintf("\x1b[%d;%dH", m.cursorRow, m.cursorCol) + cursor
		}
	}
	fmt.Print("\x1b[?25l\x1b[H\x1b[2J" + view + cursor)
}

// approve starts the approver on this terminal and waits for the person. The
// terminal is then put back as found: the approver, or a program it ran, may
// have left it changed, and the console must not keep that and give it back.
func approve(self, id string, fd int, found *term.State) error {
	cmd := exec.Command(self, "approve", id)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Println("approve ended with an error")
	}
	if err := term.Restore(fd, found); err != nil {
		return fmt.Errorf("the terminal could not be restored: %w", err)
	}
	fmt.Print("\npress enter to return to the console")
	bufio.NewReader(os.Stdin).ReadString('\n')
	return nil
}
