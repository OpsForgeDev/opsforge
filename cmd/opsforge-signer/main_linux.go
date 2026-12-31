// Command opsforge-signer is run as root through sudo. It has no options: every
// path is fixed so the caller cannot point it elsewhere.
package main

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	"golang.org/x/sys/unix"

	"github.com/OpsForgeDev/opsforge/internal/approval"
	"github.com/OpsForgeDev/opsforge/internal/signer"
)

const keyDir = "/etc/opsforge/keys"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "opsforge-signer:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	uid, err := strconv.Atoi(os.Getenv("SUDO_UID"))
	if os.Geteuid() != 0 || err != nil || uid < 0 {
		return errors.New("must be run with sudo")
	}
	unix.Umask(0o022)
	s := signer.Signer{KeyDir: keyDir, Approvers: approval.DefaultPath, UID: uid}
	switch {
	case len(args) == 1 && args[0] == "sign":
		return sign(s)
	case len(args) == 1 && args[0] == "create":
		k, err := s.Create()
		if err == nil {
			fmt.Println("created approver", k.ID)
		}
		return err
	case len(args) == 1 && args[0] == "enroll":
		k, err := s.Enroll()
		if err == nil {
			fmt.Println("enrolled approver", k.ID)
		}
		return err
	case len(args) == 2 && args[0] == "remove":
		return s.Remove(args[1])
	}
	return errors.New("usage: sign | create | enroll | remove <id>")
}

func sign(s signer.Signer) error {
	op, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	if err != nil {
		return err
	}
	if len(op) == 0 {
		return errors.New("empty input")
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return errors.New("a terminal is required")
	}
	defer tty.Close()
	sig, err := s.Sign(op, tty, func(question string) (string, error) {
		// Anything typed before the text was shown is not an answer to it.
		if err := unix.IoctlSetInt(int(tty.Fd()), unix.TCFLSH, unix.TCIFLUSH); err != nil {
			return "", err
		}
		if _, err := fmt.Fprint(tty, question); err != nil {
			return "", err
		}
		return bufio.NewReader(tty).ReadString('\n')
	})
	if err != nil {
		return err
	}
	fmt.Println(base64.StdEncoding.EncodeToString(sig))
	return nil
}
