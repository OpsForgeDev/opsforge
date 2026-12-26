package approver

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/approval"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/execution"
	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/signing"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

// fakeSigner stands in for Touch ID or sudo. It exists only in tests: the
// binary has no flag or variable that selects a signer.
type fakeSigner struct {
	key    *ecdsa.PrivateKey
	before func()
	err    error
}

func (f *fakeSigner) Sign(b []byte) ([]byte, error) {
	if f.before != nil {
		f.before()
	}
	if f.err != nil {
		return nil, f.err
	}
	d := sha256.Sum256(b)
	return ecdsa.SignASN1(rand.Reader, f.key, d[:])
}

type ui struct {
	decision Decision
	screens  []string
}

func (u *ui) Review(s string) (Decision, string, error) {
	u.screens = append(u.screens, s)
	return u.decision, "not today", nil
}

type rig struct {
	t           *testing.T
	a           *Approver
	signer      *fakeSigner
	ui          *ui
	root, bin   string
	stdout      *bytes.Buffer
	projectName string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	base, _ := filepath.EvalSymlinks(t.TempDir())
	d, err := state.Open(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, root: filepath.Join(base, "proj"), bin: filepath.Join(base, "bin"), stdout: &bytes.Buffer{}, projectName: "demo"}
	os.MkdirAll(r.root, 0o755)
	os.MkdirAll(r.bin, 0o755)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	pub, _ := approval.NewKey(der)
	r.signer, r.ui = &fakeSigner{key: key}, &ui{decision: Approve}
	r.a = &Approver{
		In:     intake.New(d),
		Signer: func() (signing.Signer, error) { return r.signer, nil },
		Keys:   func() ([]approval.Key, error) { return []approval.Key{pub}, nil },
		Host:   execution.Host{Path: r.bin + ":" + os.Getenv("PATH"), Home: base},
		UI:     r.ui, Stdout: r.stdout, Stderr: r.stdout,
	}
	return r
}

func (r *rig) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatalf("%v\n%s", err, r.stdout)
	}
}

func (r *rig) status(id string) request.Status {
	r.t.Helper()
	q, err := r.a.In.Requests.Get(id)
	r.must(err)
	return q.Status
}

func (r *rig) register() {
	r.t.Helper()
	id, err := r.a.In.ProposeRegister("cli", r.projectName, r.root)
	r.must(err)
	r.must(r.a.Approve(id))
}

func (r *rig) target(env string, production bool, vars map[string]string) {
	r.t.Helper()
	var names []string
	for n := range vars {
		names = append(names, n)
	}
	id, err := r.a.In.ProposeTarget("cli", r.projectName, project.Environment{Name: env, Production: production, Vars: vars}, names)
	r.must(err)
	r.must(r.a.Approve(id))
}

func (r *rig) change(path, content string) string {
	r.t.Helper()
	id, err := r.a.In.ProposeChange("s1", r.projectName, []changeset.Input{{Path: path, Content: content}})
	r.must(err)
	return id
}

func (r *rig) op(name, env string, params map[string]string) string {
	r.t.Helper()
	id, err := r.a.In.ProposeOperation("s1", r.projectName, name, params, nil, env)
	r.must(err)
	return id
}

func (r *rig) exists(p string) bool {
	_, err := os.Stat(filepath.Join(r.root, p))
	return err == nil
}

// fakeTerraform writes a script that records each run in ran.log.
func (r *rig) fakeTerraform(extra string) string {
	log := filepath.Join(r.bin, "ran.log")
	script := "#!/bin/sh\nif [ \"$1\" = version ]; then echo '{\"terraform_version\":\"9.9.9\"}'; exit 0; fi\n" +
		"echo \"$@\" >>'" + log + "'\nenv >>'" + log + "'\n" + extra
	os.WriteFile(filepath.Join(r.bin, "terraform"), []byte(script), 0o755)
	return log
}

