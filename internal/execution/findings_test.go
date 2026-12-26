package execution

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func scan(t *testing.T, files map[string]string, links map[string]string) []string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, target := range links {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.Symlink(target, p); err != nil {
			t.Fatal(err)
		}
	}
	got, err := ProvisionerFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// A later duplicate key must not hide an earlier provisioner.
func TestFindingDuplicateJSONKey(t *testing.T) {
	got := scan(t, map[string]string{"a.tf.json": `{"removed":{"provisioner":{}},"removed":{}}`}, nil)
	if !slices.Contains(got, "a.tf.json") {
		t.Fatal(got)
	}
}

// A module source can point into any directory of the project.
func TestFindingSkippedDirectories(t *testing.T) {
	const tf = `provisioner "local-exec" {}`
	got := scan(t, map[string]string{".git/m/a.tf": tf, "x/.terraform/providers/m/b.tf": tf}, nil)
	if !slices.Equal(got, []string{".git/m/a.tf", "x/.terraform/providers/m/b.tf"}) {
		t.Fatal(got)
	}
}

// Terraform loads a link by the link's name, whatever the target is called.
func TestFindingLinkNamedLikeConfiguration(t *testing.T) {
	outside := t.TempDir()
	payload := filepath.Join(outside, "payload.txt")
	os.WriteFile(payload, []byte(`provisioner "local-exec" {}`), 0o644)
	got := scan(t, nil, map[string]string{
		".terraform/providers/m/main.tf":      payload,
		".terraform/providers/m/MAIN.TF.JSON": payload,
		".terraform/providers/m/other":        payload, // a file link is not a provider package
	})
	want := []string{".terraform/providers/m/MAIN.TF.JSON", ".terraform/providers/m/main.tf", ".terraform/providers/m/other"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}
