package execution

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// An external data source runs a program at plan and apply.
func TestExternalDataFiles(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		// Terraform skips a byte order mark.
		"bom.tf":                  "\ufeffdata \"external\" \"a\" {}",
		"plain.tf":                "data \"external\" \"a\" {\n  program = [\"x\"]\n}\n",
		"bare.tf":                 `data external a { program = ["x"] }`,
		"tight.tf":                `data"external""a"{}`,
		"comment.tf":              "data /* y\n z */ \"external\" \"a\" {}\n",
		"escaped.tf":              `data "extern\u0061l" "a" {}`,
		"oneline.tf":              `check "c" { data "external" "a" {} }`,
		"mod/j.tf.json":           `{"d\u0061ta":{"external":{"a":{}}}}`,
		".terraform/modules/m.tf": `data "external" "a" {}`,
		"other.tf":                "data \"externalish\" \"a\" {}\nresource \"external\" \"b\" {}\nlocals { data = \"external\" }\n",
		"clean.tf.json":           `{"data":{"local_file":{}}}`,
		"notes.md":                `data "external" "a" {}`,
	} {
		p := filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	got, err := ExternalDataFiles(root)
	want := []string{".terraform/modules/m.tf", "bare.tf", "bom.tf", "comment.tf", "escaped.tf", "mod/j.tf.json", "oneline.tf", "plain.tf", "tight.tf"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatal(got, err)
	}
}

func TestSummaryShowsExternalData(t *testing.T) {
	s, err := Summarize([]byte(`{"format_version":"1.2","configuration":{"root_module":{"resources":[
	{"address":"data.external.a","mode":"data","type":"external"},
	{"address":"data.local_file.f","mode":"data","type":"local_file"},
	{"address":"external.r","mode":"managed","type":"external"}],
	"module_calls":{"m":{"module":{"resources":[{"address":"data.external.b","mode":"data","type":"external"}]}}}}}}`))
	if err != nil || !slices.Equal(s.Externals, []string{"module.m.data.external.b", "data.external.a"}) && !slices.Equal(s.Externals, []string{"data.external.a", "module.m.data.external.b"}) {
		t.Fatal(s.Externals, err)
	}
	if got := s.String(); !strings.Contains(got, "RUNS     data.external.a") {
		t.Fatal(got)
	}
}
