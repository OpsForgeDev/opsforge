// Package mcp is the stdio server. It validates, saves and cancels its own
// requests and reads names. It cannot sign, approve or execute.
package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"

	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/strictjson"
)

// maxMessage bounds one line: a full change set, escaped, fits.
const maxMessage = 8 << 20

// Protocol versions. Modern clients send their version with each request;
// legacy clients negotiate it in initialize.
const modernVersion = "2026-07-28"

var legacyVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// Server serves one session.
type Server struct {
	In      *intake.Intake
	Version string
	// Dir is the folder the assistant started the server in.
	Dir    string
	origin string
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Serve reads newline-delimited JSON-RPC until in closes.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	s.origin = "mcp-" + request.NewID()
	r := bufio.NewReaderSize(in, 64<<10)
	enc := json.NewEncoder(out)
	for {
		line, tooLong, err := readLine(r)
		if errors.Is(err, io.EOF) && len(line) == 0 && !tooLong {
			return nil
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		var res *response
		if tooLong {
			res = &response{ID: json.RawMessage("null"), Error: &rpcError{Code: -32600, Message: "message too large"}}
		} else if len(bytes.TrimSpace(line)) > 0 {
			res = s.handle(line)
		}
		if res != nil {
			res.JSONRPC = "2.0"
			if err := enc.Encode(res); err != nil {
				return err
			}
		}
	}
}

// readLine returns one line without buffering more than maxMessage.
func readLine(r *bufio.Reader) (line []byte, tooLong bool, err error) {
	for {
		part, err := r.ReadSlice('\n')
		if !tooLong {
			if len(line)+len(part) > maxMessage {
				tooLong, line = true, nil
			} else {
				line = append(line, part...)
			}
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, tooLong, err
		}
	}
}

func fail(id json.RawMessage, code int, msg string) *response {
	return &response{ID: id, Error: &rpcError{Code: code, Message: msg}}
}

func (s *Server) handle(line []byte) *response {
	var m message
	// The envelope is strict too: a duplicate key anywhere is refused.
	err := strictjson.Unmarshal(line, &m)
	if res := s.duplicateArgument(line, err); res != nil {
		return res
	}
	if err != nil || m.JSONRPC != "2.0" {
		return fail(json.RawMessage("null"), -32700, "parse error: not a strict JSON-RPC 2.0 message")
	}
	if m.ID == nil || m.Method == "" {
		return nil // a notification, or a response we never asked for
	}
	var params map[string]json.RawMessage
	if len(m.Params) > 0 {
		if err := strictjson.Unmarshal(m.Params, &params); err != nil {
			return fail(m.ID, -32602, "params must be an object")
		}
	}
	modern, res := s.era(m.ID, params)
	if res != nil {
		return res
	}
	result := map[string]any{}
	switch m.Method {
	case "initialize":
		var want string
		json.Unmarshal(params["protocolVersion"], &want)
		if !slices.Contains(legacyVersions, want) {
			want = legacyVersions[0]
		}
		result = map[string]any{"protocolVersion": want, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": s.info(), "instructions": instructions}
	case "server/discover":
		result = map[string]any{"supportedVersions": []string{modernVersion}, "capabilities": map[string]any{"tools": map[string]any{}},
			"instructions": instructions, "ttlMs": 3600000, "cacheScope": "private",
			"_meta": map[string]any{"io.modelcontextprotocol/serverInfo": s.info()}}
	case "ping":
	case "tools/list":
		result["tools"] = tools
		if modern {
			result["ttlMs"], result["cacheScope"] = 3600000, "private"
		}
	case "tools/call":
		for k := range params {
			if k != "name" && k != "arguments" && k != "_meta" && k != "task" {
				return fail(m.ID, -32602, "unknown field in params")
			}
		}
		var name string
		if json.Unmarshal(params["name"], &name) != nil || !slices.ContainsFunc(tools, func(t tool) bool { return t.Name == name }) {
			return fail(m.ID, -32602, "unknown tool")
		}
		result = s.call(name, params["arguments"])
	default:
		return fail(m.ID, -32601, "method not found")
	}
	if modern {
		result["resultType"] = "complete"
	}
	return &response{ID: m.ID, Result: result}
}

// era reports whether the request carries a modern protocol version.
func (s *Server) era(id json.RawMessage, params map[string]json.RawMessage) (bool, *response) {
	var meta map[string]json.RawMessage
	json.Unmarshal(params["_meta"], &meta)
	raw, ok := meta["io.modelcontextprotocol/protocolVersion"]
	if !ok {
		return false, nil
	}
	var v string
	if json.Unmarshal(raw, &v) != nil || v != modernVersion {
		return false, &response{ID: id, Error: &rpcError{Code: -32022, Message: "Unsupported protocol version",
			Data: map[string]any{"supported": []string{modernVersion}, "requested": v}}}
	}
	return true, nil
}

func (s *Server) info() map[string]any {
	return map[string]any{"name": "opsforge", "version": s.Version}
}

const instructions = "Propose changes for a person to review. You cannot approve or run anything. " +
	"Only the status \"applied\" means it happened."

func (s *Server) call(name string, raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	out, err := s.dispatch(name, raw)
	if err != nil {
		var e *intake.Error
		if !errors.As(err, &e) {
			// Internal errors can carry paths or content: do not return them.
			e = &intake.Error{Code: intake.CodeInternal, Message: "the outcome is unknown; check operation_status"}
		}
		return content(map[string]any{"error": e.Code, "message": e.Message}, true)
	}
	return content(out, false)
}

func content(v map[string]any, isError bool) map[string]any {
	b, _ := json.Marshal(v)
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": string(b)}}, "structuredContent": v, "isError": isError}
}

func args[T any](toolName string, raw json.RawMessage) (T, error) {
	var v T
	if err := strictjson.Unmarshal(raw, &v); err != nil {
		return v, mismatch(toolName, err)
	}
	return v, nil
}

type (
	none        struct{}
	projectArgs struct {
		Project string `json:"project"`
	}
	changeArgs struct {
		Project string            `json:"project,omitempty"`
		Files   []changeset.Input `json:"files"`
	}
	validateArgs struct {
		Files []changeset.Input `json:"files"`
	}
	operationArgs struct {
		Project     string            `json:"project"`
		Operation   string            `json:"operation"`
		Params      map[string]string `json:"params,omitempty"`
		Flags       []string          `json:"flags,omitempty"`
		Environment string            `json:"environment,omitempty"`
	}
	idArgs struct {
		RequestID string `json:"request_id"`
	}
)

func (s *Server) dispatch(name string, raw json.RawMessage) (map[string]any, error) {
	switch name {
	case "project_list":
		if _, err := args[none](name, raw); err != nil {
			return nil, err
		}
		p, err := s.In.ProjectList(s.Dir)
		return map[string]any{"projects": p}, err
	case "project_inspect":
		a, err := args[projectArgs](name, raw)
		if err != nil {
			return nil, err
		}
		h, err := s.In.Inspect(a.Project)
		return map[string]any{"health": h}, err
	case "operation_catalog":
		if _, err := args[none](name, raw); err != nil {
			return nil, err
		}
		return map[string]any{"operations": catalog.List()}, nil
	case "change_validate":
		a, err := args[validateArgs](name, raw)
		if err != nil {
			return nil, err
		}
		return map[string]any{"valid": true}, s.In.ValidateChanges(a.Files)
	case "change_propose":
		a, err := args[changeArgs](name, raw)
		if err != nil {
			return nil, err
		}
		id, err := s.In.ProposeChange(s.origin, a.Project, a.Files)
		return map[string]any{"request_id": id}, err
	case "operation_propose":
		a, err := args[operationArgs](name, raw)
		if err != nil {
			return nil, err
		}
		id, err := s.In.ProposeOperation(s.origin, a.Project, a.Operation, a.Params, a.Flags, a.Environment)
		return map[string]any{"request_id": id}, err
	case "operation_status":
		a, err := args[idArgs](name, raw)
		if err != nil {
			return nil, err
		}
		status, refs, err := s.In.Status(s.origin, a.RequestID)
		out := map[string]any{"request_id": a.RequestID, "status": status}
		if len(refs) > 0 {
			m := map[string]string{}
			for _, kv := range refs {
				m[kv.Name] = kv.Value
			}
			out["references"] = m
		}
		return out, err
	case "request_cancel":
		a, err := args[idArgs](name, raw)
		if err != nil {
			return nil, err
		}
		status, err := s.In.Cancel(s.origin, a.RequestID)
		return map[string]any{"request_id": a.RequestID, "status": status}, err
	}
	return nil, &intake.Error{Code: intake.CodeInvalid, Message: "unknown tool"}
}
