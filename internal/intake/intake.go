// Package intake is what the MCP server, the console and the SDK may call:
// read names, save and cancel requests, reject. Nothing here can approve or
// execute, and it must not import the packages that can.
package intake

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/OpsForgeDev/opsforge/internal/audit"
	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/policy"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

// Error codes returned to callers.
const (
	CodeInvalid  = "invalid_request"
	CodePolicy   = "policy_denied"
	CodeNotFound = "not_found"
	CodeLimit    = "limit"
	CodeInternal = "internal"
)

// Error carries a code and a message that is safe to show an assistant.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func invalid(err error) error    { return &Error{CodeInvalid, err.Error()} }
func notFound(what string) error { return &Error{CodeNotFound, "unknown " + what} }

// Intake works on one state directory.
type Intake struct {
	Dir      *state.Dir
	Requests request.Store
	Projects project.Registry
	Audit    audit.Log
	// Protected says this is the protected install, which does not run Docker.
	Protected bool
}

// New wires the stores of a state directory.
func New(d *state.Dir) *Intake {
	return &Intake{Dir: d, Requests: request.Store{Dir: d}, Projects: project.Registry{Dir: d}, Audit: audit.Log{Dir: d}}
}

// Event builds the audit record of a request.
func Event(kind string, r *request.Request) audit.Event {
	return audit.Event{Kind: kind, RequestID: r.ID, Project: r.ProjectID, Operation: r.Operation}
}

func (in *Intake) record(kind string) func(*request.Request) error {
	return func(r *request.Request) error { return in.Audit.Append(Event(kind, r)) }
}

// recordAssistant is record for what an assistant can cause. Everything it can
// reach uses this, except Cancel, which has no limit: only a waiting request is
// cancelled, once, and no more than request.MaxPending wait when the log is full.
func (in *Intake) recordAssistant(kind string) func(*request.Request) error {
	return func(r *request.Request) error { return in.Audit.AppendAssistant(Event(kind, r)) }
}

// Environment as shown to callers.
type Environment struct {
	Name       string `json:"name"`
	Production bool   `json:"production"`
	Confirmed  bool   `json:"confirmed"`
}

// Project as shown to callers: names, environments and designations. Current
// says the caller was started in the project's folder; no path is shown.
type Project struct {
	Name         string        `json:"name"`
	Current      bool          `json:"current"`
	Environments []Environment `json:"environments"`
}

// within reports whether dir is root or below it. Folders are compared as files,
// so links and the letter case of a case-insensitive filesystem do not matter.
func within(dir, root string) bool {
	want, err := os.Stat(root)
	if err != nil || dir == "" {
		return false
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	for {
		if got, err := os.Stat(real); err == nil && os.SameFile(want, got) {
			return true
		}
		parent := filepath.Dir(real)
		if parent == real {
			return false
		}
		real = parent
	}
}

// ProjectList returns the registered projects and marks those that hold dir.
func (in *Intake) ProjectList(dir string) ([]Project, error) {
	all, err := in.Projects.List()
	if err != nil {
		return nil, err
	}
	out := []Project{}
	for _, p := range all {
		v := Project{Name: p.Name, Current: within(dir, p.Root), Environments: []Environment{}}
		for _, e := range p.Environments {
			v.Environments = append(v.Environments, Environment{e.Name, e.IsProduction(), e.Confirmed})
		}
		out = append(out, v)
	}
	return out, nil
}

func (in *Intake) project(name string) (*project.Project, error) {
	p, err := in.Projects.ByName(name)
	if errors.Is(err, state.ErrNotFound) {
		return nil, notFound("project")
	}
	return p, err
}

// Health codes of project_inspect.
const (
	HealthOK            = "ok"
	HealthRootMissing   = "root_missing"
	HealthNoEnvironment = "no_environment"
)

// Inspect returns a health code.
func (in *Intake) Inspect(name string) (string, error) {
	p, err := in.project(name)
	if err != nil {
		return "", err
	}
	if real, err := project.ResolveRoot(p.Root, in.Dir.Root); err != nil || real != p.Root {
		return HealthRootMissing, nil
	}
	if len(p.Environments) == 0 {
		return HealthNoEnvironment, nil
	}
	return HealthOK, nil
}

// ValidateChanges checks format and limits.
func (in *Intake) ValidateChanges(files []changeset.Input) error {
	if err := changeset.Validate(files); err != nil {
		return invalid(err)
	}
	return nil
}

func (in *Intake) create(r *request.Request, record func(*request.Request) error) (string, error) {
	err := in.Requests.Create(r, record)
	if errors.Is(err, request.ErrLimit) {
		return "", &Error{CodeLimit, "too many requests are waiting"}
	}
	if errors.Is(err, audit.ErrFull) {
		return "", &Error{CodeLimit, "OpsForge accepts no more proposals from assistants; ask the person to open the OpsForge console"}
	}
	return r.ID, err
}

// ProposeChange saves a change set for review.
func (in *Intake) ProposeChange(origin, projectName string, files []changeset.Input) (string, error) {
	p, err := in.project(projectName)
	if err != nil {
		return "", err
	}
	prepared, err := changeset.Prepare(p.Root, files)
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			return "", &Error{CodeInvalid, "a file in the change set cannot be read"}
		}
		return "", invalid(err)
	}
	if !slices.ContainsFunc(prepared, func(f changeset.File) bool { return !f.Unchanged() }) {
		return "", invalid(changeset.ErrNothing)
	}
	return in.create(&request.Request{ProjectID: p.ID, ProjectName: p.Name, Operation: catalog.FileChange, Changes: prepared, Origin: origin},
		in.recordAssistant("proposed"))
}

