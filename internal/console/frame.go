package console

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/sdk"
)

// Below this width the figures and some columns are left out.
const wide = 80

// The mark of opsforgedev.com in one line: a block with the prompt cut out of it
// (reverse video), and the green spark in its notch. Values are ASCII by the time
// they are on screen, so none can imitate it.
const (
	prompt = ">_"
	name   = "▘ OPSFORGE"
	brand  = prompt + name
)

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
	figures bool     // with the figures and the alert strip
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
		waiting = "waiting n/a"
	}
	if m.figures != nil {
		waiting = fmt.Sprintf("%d waiting", m.figures.Waiting)
	}
	if m.unprotected {
		mode = "install: UNPROTECTED"
	}
	title := brand + " " + m.version + " [" + waiting + "]"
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

// minutesLeft rounds up: a request that still has seconds left is not "in 0 min".
func (m *Model) minutesLeft(at time.Time) int {
	return int((at.Sub(m.now()) + time.Minute - 1) / time.Minute)
}

func (m *Model) expiry(at time.Time) string {
	if !at.After(m.now()) {
		return "expired"
	}
	return fmt.Sprintf("in %d min", m.minutesLeft(at))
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
	}
	return s + ": outcome unknown"
}

// marked is one entry of the strip.
func (m *Model) marked(s string) []string {
	var out []string
	mark, w := "! ", m.width-6
	for _, l := range wrap(s, w) {
		out = append(out, "┃ "+mark+pad(l, w)+" ┃")
		mark = "  "
	}
	return out
}

// expiring lists the requests that are about to expire and have not yet.
func (m *Model) expiring() (out []sdk.Alert) {
	for _, a := range m.figures.Alerts {
		if a.Kind == "expiring" && a.At.After(m.now()) {
			out = append(out, a)
		}
	}
	return out
}

// expiringLine says in one line of the strip what is about to expire: one
// request by its operation and project, more by their number. The words for one
// shorten as the line does, and only then is the project cut.
func (m *Model) expiringLine(soon []sdk.Alert) string {
	room := m.width - 6 // of the strip, as marked draws it
	if len(soon) == 1 {
		a := soon[0]
		op, project := plain(a.Operation), plain(a.Project)
		if a.Production {
			op = m.mark() + op
		}
		if s := op + " in " + project + " expires " + m.expiry(a.At); len(s) <= room {
			return s
		}
		if s := "expires: " + op + " " + project; len(s) <= room {
			return s
		}
		return cut(fmt.Sprintf("%dm: %s %s", m.minutesLeft(a.At), op, project), room)
	}
	s := fmt.Sprintf("%d requests expire within 5 min", len(soon))
	if !m.isWide() {
		s = fmt.Sprintf("%d expiring within 5 min", len(soon))
	}
	if slices.ContainsFunc(soon, func(a sdk.Alert) bool { return a.Production }) {
		s = m.mark() + s
	}
	return s
}

// strip lists what needs a look; it is empty when nothing does. Unknown and
// failed requests are listed; those about to expire, which proposals alone can
// make, take one line.
func (m *Model) strip() []string {
	var out []string
	if m.figures == nil {
		if !m.isWide() {
			out = m.marked(m.unavailable())
		}
		return out
	}
	shown, more := 0, 0
	for _, a := range m.figures.Alerts {
		switch {
		case a.Kind == "expiring":
		case shown < maxAlerts:
			out = append(out, m.marked(m.alertText(a))...)
			shown++
		default:
			more++
		}
	}
	if more > 0 {
		out = append(out, "┃ "+pad(fmt.Sprintf("  and %d more", more), m.width-4)+" ┃")
	}
	if soon := m.expiring(); len(soon) > 0 {
		out = append(out, m.marked(m.expiringLine(soon))...)
	}
	return out
}

