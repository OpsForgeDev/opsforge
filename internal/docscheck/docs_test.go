// Package docscheck tests that the documentation holds together.
package docscheck

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const root = "../.."

var (
	reLink    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	reFence   = regexp.MustCompile("(?s)```.*?```")
	reHeading = regexp.MustCompile(`(?m)^#{1,6} +(.+)$`)
	reNotSlug = regexp.MustCompile(`[^\p{L}\p{N} _-]`)
)

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return reFence.ReplaceAllString(string(b), "")
}

// anchors are the names GitHub gives the headings of a page.
func anchors(text string) map[string]bool {
	out := map[string]bool{}
	for _, m := range reHeading.FindAllStringSubmatch(text, -1) {
		out[strings.ReplaceAll(reNotSlug.ReplaceAllString(strings.ToLower(m[1]), ""), " ", "-")] = true
	}
	return out
}

func pages(t *testing.T) []string {
	t.Helper()
	out := []string{filepath.Join(root, "README.md")}
	err := filepath.WalkDir(filepath.Join(root, "docs"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".md") {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLinks(t *testing.T) {
	for _, page := range pages(t) {
		for _, m := range reLink.FindAllStringSubmatch(read(t, page), -1) {
			link := m[1]
			if strings.Contains(link, "://") {
				continue
			}
			file, anchor, _ := strings.Cut(link, "#")
			target := page
			if file != "" {
				target = filepath.Join(filepath.Dir(page), file)
			}
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s: %s does not exist", page, link)
			} else if anchor != "" && !anchors(read(t, target))[anchor] {
				t.Errorf("%s: %s has no heading %q", page, link, anchor)
			}
		}
	}
}

// The index lists every page of every section once, and nothing that is missing.
func TestIndex(t *testing.T) {
	var index struct {
		Sections []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			Pages []struct {
				Title string `json:"title"`
				Path  string `json:"path"`
			} `json:"pages"`
		} `json:"sections"`
	}
	b, err := os.ReadFile(filepath.Join(root, "docs", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &index); err != nil {
		t.Fatal(err)
	}
	listed := map[string]int{}
	for _, s := range index.Sections {
		for _, p := range s.Pages {
			listed[p.Path]++
			text := read(t, filepath.Join(root, "docs", p.Path))
			if !strings.HasPrefix(text, "# ") {
				t.Errorf("%s has no title", p.Path)
			}
		}
		found, err := filepath.Glob(filepath.Join(root, "docs", s.ID, "*.md"))
		if err != nil || len(found) == 0 {
			t.Errorf("section %s has no pages", s.ID)
		}
		for _, f := range found {
			rel := s.ID + "/" + filepath.Base(f)
			if listed[rel] != 1 {
				t.Errorf("%s is listed %d times", rel, listed[rel])
			}
		}
	}
}
