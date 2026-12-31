package intake

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/audit"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/state"
)

// TestCallerProcess is not a test: it is an assistant that calls in a loop,
// started by the measurement below.
func TestCallerProcess(t *testing.T) {
	dir := os.Getenv("OPSFORGE_CALLER_STATE")
	if dir == "" {
		t.Skip("started by TestMeasureWait")
	}
	d, err := state.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	in := New(d)
	origin := "caller-" + strconv.Itoa(os.Getpid())
	body := []changeset.Input{{Path: "a.txt", Content: strings.Repeat("x", 1000)}}
	for {
		if id, err := in.ProposeChange(origin, "demo", body); err == nil {
			in.Status(origin, id)
			in.Cancel(origin, id)
		}
	}
}

// How long a person's reject waits while assistants call in a loop. It prints
// numbers and asserts none: OPSFORGE_MEASURE=1 go test -run MeasureWait -v
func TestMeasureWait(t *testing.T) {
	if os.Getenv("OPSFORGE_MEASURE") == "" {
		t.Skip("a measurement: set OPSFORGE_MEASURE=1")
	}
	for _, c := range []struct{ logMiB, callers int }{{0, 0}, {0, 6}, {20, 0}, {20, 6}, {49, 0}, {49, 6}} {
		base := t.TempDir()
		d, err := state.Open(filepath.Join(base, "state"))
		if err != nil {
			t.Fatal(err)
		}
		in := New(d)
		root := filepath.Join(base, "proj")
		os.Mkdir(root, 0o755)
		if real, err := filepath.EvalSymlinks(root); err == nil {
			root = real
		}
		if err := in.Projects.Save(&project.Project{ID: project.NewID(), Name: "demo", Root: root, Environments: []project.Environment{}, Deny: []string{}}); err != nil {
			t.Fatal(err)
		}
		var big []changeset.Input
		for i := range 4 {
			big = append(big, changeset.Input{Path: "f" + strconv.Itoa(i), Content: strings.Repeat("some text\n", 26000)})
		}
		propose := func() string {
			id, err := in.ProposeChange("me", "demo", big)
			if err != nil {
				t.Fatal(err)
			}
			return id
		}
		for range 40 {
			if _, err := in.Cancel("me", propose()); err != nil {
				t.Fatal(err)
			}
		}
		var mine []string
		for range 5 {
			mine = append(mine, propose())
		}
		fillLog(t, in, c.logMiB<<20)
		var cmds []*exec.Cmd
		for range c.callers {
			cmd := exec.Command(os.Args[0], "-test.run=^TestCallerProcess$")
			cmd.Env = append(os.Environ(), "OPSFORGE_CALLER_STATE="+d.Root)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			cmds = append(cmds, cmd)
		}
		time.Sleep(500 * time.Millisecond)
		var get, reject []time.Duration
		for _, id := range mine {
			start := time.Now()
			if err := in.Recover(); err != nil {
				t.Fatal(err)
			}
			if _, err := in.Requests.Get(id); err != nil {
				t.Fatal(err)
			}
			get = append(get, time.Since(start))
			start = time.Now()
			if err := in.Reject(id, ""); err != nil {
				t.Fatal(err)
			}
			reject = append(reject, time.Since(start))
		}
		for _, cmd := range cmds {
			cmd.Process.Kill()
			cmd.Wait()
		}
		t.Logf("log %2d MiB, %d callers: read before a review median %v max %v; reject median %v max %v", c.logMiB, c.callers,
			median(get), slices.Max(get), median(reject), slices.Max(reject))
	}
}

func median(d []time.Duration) time.Duration {
	d = slices.Clone(d)
	slices.Sort(d)
	return d[len(d)/2].Round(time.Millisecond)
}

// fillLog adds valid entries until the log has this size.
func fillLog(t *testing.T, in *Intake, size int) {
	events, err := in.Audit.Read()
	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	f, err := os.OpenFile(in.Dir.Path("audit.log"), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	var log []byte
	for int(fi.Size())+len(log) < size {
		e := audit.Event{Seq: last.Seq + 1, Time: last.Time, Kind: "rejected", RequestID: request.NewID(), Project: last.Project,
			Operation: "file.change", Refs: []operation.KV{}, Prev: last.Hash}
		b, _ := json.Marshal(e)
		e.Hash = operation.Digest(b)
		b, _ = json.Marshal(e)
		log, last = append(append(log, b...), '\n'), e
	}
	if _, err := f.Write(log); err != nil {
		t.Fatal(err)
	}
}
