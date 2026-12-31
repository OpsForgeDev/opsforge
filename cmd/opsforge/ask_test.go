package main

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// What was typed before a question was shown does not answer it.
func TestAskDropsTypedAhead(t *testing.T) {
	master, slave := openPTY(t)
	defer master.Close()
	defer slave.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func(in, out *os.File) { os.Stdin, os.Stdout = in, out; stdin.Reset(in) }(os.Stdin, os.Stdout)
	if _, err := master.WriteString("a\n"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond) // it is in the terminal's buffer
	os.Stdin, os.Stdout = slave, w
	go func() {
		io.ReadFull(r, make([]byte, len("question")))
		master.WriteString("later\n")
	}()
	got, err := ask("question")
	if err != nil || strings.Contains(got, "a\n") || got != "later" {
		t.Fatalf("%q, %v", got, err)
	}
}

// Earlier input is dropped before the question is on screen. Dropped after it, an
// answer given at once would go too.
func TestAskDropsBeforeItShows(t *testing.T) {
	master, slave := openPTY(t)
	defer master.Close()
	defer slave.Close()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func(in, out *os.File, f func() error) {
		os.Stdin, os.Stdout, dropInput = in, out, f
		stdin.Reset(in)
	}(os.Stdin, os.Stdout, dropInput)
	os.Stdin, os.Stdout = slave, w
	drop, dropped := dropInput, false
	dropInput = func() error {
		dropped = true
		r.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		if n, _ := r.Read(make([]byte, 1)); n > 0 {
			t.Error("the question was shown first")
		}
		err := drop()
		_, werr := master.WriteString("now\n") // the earliest moment for an answer
		return errors.Join(err, werr)
	}
	if got, err := ask("question"); err != nil || got != "now" || !dropped {
		t.Fatalf("%q, %v, dropped %v", got, err, dropped)
	}
}
