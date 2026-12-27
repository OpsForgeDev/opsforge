// Package audit is the append-only, hash-chained decision log. If an event
// cannot be recorded, the caller must not proceed.
package audit

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"syscall"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/strictjson"
)

const file = "audit.log"

// AssistantLimit is how large the log may be after an entry that an assistant
// caused. The log cannot be read above state.MaxFile, and then nothing can be
// approved: the room between the two is for people.
const AssistantLimit = 48 << 20

// entryRoom is the least room such an entry needs, more than any takes today.
// So Full and the next refusal agree, whatever the length of that entry.
const entryRoom = 512

// ErrFull means an assistant's entry has no room.
var ErrFull = errors.New("the audit log has no room for entries caused by an assistant")

// Event is one decision. It never holds file content, command output or
// environment values.
type Event struct {
	Seq       int            `json:"seq"`
	Time      string         `json:"time"`
	Kind      string         `json:"kind"`
	RequestID string         `json:"request_id"`
	Project   string         `json:"project"`
	Operation string         `json:"operation"`
	Digest    string         `json:"digest"`
	Detail    string         `json:"detail"`
	Refs      []operation.KV `json:"refs"`
	Prev      string         `json:"prev"`
	Hash      string         `json:"hash"`
}

// Log is the audit log of one state directory.
type Log struct {
	Dir *state.Dir
	// Limit replaces AssistantLimit in tests, if it is not 0.
	Limit int
}

func (l Log) limit() int { return cmp.Or(l.Limit, AssistantLimit) }

func hash(e Event) (string, error) {
	e.Hash = ""
	b, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	return operation.Digest(b), nil
}

// Full reports whether an assistant's next entry would be refused.
func (l Log) Full() (bool, error) {
	fi, err := os.Lstat(l.Dir.Path(file))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil && fi.Size()+entryRoom > int64(l.limit()), err
}

// Read verifies the whole chain and returns its events.
func (l Log) Read() ([]Event, error) {
	unlock, err := l.Dir.Lock("audit", true)
	if err != nil {
		return nil, err
	}
	defer unlock()
	events, _, err := l.read()
	return events, err
}

// read also returns the size of the log.
func (l Log) read() ([]Event, int, error) {
	data, err := l.Dir.Read(file)
	if errors.Is(err, state.ErrNotFound) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if len(data) == 0 {
		return nil, 0, errors.New("audit log is empty: it has been truncated")
	}
	if data[len(data)-1] != '\n' {
		return nil, 0, errors.New("audit log ends in a partial line")
	}
	var events []Event
	prev := ""
	for i, line := range bytes.Split(data[:len(data)-1], []byte("\n")) {
		var e Event
		if err := strictjson.Unmarshal(line, &e); err != nil {
			return nil, 0, fmt.Errorf("audit line %d is unreadable", i+1)
		}
		want, err := hash(e)
		if err != nil {
			return nil, 0, err
		}
		canonical, err := json.Marshal(e)
		if err != nil {
			return nil, 0, err
		}
		if e.Seq != i+1 || e.Prev != prev || e.Hash != want || !bytes.Equal(canonical, line) {
			return nil, 0, fmt.Errorf("audit chain broken at line %d", i+1)
		}
		prev = e.Hash
		events = append(events, e)
	}
	return events, len(data), nil
}

// Append verifies the chain, adds one event and syncs it to disk.
func (l Log) Append(e Event) error { return l.append(e, false) }

// AppendAssistant is Append for an event that an assistant caused. It returns
// ErrFull, and writes nothing, if the log would pass AssistantLimit.
func (l Log) AppendAssistant(e Event) error { return l.append(e, true) }

func (l Log) append(e Event, assistant bool) error {
	unlock, err := l.Dir.Lock("audit", true)
	if err != nil {
		return err
	}
	defer unlock()
	if assistant {
		// Before the log is read, so refusals do not hold the lock for long.
		if full, err := l.Full(); err != nil {
			return err
		} else if full {
			return ErrFull
		}
	}
	events, size, err := l.read()
	if err != nil {
		return err
	}
	e.Seq, e.Prev = len(events)+1, ""
	if len(events) > 0 {
		e.Prev = events[len(events)-1].Hash
	}
	e.Time = time.Now().UTC().Format(time.RFC3339Nano)
	if e.Refs == nil {
		e.Refs = []operation.KV{}
	}
	if e.Hash, err = hash(e); err != nil {
		return err
	}
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	// Under the lock that the write holds, so no other process adds in between.
	if assistant && size+max(len(line)+1, entryRoom) > l.limit() {
		return ErrFull
	}
	f, err := os.OpenFile(l.Dir.Path(file), os.O_WRONLY|os.O_APPEND|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := f.Write(append(line, '\n'))
	if err == nil && n != len(line)+1 {
		err = io.ErrShortWrite
	}
	if err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if len(events) == 0 {
		return state.SyncDir(l.Dir.Root)
	}
	return nil
}
