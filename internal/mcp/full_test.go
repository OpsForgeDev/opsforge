package mcp

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/audit"
	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

const refusedFull = `"structuredContent":{"error":"limit","message":"OpsForge accepts no more proposals from assistants; ask the person to open the OpsForge console"}`

// A small limit: every entry checks the whole log, which is slow at 48 MiB.
const testLimit = 64 << 10

// fill sets the limit and leaves about room bytes below the assistants' limit.
func fill(t *testing.T, in *intake.Intake, room int) {
	t.Helper()
	in.Audit.Limit = testLimit
	if err := in.Audit.Append(audit.Event{Kind: "filler", Detail: strings.Repeat("x", testLimit-room-225)}); err != nil {
		t.Fatal(err)
	}
}

func logSize(t *testing.T, in *intake.Intake) int64 {
	t.Helper()
	fi, err := os.Stat(in.Dir.Path("audit.log"))
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

// TestServerProcess is not a test: it is an MCP server in a process of its own,
// started by the test below.
func TestServerProcess(t *testing.T) {
	dir := os.Getenv("MCP_TEST_STATE")
	if dir == "" {
		t.Skip("started by the other test")
	}
	d, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	in := intake.New(d)
	in.Audit.Limit = testLimit
	if err := (&Server{In: in, Version: "test"}).Serve(os.Stdin, os.Stdout); err != nil {
		os.Exit(3)
	}
	os.Exit(0)
}

type client struct {
	in  io.WriteCloser
	out *bufio.Reader
}

func (c client) ask(line string) (string, error) {
	if _, err := io.WriteString(c.in, line+"\n"); err != nil {
		return "", err
	}
	return c.out.ReadString('\n')
}

// Several servers at once: together they fill the log to the limit and no
// further, whatever they send. Only their cancels are written after that.
func TestLimitAcrossProcesses(t *testing.T) {
	s, _ := server(t)
	fill(t, s.In, 2020) // five proposals of 336 bytes, and less than the room kept for a sixth
	const servers, each, fit = 4, 3, 5
	var clients []client
	for range servers {
		cmd := exec.Command(os.Args[0], "-test.run=^TestServerProcess$")
		cmd.Env = append(os.Environ(), "MCP_TEST_STATE="+s.In.Dir.Root)
		cmd.Stderr = os.Stderr
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			in.Close()
			if err := cmd.Wait(); err != nil {
				t.Error(err)
			}
		})
		c := client{in, bufio.NewReader(out)}
		if r, err := c.ask(`{"jsonrpc":"2.0","id":1,"method":"ping"}`); err != nil || !strings.Contains(r, `"result"`) {
			t.Fatal(r, err)
		}
		clients = append(clients, c)
	}
	atOnce := func(f func(n int, c client)) {
		var wg sync.WaitGroup
		for n, c := range clients {
			wg.Go(func() { f(n, c) })
		}
		wg.Wait()
	}

	ids := make([][]string, servers)
	atOnce(func(n int, c client) {
		for i := range each {
			r, err := c.ask(call("change_propose", fmt.Sprintf(`{"project":"demo","files":[{"path":"f%d-%d","content":"x"}]}`, n, i)))
			if _, rest, ok := strings.Cut(r, `"structuredContent":{"request_id":"`); ok {
				ids[n] = append(ids[n], rest[:32])
			} else if err != nil || !strings.Contains(r, refusedFull) {
				t.Errorf("server %d: %s %v", n, r, err)
			}
		}
	})
	all, err := s.In.Requests.List()
	saved := 0
	for _, own := range ids {
		saved += len(own)
	}
	if err != nil || saved != fit || len(all) != fit || logSize(t, s.In) > testLimit {
		t.Fatalf("%d accepted, %d saved, want %d; log is %d bytes over (%v)", saved, len(all), fit, logSize(t, s.In)-testLimit, err)
	}

	// Nothing else an assistant sends is written.
	full := logSize(t, s.In)
	atOnce(func(n int, c client) {
		for _, line := range []string{
			call("change_propose", `{"project":"demo","files":[{"path":"a","content":"x"}]}`),
			call("operation_propose", `{"project":"demo","operation":"terraform.plan","environment":"dev"}`),
			call("change_propose", `{"project":"demo","files":[{"path":"../a","content":"x"}]}`),
			call("change_propose", `{"project":"nope","files":[{"path":"a","content":"x"}]}`),
			call("operation_propose", `{"project":"demo","operation":"project.register"}`),
			call("operation_propose", `{"project":"demo","operation":"nope"}`),
			call("operation_status", `{"request_id":"`+request.NewID()+`"}`),
			call("request_cancel", `{"request_id":"`+request.NewID()+`"}`),
			call("change_propose", `{}`),
			call("nope", `{}`),
			"{",
		} {
			if r, err := c.ask(line); err != nil || !strings.Contains(r, `"error"`) && !strings.Contains(r, `\"error\"`) {
				t.Errorf("not refused: %s %v", r, err)
			}
		}
	})
	if got := logSize(t, s.In); got != full {
		t.Fatalf("refused requests added %d bytes", got-full)
	}

	// Cancelling works, once for each request, and makes no room.
	atOnce(func(n int, c client) {
		for _, id := range append(ids[n], ids[n]...) {
			if r, err := c.ask(call("request_cancel", `{"request_id":"`+id+`"}`)); err != nil || !strings.Contains(r, `"status":"closed"`) {
				t.Errorf("cancel: %s %v", r, err)
			}
		}
		if r, err := c.ask(call("change_propose", `{"project":"demo","files":[{"path":"a","content":"x"}]}`)); err != nil || !strings.Contains(r, refusedFull) {
			t.Errorf("after cancelling: %s %v", r, err)
		}
	})
	events, err := s.In.Audit.Read()
	if err != nil || len(events) != 1+2*fit {
		t.Fatal(len(events), err)
	}
}