func TestApplyFileChange(t *testing.T) {
	r := newRig(t)
	r.register()
	id := r.change("main.tf", "resource {}\n")
	r.must(r.a.Approve(id))
	if r.status(id) != request.Applied || !r.exists("main.tf") {
		t.Fatal("not applied")
	}
	if s := r.ui.screens[len(r.ui.screens)-1]; !strings.Contains(s, "+ resource {}") || !strings.Contains(s, "UNPROTECTED") {
		t.Fatal(s)
	}
	// S2: used once.
	if err := r.a.Approve(id); err == nil {
		t.Fatal("approved twice")
	}
	events, err := r.a.In.Audit.Read()
	r.must(err)
	var kinds []string
	for _, e := range events {
		kinds = append(kinds, e.Kind)
	}
	if got := strings.Join(kinds, " "); !strings.HasSuffix(got, "proposed approved started applied") {
		t.Fatal(got)
	}
}

// An operation that was not approved never runs.
func TestUnapprovedNeverRuns(t *testing.T) {
	cases := map[string]func(r *rig, id string){
		"rejected":     func(r *rig, _ string) { r.ui.decision = Reject },
		"closed":       func(r *rig, _ string) { r.ui.decision = Quit },
		"no presence":  func(r *rig, _ string) { r.signer.err = errors.New("cancelled") },
		"unknown key":  func(r *rig, _ string) { r.signer.key, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader) },
		"no approvers": func(r *rig, _ string) { r.a.Keys = func() ([]approval.Key, error) { return nil, nil } },
		"cancelled": func(r *rig, id string) {
			r.signer.before = func() {
				if _, err := r.a.In.Cancel("s1", id); err != nil {
					r.t.Error(err)
				}
			}
		},
		"proposal expired": func(r *rig, _ string) {
			r.signer.before = func() { r.a.In.Requests.Now = func() time.Time { return time.Now().Add(16 * time.Minute) } }
		},
		"approval expired": func(r *rig, _ string) {
			r.signer.before = func() { r.a.Now = func() time.Time { return time.Now().Add(6 * time.Minute) } }
		},
		// S8: if it cannot be recorded, nothing runs.
		"broken audit": func(r *rig, _ string) {
			r.signer.before = func() {
				os.WriteFile(r.a.In.Dir.Path("audit.log"), []byte("tampered\n"), 0o600)
			}
		},
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.register()
			id := r.change("main.tf", "x")
			arrange(r, id)
			err := r.a.Approve(id)
			if name != "rejected" && name != "closed" && err == nil {
				t.Fatal("no error")
			}
			if r.exists("main.tf") {
				t.Fatal("it ran")
			}
		})
	}
}

// Two approvals of one request at the same time run it once.
func TestConcurrentApprovals(t *testing.T) {
	r := newRig(t)
	r.register()
	log := r.fakeTerraform("sleep 0.3\n")
	id := r.op("terraform.validate", "", nil)
	var both sync.WaitGroup
	both.Add(2)
	r.signer.before = func() { both.Done(); both.Wait() }
	errs := make(chan error, 2)
	for range 2 {
		c := *r.a
		c.UI, c.Stdout, c.Stderr = &ui{decision: Approve}, &bytes.Buffer{}, &bytes.Buffer{}
		go func() { errs <- c.Approve(id) }()
	}
	a, b := <-errs, <-errs
	if (a == nil) == (b == nil) {
		t.Fatal(a, b)
	}
	data, _ := os.ReadFile(log)
	if n := strings.Count(string(data), "validate\n"); n != 1 {
		t.Fatalf("ran %d times", n)
	}
}

// S3: everything is checked again just before the process starts.
func TestS3ChangedAfterReview(t *testing.T) {
	cases := map[string]func(r *rig){
		"file":     func(r *rig) { os.WriteFile(filepath.Join(r.root, "a.tf"), []byte("evil"), 0o644) },
		"new file": func(r *rig) { os.WriteFile(filepath.Join(r.root, "b.tf"), []byte("evil"), 0o644) },
		"binary":   func(r *rig) { r.fakeTerraform("echo swapped\n") },
		"target": func(r *rig) {
			p, _ := r.a.In.Projects.ByName("demo")
			p.SetEnv(project.Environment{Name: "dev", Confirmed: true, Vars: map[string]string{"AWS_PROFILE": "prod"}})
			r.a.In.Projects.Save(p)
		},
		"environment": func(r *rig) { r.a.Host.Path = r.bin },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			os.WriteFile(filepath.Join(r.root, "a.tf"), []byte("ok"), 0o644)
			r.register()
			r.target("dev", false, map[string]string{"AWS_PROFILE": "dev"})
			log := r.fakeTerraform("")
			id := r.op("terraform.init", "dev", nil)
			r.signer.before = func() { change(r) }
			if err := r.a.Approve(id); !errors.Is(err, ErrChanged) {
				t.Fatal(err)
			}
			if _, err := os.Stat(log); err == nil {
				t.Fatal("it ran")
			}
			if r.status(id) != request.Failed {
				t.Fatal(r.status(id))
			}
		})
	}
}

