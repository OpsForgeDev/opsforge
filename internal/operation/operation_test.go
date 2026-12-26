package operation

import (
	"strings"
	"testing"
)

func sample() *Operation {
	return &Operation{Format: 1, RequestID: "r", Name: "terraform.apply", Class: 4, Nonce: "n",
		Argv: []string{"/bin/terraform", "apply"}, Issued: 100, Expires: 400}
}

// S2: every field takes part in the digest.
func TestS2DigestCoversFields(t *testing.T) {
	base, err := sample().Encode()
	if err != nil {
		t.Fatal(err)
	}
	mutate := map[string]func(*Operation){
		"request": func(o *Operation) { o.RequestID = "x" }, "project": func(o *Operation) { o.ProjectID = "x" },
		"root": func(o *Operation) { o.Root = "/x" }, "env": func(o *Operation) { o.Environment = "x" },
		"argv": func(o *Operation) { o.Argv[1] = "destroy" }, "dir": func(o *Operation) { o.WorkDir = "/x" },
		"input": func(o *Operation) { o.Inputs = []Input{{Path: "a", SHA256: "b"}} },
		"tool":  func(o *Operation) { o.Tool.SHA256 = "x" }, "envvar": func(o *Operation) { o.Env = []KV{{"A", "b"}} },
		"target": func(o *Operation) { o.Target = &Target{Production: true} },
		"review": func(o *Operation) { o.Reviewed = []KV{{"plan", "x"}} }, "nonce": func(o *Operation) { o.Nonce = "x" },
		"issued": func(o *Operation) { o.Issued = 101 }, "expires": func(o *Operation) { o.Expires = 399 },
	}
	for name, m := range mutate {
		o := sample()
		m(o)
		got, err := o.Encode()
		if err != nil {
			t.Fatal(name, err)
		}
		if Digest(got) == Digest(base) {
			t.Errorf("%s does not change the digest", name)
		}
	}
}

func TestParseOnlyCanonical(t *testing.T) {
	b, _ := sample().Encode()
	if _, err := Parse(b); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		" " + string(b),
		strings.Replace(string(b), `"class":4`, `"class":4,"extra":1`, 1),
		strings.Replace(string(b), `"class":4`, `"class":2,"class":4`, 1),
		strings.Replace(string(b), `"expires":400`, `"expires":4000`, 1),
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestEscape(t *testing.T) {
	o := sample()
	o.Argv = append(o.Argv, "a\x1b[2J\r\n\u202eb")
	if r := o.Render(); strings.ContainsAny(r, "\x1b\r\u202e") || !strings.Contains(r, `\x1b[2J\r\n\u202eb`) {
		t.Fatalf("not escaped: %q", r)
	}
}

func TestEscapeInvisible(t *testing.T) {
	for _, r := range []rune{0x00a0, 0x034f, 0x115f, 0x2800, 0x3164, 0xfe0f, 0xffa0, 0x200b, 0x2028, 0xe0041} {
		if s := "a" + string(r) + "b"; Escape(s) == s || Printable(s) {
			t.Errorf("%U is shown as is", r)
		}
	}
	if Escape(`a\x1b`) == Escape("a\x1b") {
		t.Error("literal text and control character look the same")
	}
}
