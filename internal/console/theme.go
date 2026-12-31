package console

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// The mark of opsforgedev.com in one line: a block with the prompt cut out of it
// (reverse video), and the green spark in its notch. Values are ASCII by the time
// they are on screen, so none can imitate it.
const (
	prompt = ">_"
	name   = "▘ OPSFORGE"
	brand  = prompt + name
)

type rgb uint32

// theme is the colours of the projects, requests, history and help screens. The
// review and the unprotected alert always keep the terminal's own.
type theme struct {
	name                                    string
	bg, fg, muted, accent, danger, selected rgb
}

// themes, in the order t cycles through them; the first is the default, the last
// paints nothing. The values are each theme's published palette. "opsforge" is
// the website's, which has no red: the one for PRODUCTION is ours. Nord's
// PRODUCTION is nord12, which Nord keeps for dangerous functions; its red is hard
// to read on its own grey.
var themes = []theme{
	{"opsforge", 0x0f1217, 0xe8eaee, 0xa2abba, 0x4fd3a0, 0xff6b6b, 0x2a303a},
	{"opsforge-light", 0xffffff, 0x14171c, 0x566070, 0x0a6f4b, 0xb42318, 0xdfe3ea},
	{"dracula", 0x282a36, 0xf8f8f2, 0x6272a4, 0x50fa7b, 0xff5555, 0x44475a},
	{"nord", 0x2e3440, 0xd8dee9, 0x81a1c1, 0xa3be8c, 0xd08770, 0x3b4252},
	{"gruvbox", 0x282828, 0xebdbb2, 0x928374, 0xb8bb26, 0xfb4934, 0x3c3836},
	{"solarized-dark", 0x002b36, 0x839496, 0x657b83, 0x859900, 0xdc322f, 0x073642},
	{"solarized-light", 0xfdf6e3, 0x586e75, 0x657b83, 0x859900, 0xdc322f, 0xeee8d5},
	{"catppuccin", 0x1e1e2e, 0xcdd6f4, 0x7f849c, 0xa6e3a1, 0xf38ba8, 0x313244},
	{"tokyo-night", 0x1a1b26, 0xa9b1d6, 0x787c99, 0x9ece6a, 0xf7768e, 0x2a2f40},
	{"one-dark", 0x282c34, 0xabb2bf, 0x828997, 0x98c379, 0xe06c75, 0x3e4451},
	{"monokai", 0x272822, 0xf8f8f2, 0x88846f, 0xa6e22e, 0xf92672, 0x3e3d32},
	{name: "terminal"},
}

func themeIndex(name string) int {
	return slices.IndexFunc(themes, func(t theme) bool { return t.name == name })
}

// Colours a terminal can show. A theme needs 256 or more.
const (
	colour16 = iota
	colour256
	trueColour
)

// useColour follows no-color.org. A terminal of unknown type gets none.
func useColour(getenv func(string) string) bool {
	return getenv("NO_COLOR") == "" && getenv("TERM") != "" && getenv("TERM") != "dumb"
}

func colourDepth(getenv func(string) string) int {
	if c := getenv("COLORTERM"); c == "truecolor" || c == "24bit" {
		return trueColour
	}
	if strings.Contains(getenv("TERM"), "256color") {
		return colour256
	}
	return colour16
}

// loadTheme reads how the terminal shows colour and which theme was chosen:
// OPSFORGE_THEME, else the saved one, else the first. A saved value that names
// no theme, or cannot be read, gives the first.
func (m *Model) loadTheme(getenv func(string) string) {
	m.colour, m.depth = useColour(getenv), colourDepth(getenv)
	chosen := getenv("OPSFORGE_THEME")
	m.themeSet = themeIndex(chosen) >= 0
	if chosen != "" && !m.themeSet {
		m.message = "OPSFORGE_THEME: no theme " + chosen
	}
	if !m.themeSet {
		chosen, _ = m.c.Theme()
	}
	m.theme = max(0, themeIndex(chosen))
}

func (m *Model) nextTheme() {
	if !m.colour || m.depth < colour256 {
		m.message = "themes need colour and a terminal with 256 colours"
		return
	}
	m.theme = (m.theme + 1) % len(themes)
	chosen := themes[m.theme].name
	m.message = "theme: " + chosen
	if err := m.c.SetTheme(chosen); err != nil {
		m.message += " (not saved: " + err.Error() + ")"
	} else if m.themeSet {
		m.message += " (OPSFORGE_THEME wins at the next start)"
	}
}

// painted is the theme that paints the window, or nil.
func (m *Model) painted() *theme {
	if !m.colour || m.depth < colour256 || themes[m.theme].name == "terminal" {
		return nil
	}
	return &themes[m.theme]
}

var cubeLevels = [6]int{0, 95, 135, 175, 215, 255}

// from256 is the colour of an index from 16 to 255.
func from256(n int) rgb {
	if n >= 232 {
		v := rgb(8 + 10*(n-232))
		return v<<16 | v<<8 | v
	}
	n -= 16
	return rgb(cubeLevels[n/36])<<16 | rgb(cubeLevels[n/6%6])<<8 | rgb(cubeLevels[n%6])
}

