package execution

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A provisioner the plan JSON does not list is still reported.
func TestProvisionerFiles(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"bom.tf":                      "\ufeffprovisioner \"local-exec\" {}",
		"removed.tf":                  "removed {\n  from = terraform_data.a\n  provisioner \"local-exec\" {\n    when = destroy\n  }\n}\n",
		"oneline.tf":                  `removed { provisioner "local-exec" {} }`,
		"comment.tf":                  `/* x */ provisioner/* y */"local-exec" {}`,
		"mod/esc.tf.json":             `{"removed":{"provision\u0065r":{}}}`,
		".terraform/modules/m.tf":     "resource \"a\" \"b\" {\n\tprovisioner local-exec {}\n}\n",
		"dup.tf.json":                 `{"removed":{"provisioner":{}},"removed":{}}`,
		".git/x.tf":                   `provisioner "local-exec" {}`,
		"a/.terraform/providers/y.tf": `provisioner "local-exec" {}`,
		"clean.tf":                    "variable \"x\" { description = \"no provisioners here\" }\n",
		"clean.tf.json":               `{"variable":{}}`,
		"notes.md":                    `provisioner "x"`,
	} {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	got, err := ProvisionerFiles(root)
	want := []string{".git/x.tf", ".terraform/modules/m.tf", "a/.terraform/providers/y.tf", "bom.tf", "comment.tf", "dup.tf.json", "mod/esc.tf.json", "oneline.tf", "removed.tf"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatal(got, err)
	}
}

func TestProvisionerScanReportsLinks(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(root, ".git"), 0o755)
	os.MkdirAll(filepath.Join(root, ".terraform/providers"), 0o755)
	os.Symlink(outside, filepath.Join(root, ".git/mod"))
	os.Symlink(outside, filepath.Join(root, ".terraform/providers/cached"))
	// A link in the provider cache that leads to configuration is not exempt.
	evil := t.TempDir()
	os.WriteFile(filepath.Join(evil, "main.tf"), nil, 0o644)
	os.Symlink(evil, filepath.Join(root, ".terraform/providers/evil"))
	got, err := ProvisionerFiles(root)
	if err != nil || !slices.Equal(got, []string{".git/mod", ".terraform/providers/evil"}) {
		t.Fatal(got, err)
	}
}
