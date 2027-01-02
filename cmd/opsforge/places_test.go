package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (c *cli) aws(content string) {
	c.t.Helper()
	dir := filepath.Join(c.a.home, ".aws")
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(content), 0o600); err != nil {
		c.t.Fatal(err)
	}
}

// What ~/.aws/config holds is offered, and the places are asked about.
func TestTargetReadsTheAWSConfig(t *testing.T) {
	c := newCLI(t)
	c.aws("[default]\nregion = eu-west-1\n[profile dev]\nregion = eu-central-1\nsso_account_id = 111111111111\n")
	os.WriteFile(filepath.Join(c.root, "main.tf"), []byte("provider \"aws\" {\n  region = \"eu-central-1\"\n}\n"), 0o644)
	c.a.protected = true
	run := func(answers ...string) string {
		t.Helper()
		c.out.Reset()
		c.answers = answers
		if err := c.a.target("demo", "dev"); err != nil {
			t.Fatal(err, c.out.String())
		}
		if len(c.answers) != 0 {
			t.Fatal("not asked:", c.answers, c.out.String())
		}
		return c.out.String()
	}
	c.answers = []string{"", ""}
	if err := c.a.init(); err != nil {
		t.Fatal(err)
	}
	// profile dev; the region offered is that of dev; no workspace, no cluster, no Docker; confirm.
	out := run("no", "dev", "", "", "", "", "", "", "yes")
	for _, want := range []string{"default, dev", "AWS_PROFILE [default]", "AWS_REGION [eu-central-1]", "sso_account_id 111111111111", `region = "eu-central-1" at main.tf:2`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	p, _ := c.a.in.Projects.ByName("demo")
	e, _ := p.Env("dev")
	if e.Vars["AWS_PROFILE"] != "dev" || e.Vars["AWS_REGION"] != "eu-central-1" || len(e.Places) != 64 || e.IsProduction() {
		t.Fatalf("%+v", e)
	}
	// Nothing new: enter throughout asks no more and changes nothing.
	if out = run("", "", "", "", "", "", "", ""); !strings.Contains(out, "no change to dev") {
		t.Fatal(out)
	}
	// A changed place is asked again; anything but yes confirms nothing.
	c.aws("[profile dev]\nsso_account_id = 999999999999\n")
	if out = run("", "", "", "", "", "", "", "", ""); !strings.Contains(out, "shown as production") {
		t.Fatal(out)
	}
	p, _ = c.a.in.Projects.ByName("demo")
	if e, _ = p.Env("dev"); e.Places != "" {
		t.Fatalf("%+v", e)
	}
	// A production target is not asked about places.
	run("yes", "", "", "", "", "", "", "")
}