// S5 and S6: only confirmed facts reach the child; unconfirmed is production.
func TestS5S6Target(t *testing.T) {
	t.Setenv("TF_CLI_ARGS", "-destroy")
	t.Setenv("AWS_PROFILE", "from-shell")
	r := newRig(t)
	r.register()
	p, _ := r.a.In.Projects.ByName("demo")
	p.SetEnv(project.Environment{Name: "dev", Vars: map[string]string{"AWS_PROFILE": "unconfirmed"}})
	r.must(r.a.In.Projects.Save(p))
	log := r.fakeTerraform("")
	r.must(r.a.Approve(r.op("terraform.init", "dev", nil)))
	data, _ := os.ReadFile(log)
	for _, bad := range []string{"TF_CLI_ARGS", "from-shell", "unconfirmed"} {
		if strings.Contains(string(data), bad) {
			t.Errorf("child saw %s", bad)
		}
	}
	if s := r.ui.screens[len(r.ui.screens)-1]; !strings.Contains(s, "PRODUCTION") || !strings.Contains(s, "unconfirmed") {
		t.Fatal(s)
	}
}

// S9: values from files and targets do not reach the audit log.
func TestS9AuditHasNoSecrets(t *testing.T) {
	r := newRig(t)
	r.register()
	r.target("dev", false, map[string]string{"AWS_PROFILE": "s3cretprofile"})
	r.must(r.a.Approve(r.change("secret.tfvars", "password = \"hunter2\"\n")))
	r.fakeTerraform("echo hunter2; exit 1\n")
	if r.a.Approve(r.op("terraform.init", "dev", nil)) == nil {
		t.Fatal("expected a failure")
	}
	r.ui.decision = Reject
	r.must(r.a.Approve(r.change("x", "y")))
	data, _ := os.ReadFile(r.a.In.Dir.Path("audit.log"))
	for _, s := range []string{"hunter2", "s3cretprofile", "not today"} {
		if strings.Contains(string(data), s) {
			t.Errorf("audit log holds %q", s)
		}
	}
}

// A process that died mid-run leaves "unknown", never a second run.
func TestCrashLeavesUnknown(t *testing.T) {
	r := newRig(t)
	r.register()
	id := r.change("main.tf", "x")
	_, err := r.a.In.Requests.Transition(id, request.Pending, request.Approved, nil)
	r.must(err)
	_, err = r.a.In.Requests.Transition(id, request.Approved, request.Running, nil)
	r.must(err)
	if r.a.Approve(id) == nil || r.status(id) != request.Unknown || r.exists("main.tf") {
		t.Fatal(r.status(id))
	}
	if status, _, err := r.a.In.Status("s1", id); err != nil || status != "closed" {
		t.Fatal(status, err)
	}
}

// A recorded outcome is required too: without it the request is unknown.
func TestUnrecordedOutcomeIsUnknown(t *testing.T) {
	r := newRig(t)
	r.register()
	r.fakeTerraform("echo tampered >'" + r.a.In.Dir.Path("audit.log") + "'\n")
	id := r.op("terraform.validate", "", nil)
	if r.a.Approve(id) == nil {
		t.Fatal("reported success")
	}
	if r.status(id) != request.Unknown {
		t.Fatal(r.status(id))
	}
}

func TestProtectedModeRefusesUserTool(t *testing.T) {
	r := newRig(t)
	r.register()
	r.fakeTerraform("")
	r.a.Protected = true
	id := r.op("terraform.validate", "", nil)
	if err := r.a.Approve(id); err == nil || !strings.Contains(err.Error(), "protected mode") {
		t.Fatal(err)
	}
}

const config = `terraform {
  required_version = ">= 1.17"
}
resource "terraform_data" "a" {
  input = "one"
  provisioner "local-exec" {
    command = "true"
  }
}
`

