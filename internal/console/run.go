package console

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode"

	"golang.org/x/term"

	"github.com/OpsForgeDev/opsforge/sdk"
)

// Keys splits one terminal read into key names. Several printable characters at
// once are a paste; outside a text prompt they are ignored.
func Keys(b []byte, typing bool) []string {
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
	case "\x03":
		return []string{"ctrl-c"}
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
	old, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer func() {
		term.Restore(fd, old)
		fmt.Print("\x1b[?1049l")
	}()
	fmt.Print("\x1b[?1049h")
	buf := make([]byte, 1024)
	for {
		width, height, err := term.GetSize(int(os.Stdout.Fd()))
		if err != nil || width <= 0 || height <= 0 {
			width, height = wide, 24
		}
		m.width = width
		fmt.Print("\x1b[H\x1b[2J" + strings.ReplaceAll(strings.TrimSuffix(m.View(height), "\n"), "\n", "\r\n"))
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
			term.Restore(fd, old)
			fmt.Print("\x1b[?1049l")
			cmd := exec.Command(self, "approve", a.Approve)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
			runErr := cmd.Run()
			if runErr != nil {
				fmt.Println("approve ended with an error")
			}
			fmt.Print("\npress enter to return to the console")
			bufio.NewReader(os.Stdin).ReadString('\n')
			if _, err := term.MakeRaw(fd); err != nil {
				return err
			}
			fmt.Print("\x1b[?1049h")
			m.Home()
			break
		}
	}
}
