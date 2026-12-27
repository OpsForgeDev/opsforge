package mcp

import (
	"strings"
	"testing"
)

// In protected mode an assistant is not offered Docker and cannot propose it.
func TestProtectedModeOffersNoDocker(t *testing.T) {
	s, _ := server(t)
	propose := call("operation_propose", `{"project":"demo","environment":"dev","operation":"docker.build","params":{"file":"Dockerfile","tag":"a:v1","context":"."}}`)
	list := call("operation_catalog", `{}`)

	if r := run(t, s, list, propose); !strings.Contains(r[0], "docker.build") || !strings.Contains(r[1], "request_id") {
		t.Fatalf("unprotected: %v", r)
	}
	s.In.Protected = true
	before, _ := s.In.Requests.List()
	r := run(t, s, list, propose)
	if strings.Contains(r[0], "docker") || !strings.Contains(r[0], "terraform.apply") {
		t.Errorf("catalog: %s", r[0])
	}
	if !strings.Contains(r[1], "policy_denied") || !strings.Contains(r[1], "only in unprotected mode") {
		t.Errorf("propose: %s", r[1])
	}
	if after, _ := s.In.Requests.List(); len(after) != len(before) {
		t.Errorf("a request was saved: %d, %d", len(before), len(after))
	}
}

// A repeated argument is explained only in a JSON-RPC 2.0 message.
func TestDuplicateArgumentNeedsJSONRPC2(t *testing.T) {
	s, _ := server(t)
	for _, version := range []string{`"jsonrpc":"9.9",`, ""} {
		line := strings.Replace(call("project_list", `{"a":1,"a":2}`), `"jsonrpc":"2.0",`, version, 1)
		if r := run(t, s, line); !strings.Contains(r[0], "-32700") {
			t.Errorf("%q: %s", version, r[0])
		}
	}
}

// A repeated argument is explained only when the rest of the message is
// unambiguous: a second duplicate would change the version, the ID or the tool.
func TestDuplicateArgumentNeedsUnambiguousEnvelope(t *testing.T) {
	s, _ := server(t)
	const args = `"arguments":{"a":1,"a":2}`
	for _, line := range []string{
		`{"jsonrpc":"9.9","id":1,"method":"tools/call","params":{"name":"project_list",` + args + `},"jsonrpc":"2.0"}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"project_list",` + args + `},"id":7}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"project_list",` + args + `},"params":{"name":"project_list"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"request_cancel",` + args + `,"name":"project_list"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"project_list",` + args + `,"arguments":{}}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"project_list",` + args + `,"_meta":{"x":1,"x":2}}}`,
	} {
		if r := run(t, s, line); !strings.Contains(r[0], "-32700") {
			t.Errorf("%s\n  answered %s", line, r[0])
		}
	}
}
