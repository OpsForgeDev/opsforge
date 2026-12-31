package approver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/execution"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
)

func (r *rig) aws(content string) {
	r.t.Helper()
	dir := filepath.Join(r.a.Host.Home, ".aws")
	os.MkdirAll(dir, 0o755)
	r.must(os.WriteFile(filepath.Join(dir, "config"), []byte(content), 0o600))
}

func (r *rig) digest(profile string) string {
	r.t.Helper()
	p, err := execution.FindPlaces(r.root, r.a.Host.Home, profile)
	r.must(err)
	return p.Digest()
}

func (r *rig) confirm(places string) error {
	r.t.Helper()
	id, err := r.a.In.ProposeTarget("cli", "demo", project.Environment{Name: "dev", Vars: map[string]string{}, Places: places}, nil)
	r.must(err)
	return r.a.Approve(id)
}

func (r *rig) last() string { return r.ui.screens[len(r.ui.screens)-1] }

func placesRig(t *testing.T) *rig {
	r := newRig(t)
	os.WriteFile(filepath.Join(r.root, "main.tf"), []byte("provider \"aws\" {\n  region = \"eu-west-1\"\n}\n"), 0o644)
	r.register()
	r.aws("[default]\nsso_account_id = 111111111111\n")
	r.fakeTerraform("")
	return r
}

// M1, S6: a place that nobody confirmed is production, also in an environment
// that was marked not production. Confirming it, and changing it, both count.
func TestM1UnconfirmedPlaceIsProduction(t *testing.T) {
	r := placesRig(t)
	r.target("dev", false, nil)
	if !strings.Contains(r.last(), "not confirmed") {
		t.Error("setting the target says nothing:", r.last())
	}
	production := func(want bool, when string) {
		t.Helper()
		r.must(r.a.Approve(r.op("terraform.init", "dev", nil)))
		if s := r.last(); strings.Contains(s, "PRODUCTION TARGET") != want || strings.Contains(s, "opsforge project target demo dev") != want ||
			!strings.Contains(s, `region = "`) || !strings.Contains(s, "sso_account_id ") {
			t.Fatalf("%s: want production %v\n%s", when, want, s)
		}
	}
	production(true, "not confirmed")
	r.must(r.confirm(r.digest("")))
	if s := r.last(); !strings.Contains(s, `region = "eu-west-1"`) || !strings.Contains(s, "111111111111") {
		t.Fatal("the places being confirmed are not shown:", s)
	}
	production(false, "confirmed")
	os.WriteFile(filepath.Join(r.root, "main.tf"), []byte("provider \"aws\" {\n  region = \"us-east-1\"\n}\n"), 0o644)
	production(true, "another region")
	r.must(r.confirm(r.digest("")))
	production(false, "confirmed again")
	r.aws("[default]\nsso_account_id = 999999999999\n")
	production(true, "another account in ~/.aws/config")
}

// Only what is there now can be confirmed.
func TestM1ConfirmsOnlyCurrentPlaces(t *testing.T) {
	r := placesRig(t)
	old := r.digest("")
	r.aws("[default]\nsso_account_id = 999999999999\n")
	if err := r.confirm(old); err == nil || !strings.Contains(err.Error(), "places changed") {
		t.Fatal(err)
	}
	if _, ok := r.env("dev"); ok {
		t.Fatal("saved")
	}
}

func (r *rig) env(name string) (project.Environment, bool) {
	p, err := r.a.In.Projects.ByName("demo")
	r.must(err)
	return p.Env(name)
}

// M1: with nothing that says which account, the step is refused until it is set.
func TestM1UnsetTargetIsRefused(t *testing.T) {
	r := placesRig(t)
	os.Remove(filepath.Join(r.a.Host.Home, ".aws", "config"))
	r.target("dev", false, nil)
	log := filepath.Join(r.bin, "ran.log")
	id := r.op("terraform.plan", "dev", nil)
	if err := r.a.Approve(id); err == nil || !strings.Contains(err.Error(), "opsforge project target demo dev") {
		t.Fatal(err)
	}
	if _, err := os.Stat(log); err == nil || r.status(id) != request.Pending {
		t.Fatal("it ran")
	}
	r.target("dev", false, map[string]string{"AWS_PROFILE": "dev"})
	r.must(r.a.Approve(r.op("terraform.init", "dev", nil)))
}

// S3: the AWS config is part of what is checked again before the start.
func TestM1AWSConfigChangedAfterReview(t *testing.T) {
	r := placesRig(t)
	r.must(r.confirm(r.digest("")))
	id := r.op("terraform.init", "dev", nil)
	r.signer.before = func() { r.aws("[default]\nsso_account_id = 999999999999\n") }
	if err := r.a.Approve(id); err == nil || !strings.Contains(err.Error(), "changed since the review") {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.bin, "ran.log")); err == nil {
		t.Fatal("it ran")
	}
}
