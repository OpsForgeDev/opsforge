package console

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/buildinfo"
	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/sdk"
)

// Below this width the figures and some columns are left out.
const wide = 80

// Alerts shown before "and N more".
const maxAlerts = 3

// plain makes a value printable ASCII, so that one character is one column.
func plain(s string) string {
	var b strings.Builder
	for _, r := range operation.Escape(s) {
		if r < 0x7f {
			b.WriteRune(r)
			continue
		}
		q := strconv.QuoteRuneToASCII(r)
		b.WriteString(q[1 : len(q)-1])
	}
	return b.String()
}

func cut(s string, w int) string {
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	if w < 1 {
		return ""
	}
	return string(r[:w-1]) + "…"
}

func pad(s string, w int) string {
	s = cut(s, w)
	return s + strings.Repeat(" ", max(0, w-len([]rune(s))))
}

// wrap breaks text at spaces into lines of at most w runes; a longer word is
// broken anywhere.
func wrap(s string, w int) []string {
	w = max(w, 1)
	var out []string
	line := []rune{}
	for _, word := range strings.Split(s, " ") {
		r := []rune(word)
		if len(line) > 0 {
			if len(line)+1+len(r) <= w {
				line = append(append(line, ' '), r...)
				continue
			}
			out = append(out, string(line))
		}
		for len(r) > w {
			out, r = append(out, string(r[:w])), r[w:]
		}
		line = r
	}
	return append(out, string(line))
}

type column struct {
	title string
	width int
	right bool
}

// page is one screen: a header, a table and a footer. Rows are already plain.
type page struct {
	crumb   string
	figures bool
	columns []column // widths for a screen of 80 or 40 columns
	flex    int      // the column that takes the rest of the width
	rows    [][]string
	empty   string // shown when there are no rows
	keep    int    // this row stays visible; -1: scroll from the top row
	keys    []string
}

func (m *Model) isWide() bool { return m.width >= wide }

func (m *Model) mark() string {
	if m.isWide() {
		return "PRODUCTION "
	}
	return "PROD "
}

func box(l, fill, r string, w int) string { return l + strings.Repeat(fill, max(0, w-2)) + r }

func (m *Model) header() []string {
	w := m.width
	waiting, mode := "waiting: not available", "install: protected"
	if !m.isWide() {
		waiting = "waiting: n/a"
	}
	if m.figures != nil {
		waiting = fmt.Sprintf("%d waiting", m.figures.Waiting)
	}
	if m.unprotected {
		mode = "install: UNPROTECTED"
	}
	title := "OpsForge " + buildinfo.Version + " [" + waiting + "]"
	out := []string{box("╭", "─", "╮", w)}
	if m.isWide() {
		out = append(out, "│ "+pad(title, w-4-len(mode))+mode+" │")
	} else {
		out = append(out, "│ "+pad(title, w-4)+" │", "│ "+pad(mode, w-4)+" │")
	}
	return append(out, box("╰", "─", "╯", w))
}

func (m *Model) figureRows() []string {
	if !m.isWide() {
		return nil // the alert strip says when they are not available
	}
	if m.figures == nil {
		return indent(wrap(m.unavailable(), m.width-1))
	}
	row := func(v ...string) string {
		s := " "
		for _, x := range v {
			s += pad(x, 18)
		}
		return strings.TrimRight(s, " ")
	}
	return []string{
		row("Projects", "Waiting", "Applied today", "Failed today"),
		row(strconv.Itoa(len(m.projectList)), strconv.Itoa(m.figures.Waiting), strconv.Itoa(m.figures.AppliedToday), strconv.Itoa(m.figures.FailedToday)),
	}
}

func (m *Model) unavailable() string {
	return "Figures not available: " + plain(m.figuresErr.Error())
}

func indent(lines []string) []string {
	for i := range lines {
		lines[i] = " " + lines[i]
	}
	return lines
}

// when shows a time today as a clock time, and another day with its date.
func (m *Model) when(t time.Time) string {
	now := m.now()
	t = t.In(now.Location())
	if t.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return t.Format("15:04")
	}
	return t.Format("01-02 15:04")
}

