// Package sdk is the thin layer between the console and the engine. It reads,
// saves, rejects and cancels. It cannot approve or execute.
package sdk

import (
	"errors"
	"os"
	"slices"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/audit"
	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

// Request and Project as the console shows them.
type (
	Request = request.Request
	Project = project.Project
	Event   = audit.Event
)

// Client reads and closes requests.
type Client struct{ in *intake.Intake }

// Open uses the default state directory.
func Open() (*Client, error) {
	root, err := state.DefaultRoot()
	if err != nil {
		return nil, err
	}
	d, err := state.Open(root)
	if err != nil {
		return nil, err
	}
	return New(intake.New(d)), nil
}

// New wraps an engine intake.
func New(in *intake.Intake) *Client { return &Client{in: in} }

// Projects lists registered projects.
func (c *Client) Projects() ([]Project, error) { return c.in.Projects.List() }

// Requests lists every request, newest first, after marking dead runs unknown.
func (c *Client) Requests() ([]*Request, error) {
	all, err := c.in.Requests.List()
	if err != nil {
		return nil, err
	}
	return all, c.in.RecoverListed(all)
}

// IsPending reports whether a request still waits for a person.
func IsPending(r *Request) bool { return r.Status == request.Pending }

// Changes renders the file diffs of a request against the current files.
func (c *Client) Changes(r *Request) ([]string, error) {
	if r.Operation != catalog.FileChange {
		return nil, nil
	}
	p, err := c.in.Projects.Get(r.ProjectID)
	if err != nil {
		return nil, err
	}
	old, err := changeset.Originals(p.Root, r.Changes)
	if err != nil {
		return nil, err
	}
	var out []string
	for i, f := range r.Changes {
		title := f.Path
		if f.Unchanged() {
			out = append(out, "--- "+title+" (unchanged)", "")
			continue
		}
		if f.Original == "" {
			title += " (new file)"
		}
		if changeset.Flagged(f.Path) {
			title += "  <- changes how assistants or CI behave"
		}
		out = append(out, "--- "+title)
		out = append(out, changeset.Diff(old[i], f.Content))
	}
	return out, nil
}

// Reject closes a pending request with a reason.
func (c *Client) Reject(id, reason string) error { return c.in.Reject(id, reason) }

// Theme is the name of the console's saved theme, "" if none was saved.
func (c *Client) Theme() (string, error) {
	b, err := c.in.Dir.Read("theme")
	if errors.Is(err, state.ErrNotFound) {
		return "", nil
	}
	return strings.TrimSpace(string(b)), err
}

// SetTheme saves it in the state directory. It is a name and nothing more.
func (c *Client) SetTheme(name string) error { return c.in.Dir.Write([]byte(name+"\n"), "theme") }

// History returns the verified audit log, newest first.
func (c *Client) History() ([]Event, error) {
	ev, err := c.in.Audit.Read()
	slices.Reverse(ev)
	return ev, err
}

// Folder returns the real path of a folder that can be a project.
func (c *Client) Folder(dir string) (string, error) { return project.ResolveRoot(dir, c.in.Dir.Root) }

// ProposeRegister saves a request to register a folder; "" is the current one.
func (c *Client) ProposeRegister(name, dir string) (string, error) {
	if dir == "" {
		var err error
		if dir, err = os.Getwd(); err != nil {
			return "", err
		}
	}
	return c.in.ProposeRegister("console", name, dir)
}
