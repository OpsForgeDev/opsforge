// Package console is the terminal UI. It lists, shows and rejects; to approve
// it starts `opsforge approve` on the same terminal. It never signs.
package console

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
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
	cursor        int
	scroll        int
	height        int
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
	m := &Model{c: c, unprotected: unprotected, cwd: cwd, screen: projects, height: 30}
	if unprotected {
		m.screen = alert
	}
	m.reload()
	return m
}

func (m *Model) fail(err error) {
	if err != nil {
		m.message = err.Error()
	}
}

// rows of the current list. A pending registration appears with the projects.
func (m *Model) reload() {
	all, err := m.c.Requests()
	m.fail(err)
	list, err := m.c.Projects()
	m.fail(err)
	m.projectList = list
	m.requestList = nil
	known := map[string]bool{}
	for _, p := range list {
		known[p.ID] = true
	}
	for _, r := range all {
		if !sdk.IsPending(r) {
			continue
		}
		if m.screen == requests && m.project != nil && r.ProjectID == m.project.ID ||
			m.screen != requests && !known[r.ProjectID] {
			m.requestList = append(m.requestList, r)
		}
	}
	m.cursor = max(0, min(m.cursor, m.rows()-1))
}

func (m *Model) rows() int {
	switch m.screen {
	case projects:
		return len(m.projectList) + len(m.requestList)
	case requests:
		return len(m.requestList)
	}
	return 0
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
	m.cursor = max(0, min(m.cursor+d, m.rows()-1))
}

func (m *Model) goBack() {
	m.scroll = 0
	if n := len(m.stack); n > 0 {
		if m.screen == requests {
			m.cursor = 0
		}
		m.screen, m.stack = m.stack[n-1], m.stack[:n-1]
	}
	m.reload()
}

func (m *Model) open() {
	switch {
	case m.screen == projects && m.cursor < len(m.projectList):
		p := m.projectList[m.cursor]
		m.project, m.cursor = &p, 0
		m.enter(requests)
		m.reload()
	case m.screen == projects && m.cursor < m.rows():
		m.show(m.requestList[m.cursor-len(m.projectList)])
	case m.screen == requests && m.cursor < m.rows():
		m.show(m.requestList[m.cursor])
	}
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
	for _, p := range m.projectList {
		if p.ID == r.ProjectID {
			env, ok := p.Env(r.Environment)
			return !ok || env.IsProduction()
		}
	}
	return true
}

func (m *Model) reject() {
	var r *sdk.Request
	switch {
	case m.screen == review:
		r = m.current
	case m.screen == requests && m.cursor < m.rows():
		r = m.requestList[m.cursor]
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
	m.enter(history)
	m.scroll = 0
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
		line("OpsForge projects")
		line("")
		if m.rows() == 0 {
			line("  none yet: press n to register a folder, or run `opsforge init` in it")
		}
		for i, p := range m.projectList {
			line(cursor(i == m.cursor) + e(p.Name) + "  " + e(p.Root))
		}
		for i, r := range m.requestList {
			line(cursor(i+len(m.projectList) == m.cursor) + "pending: " + e(r.Operation) + " " + e(r.ProjectName))
		}
	case requests:
		line("OpsForge > " + e(m.project.Name) + " > pending requests")
		line("")
		if m.rows() == 0 {
			line("  no request is waiting")
		}
		for i, r := range m.requestList {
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
			line(cursor(i == m.cursor) + s)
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

func cursor(on bool) string {
	if on {
		return "> "
	}
	return "  "
}
