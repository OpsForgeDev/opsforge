// Package console is the terminal UI. It lists, shows and rejects; to approve
// it starts `opsforge approve` on the same terminal. It never signs.
package console

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/sdk"
)

type screen int

const (
	alert screen = iota
	projects
	requests
	review
	history
	help
)

// Action is what the terminal loop must do for the model.
type Action struct {
	Quit    bool
	Approve string // request ID
}

type input struct {
	prompt string
	text   []rune
	done   func(string)
}

// Model is the console state, independent of the terminal.
type Model struct {
	c             *sdk.Client
	unprotected   bool
	cwd           string
	screen        screen
	stack         []screen // the screens under this one
	selected      string   // ID of a project or request; "" or one that is gone selects nothing
	near          int      // where the selection is, or was
	top           int      // first row on screen
	scroll        int
	width, height int
	now           func() time.Time
	figures       *sdk.Overview // nil: figuresErr says why
	figuresErr    error
	project       *sdk.Project
	projectList   []sdk.Project
	requestList   []*sdk.Request
	current       *sdk.Request
	body          []string // the review
	log           []string // the history
	message       string
	input         *input
	pendingAction Action
}

// NewModel starts on the project list, after the unprotected alert if needed.
func NewModel(c *sdk.Client, unprotected bool, cwd string) *Model {
	m := &Model{c: c, unprotected: unprotected, cwd: cwd, screen: projects, width: wide, height: 30, now: time.Now}
	if unprotected {
		m.screen = alert
	}
	m.reload()
	m.choose(0)
	return m
}

func (m *Model) fail(err error) {
	if err != nil {
		m.message = err.Error()
	}
}

// list is the list on screen, or the one under the current screen.
func (m *Model) list() screen {
	if m.screen == requests || slices.Contains(m.stack, requests) {
		return requests
	}
	return projects
}

// reload reads the lists and the figures. Without figures the lists still work.
// A pending registration appears with the projects.
func (m *Model) reload() {
	var all []*sdk.Request
	m.figures, m.figuresErr = m.c.Overview(m.now())
	if m.figuresErr == nil {
		m.projectList, all = m.figures.Projects, m.figures.Pending
	} else {
		var err error
		all, err = m.c.Requests()
		m.fail(err)
		m.projectList, err = m.c.Projects()
		m.fail(err)
	}
	m.requestList = nil
	known := map[string]bool{}
	for _, p := range m.projectList {
		known[p.ID] = true
	}
	inProject := m.list() == requests
	for _, r := range all {
		if !sdk.IsPending(r) {
			continue
		}
		if inProject && r.ProjectID == m.project.ID || !inProject && !known[r.ProjectID] {
			m.requestList = append(m.requestList, r)
		}
	}
	if i := m.index(); i >= 0 {
		m.near = i
	}
}

// ids of the rows of the list.
func (m *Model) ids() []string {
	var out []string
	if m.list() == projects {
		for _, p := range m.projectList {
			out = append(out, p.ID)
		}
	}
	for _, r := range m.requestList {
		out = append(out, r.ID)
	}
	return out
}

// index of the selected row, or -1 when it is gone.
func (m *Model) index() int { return slices.Index(m.ids(), m.selected) }

// choose selects a row; nothing in an empty list.
func (m *Model) choose(i int) {
	ids := m.ids()
	m.selected, m.near = "", 0
	if len(ids) > 0 {
		m.near = max(0, min(i, len(ids)-1))
		m.selected = ids[m.near]
	}
}

// Tick refreshes the lists and the history, and reports whether to redraw. It
// leaves a review, a prompt, help and the alert alone.
func (m *Model) Tick() bool {
	if m.input != nil || m.screen != projects && m.screen != requests && m.screen != history {
		return false
	}
	if errors.Is(m.figuresErr, sdk.ErrBound) {
		return false // too many records to read them all again and again
	}
	m.reload()
	if m.screen == history {
		m.loadHistory()
	}
	return true
}

// Home returns to the project list after an approval.
func (m *Model) Home() {
	fromProject := m.list() == requests
	m.screen, m.stack, m.scroll = projects, nil, 0
	m.reload()
	m.choose(0)
	if fromProject {
		m.selected = m.project.ID
		m.near = max(0, m.index())
	}
}

// Ask opens a one-line text prompt.
func (m *Model) ask(prompt string, done func(string)) {
	m.input = &input{prompt: prompt, done: done}
}