// Catalog returns the operations this install runs.
func (in *Intake) Catalog() []catalog.Spec {
	return slices.DeleteFunc(catalog.List(), func(s catalog.Spec) bool { return policy.Install(s, in.Protected) != nil })
}

// ProposeOperation saves one catalog operation for review.
func (in *Intake) ProposeOperation(origin, projectName, op string, params map[string]string, flags []string, environment string) (string, error) {
	spec, ok := catalog.Lookup(op)
	if !ok {
		return "", &Error{CodePolicy, "unknown operation"}
	}
	if err := policy.Install(spec, in.Protected); err != nil {
		return "", &Error{CodePolicy, err.Error()}
	}
	p, err := in.project(projectName)
	if err != nil {
		return "", err
	}
	kv, err := spec.Check(params, flags)
	if err != nil {
		return "", invalid(err)
	}
	if err := policy.Check(p, spec, environment); err != nil {
		msg := "not allowed for this project"
		if spec.Target == "" && environment != "" {
			msg = "this operation has no target; do not name an environment"
		} else if spec.Target != "" {
			msg = "name a registered environment that this operation is allowed for"
		}
		return "", &Error{CodePolicy, msg}
	}
	return in.create(&request.Request{ProjectID: p.ID, ProjectName: p.Name, Operation: op, Params: kv, Environment: environment, Origin: origin},
		in.recordAssistant("proposed"))
}

// ProposeRegister saves a request to register a folder. Console and CLI only.
func (in *Intake) ProposeRegister(origin, name, root string) (string, error) {
	if err := project.CheckName(name); err != nil {
		return "", invalid(err)
	}
	real, err := project.ResolveRoot(root, in.Dir.Root)
	if err != nil {
		return "", invalid(err)
	}
	all, err := in.Projects.List()
	if err != nil {
		return "", err
	}
	for _, p := range all {
		if p.Name == name || p.Root == real {
			return "", &Error{CodeInvalid, "a project with this name or folder is already registered"}
		}
	}
	id := project.NewID()
	return in.create(&request.Request{ProjectID: id, ProjectName: name, Operation: catalog.ProjectRegister, Origin: origin,
		Params: []operation.KV{{Name: "name", Value: name}, {Name: "root", Value: real}, {Name: "project_id", Value: id}}}, in.record("proposed"))
}

