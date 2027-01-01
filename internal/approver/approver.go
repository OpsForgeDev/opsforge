// Package approver is the only path that executes: render, get a signature,
// verify, check again, run.
package approver

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/approval"
	"github.com/OpsForgeDev/opsforge/internal/artifact"
	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/execution"
	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/signing"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/trust"
)

// Decision of the person looking at the review.
type Decision int

const (
	Quit Decision = iota // leave the request pending
	Approve
	Reject
)

// UI is the person's terminal.
type UI interface {
	Review(screen string) (Decision, string, error)
}

// Approver runs `opsforge approve <id>`.
type Approver struct {
	In        *intake.Intake
	Signer    func() (signing.Signer, error)
	Keys      func() ([]approval.Key, error)
	Host      execution.Host
	Protected bool
	Trust     trust.Policy
	UI        UI
	Stdout    io.Writer
	Stderr    io.Writer
	Now       func() time.Time
}

const unprotectedAlert = "UNPROTECTED MODE: a program running as you can replace OpsForge or the tools it runs."

func (a *Approver) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a *Approver) artifacts() artifact.Store { return artifact.Store{Dir: a.In.Dir} }

// ErrChanged means the facts differ from what was approved.
var ErrChanged = errors.New("something changed since the review; nothing was run")

// Approve takes one pending request through review to its outcome.
func (a *Approver) Approve(id string) error {
	if err := a.In.Recover(); err != nil {
		return err
	}
	req, err := a.In.Requests.Get(id)
	if errors.Is(err, state.ErrNotFound) {
		return errors.New("no such request")
	}
	if err != nil {
		return err
	}
	if err := a.In.RecoverListed([]*request.Request{req}); err != nil {
		return err
	}
	if req.Status != request.Pending {
		return fmt.Errorf("the request is %s", req.Status)
	}
	nonce := request.NewID()
	reviewed, err := a.build(req, nonce, a.now().Unix())
	if err != nil {
		return err
	}

	decision, reason, err := a.UI.Review(a.screen(reviewed))
	if err != nil {
		return err
	}
	switch decision {
	case Reject:
		return a.In.Reject(id, reason)
	case Approve:
	default:
		return nil
	}

	// The review may have taken longer than an approval lasts, or than the
	// request waits. Do not ask for a finger or a password for a closed one.
	if req, err = a.In.Requests.Get(id); err != nil {
		return err
	}
	if req.Status != request.Pending {
		return fmt.Errorf("the request is %s", req.Status)
	}
	// The approval lasts from now, not from when the review was shown. Only the
	// two times change: every fact signed is the one that was reviewed, and all
	// of them are checked again below.
	issued := a.now().Unix()
	if err := reviewed.stamp(issued); err != nil {
		return err
	}
	fmt.Fprintf(a.Stdout, "approval valid until %s\n", time.Unix(reviewed.op.Expires, 0).UTC().Format(time.RFC3339))

	signer, err := a.Signer()
	if err != nil {
		return err
	}
	sig, err := signer.Sign(reviewed.bytes)
	if err != nil {
		return err
	}
	keys, err := a.Keys()
	if err != nil {
		return err
	}
	approverID, err := approval.Verify(reviewed.bytes, sig, keys, a.now())
	if err != nil {
		return err
	}

	unlock, err := a.In.Dir.Lock(intake.LockName(req), false)
	if errors.Is(err, state.ErrLocked) {
		return errors.New("another operation is running for this project; approve again when it ends")
	}
	if err != nil {
		return err
	}
	defer unlock()

	digest := operation.Digest(reviewed.bytes)
	event := func(kind, detail string, refs []operation.KV) func(*request.Request) error {
		return func(r *request.Request) error {
			e := intake.Event(kind, r)
			e.Digest, e.Detail, e.Refs = digest, detail, refs
			return a.In.Audit.Append(e)
		}
	}
	// Under the queue lock: still pending and not expired, then use the nonce
	// and record the decision.
	approved, err := a.In.Requests.Transition(id, request.Pending, request.Approved, func(r *request.Request) error {
		if a.now().Unix() >= r.Expires {
			return errors.New("the request expired")
		}
		if err := approval.Consume(a.In.Dir, nonce); err != nil {
			return err
		}
		return event("approved", "approver "+approverID, nil)(r)
	})
	if err != nil {
		return err
	}
	refuse := func(cause error) error {
		_, err := a.In.Requests.Transition(id, request.Approved, request.Failed, event("refused", "not started", nil))
		return errors.Join(cause, err)
	}

	// The same facts again, just before the process starts.
	fresh, err := a.build(approved, nonce, issued)
	if err != nil {
		return refuse(fmt.Errorf("%w: %v", ErrChanged, err))
	}
	if operation.Digest(fresh.bytes) != digest {
		return refuse(ErrChanged)
	}
	if a.now().Unix() >= fresh.op.Expires {
		return refuse(errors.New("the approval expired; nothing was run"))
	}
	if _, err := a.In.Requests.Transition(id, request.Approved, request.Running, event("started", "", fresh.uses)); err != nil {
		return refuse(fmt.Errorf("cannot record the start; nothing was run: %w", err))
	}

	out, runErr := a.execute(fresh)
	status, kind, detail := request.Applied, "applied", ""
	if runErr != nil {
		status, kind, detail = request.Failed, "failed", "see the terminal"
	}
	_, err = a.In.Requests.Transition(id, request.Running, status, func(r *request.Request) error {
		r.Refs, r.Written = out.refs, out.written
		return event(kind, detail, out.refs)(r)
	})
	if err != nil {
		_, uerr := a.In.Requests.Transition(id, request.Running, request.Unknown, nil)
		return errors.Join(fmt.Errorf("the outcome could not be recorded; treat it as unknown: %w", err), runErr, uerr)
	}
	if runErr != nil {
		if len(out.written) > 0 {
			return fmt.Errorf("partly applied, wrote %s: %w", strings.Join(out.written, ", "), runErr)
		}
		return fmt.Errorf("the operation failed: %w", runErr)
	}
	for _, kv := range out.refs {
		fmt.Fprintf(a.Stdout, "%s stored: %s\n", kv.Name, kv.Value)
	}
	fmt.Fprintln(a.Stdout, "applied")
	return nil
}

