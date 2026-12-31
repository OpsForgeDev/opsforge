package approver

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/signing"
)

// clock moves the time of the approver and of the saved requests together.
type clock struct{ ahead time.Duration }

func (c *clock) now() time.Time { return time.Now().Add(c.ahead) }

func (r *rig) clock() *clock {
	c := &clock{}
	r.a.Now, r.a.In.Requests.Now = c.now, c.now
	return c
}

// reading is a person who takes a while over the review.
type reading struct {
	*ui
	during func()
}

func (u *reading) Review(s string) (Decision, string, error) {
	u.during()
	return u.ui.Review(s)
}

// recording keeps what was signed.
type recording struct {
	*fakeSigner
	signed []*operation.Operation
}

func (s *recording) Sign(b []byte) ([]byte, error) {
	op, err := operation.Parse(b)
	if err != nil {
		return nil, err
	}
	s.signed = append(s.signed, op)
	return s.fakeSigner.Sign(b)
}

// N2: the five minutes start when the person approves, not when the review is
// shown. What is signed is what was shown.
func TestN2LongReview(t *testing.T) {
	r := newRig(t)
	r.register()
	c := r.clock()
	id := r.change("main.tf", "x")
	r.a.UI = &reading{r.ui, func() { c.ahead = 14 * time.Minute }}
	r.must(r.a.Approve(id))
	if r.status(id) != request.Applied || !r.exists("main.tf") {
		t.Fatal(r.status(id))
	}
}

// N2: reading longer loosens nothing. What changed while the review was read is
// refused, and nothing runs.
func TestN2ChangedDuringALongReview(t *testing.T) {
	for name, change := range map[string]func(r *rig){
		"file":     func(r *rig) { os.WriteFile(filepath.Join(r.root, "a.tf"), []byte("evil"), 0o644) },
		"new file": func(r *rig) { os.WriteFile(filepath.Join(r.root, "b.tf"), []byte("evil"), 0o644) },
		"binary":   func(r *rig) { r.fakeTerraform("echo swapped\n") },
		"target": func(r *rig) {
			p, _ := r.a.In.Projects.ByName("demo")
			p.SetEnv(project.Environment{Name: "dev", Confirmed: true, Vars: map[string]string{"AWS_PROFILE": "prod"}})
			r.a.In.Projects.Save(p)
		},
		"environment": func(r *rig) { r.a.Host.Path = r.bin },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			os.WriteFile(filepath.Join(r.root, "a.tf"), []byte("ok"), 0o644)
			r.register()
			r.target("dev", false, map[string]string{"AWS_PROFILE": "dev"})
			c := r.clock()
			log := r.fakeTerraform("")
			id := r.op("terraform.init", "dev", nil)
			r.a.UI = &reading{r.ui, func() { c.ahead = 9 * time.Minute; change(r) }}
			if err := r.a.Approve(id); !errors.Is(err, ErrChanged) {
				t.Fatal(err)
			}
			if _, err := os.Stat(log); err == nil {
				t.Fatal("it ran")
			}
		})
	}
}

// The approval itself still lasts five minutes, and a request fifteen.
func TestN2Limits(t *testing.T) {
	t.Run("signature takes too long", func(t *testing.T) {
		r := newRig(t)
		r.register()
		c := r.clock()
		id := r.change("main.tf", "x")
		r.a.UI = &reading{r.ui, func() { c.ahead = 6 * time.Minute }}
		r.signer.before = func() { c.ahead += operation.Lifetime }
		if err := r.a.Approve(id); err == nil || !strings.Contains(err.Error(), "approval has expired") || r.exists("main.tf") {
			t.Fatal(err)
		}
		if r.status(id) != request.Pending {
			t.Fatal(r.status(id))
		}
	})
	// A request that closed while it was read asks for no Touch ID or password.
	for name, during := range map[string]func(r *rig, c *clock, id string){
		"expired": func(_ *rig, c *clock, _ string) { c.ahead = request.Lifetime },
		"cancelled": func(r *rig, _ *clock, id string) {
			_, err := r.a.In.Cancel("s1", id)
			r.must(err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.register()
			c := r.clock()
			id := r.change("main.tf", "x")
			asked := false
			r.signer.before = func() { asked = true }
			r.a.UI = &reading{r.ui, func() { during(r, c, id) }}
			err := r.a.Approve(id)
			if err == nil || err.Error() != "the request is "+name || asked || r.exists("main.tf") {
				t.Fatal(err, asked)
			}
		})
	}
}

// Everything that is signed was shown. The two times are set when the person
// approves; the review says how long that lasts, and the end is printed then.
func TestN2SignsWhatWasShown(t *testing.T) {
	r := newRig(t)
	os.WriteFile(filepath.Join(r.root, "a.tf"), []byte("ok"), 0o644)
	r.register()
	r.target("dev", false, map[string]string{"AWS_PROFILE": "dev"})
	c := r.clock()
	r.fakeTerraform("")
	var shown *operation.Operation
	rec := &recording{fakeSigner: r.signer}
	r.a.Signer = func() (signing.Signer, error) { return rec, nil }
	id := r.op("terraform.init", "dev", nil)
	q, err := r.a.In.Requests.Get(id)
	r.must(err)
	first, err := r.a.build(q, request.NewID(), c.now().Unix())
	r.must(err)
	shown = first.op
	var approved time.Time
	r.a.UI = &reading{r.ui, func() { c.ahead = 8 * time.Minute; approved = c.now() }}
	r.stdout.Reset()
	r.must(r.a.Approve(id))
	if len(rec.signed) != 1 {
		t.Fatal(len(rec.signed))
	}
	got := *rec.signed[0]
	if got.Issued < approved.Unix() || got.Expires-got.Issued != int64(operation.Lifetime.Seconds()) {
		t.Fatal(got.Issued, got.Expires, approved.Unix())
	}
	if end := time.Unix(got.Expires, 0).UTC().Format(time.RFC3339); !strings.Contains(r.stdout.String(), "valid until "+end) {
		t.Fatal("the end was not printed:", r.stdout)
	}
	if s := r.ui.screens[len(r.ui.screens)-1]; !strings.Contains(s, got.Nonce) || strings.Contains(s, "  expires ") ||
		!strings.Contains(s, "5 minutes from your approval") {
		t.Fatal("the review does not show what is signed:\n", s)
	}
	got.Nonce, got.Issued, got.Expires = shown.Nonce, shown.Issued, shown.Expires
	a, err := got.Encode()
	r.must(err)
	if string(a) != string(first.bytes) {
		t.Fatalf("signed something else:\n%s\n%s", a, first.bytes)
	}
}