// With the log full a person goes on, and an assistant asking for the status of
// a run that died writes nothing: the next person's command records it.
func TestFullLogForPeople(t *testing.T) {
	s, _ := server(t)
	s.origin = "s"
	files := `{"project":"demo","files":[{"path":"a","content":"x"}]}`
	propose := func() string {
		t.Helper()
		out, err := s.dispatch("change_propose", []byte(files))
		if err != nil {
			t.Fatal(err)
		}
		return out["request_id"].(string)
	}
	dead, waiting := propose(), propose()
	if _, err := s.In.Requests.Transition(dead, request.Pending, request.Approved, nil); err != nil {
		t.Fatal(err)
	}
	fill(t, s.In, 400)
	before := logSize(t, s.In)
	out, err := s.dispatch("operation_status", []byte(`{"request_id":"`+dead+`"}`))
	if err != nil || out["status"] != "pending" {
		t.Fatal(out, err)
	}
	if got := logSize(t, s.In); got != before {
		t.Fatalf("a status request added %d bytes", got-before)
	}

	if _, err := s.In.ProposeRegister("console", "other", t.TempDir()); err != nil {
		t.Fatal("register:", err)
	}
	if _, err := s.In.ProposeTarget("cli", "demo", project.Environment{Name: "dev"}, nil); err != nil {
		t.Fatal("target:", err)
	}
	if err := s.In.Reject(waiting, "no"); err != nil {
		t.Fatal("reject:", err)
	}
	if err := s.In.Recover(); err != nil {
		t.Fatal("recover:", err)
	}
	if out, err := s.dispatch("operation_status", []byte(`{"request_id":"`+dead+`"}`)); err != nil || out["status"] != "closed" {
		t.Fatal(out, err)
	}
	if _, err := s.dispatch("change_propose", []byte(files)); err == nil {
		t.Fatal("proposed into a full log")
	}
}
