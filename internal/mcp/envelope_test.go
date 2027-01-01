package mcp

import (
	"strings"
	"testing"
)

// Every kind of install offers every domain; the approver decides what runs.
func TestCatalogHasEveryDomain(t *testing.T) {
	s, _ := server(t)
	r := run(t, s, call("operation_catalog", `{}`))
	for _, want := range []string{"terraform.apply", "kubernetes.diff", "kubernetes.apply", "helm.template", "helm.install", "helm.upgrade", "docker.build", "docker.run"} {
		if !strings.Contains(r[0], want) {
			t.Errorf("no %s in %s", want, r[0])
		}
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
