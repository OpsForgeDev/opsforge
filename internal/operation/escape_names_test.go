package operation

import (
	"strings"
	"testing"
)

// Names are data too: the signer prints this text to a root terminal.
func TestRenderEscapesNames(t *testing.T) {
	bad := []KV{{Name: "a\x1b[2J\r", Value: "v"}}
	o := &Operation{Params: bad, Env: bad, Reviewed: bad, Target: &Target{Vars: bad},
		Inputs: []Input{{Path: `a\b` + "\x1b"}}}
	got := o.Render()
	if strings.ContainsAny(got, "\x1b\r") {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(got, `input a\\b\x1b`) {
		t.Fatal("an input path is escaped twice or not at all", got)
	}
}