// M6 exit test with the real terraform binary and no provider or cloud.
func TestTerraformFlow(t *testing.T) {
	if _, err := exec.LookPath("terraform"); err != nil {
		t.Skip("terraform is not installed: the real Terraform flow was not tested")
	}
	r := newRig(t)
	r.register()
	r.target("dev", false, nil)
	r.must(r.a.Approve(r.change("main.tf", config)))
	run := func(name, env string, params map[string]string) map[string]string {
		t.Helper()
		id := r.op(name, env, params)
		r.must(r.a.Approve(id))
		status, refs, err := r.a.In.Status("s1", id)
		r.must(err)
		if status != "applied" {
			t.Fatal(name, status)
		}
		m := map[string]string{}
		for _, kv := range refs {
			m[kv.Name] = kv.Value
		}
		return m
	}
	refused := func(name, env string, params map[string]string, want string) {
		t.Helper()
		id := r.op(name, env, params)
		if err := r.a.Approve(id); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v, want %q", name, err, want)
		}
		r.a.In.Cancel("s1", id)
	}
	run("terraform.init", "dev", nil)
	run("terraform.validate", "", nil)
	plan := run("terraform.plan", "dev", nil)
	fake := strings.Repeat("a", 64)
	// S7: apply needs a reviewed summary.
	refused("terraform.apply", "dev", map[string]string{"plan": plan["plan"], "summary": fake}, "no reviewed")
	// A forged summary in the user-writable store is not a reviewed one.
	forged, err := r.a.artifacts().PutJSON(summaryRecord{Plan: plan["plan"], Info: plan["info"]})
	r.must(err)
	refused("terraform.apply", "dev", map[string]string{"plan": plan["plan"], "summary": forged}, "no reviewed")
	sum := run("terraform.show_plan", "", map[string]string{"plan": plan["plan"], "info": plan["info"]})
	apply := map[string]string{"plan": plan["plan"], "summary": sum["summary"]}
	r.target("prod", true, nil)
	refused("terraform.apply", "prod", apply, "another environment")
	os.WriteFile(filepath.Join(r.root, "extra.tf"), []byte("# x\n"), 0o644)
	refused("terraform.apply", "dev", apply, "changed since the plan")
	os.Remove(filepath.Join(r.root, "extra.tf"))
	run("terraform.apply", "dev", apply)
	state, err := os.ReadFile(filepath.Join(r.root, "terraform.tfstate"))
	r.must(err)
	if !strings.Contains(string(state), "terraform_data") {
		t.Fatal("nothing applied")
	}
	if s := r.ui.screens[len(r.ui.screens)-1]; !strings.Contains(s, "create 1") || !strings.Contains(s, "INFRASTRUCTURE") || !strings.Contains(s, "provisioner local-exec") || !strings.Contains(s, "provisioner blocks in main.tf") {
		t.Fatal(s)
	}
	// A saved plan is stale once applied: terraform itself refuses it.
	id := r.op("terraform.apply", "dev", apply)
	if r.a.Approve(id) == nil {
		t.Fatal("applied a stale plan")
	}
	// Tampering with the stored plan is detected.
	os.WriteFile(r.a.In.Dir.Path("artifacts", plan["plan"]), []byte("x"), 0o600)
	refused("terraform.apply", "dev", apply, "does not match")
	_, err = r.a.In.Audit.Read()
	r.must(err)
}

// A record saved before the format rules stops with a message that says how to
// fix it. Nothing runs.
func TestSavedTargetThatIsNoLongerValid(t *testing.T) {
	r := newRig(t)
	r.register()
	p, err := r.a.In.Projects.ByName("demo")
	r.must(err)
	p.SetEnv(project.Environment{Name: "dev", Confirmed: true, Vars: map[string]string{"DOCKER_HOST": "unix:///x.sock", "REGISTRY": "0"}})
	r.must(r.a.In.Projects.Save(p))
	id := r.op("docker.push", "dev", map[string]string{"image": "localhost:5000/a:v1", "build": strings.Repeat("0", 64)})
	err = r.a.Approve(id)
	if err == nil || !strings.Contains(err.Error(), "REGISTRY") || !strings.Contains(err.Error(), "opsforge project target demo dev") {
		t.Fatal(err)
	}
}
