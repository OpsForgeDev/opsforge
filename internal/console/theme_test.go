package console

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/OpsForgeDev/opsforge/sdk"
)

func env(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

var truecolor = env("TERM", "xterm-256color", "COLORTERM", "truecolor")

func TestColourDepth(t *testing.T) {
	for _, c := range []struct {
		env  func(string) string
		want int
	}{
		{truecolor, trueColour},
		{env("TERM", "xterm", "COLORTERM", "24bit"), trueColour},
		{env("TERM", "screen-256color"), colour256},
		{env("TERM", "xterm"), colour16},
	} {
		if got := colourDepth(c.env); got != c.want {
			t.Errorf("%d, want %d", got, c.want)
		}
	}
}

// emitted is the colour that the first code for a layer in s asks for.
func emitted(t *testing.T, s, layer string) rgb {
	t.Helper()
	f := regexp.MustCompile(layer + `;(?:5;(\d+)|2;(\d+);(\d+);(\d+))`).FindStringSubmatch(s)
	if f == nil {
		t.Fatalf("no colour %s in %q", layer, s)
	}
	n := func(i int) int { v, _ := strconv.Atoi(f[i]); return v }
	if f[1] != "" {
		return from256(n(1))
	}
	return rgb(n(2))<<16 | rgb(n(3))<<8 | rgb(n(4))
}

// Every theme keeps the text, the keys, the mark and PRODUCTION readable, also
// with 256 colours. The bound for the mark is 2.9: Solarized's own green on its
// light background is 2.97.
func TestThemesAreReadable(t *testing.T) {
	want := []string{"opsforge", "opsforge-light", "dracula", "nord", "gruvbox", "solarized-dark",
		"solarized-light", "catppuccin", "tokyo-night", "one-dark", "monokai", "terminal"}
	var names []string
	for _, th := range themes {
		names = append(names, th.name)
	}
	if !slices.Equal(names, want) {
		t.Fatal(names)
	}
	m := fixture(t, 80)
	m.colour = true
	for n, th := range themes[:len(themes)-1] { // "terminal" has the terminal's colours
		for _, depth := range []int{colour256, trueColour} {
			m.theme, m.depth = n, depth
			c := m.codes()
			bg, selected := emitted(t, c.line, "48"), emitted(t, c.selected, "48")
			check := func(what string, fg, on rgb, atLeast float64) {
				if got := contrast(fg, on); got < atLeast {
					t.Errorf("%s, depth %d: %s has contrast %.2f, want %.1f", th.name, depth, what, got, atLeast)
				}
			}
			text := emitted(t, c.line, "38")
			check("text", text, bg, 4)
			check("keys", emitted(t, c.keys, "38"), bg, 3)
			check("borders", emitted(t, c.border, "38"), bg, 3)
			check("the mark", emitted(t, c.spark, "38"), bg, 2.9)
			// A block of its own colour, so the row under it does not matter.
			check("PRODUCTION", emitted(t, c.danger, "38"), emitted(t, c.danger, "48"), 3)
			check("the PRODUCTION block", emitted(t, c.danger, "48"), bg, 3)
			check("the selected row", text, selected, 3)
		}
	}
}

// A theme paints the whole window and changes no character.
func TestThemePaintsTheWindow(t *testing.T) {
	for _, depth := range []int{colour256, trueColour} {
		for _, w := range []int{1, 20, 40, 80, 133} {
			for _, h := range []int{1, 2, 3, 5, 8, 11, 16, 30} {
				m := fixture(t, w)
				m.project = &m.projectList[1]
				m.depth = depth
				for _, s := range []screen{projects, requests, history, help} {
					m.screen, m.colour, m.theme = s, false, 0
					plainView := strings.Split(strings.TrimSuffix(m.View(h), "\n"), "\n")
					if strings.Contains(strings.Join(plainView, ""), "\x1b") {
						t.Fatal("a theme without colour")
					}
					for n := range themes[:len(themes)-1] {
						m.colour, m.theme = true, n
						got := strings.Split(strings.TrimSuffix(m.View(h), "\n"), "\n")
						if len(got) != h {
							t.Fatalf("%s %dx%d, screen %d: %d lines", themes[n].name, w, h, s, len(got))
						}
						for i, l := range got {
							text := sgr.ReplaceAllString(l, "")
							want := ""
							if i < len(plainView) {
								want = plainView[i]
							}
							if utf8.RuneCountInString(text) != w || strings.TrimRight(text, " ") != strings.TrimRight(want, " ") ||
								!strings.HasPrefix(l, "\x1b[") || !strings.HasSuffix(l, "\x1b[0m") || strings.Count(l, "\x1b[0m") != 1 {
								t.Fatalf("%s %dx%d, screen %d, line %d: %q, want the text %q", themes[n].name, w, h, s, i, l, want)
							}
						}
					}
				}
			}
		}
	}
}

func TestThemeColoursAreUsed(t *testing.T) {
	m := fixture(t, 80)
	m.colour, m.depth, m.theme = true, trueColour, slices.IndexFunc(themes, func(t theme) bool { return t.name == "dracula" })
	v := m.View(30)
	snapshot(t, "projects-dracula-80", v)
	for what, code := range map[string]string{
		"background": "48;2;40;42;54", "text": "38;2;248;248;242", "borders": "38;2;98;114;164",
		"mark": "38;2;80;250;123", "PRODUCTION": "38;2;40;42;54;48;2;255;85;85", "selected row": "48;2;68;71;90",
	} {
		if !strings.Contains(v, code) {
			t.Errorf("no %s colour", what)
		}
	}
	m.depth = colour256
	if v = m.View(30); strings.Contains(v, ";2;") || !strings.Contains(v, "48;5;") {
		t.Error("24 bit codes for a 256 colour terminal")
	}
	m.depth = colour16 // too few colours: the terminal's own
	if v = m.View(30); strings.Contains(v, "48;") {
		t.Error("a background on a 16 colour terminal")
	}
}

// After the mark the row goes on in its own background.
func TestProductionKeepsTheRow(t *testing.T) {
	m := fixture(t, 80)
	m.colour, m.depth = true, trueColour
	c := m.codes()
	for _, style := range []int{plainLine, selectedLine} {
		row := "│   PRODUCTION website │"
		want := emitted(t, c.line, "48")
		if style == selectedLine {
			row = "│ > PRODUCTION website │"
			want = emitted(t, c.selected, "48")
		}
		_, after, ok := strings.Cut(m.paint(c, row, style), "PRODUCTION")
		codes, _, _ := strings.Cut(after, "website")
		// The last background before the text is the one it has.
		if at := strings.LastIndex(codes, "[48;"); !ok || at < 0 || emitted(t, codes[at:], "48") != want {
			t.Errorf("style %d: %q", style, after)
		}
	}
}

// The review and the alert keep the terminal's colours.
func TestThemeLeavesReviewAlone(t *testing.T) {
	in, _ := setup(t)
	m := NewModel(sdk.New(in), true, "/")
	m.loadTheme(truecolor)
	if strings.Contains(m.View(30), "\x1b") {
		t.Error("the alert is painted")
	}
	keys(m, "x")
	m.show(&sdk.Request{ID: "0123456789abcdef0123456789abcdef", ProjectID: "p1", Operation: "terraform.apply", Environment: "prod", Status: "pending"})
	if v := m.View(30); strings.Contains(v, "\x1b") {
		t.Errorf("the review is painted: %q", v)
	}
	before := m.theme
	if keys(m, "t"); m.theme != before {
		t.Error("t changed the theme on the review")
	}
}

func TestThemeIsChosenAndKept(t *testing.T) {
	in, _ := setup(t)
	c := sdk.New(in)
	start := func(get func(string) string) *Model {
		m := NewModel(c, false, "/")
		m.loadTheme(get)
		return m
	}
	name := func(m *Model) string { return themes[m.theme].name }
	m := start(truecolor)
	if name(m) != "opsforge" {
		t.Fatal(name(m))
	}
	for i := range len(themes) {
		keys(m, "t")
		want := themes[(i+1)%len(themes)].name
		if name(m) != want || !strings.Contains(m.message, "theme: "+want) {
			t.Fatal(name(m), m.message)
		}
		if got := name(start(truecolor)); got != want {
			t.Fatalf("kept %q, want %q", got, want)
		}
	}
	keys(m, "t", "t") // dracula
	withEnv := env("TERM", "xterm", "COLORTERM", "truecolor", "OPSFORGE_THEME", "nord")
	m = start(withEnv)
	if name(m) != "nord" {
		t.Fatal(name(m))
	}
	if keys(m, "t"); !strings.Contains(m.message, "OPSFORGE_THEME") {
		t.Error("not told that the variable wins:", m.message)
	}
	m = start(env("TERM", "xterm", "COLORTERM", "truecolor", "OPSFORGE_THEME", "no\x1b[2J"))
	if v := m.View(30); name(m) != "gruvbox" || !strings.Contains(sgr.ReplaceAllString(v, ""), "OPSFORGE_THEME: no theme no\\x1b[2J") {
		t.Errorf("%s:\n%q", name(m), v)
	}

	// What was saved is only a name. Anything else gives the first theme.
	for _, bad := range []func(){
		func() { os.WriteFile(in.Dir.Path("theme"), []byte("no such\x1b[2J\n"), 0o600) },
		func() {
			os.WriteFile(in.Dir.Path("theme"), []byte("nord\n"), 0o600)
			os.Chmod(in.Dir.Path("theme"), 0o644)
		},
	} {
		bad()
		if got := name(start(truecolor)); got != "opsforge" {
			t.Error(got)
		}
	}

	for _, get := range []func(string) string{env("TERM", "xterm"), env("TERM", "dumb"), env("TERM", "xterm-256color", "NO_COLOR", "1")} {
		m = start(get)
		before := m.theme
		if keys(m, "t"); m.theme != before || !strings.Contains(m.message, "themes need") {
			t.Error("t without enough colour:", m.message)
		}
	}
}

// In a prompt t is a letter, and the cursor stays at the end of the text although
// the theme paints the lines below it.
func TestThemePromptCursor(t *testing.T) {
	for _, h := range []int{8, 30} {
		m := fixture(t, 80)
		m.colour, m.depth = true, trueColour
		keys(m, "n", "a", "t")
		lines := strings.Split(sgr.ReplaceAllString(m.View(h), ""), "\n")
		at := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "folder to register") })
		if at < 0 {
			t.Fatal(lines)
		}
		row, col := m.cursorRow, m.cursorCol
		if want := utf8.RuneCountInString(strings.TrimRight(lines[at], " ")) + 1; row != at+1 || col != want {
			t.Error(fmt.Sprintf("height %d: cursor at %d,%d, want %d,%d", h, row, col, at+1, want))
		}
	}
}
