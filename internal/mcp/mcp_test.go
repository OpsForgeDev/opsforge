package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

func server(t *testing.T) (*Server, string) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	d, err := state.Open(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "proj")
	os.Mkdir(root, 0o755)
	s := &Server{In: intake.New(d), Version: "test"}
	if err := s.In.Projects.Save(&project.Project{ID: "p1", Name: "demo", Root: root,
		Environments: []project.Environment{{Name: "dev", Confirmed: true, Vars: map[string]string{"AWS_PROFILE": "s3cretprofile"}}}}); err != nil {
		t.Fatal(err)
	}
	return s, root
}

// run feeds lines to the server and returns the responses.
func run(t *testing.T, s *Server, lines ...string) []string {
	var out strings.Builder
	if err := s.Serve(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		return nil
	}
	return strings.Split(strings.TrimSpace(out.String()), "\n")
}

func call(name, args string) string {
	return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"_meta":{"progressToken":1},"name":"` + name + `","arguments":` + args + `}}`
}

func TestHandshakes(t *testing.T) {
	s, _ := server(t)
	r := run(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2099-01-01"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"resources/list"}`)
	if len(r) != 6 {
		t.Fatal(r)
	}
	for i, want := range []string{`"protocolVersion":"2025-06-18"`, `"result":{}`, `"name":"request_cancel"`, `"supportedVersions":["2026-07-28"]`, `-32022`, `-32601`} {
		if !strings.Contains(r[i], want) {
			t.Errorf("response %d lacks %s: %s", i, want, r[i])
		}
	}
	// The contract is exactly these eight tools.
	var names []string
	for _, tl := range tools {
		names = append(names, tl.Name)
	}
	const want = "project_list project_inspect operation_catalog change_validate change_propose operation_propose operation_status request_cancel"
	if strings.Join(names, " ") != want {
		t.Fatal(names)
	}
}

// S1: there is no tool, argument or method that approves.
func TestS1CannotApprove(t *testing.T) {
	s, root := server(t)
	r := run(t, s, call("change_propose", `{"project":"demo","files":[{"path":"a","content":"x"}]}`))
	id := between(t, r[0], `"request_id":"`, `"`)
	for _, line := range []string{
		call("approve", `{"request_id":"`+id+`"}`),
		call("request_approve", `{"request_id":"`+id+`"}`),
		`{"jsonrpc":"2.0","id":1,"method":"approve","params":{"request_id":"` + id + `"}}`,
		call("operation_status", `{"request_id":"`+id+`","approve":true}`),
		call("change_propose", `{"project":"demo","approved":true,"files":[{"path":"a","content":"x"}]}`),
		call("operation_propose", `{"project":"demo","operation":"file.change"}`),
		call("operation_propose", `{"project":"demo","operation":"project.target"}`),
	} {
		got := run(t, s, line)
		if !strings.Contains(got[0], "error") && !strings.Contains(got[0], `"isError":true`) {
			t.Errorf("accepted %s: %s", line, got[0])
		}
	}
	q, err := s.In.Requests.Get(id)
	if err != nil || q.Status != request.Pending && q.Status != request.Expired {
		t.Fatal(q, err)
	}
	if _, err := os.Stat(filepath.Join(root, "a")); err == nil {
		t.Fatal("written")
	}
}

func TestStrictAndLimits(t *testing.T) {
	s, _ := server(t)
	for name, line := range map[string]string{
		"duplicate key":   call("project_inspect", `{"project":"demo","project":"x"}`),
		"unknown field":   call("project_list", `{"x":1}`),
		"wrong case":      call("project_inspect", `{"Project":"demo"}`),
		"duplicate id":    `{"jsonrpc":"2.0","id":1,"id":2,"method":"ping"}`,
		"extra envelope":  `{"jsonrpc":"2.0","id":1,"method":"ping","extra":1}`,
		"not json":        `hello`,
		"oversized":       `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"a":"` + strings.Repeat("a", maxMessage) + `"}}`,
		"flag":            call("operation_propose", `{"project":"demo","operation":"terraform.plan","environment":"dev","flags":["-destroy"]}`),
		"unknown op":      call("operation_propose", `{"project":"demo","operation":"shell"}`),
		"unknown env":     call("operation_propose", `{"project":"demo","operation":"terraform.plan","environment":"nope"}`),
		"escaping path":   call("change_propose", `{"project":"demo","files":[{"path":"../x","content":""}]}`),
		"unknown project": call("project_inspect", `{"project":"nope"}`),
	} {
		got := run(t, s, line)
		if len(got) != 1 || !strings.Contains(got[0], "error") || strings.Contains(got[0], `"isError":false`) {
			t.Errorf("%s: %.200s", name, strings.Join(got, ""))
		}
	}
}

// A session sees only its own requests; at most 16 wait.
func TestSessionsAndQueueLimit(t *testing.T) {
	s, _ := server(t)
	r := run(t, s, call("operation_propose", `{"project":"demo","operation":"terraform.validate"}`))
	id := between(t, r[0], `"request_id":"`, `"`)
	other := &Server{In: s.In}
	for _, tool := range []string{"operation_status", "request_cancel"} {
		if got := run(t, other, call(tool, `{"request_id":"`+id+`"}`)); !strings.Contains(got[0], "not_found") {
			t.Fatal(got)
		}
	}
	var last string
	for range request.MaxPending {
		last = run(t, other, call("operation_propose", `{"project":"demo","operation":"terraform.validate"}`))[0]
	}
	if !strings.Contains(last, `"limit"`) {
		t.Fatal(last)
	}
}

// S9: nothing sent to the assistant holds target values or paths.
func TestS9NoValuesToAssistant(t *testing.T) {
	s, root := server(t)
	r := run(t, s, call("project_list", `{}`), call("project_inspect", `{"project":"demo"}`), call("operation_catalog", `{}`))
	all := strings.Join(r, "\n")
	for _, secret := range []string{"s3cretprofile", root} {
		if strings.Contains(all, secret) {
			t.Errorf("sent %q", secret)
		}
	}
	os.WriteFile(s.In.Dir.Path("projects", "p1.json"), []byte("{broken s3cretprofile"), 0o600)
	got := run(t, s, call("project_list", `{}`))[0]
	var v map[string]any
	if json.Unmarshal([]byte(got), &v) != nil || !strings.Contains(got, `"internal"`) || strings.Contains(got, "s3cret") || strings.Contains(got, root) {
		t.Fatal(got)
	}
}

func between(t *testing.T, s, a, b string) string {
	_, rest, ok := strings.Cut(s, a)
	v, _, ok2 := strings.Cut(rest, b)
	if !ok || !ok2 {
		t.Fatal(s)
	}
	return v
}