const (
	// manyBlank lines in a row are more than a source file has: they can push
	// the line that matters out of sight.
	manyBlank = 50
	// maxDestroyed resources are named next to the question.
	maxDestroyed = 20
)

// destroyed names what the plan deletes, then what it replaces.
func destroyed(b *strings.Builder, changes []execution.Change) {
	n := 0
	for _, kind := range []struct{ action, label string }{{"delete", "DELETES "}, {"replace", "REPLACES"}} {
		for _, c := range changes {
			if c.Action != kind.action {
				continue
			}
			if n++; n <= maxDestroyed {
				fmt.Fprintf(b, "    %s %s\n", kind.label, operation.Escape(c.Address))
			}
		}
	}
	if n > maxDestroyed {
		fmt.Fprintf(b, "    and %d more to delete or replace, listed in the plan above\n", n-maxDestroyed)
	}
}

func (a *Approver) screen(p *prepared) string {
	var b strings.Builder
	if !a.Protected {
		b.WriteString("  !!! " + unprotectedAlert + " !!!\n")
	}
	shown := *p.op
	shown.Issued, shown.Expires = 0, 0 // set when the person approves
	b.WriteString(shown.Render())
	if p.summary != nil {
		b.WriteString("\n  plan: " + p.summary.String())
	}
	if p.output != nil {
		p.output.write(&b)
	}
	var files []string
	if p.op.Name == catalog.FileChange {
		for i, f := range p.changes {
			name := operation.Escape(f.Path)
			kind := "modify"
			if f.Original == "" {
				kind = "new file"
			}
			if f.Unchanged() {
				fmt.Fprintf(&b, "\n--- %s (unchanged)\n", name)
				files = append(files, name+" (unchanged)")
				continue
			}
			flag := ""
			if changeset.Flagged(f.Path) {
				flag = "   <- changes how assistants or CI behave"
			}
			c := changeset.Compare(p.originals[i], f.Content)
			fmt.Fprintf(&b, "\n--- %s (%s)%s\n%s", name, kind, flag, c.Text)
			count := fmt.Sprintf("%s (%s) +%d -%d", name, kind, c.Added, c.Removed)
			if c.Whole {
				count += "   <- not compared line by line"
			}
			if c.Blank >= manyBlank {
				count += fmt.Sprintf("   <- %d blank lines in a row", c.Blank)
			}
			files = append(files, count)
		}
	}
	// Last, next to the question: what a long screen may have scrolled away.
	b.WriteString("\nSUMMARY\n")
	if p.op.Target != nil && p.op.Target.Production {
		b.WriteString("  !!! PRODUCTION TARGET !!!\n")
	}
	fmt.Fprintf(&b, "  %s in %s\n", operation.Escape(p.op.Name), operation.Escape(p.op.ProjectName))
	for _, f := range files {
		fmt.Fprintf(&b, "  %s\n", f)
	}
	if p.summary != nil {
		fmt.Fprintf(&b, "  plan: create %d, update %d, delete %d, replace %d\n", p.summary.Counts.Create,
			p.summary.Counts.Update, p.summary.Counts.Delete, p.summary.Counts.Replace)
		destroyed(&b, p.summary.Changes)
	}
	if p.output != nil {
		p.output.summarize(&b)
	}
	for _, w := range p.op.Warnings {
		fmt.Fprintf(&b, "  WARNING %s\n", operation.Escape(w))
	}
	return b.String()
}