// contrast is the WCAG ratio of two colours.
func contrast(a, b rgb) float64 {
	lum := func(c rgb) (l float64) {
		for i, k := range []float64{0.2126, 0.7152, 0.0722} {
			v := float64(c>>(16-8*i)&255) / 255
			if v <= 0.04045 {
				v /= 12.92
			} else {
				v = math.Pow((v+0.055)/1.055, 2.4)
			}
			l += k * v
		}
		return l
	}
	x, y := lum(a), lum(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// text256 is the index for text on a background: the nearest one that is as easy
// to read as the colour itself, or has a ratio of 3. The nearest of all can be
// much darker.
func text256(c, on rgb) int {
	need, back := min(3, contrast(c, on)), from256(to256(on))
	return nearest256(c, func(n rgb) bool { return contrast(n, back) >= need })
}

// to256 is the nearest of those indexes: in the colour cube or in the greys.
func to256(c rgb) int { return nearest256(c, func(rgb) bool { return true }) }

func nearest256(c rgb, ok func(rgb) bool) int {
	distance := func(a, b rgb) (d int) {
		for _, shift := range []int{16, 8, 0} {
			x := int(a>>shift&255) - int(b>>shift&255)
			d += x * x
		}
		return d
	}
	best := -1
	for n := 16; n < 256; n++ {
		if ok(from256(n)) && (best < 0 || distance(c, from256(n)) < distance(c, from256(best))) {
			best = n
		}
	}
	return best
}

// Styles of a whole line.
const (
	plainLine = iota
	selectedLine
	keysLine
)

// codes are the SGR sequences of one look. Each "off" goes back to the colours
// that the line started with.
type codes struct {
	line                  string // starts a painted line
	border, borderOff     string
	keys, keysOff         string
	selected, selectedOff string
	spark, sparkOff       string // the spark and the name
	danger, dangerOff     string // PRODUCTION
	row                   string // the background of the selected row
}

func (m *Model) codes() codes {
	t := m.painted()
	if t == nil { // the terminal's own colours
		return codes{"", "\x1b[2m", "\x1b[22m", "\x1b[2m", "\x1b[22m", "\x1b[1m", "\x1b[22m",
			"\x1b[32m", "\x1b[39m", "\x1b[31m", "\x1b[39m", ""}
	}
	// layer is 38 for the text and 48 for the background.
	code := func(layer int, c rgb) string {
		if m.depth == colour256 {
			n := to256(c)
			if layer == 38 {
				n = text256(c, t.bg)
			}
			return fmt.Sprintf("%d;5;%d", layer, n)
		}
		return fmt.Sprintf("%d;2;%d;%d;%d", layer, c>>16, c>>8&255, c&255)
	}
	// on is code for the block: its background is the readable form of the colour.
	on := func(layer int, c rgb) string {
		if m.depth == colour256 && layer == 48 {
			return fmt.Sprintf("48;5;%d", text256(c, t.bg))
		} else if m.depth == colour256 {
			return fmt.Sprintf("38;5;%d", to256(c))
		}
		return code(layer, c)
	}
	set := func(layer int, c rgb) string { return "\x1b[" + code(layer, c) + "m" }
	text := set(38, t.fg)
	return codes{
		line:   "\x1b[" + code(48, t.bg) + ";" + code(38, t.fg) + "m",
		border: set(38, t.muted), borderOff: text,
		keys: set(38, t.muted), keysOff: text,
		selected: "\x1b[1m" + set(48, t.selected), selectedOff: "\x1b[22m" + set(48, t.bg),
		spark: set(38, t.accent), sparkOff: text,
		// A block with the text cut out of it, as the mark is: on a selected
		// row the colour alone is hard to read in several palettes.
		danger: "\x1b[" + on(38, t.bg) + ";" + on(48, t.danger) + "m", dangerOff: "\x1b[" + code(48, t.bg) + ";" + code(38, t.fg) + "m",
		row: set(48, t.selected),
	}
}

// paint colours a finished line of at most m.width columns: borders, the
// selected row, the mark, the production mark and the key hints. A theme also
// paints the background to the end of the line. c is m.codes(), made once for a
// screen.
func (m *Model) paint(c codes, l string, style int) string {
	if !m.colour {
		return l
	}
	if strings.HasPrefix(l, "│ > ") {
		style = selectedLine
	}
	fill := ""
	if c.line != "" {
		fill = strings.Repeat(" ", max(0, m.width-utf8.RuneCountInString(l)))
	}
	text := func(s string) string {
		s = strings.Replace(s, brand, "\x1b[7m"+prompt+"\x1b[27m"+c.spark+name+c.sparkOff, 1)
		if mark := strings.TrimSpace(m.mark()); strings.Contains(s, mark+" ") {
			off := c.dangerOff
			if style == selectedLine {
				off += c.row
			}
			s = strings.Replace(s, mark, c.danger+mark+off, 1)
		}
		if strings.TrimSpace(s) != "" {
			switch style {
			case selectedLine:
				s = c.selected + s + c.selectedOff
			case keysLine:
				s = c.keys + s + c.keysOff
			}
		}
		return s
	}
	var b strings.Builder
	b.WriteString(c.line)
	for l != "" {
		border := func(r rune) bool { return strings.ContainsRune("╭╮╰╯─│┌┬┐├┼┤└┴┘┃", r) }
		n := strings.IndexFunc(l, func(r rune) bool { return !border(r) })
		if n < 0 {
			n = len(l)
		}
		if n > 0 {
			b.WriteString(c.border + l[:n] + c.borderOff)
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
	if c.line != "" {
		b.WriteString(fill + "\x1b[0m")
	}
	return b.String()
}
