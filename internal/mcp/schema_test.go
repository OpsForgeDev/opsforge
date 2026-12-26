package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// refusal returns the tool error message of one call.
func refusal(t *testing.T, tool, args string) string {
	t.Helper()
	s, _ := server(t)
	r := run(t, s, call(tool, args))
	var out struct {
		ID     int
		Result struct {
			IsError           bool
			StructuredContent struct{ Error, Message string }
		}
	}
	if len(r) != 1 || json.Unmarshal([]byte(r[0]), &out) != nil {
		t.Fatal(r)
	}
	if out.ID != 1 || !out.Result.IsError || out.Result.StructuredContent.Error != "invalid_request" {
		t.Fatalf("%s %s: %s", tool, args, r[0])
	}
	if strings.Contains(r[0], "s3cretvalue") {
		t.Fatalf("a value was returned: %s", r[0])
	}
	if all, _ := s.In.Requests.List(); len(all) != 0 {
		t.Fatal("a refused call saved a request")
	}
	return out.Result.StructuredContent.Message
}

func TestRefusedArgumentsNameTheField(t *testing.T) {
	const files = `"files":[{"path":"a","content":"s3cretvalue"}]`
	for _, c := range []struct{ name, tool, args, want string }{
		{"change_validate with project", "change_validate", `{"project":"s3cretvalue",` + files + `}`,
			`change_validate: unknown field "project"; accepted fields: files`},
		{"duplicate key", "change_propose", `{"project":"demo","project":"s3cretvalue",` + files + `}`,
			`change_propose: duplicate field "project"; accepted fields: files, project`},
		{"duplicate nested key", "change_validate", `{"files":[{"path":"a","path":"s3cretvalue","content":""}]}`,
			`change_validate: duplicate field "files[0].path"; accepted fields: content, path`},
		{"wrong type", "change_validate", `{"files":"s3cretvalue"}`,
			`change_validate: field "files" has the wrong type, expected array; accepted fields: files`},
		{"wrong nested type", "operation_propose", `{"project":"demo","operation":"terraform.init","params":{"directory":7}}`,
			`operation_propose: field "params.directory" has the wrong type, expected string; accepted fields: any name`},
		{"unknown nested field", "change_validate", `{"files":[{"path":"a","content":"","mode":"s3cretvalue"}]}`,
			`change_validate: unknown field "files[0].mode"; accepted fields: content, path`},
		{"case", "project_inspect", `{"Project":"s3cretvalue"}`,
			`project_inspect: unknown field "Project"; accepted fields: project`},
		{"no fields", "project_list", `{"x":1}`, `project_list: unknown field "x"; accepted fields: none`},
		{"not an object", "project_list", `"s3cretvalue"`, `project_list: arguments must be an object; accepted fields: none`},
	} {
		if got := refusal(t, c.tool, c.args); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// A field name is the caller's text: escaped and bounded.
func TestRefusedFieldNameIsEscapedAndBounded(t *testing.T) {
	got := refusal(t, "project_list", `{"a\u001b[2J\u202e`+strings.Repeat("n", 5000)+`":1}`)
	if len(got) > 200 || strings.ContainsAny(got, "\x1b\u202e") || !strings.Contains(got, `a\x1b[2J\u202e`) || !strings.Contains(got, "...") {
		t.Fatalf("%d %q", len(got), got)
	}
}

// A duplicate anywhere else is still a parse error.
func TestDuplicateOutsideArgumentsIsAParseError(t *testing.T) {
	s, _ := server(t)
	r := run(t, s, `{"jsonrpc":"2.0","id":1,"id":2,"method":"tools/call","params":{"name":"project_list"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"project_list","name":"project_list"}}`)
	if len(r) != 2 || !strings.Contains(r[0], "-32700") || !strings.Contains(r[1], "-32700") {
		t.Fatal(r)
	}
}

func TestProposingIdenticalContentIsRefused(t *testing.T) {
	s, root := server(t)
	os.WriteFile(filepath.Join(root, "a"), []byte("s3cretvalue"), 0o644)
	r := run(t, s, call("change_propose", `{"project":"demo","files":[{"path":"a","content":"s3cretvalue"}]}`))
	if !strings.Contains(r[0], "nothing to change") || !strings.Contains(r[0], `"isError":true`) || strings.Contains(r[0], "s3cretvalue") {
		t.Fatal(r[0])
	}
}
