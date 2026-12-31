package console

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/sdk"
)

// The folder is resolved, and refused, before the name is asked. "." and "~"
// mean what they mean in a shell, and the offered name is one that is accepted.
func TestRegisterFolder(t *testing.T) {
	in, _ := setup(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", base)
	here := filepath.Join(base, "My App (2)")
	for _, d := range []string{here, filepath.Join(base, "code", "api")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	typed := func(m *Model, s string) {
		for _, r := range s {
			m.Key(string(r))
		}
	}
	for text, want := range map[string]struct{ root, name string }{
		"": {here, "my-app-2"}, ".": {here, "my-app-2"}, "~/code/api": {filepath.Join(base, "code", "api"), "api"},
		"../code/api": {filepath.Join(base, "code", "api"), "api"},
	} {
		m := NewModel(sdk.New(in), false, here)
		m.Key("n")
		typed(m, text)
		m.Key("enter")
		if m.input == nil || !strings.Contains(m.input.prompt, "(enter for "+want.name+")") {
			t.Fatalf("%q: %+v, %s", text, m.input, m.message)
		}
		a := m.Key("enter")
		r, err := in.Requests.Get(a.Approve)
		if err != nil {
			t.Fatalf("%q: %v, %s", text, err, m.message)
		}
		if r.ProjectName != want.name || !hasParam(r.Params, "root", want.root) {
			t.Errorf("%q: %+v", text, r)
		}
		if _, err := in.Cancel("console", r.ID); err != nil {
			t.Fatal(err)
		}
	}
	for _, text := range []string{"~", "/", "nope", "~other/x"} {
		m := NewModel(sdk.New(in), false, here)
		m.Key("n")
		typed(m, text)
		m.Key("enter")
		if m.input != nil || m.message == "" {
			t.Errorf("%q: asked for a name: %v", text, m.input)
		}
	}
}

func hasParam(params []operation.KV, name, value string) bool {
	for _, kv := range params {
		if kv.Name == name && kv.Value == value {
			return true
		}
	}
	return false
}
