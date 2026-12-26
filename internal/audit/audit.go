// Package audit is the append-only, hash-chained decision log. If an event
// cannot be recorded, the caller must not proceed.
package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"

	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/strictjson"
)

const file = "audit.log"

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
type Log struct{ Dir *state.Dir }

func hash(e Event) (string, error) {
	e.Hash = ""
	b, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	return operation.Digest(b), nil
}

// Read verifies the whole chain and returns its events.
func (l Log) Read() ([]Event, error) {
	unlock, err := l.Dir.Lock("audit", true)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return l.read()
}

func (l Log) read() ([]Event, error) {
	data, err := l.Dir.Read(file)
	if errors.Is(err, state.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("audit log is empty: it has been truncated")
	}
	if data[len(data)-1] != '\n' {
		return nil, errors.New("audit log ends in a partial line")
	}
	var events []Event
	prev := ""
	for i, line := range bytes.Split(data[:len(data)-1], []byte("\n")) {
		var e Event
		if err := strictjson.Unmarshal(line, &e); err != nil {
			return nil, fmt.Errorf("audit line %d is unreadable", i+1)
		}
		want, err := hash(e)
		if err != nil {
			return nil, err
		}
		canonical, err := json.Marshal(e)
		if err != nil {
			return nil, err
		}
		if e.Seq != i+1 || e.Prev != prev || e.Hash != want || !bytes.Equal(canonical, line) {
			return nil, fmt.Errorf("audit chain broken at line %d", i+1)
		}
		prev = e.Hash
		events = append(events, e)
	}
	return events, nil
}

// Append verifies the chain, adds one event and syncs it to disk.
func (l Log) Append(e Event) error {
	unlock, err := l.Dir.Lock("audit", true)
	if err != nil {
		return err
	}
	defer unlock()
	events, err := l.read()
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