// expiry rounds up: a request that still has seconds left is not "in 0 min".
func (m *Model) expiry(at time.Time) string {
	left := at.Sub(m.now())
	if left <= 0 {
		return "expired"
	}
	return fmt.Sprintf("in %d min", (left+time.Minute-1)/time.Minute)
}

func (m *Model) alertText(a sdk.Alert) string {
	s := plain(a.Operation)
	if a.Production {
		s = m.mark() + s
	}
	if a.Project != "" {
		s += " in " + plain(a.Project)
	}
	switch a.Kind {
	case "failed":
		return s + " failed at " + m.when(a.At)
	case "expiring":
		if e := m.expiry(a.At); e != "expired" {
			return s + " expires " + e
		}
		return s + " expired"
	}
	return s + ": outcome unknown"
}

// strip lists what needs a look; it is empty when nothing does.
func (m *Model) strip() []string {
	var text []string
	more := 0
	switch {
	case m.figures != nil:
		for _, a := range m.figures.Alerts[:min(maxAlerts, len(m.figures.Alerts))] {
			text = append(text, m.alertText(a))
		}
		more = len(m.figures.Alerts) - len(text)
	case !m.isWide():
		text = []string{m.unavailable()}
	}
	var out []string
	w := m.width - 6
	for _, s := range text {
		mark := "! "
		for _, l := range wrap(s, w) {
			out = append(out, "┃ "+mark+pad(l, w)+" ┃")
			mark = "  "
		}
	}
	if more > 0 {
		out = append(out, "┃ "+pad(fmt.Sprintf("  and %d more", more), w+2)+" ┃")
	}
	return out
}

// footer wraps between keys, never inside one.
func (m *Model) footer(keys []string) []string {
	var out []string
	line := ""
	for _, k := range keys {
		if line != "" && len(line)+2+len(k) > m.width-1 {
			out, line = append(out, line), ""
		}
		if line != "" {
			line += "  "
		}
		line += k
	}
	return indent(append(out, line))
}

// render lays a page out in at most height lines of at most m.width columns.
// When there is no room, parts go before the rows do.
func (m *Model) render(p page, height int) string {
	head, crumb, strip := m.header(), []string{}, m.strip()
	figures := []string{}
	if p.figures {
		figures = m.figureRows()
	}
	if p.crumb != "" {
		crumb = indent(wrap(p.crumb, m.width-1))
	}
	var foot []string
	if m.message != "" && m.input == nil {
		foot = indent(wrap(plain(m.message), m.width-1))
	}
	if m.input != nil {
		foot = indent(wrap(plain(m.input.prompt+": "+string(m.input.text)), m.width-1))
	} else {
		foot = append(foot, m.footer(p.keys)...)
	}
	empty := []string{}
	if len(p.rows) == 0 {
		empty = indent(wrap(p.empty, m.width-1))
	}
	border := 4 // the table around its rows
	if len(p.rows) == 0 {
		border = 0
	}

	room := func() int {
		return height - len(head) - len(figures) - len(crumb) - len(strip) - len(foot) - len(empty) - border
	}
	need := min(3, len(p.rows))
	for _, part := range []*[]string{&figures, &crumb, &head, &strip} {
		if room() < need {
			*part = nil
		}
	}
	if room() < min(1, need) {
		border = 0
	}
	if room() < min(1, need) && m.input == nil {
		foot = nil
	}

	var out []string
	for _, part := range [][]string{head, figures, crumb, empty} {
		out = append(out, part...)
	}
	out = append(out, m.table(p, max(0, room()), border > 0)...)
	out = append(append(out, strip...), foot...)
	if len(out) > height {
		out = out[len(out)-max(1, height):]
	}
	for i := range out {
		out[i] = cut(out[i], m.width)
	}
	return strings.Join(out, "\n") + "\n"
}