// Key handles one key: a rune, or "up", "down", "left", "right", "enter",
// "esc", "backspace", "ctrl-c".
func (m *Model) Key(k string) Action {
	if k == "ctrl-c" {
		return Action{Quit: true}
	}
	if m.input != nil {
		m.type_(k)
		a := m.pendingAction
		m.pendingAction = Action{}
		return a
	}
	m.message = ""
	if m.screen == alert {
		m.screen = projects
		m.reload()
		return Action{}
	}
	switch k {
	case "q":
		return Action{Quit: true}
	case "?":
		m.enter(help)
	case "H":
		m.openHistory()
	case "up", "k":
		m.move(-1)
	case "down", "j":
		m.move(1)
	case "left", "h", "esc":
		m.goBack()
	case "right", "l", "enter":
		m.open()
	case "n":
		if m.screen == projects {
			m.register()
		}
	case "r":
		m.reject()
	case "a":
		// Only "a" approves, and only from the review screen.
		if m.screen == review && sdk.IsPending(m.current) {
			return Action{Approve: m.current.ID}
		}
	}
	return Action{}
}

func (m *Model) type_(k string) {
	in := m.input
	switch k {
	case "enter":
		m.input = nil
		in.done(strings.TrimSpace(string(in.text)))
	case "esc":
		m.input = nil
	case "backspace":
		if len(in.text) > 0 {
			in.text = in.text[:len(in.text)-1]
		}
	default:
		if r := []rune(k); len(r) == 1 && unicode.IsGraphic(r[0]) && len(in.text) < 512 {
			in.text = append(in.text, r[0])
		}
	}
}

// enter opens a screen at its top, on top of the current one. A screen that is
// already open is returned to, so back always leads to the list.
func (m *Model) enter(s screen) {
	if m.screen == s {
		return
	}
	m.scroll = 0
	if i := slices.Index(m.stack, s); i >= 0 {
		m.screen, m.stack = s, m.stack[:i]
		return
	}
	m.stack = append(m.stack, m.screen)
	m.screen = s
}

// lines is the text of a screen that scrolls.
func (m *Model) lines() []string {
	switch m.screen {
	case review:
		return m.body
	case history:
		return m.log
	case help:
		return helpText
	}
	return nil
}

func (m *Model) move(d int) {
	if text := m.lines(); m.screen == review || m.screen == history || m.screen == help {
		m.scroll = max(0, min(m.scroll+d, len(text)-1))
		return
	}
	i := m.index()
	if i < 0 {
		m.choose(m.near) // the first move after the selected row went selects again
		return
	}
	m.choose(i + d)
}

func (m *Model) goBack() {
	m.scroll = 0
	if n := len(m.stack); n > 0 {
		if m.screen == requests {
			m.selected = m.project.ID
		}
		m.screen, m.stack = m.stack[n-1], m.stack[:n-1]
	}
	m.reload()
}

func (m *Model) open() {
	i := m.index()
	if i < 0 || m.screen != projects && m.screen != requests {
		return
	}
	if m.screen == projects && i < len(m.projectList) {
		p := m.projectList[i]
		m.project = &p
		m.enter(requests)
		m.reload()
		m.choose(0)
		return
	}
	m.show(m.request())
}

// request is the selected one, or nil.
func (m *Model) request() *sdk.Request {
	for _, r := range m.requestList {
		if r.ID == m.selected {
			return r
		}
	}
	return nil
}

func (m *Model) show(r *sdk.Request) {
	m.current = r
	m.enter(review)
	e := operation.Escape
	body := []string{"operation    " + e(r.Operation), "status       " + e(string(r.Status)), "request      " + e(r.ID)}
	if r.Environment != "" {
		line := "environment  " + e(r.Environment)
		if m.production(r) {
			line += "   !!! PRODUCTION !!!"
		}
		body = append(body, line)
	}
	for _, kv := range r.Params {
		body = append(body, fmt.Sprintf("param        %s = %s", e(kv.Name), e(kv.Value)))
	}
	if r.Reason != "" {
		body = append(body, "rejected     "+e(r.Reason))
	}
	diffs, err := m.c.Changes(r)
	if err != nil {
		body = append(body, "", "cannot show the changes: "+e(err.Error()))
	}
	for i, d := range diffs {
		if i%2 == 0 {
			body = append(body, "", e(d))
			continue
		}
		body = append(body, strings.Split(strings.TrimSuffix(d, "\n"), "\n")...)
	}
	m.body = body
}

