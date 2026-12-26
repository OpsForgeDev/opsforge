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
		"removed.tf":              "removed {\n  from = terraform_data.a\n  provisioner \"local-exec\" {\n    when = destroy\n  }\n}\n",
		"oneline.tf":              `removed { provisioner "local-exec" {} }`,
		"comment.tf":              `/* x */ provisioner/* y */"local-exec" {}`,
		"mod/esc.tf.json":         `{"removed":{"provision\u0065r":{}}}`,
		".terraform/modules/m.tf": "resource \"a\" \"b\" {\n\tprovisioner local-exec {}\n}\n",
		"clean.tf":                "variable \"x\" { description = \"no provisioners here\" }\n",
		"clean.tf.json":           `{"variable":{}}`,
		"notes.md":                `provisioner "x"`,
	} {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	got, err := ProvisionerFiles(root)
	want := []string{".terraform/modules/m.tf", "comment.tf", "mod/esc.tf.json", "oneline.tf", "removed.tf"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatal(got, err)
	}
}