// ProposeTarget saves a request to set an environment. Console and CLI only.
func (in *Intake) ProposeTarget(origin, projectName string, env project.Environment, varNames []string) (string, error) {
	p, err := in.project(projectName)
	if err != nil {
		return "", err
	}
	if err := project.CheckName(env.Name); err != nil {
		return "", invalid(err)
	}
	params := []operation.KV{{Name: "environment", Value: env.Name}, {Name: "production", Value: strconv.FormatBool(env.Production)}}
	for _, n := range varNames {
		if err := project.CheckVar(n, env.Vars[n]); err != nil {
			return "", invalid(err)
		}
		params = append(params, operation.KV{Name: "var." + n, Value: env.Vars[n]})
	}
	if env.Places != "" {
		if err := project.CheckPlaces(env.Places); err != nil {
			return "", invalid(err)
		}
		params = append(params, operation.KV{Name: "places", Value: env.Places})
	}
	return in.create(&request.Request{ProjectID: p.ID, ProjectName: p.Name, Operation: catalog.ProjectTarget, Origin: origin, Params: params}, in.record("proposed"))
}

// own loads a request of this session. Another session's request does not exist.
func (in *Intake) own(origin, id string) (*request.Request, error) {
	r, err := in.Requests.Get(id)
	if errors.Is(err, state.ErrNotFound) || err == nil && r.Origin != origin {
		return nil, notFound("request")
	}
	return r, err
}

// Status returns the public status and, per decision D1, stored references.
func (in *Intake) Status(origin, id string) (string, []operation.KV, error) {
	r, err := in.own(origin, id)
	if err != nil {
		return "", nil, err
	}
	if err := in.recover([]*request.Request{r}, in.recordAssistant("unknown")); err != nil {
		return "", nil, err
	}
	var refs []operation.KV
	if r.Status == request.Applied {
		refs = r.Refs
	}
	return r.Public(), refs, nil
}

// Cancel withdraws a pending request of this session.
func (in *Intake) Cancel(origin, id string) (string, error) {
	if _, err := in.own(origin, id); err != nil {
		return "", err
	}
	r, err := in.Requests.Transition(id, request.Pending, request.Cancelled, func(r *request.Request) error {
		return in.Audit.AppendCancel(Event("cancelled", r))
	})
	if errors.Is(err, request.ErrState) {
		r, err = in.own(origin, id)
	}
	if err != nil {
		return "", err
	}
	return r.Public(), nil
}

// Reject closes a pending request with the person's reason. The reason stays
// local: it is not returned to the assistant or written to the audit log.
func (in *Intake) Reject(id, reason string) error {
	_, err := in.Requests.Transition(id, request.Pending, request.Rejected, func(r *request.Request) error {
		r.Reason = reason
		return in.Audit.Append(Event("rejected", r))
	})
	return err
}

// LockName is the execution lock of a request.
func LockName(r *request.Request) string {
	if r.Operation == catalog.ProjectRegister || r.Operation == catalog.ProjectTarget {
		return "registry"
	}
	return "project-" + r.ProjectID
}

// Recover marks approved or running requests whose process is gone as unknown.
// They are never run again.
func (in *Intake) Recover() error {
	active, err := in.Requests.Active()
	if err != nil {
		return err
	}
	return in.RecoverListed(active)
}

// RecoverListed is Recover for requests that were just read. It updates those
// that it, or another process, moved on.
func (in *Intake) RecoverListed(all []*request.Request) error {
	return in.recover(all, in.record("unknown"))
}

func (in *Intake) recover(all []*request.Request, record func(*request.Request) error) error {
	for _, r := range all {
		if r.Status != request.Approved && r.Status != request.Running {
			continue
		}
		unlock, err := in.Dir.Lock(LockName(r), false)
		if errors.Is(err, state.ErrLocked) {
			continue
		}
		if err != nil {
			return err
		}
		moved, err := in.Requests.Transition(r.ID, r.Status, request.Unknown, record)
		unlock()
		if errors.Is(err, audit.ErrFull) {
			continue // left for the next command of a person
		}
		if err != nil && !errors.Is(err, request.ErrState) {
			return fmt.Errorf("recover %s: %w", r.ID, err)
		}
		*r = *moved
	}
	return nil
}
