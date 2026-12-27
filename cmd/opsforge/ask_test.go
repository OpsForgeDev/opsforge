package main

import (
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
		time.Sleep(100 * time.Millisecond) // after the flush that follows it
		master.WriteString("later\n")
	}()
	got, err := ask("question")
	if err != nil || strings.Contains(got, "a\n") || got != "later" {
		t.Fatalf("%q, %v", got, err)
	}
}
