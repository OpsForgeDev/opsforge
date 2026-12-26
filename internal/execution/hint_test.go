package execution

import (
	"os/exec"
	"strings"
	"testing"
)

// The advice is pasted into a shell: a hostile folder name stays one word.
func TestShellQuote(t *testing.T) {
	for _, s := range []string{"/a b", "/a'b", "/$(id)", "/`id`;x", `/a\b"c`} {
		out, err := exec.Command("/bin/sh", "-c", "printf %s "+shellQuote(s)).Output()
		if err != nil || string(out) != s {
			t.Errorf("%q became %q (%v)", s, out, err)
		}
	}
	got := HowToProtect("docker", "/tmp/a\x1b[2J/docker", "", func(string) error { return nil })
	if strings.Contains(got, "sudo") || strings.Contains(got, "\x1b") {
		t.Fatal(got)
	}
}
