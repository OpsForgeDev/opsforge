package changeset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// spellings returns name with one part of it replaced by a rune a filesystem
// might treat as the same: case variants and compatibility ligatures.
func spellings(name string) []string {
	var out []string
	for i, r := range name {
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			out = append(out, name[:i]+string(f)+name[i+len(string(r)):])
		}
	}
	for ascii, lig := range map[string]string{"ff": "\ufb00", "fi": "\ufb01", "fl": "\ufb02", "st": "\ufb06", "ss": "\u00df"} {
		if strings.Contains(name, ascii) {
			out = append(out, strings.Replace(name, ascii, lig, 1))
		}
	}
	return out
}

// Whatever this filesystem treats as a refused name is refused. On a
// case-insensitive one that includes non-ASCII spellings.
func TestFindingRefusedSpellings(t *testing.T) {
	aliases := 0
	for _, name := range []string{".git", ".terraform", "terraform.tfstate", "terraform.tfstate.backup", "terraform.tfstate.d", ".terraform.tfstate.lock.info"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		real, _ := os.Stat(filepath.Join(dir, name))
		for _, s := range spellings(name) {
			if Validate([]Input{{Path: "sub/" + s}}) != nil {
				continue
			}
			if got, err := os.Stat(filepath.Join(dir, s)); err == nil && os.SameFile(real, got) {
				aliases++
				t.Errorf("%q is accepted and is %q on this filesystem", s, name)
			} else {
				t.Errorf("%q is accepted", s)
			}
		}
	}
	t.Logf("accepted spellings that alias a refused name here: %d", aliases)
}