// table draws the rows that fit in room, scrolled to the one to keep.
func (m *Model) table(p page, room int, border bool) []string {
	if len(p.rows) == 0 {
		return nil
	}
	room = min(room, len(p.rows))
	if p.keep >= 0 {
		if p.keep < m.top {
			m.top = p.keep
		} else if p.keep >= m.top+room {
			m.top = p.keep - room + 1
		}
	}
	m.top = max(0, min(m.top, len(p.rows)-room))

	cols, flex, cells := p.columns, p.flex, p.rows[m.top:m.top+room]
	rest := func() int {
		w := m.width - 3*len(cols) - 1
		for i, c := range cols {
			if i != flex {
				w -= c.width
			}
		}
		return w
	}
	// Too narrow for the main column: leave others out, from the right.
	for len(cols) > 1 && rest() < 10 {
		i := len(cols) - 1
		if i == flex {
			i--
		}
		cols = slices.Delete(slices.Clone(cols), i, i+1)
		cells = slices.Clone(cells)
		for j := range cells {
			cells[j] = slices.Delete(slices.Clone(cells[j]), i, i+1)
		}
		if i < flex {
			flex--
		}
	}
	cols[flex].width = max(1, rest())
	line := func(cells []string) string {
		s := "│"
		for i, c := range cols {
			v := pad(cells[i], c.width)
			if c.right {
				v = fmt.Sprintf("%*s", c.width, cut(cells[i], c.width))
			}
			s += " " + v + " │"
		}
		return s
	}
	rule := func(l, mid, r string) string {
		var s []string
		for _, c := range cols {
			s = append(s, strings.Repeat("─", c.width+2))
		}
		return l + strings.Join(s, mid) + r
	}
	var out []string
	if border {
		titles := make([]string, len(cols))
		for i, c := range cols {
			titles[i] = c.title
		}
		out = append(out, rule("┌", "┬", "┐"), line(titles), rule("├", "┼", "┤"))
	}
	for _, r := range cells {
		out = append(out, line(r))
	}
	if border {
		last := rule("└", "┴", "┘")
		if room < len(p.rows) {
			// Rows are hidden: say which ones these are, on the border.
			note := []rune(fmt.Sprintf(" %d-%d of %d ", m.top+1, m.top+room, len(p.rows)))
			if r := []rune(last); len(note)+4 <= len(r) {
				copy(r[2:], note)
				last = string(r)
			}
		}
		out = append(out, last)
	}
	return out
}

func pointer(on bool) string {
	if on {
		return "> "
	}
	return "  "
}

func (m *Model) projectsPage() page {
	p := page{figures: true, keep: m.near,
		empty: "none yet: press n to register a folder, or run `opsforge init` in it",
		keys:  []string{"enter open", "n register", "H history", "? help", "q quit"}}
	if m.isWide() {
		p.columns = []column{{"Project", 27, false}, {"Waiting", 7, true}, {"Last operation", 20, false}, {"Status", 13, false}}
	} else {
		p.columns = []column{{"Project", 14, false}, {"Waiting", 7, true}, {"Status", 9, false}}
	}
	add := func(id, name string, production bool, waiting string, last *sdk.Request) {
		if production {
			name = m.mark() + name
		}
		op, status := "", ""
		if last != nil {
			op, status = plain(last.Operation), plain(string(last.Status))
		}
		if m.figures == nil {
			waiting = "-"
			if last == nil {
				op, status = "-", "-"
			}
		}
		row := []string{pointer(id == m.selected) + name, waiting, op, status}
		if !m.isWide() {
			// The operation has no column here, and this one needs an answer.
			if last != nil && last.Operation == catalog.ProjectRegister && sdk.IsPending(last) {
				status = "register"
			}
			row = []string{row[0], waiting, status}
		}
		p.rows = append(p.rows, row)
	}
	for i := range m.projectList {
		pr := &m.projectList[i]
		var a sdk.Activity
		if m.figures != nil {
			a = m.figures.Activity[pr.ID]
		}
		add(pr.ID, plain(pr.Name), sdk.HasProduction(pr), strconv.Itoa(a.Waiting), a.Last)
	}
	for _, r := range m.requestList {
		add(r.ID, plain(r.ProjectName), false, "1", r)
	}
	return p
}