// summary is the strip in one line, for a window too small for it. Without
// figures there is nothing to count, and the line says that instead.
func (m *Model) summary() []string {
	if m.figures == nil {
		return []string{"! figures and alerts not available"}
	}
	count := map[string]int{}
	for _, a := range m.figures.Alerts {
		count[a.Kind]++
	}
	return []string{fmt.Sprintf("! unknown %d, failed %d, expiring %d", count["unknown"], count["failed"], len(m.expiring()))}
}

// stopped says that assistants cannot propose. It is not one of the alerts: an
// assistant can cause it, and it must not take the place of a request.
func (m *Model) stopped() []string {
	if m.figures == nil || !m.figures.AssistantsStopped {
		return nil
	}
	return m.marked("the audit log is nearly full; assistants cannot propose")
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
// When there is no room, parts go before the rows do; the alerts become one
// line, which stays.
func (m *Model) render(p page, height int) string {
	head := m.header()
	var crumb, strip, stopped, figures []string
	if p.figures {
		figures, strip, stopped = m.figureRows(), m.strip(), m.stopped()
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
	}
	said := len(foot) // what follows is the keys
	if m.input == nil {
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
		return height - len(head) - len(figures) - len(crumb) - len(strip) - len(stopped) - len(foot) - len(empty) - border
	}
	need := min(3, len(p.rows))
	for _, part := range []*[]string{&figures, &crumb, &head, &stopped} {
		if room() < need {
			if part == &figures && len(figures) > 0 && m.figures == nil {
				strip = m.summary() // the reason goes with them
			}
			*part = nil
		}
	}
	if len(strip) > 0 && room() < need {
		strip = m.summary()
	}
	if room() < min(1, need) {
		border = 0
	}
	if (room() < min(1, need) || room() < 0) && m.input == nil {
		foot = nil
	}
	if room() < min(1, need) && len(p.rows) > 0 {
		strip = nil // a window of one line: the selected row has it
	}

	var out []string
	add := func(style string, lines []string) {
		for _, l := range lines {
			out = append(out, m.paint(cut(l, m.width), style))
		}
	}
	add("", head)
	add("", figures)
	add("", crumb)
	add("", empty)
	add("", m.table(p, max(0, room()), border > 0))
	add("", strip)
	add("", stopped)
	add("", foot[:min(len(foot), said)])
	add(dim, foot[min(len(foot), said):])
	if len(out) > height {
		out = out[len(out)-max(1, height):]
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
	if p.keep < 0 {
		m.top = m.scroll // clamped below, so that the last row ends the page
	}
	m.top = max(0, min(m.top, len(p.rows)-room))
	if p.keep < 0 {
		m.scroll = m.top
	}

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

func (m *Model) requestsPage() page {
	p := page{keep: m.near, crumb: plain(m.project.Name) + " > pending requests", empty: "no request is waiting",
		keys: []string{"enter review", "r reject", "h back", "H history", "? help", "q quit"}}
	if m.isWide() {
		p.columns = []column{{"Operation", 31, false}, {"Environment", 14, false}, {"Files", 5, true}, {"Expires", 17, false}}
	} else {
		p.columns = []column{{"Operation", 22, false}, {"Environment", 11, false}}
	}
	for _, r := range m.requestList {
		op := plain(r.Operation)
		if r.Environment != "" && m.production(r) {
			op = m.mark() + op
		}
		files := ""
		if r.Operation == catalog.FileChange {
			files = strconv.Itoa(len(r.Changes))
		}
		row := []string{pointer(r.ID == m.selected) + op, plain(r.Environment), files, m.expiry(time.Unix(r.Expires, 0))}
		p.rows = append(p.rows, row[:len(p.columns)])
	}
	return p
}

func (m *Model) historyPage() page {
	p := page{keep: -1, crumb: "history, newest first", empty: "nothing recorded yet",
		keys: []string{"j/k scroll", "h back", "? help", "q quit"}}
	if m.logErr != nil {
		p.empty = "The audit log could not be read: " + plain(m.logErr.Error())
	}
	if m.isWide() {
		p.columns, p.flex = []column{{"Time", 11, false}, {"Event", 9, false}, {"Operation", 18, false}, {"Project", 10, false}, {"Detail", 16, false}}, 4
	} else {
		p.columns, p.flex = []column{{"Time", 5, false}, {"Event", 9, false}, {"Operation", 16, false}}, 2
	}
	names := map[string]string{}
	for _, pr := range m.projectList {
		names[pr.ID] = pr.Name
	}
	now := m.now()
	for _, e := range m.log {
		at := plain(e.Time)
		if t, err := time.Parse(time.RFC3339Nano, e.Time); err == nil {
			t = t.In(now.Location())
			at = t.Format("01-02 15:04")
			if !m.isWide() {
				at, _, _ = strings.Cut(m.when(t), " ")
			}
		}
		row := []string{at, plain(e.Kind), plain(e.Operation), plain(names[e.Project]), plain(e.Detail)}
		p.rows = append(p.rows, row[:len(p.columns)])
	}
	return p
}

var helpRows = [][]string{
	{"arrows, h j k l", "move; l or enter opens, h or esc goes back"},
	{"a", "approve, only from the review (Touch ID or sudo)"},
	{"r", "reject with a reason"},
	{"n", "register a folder (project list)"},
	{"H", "history (the audit log)"},
	{"?", "this help"},
	{"q", "quit"},
}

// The arrows need no row of their own in a narrow terminal.
var helpNarrow = [][]string{
	{"h j k l", "move, or use the arrows"},
	{"enter l", "open"},
	{"esc h", "back"},
	{"a", "approve, only from review"},
	{"r", "reject with a reason"},
	{"n", "register a folder"},
	{"H", "history (the audit log)"},
	{"?", "this help"},
	{"q", "quit"},
}

func (m *Model) helpPage() page {
	p := page{keep: -1, crumb: "help", flex: 1, rows: helpRows, keys: []string{"j/k scroll", "h back", "H history", "q quit"},
		columns: []column{{"Key", 15, false}, {"Does", 58, false}}}
	if !m.isWide() {
		p.rows, p.columns = helpNarrow, []column{{"Key", 7, false}, {"Does", 26, false}}
	}
	return p
}

// Styles, as SGR codes. 22 ends bold and dim.
const (
	bold = "1"
	dim  = "2"
)

// useColour follows no-color.org. A terminal of unknown type gets none.
func useColour(getenv func(string) string) bool {
	return getenv("NO_COLOR") == "" && getenv("TERM") != "" && getenv("TERM") != "dumb"
}

// paint colours a finished line: borders dim, the selected row bold, the spark
// and name green, the production mark red. Values are plain ASCII by now, so a border character is
// never part of one.
func (m *Model) paint(l, style string) string {
	if !m.colour || l == "" {
		return l
	}
	if strings.HasPrefix(l, "│ > ") {
		style = bold
	}
	text := func(s string) string {
		s = strings.Replace(s, brand, "\x1b[7m"+prompt+"\x1b[27m\x1b[32m"+name+"\x1b[39m", 1)
		if mark := strings.TrimSpace(m.mark()); strings.Contains(s, mark+" ") {
			s = strings.Replace(s, mark, "\x1b[31m"+mark+"\x1b[39m", 1)
		}
		if style != "" && strings.TrimSpace(s) != "" {
			s = "\x1b[" + style + "m" + s + "\x1b[22m"
		}
		return s
	}
	var b strings.Builder
	for l != "" {
		border := func(r rune) bool { return strings.ContainsRune("╭╮╰╯─│┌┬┐├┼┤└┴┘┃", r) }
		n := strings.IndexFunc(l, func(r rune) bool { return !border(r) })
		if n < 0 {
			n = len(l)
		}
		if n > 0 {
			b.WriteString("\x1b[2m" + l[:n] + "\x1b[22m")
			l = l[n:]
		}
		if n = strings.IndexFunc(l, border); n < 0 {
			n = len(l)
		}
		if n > 0 {
			b.WriteString(text(l[:n]))
			l = l[n:]
		}
	}
	return b.String()
}