func (m *Model) production(r *sdk.Request) bool {
	for i := range m.projectList {
		if p := &m.projectList[i]; p.ID == r.ProjectID {
			return sdk.IsProduction(p, r.Environment)
		}
	}
	return true
}

func (m *Model) reject() {
	var r *sdk.Request
	switch {
	case m.screen == review:
		r = m.current
	case m.screen == requests:
		r = m.request()
	}
	if r == nil || !sdk.IsPending(r) {
		return
	}
	m.ask("reason for rejecting (enter to confirm, esc to cancel)", func(reason string) {
		if err := m.c.Reject(r.ID, reason); err != nil {
			m.fail(err)
			return
		}
		m.message = "rejected"
		if m.screen == review {
			m.goBack()
		} else {
			m.reload()
		}
	})
}

func (m *Model) register() {
	m.ask("folder to register (enter for "+operation.Escape(m.cwd)+")", func(dir string) {
		if dir == "" {
			dir = m.cwd
		}
		name := strings.ToLower(filepath.Base(dir))
		m.ask("project name (enter for "+operation.Escape(name)+")", func(n string) {
			if n != "" {
				name = n
			}
			id, err := m.c.ProposeRegister(name, dir)
			if err != nil {
				m.fail(err)
				return
			}
			m.pendingAction = Action{Approve: id}
		})
	})
}

func (m *Model) openHistory() {
	m.loadHistory()
	m.enter(history)
	m.scroll = 0
}

func (m *Model) loadHistory() {
	events, err := m.c.History()
	m.fail(err)
	names := map[string]string{}
	for _, p := range m.projectList {
		names[p.ID] = p.Name
	}
	m.log = nil
	for _, ev := range events {
		m.log = append(m.log, operation.Escape(fmt.Sprintf("%.19s  %-10s %-22s %s %s", ev.Time, ev.Kind, ev.Operation, names[ev.Project], ev.Detail)))
	}
}

var helpText = []string{
	"arrows or h j k l   move; l or enter opens, h or esc goes back",
	"a                   approve the request on screen (asks for Touch ID or sudo)",
	"r                   reject with a reason",
	"n                   register a folder (project list)",
	"H                   history (the audit log)",
	"?                   this help",
	"q                   quit",
}

// View renders the screen. Every value from records is escaped.
func (m *Model) View(height int) string {
	m.height = height
	var b strings.Builder
	line := func(s string) { b.WriteString(s + "\n") }
	e := operation.Escape
	switch m.screen {
	case alert:
		line("!!! UNPROTECTED MODE !!!")
		line("")
		line("OpsForge is not installed in a root-owned location. A program running as")
		line("you can replace it, and then an approval means nothing.")
		line("")
		line("press any key")
		return b.String()
	case projects:
		return m.render(m.projectsPage(), height)
	case requests:
		line("OpsForge > " + e(m.project.Name) + " > pending requests")
		line("")
		if len(m.requestList) == 0 {
			line("  no request is waiting")
		}
		for _, r := range m.requestList {
			s := e(r.Operation)
			if r.Operation == catalog.FileChange {
				s += fmt.Sprintf(" (%d files)", len(r.Changes))
			}
			if r.Environment != "" {
				s += "  " + e(r.Environment)
				if m.production(r) {
					s += "  !!! PRODUCTION"
				}
			}
			line(pointer(r.ID == m.selected) + s)
		}
	case review, history, help:
		body := m.lines()
		title := map[screen]string{review: "review", history: "history, newest first", help: "help"}[m.screen]
		line("OpsForge > " + title)
		line("")
		room := max(5, height-6)
		end := min(len(body), m.scroll+room)
		for _, l := range body[min(m.scroll, len(body)):end] {
			line(l)
		}
		if end < len(body) {
			line(fmt.Sprintf("-- %d more lines, down or j --", len(body)-end))
		}
	}
	line("")
	if m.input != nil {
		line(m.input.prompt + ": " + e(string(m.input.text)))
		return b.String()
	}
	if m.message != "" {
		line(e(m.message))
	}
	switch m.screen {
	case review:
		line("a approve   r reject   h back   ? help   q quit")
	default:
		line("? help   H history   q quit")
	}
	return b.String()
}
