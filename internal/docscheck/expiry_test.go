package docscheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every string in the code with "expir" in it is on the troubleshooting page or
// is listed here as no refusal. So is every message that prints the status of a
// request, which can be "expired" without saying so in the code.
func TestExpiryMessagesAreOnThePage(t *testing.T) {
	// Labels, record values and counts.
	noRefusal := map[string]bool{
		"expires": true, "expired": true, "expiring": true, "Expires": true, " expires ": true, "expires: ": true,
		"%d requests expire within 5 min": true, "%d expiring within 5 min": true,
		"! unknown %d, failed %d, expiring %d": true,
		"Status of a request from this session: pending, applied, closed or expired, with stored references.": true,
	}
	// The messages that print a status, as the page shows them once it is "expired".
	printsStatus := map[string]string{
		"the request is %s": "the request is expired",
		"%w (status is %s)": "(status is expired)",
		"the project is not registered: request %s is %s": "the project is not registered: request ... is expired",
	}
	reStatus := regexp.MustCompile(`(status|request( %s)?) is %s`)

	page := read(t, filepath.Join(root, "docs", "troubleshooting", "messages.md"))
	onPage := func(message string) {
		t.Helper()
		if !strings.Contains(page, "`"+message+"`") {
			t.Errorf("docs/troubleshooting/messages.md does not list `%s`", message)
		}
	}
	seen := map[string]bool{}
	for _, s := range literals(t, "cmd", "internal", "sdk") {
		if seen[s] {
			continue
		}
		seen[s] = true
		switch {
		case reStatus.MatchString(s):
			if shown, ok := printsStatus[s]; ok {
				onPage(shown)
			} else {
				t.Errorf("%q prints a status: add how it reads when expired to this test and to the page", s)
			}
		case strings.Contains(strings.ToLower(s), "expir") && !noRefusal[s]:
			onPage(s)
		}
	}
	// A listed string that left the code leaves the list too.
	for s := range noRefusal {
		if !seen[s] {
			t.Errorf("no longer in the code: %q", s)
		}
	}
	for s := range printsStatus {
		if !seen[s] {
			t.Errorf("no longer in the code: %q", s)
		}
	}
	// The Touch ID helper has no such message; one would need a row too.
	helper, err := os.ReadFile(filepath.Join(root, "helper", "macos", "main.swift"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(helper)), "expir") {
		t.Error("helper/macos/main.swift speaks of expiry: list its message on the page and check it here")
	}
}

// literals are the string literals of the Go sources under dirs, tests and
// struct tags aside.
func literals(t *testing.T, dirs ...string) (out []string) {
	t.Helper()
	for _, dir := range dirs {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
			if err != nil {
				return err
			}
			tags := map[*ast.BasicLit]bool{}
			ast.Inspect(file, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.Field:
					tags[n.Tag] = true
				case *ast.BasicLit:
					if n.Kind == token.STRING && !tags[n] {
						s, err := strconv.Unquote(n.Value)
						if err != nil {
							t.Fatal(p, err)
						}
						out = append(out, s)
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}
