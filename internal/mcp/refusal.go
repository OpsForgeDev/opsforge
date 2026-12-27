package mcp

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	v2 "encoding/json/v2"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/operation"
)

// maxFieldName bounds each name quoted back to the caller, in bytes.
const maxFieldName = 64

// mismatch explains a refused argument object. Only field names are reported:
// of the decoder's error nothing but the position and the kind of fault is
// used, because its text can quote values.
func mismatch(toolName string, err error) error {
	var semantic *v2.SemanticError
	var syntactic *jsontext.SyntacticError
	var pointer jsontext.Pointer
	switch {
	case errors.As(err, &semantic):
		pointer = semantic.JSONPointer
	case errors.As(err, &syntactic):
		pointer = syntactic.JSONPointer
	}

	// Follow the position through the tool's schema to the object that holds it.
	var schema map[string]any
	for _, t := range tools {
		if t.Name == toolName {
			schema = t.InputSchema
		}
	}
	holder, field := schema, ""
	for token := range pointer.Tokens() {
		if items, ok := schema["items"].(map[string]any); ok {
			if _, err := strconv.Atoi(token); err == nil {
				field, schema = field+"["+token+"]", items
				continue
			}
		}
		holder = schema
		if field != "" {
			field += "."
		}
		field += quotable(token)
		properties, _ := schema["properties"].(map[string]any)
		next, ok := properties[token].(map[string]any)
		if !ok {
			next, _ = schema["additionalProperties"].(map[string]any)
		}
		schema = next
	}

	accepted := "any name"
	if properties, ok := holder["properties"].(map[string]any); ok {
		accepted = "none"
		if len(properties) > 0 {
			accepted = strings.Join(slices.Sorted(maps.Keys(properties)), ", ")
		}
	}
	var fault string
	switch {
	case errors.Is(err, v2.ErrUnknownName):
		fault = `unknown field "` + field + `"`
	case errors.Is(err, jsontext.ErrDuplicateName):
		fault = `duplicate field "` + field + `"`
	case semantic != nil && field == "":
		fault = "arguments must be an object"
	case semantic != nil:
		fault = `field "` + field + `" has the wrong type`
		if want, ok := schema["type"].(string); ok {
			fault += ", expected " + want
		}
	default:
		fault = "arguments are not valid"
	}
	return &intake.Error{Code: intake.CodeInvalid, Message: toolName + ": " + fault + "; accepted fields: " + accepted}
}

// quotable escapes a name the caller chose and cuts it to a bounded length.
func quotable(name string) string {
	var b strings.Builder
	for _, r := range name {
		e := operation.Escape(string(r))
		if b.Len()+len(e) > maxFieldName {
			return b.String() + "..."
		}
		b.WriteString(e)
	}
	return b.String()
}

// duplicateArgument answers a tools/call whose arguments repeat a name with a
// tool error that says which. The call stays refused: the lenient decoding here
// only finds the request ID and the tool name. It is trusted only if nothing
// repeats outside the arguments; otherwise the answer is the parse error.
func (s *Server) duplicateArgument(line []byte, err error) *response {
	var at *jsontext.SyntacticError
	if !errors.As(err, &at) || !errors.Is(err, jsontext.ErrDuplicateName) {
		return nil
	}
	inArguments, found := strings.CutPrefix(string(at.JSONPointer), "/params/arguments/")
	if !found || !uniqueOutside(line, "params", "arguments") {
		return nil
	}
	var m message
	var params map[string]json.RawMessage
	var name string
	lenient := jsontext.AllowDuplicateNames(true)
	if v2.Unmarshal(line, &m, lenient) != nil || m.JSONRPC != "2.0" || m.ID == nil || m.Method != "tools/call" ||
		v2.Unmarshal(m.Params, &params, lenient) != nil || json.Unmarshal(params["name"], &name) != nil ||
		!slices.ContainsFunc(tools, func(t tool) bool { return t.Name == name }) {
		return nil
	}
	refused := mismatch(name, &jsontext.SyntacticError{JSONPointer: jsontext.Pointer("/" + inArguments), Err: jsontext.ErrDuplicateName})
	var e *intake.Error
	errors.As(refused, &e)
	result := content(map[string]any{"error": e.Code, "message": e.Message}, true)
	if modern, res := s.era(m.ID, params); res != nil {
		return res
	} else if modern {
		result["resultType"] = "complete"
	}
	return &response{ID: m.ID, Result: result}
}

// uniqueOutside reports that no name repeats in the object or anything in it,
// except inside the member that path leads to. The member itself must appear
// once.
func uniqueOutside(object []byte, path ...string) bool {
	d := jsontext.NewDecoder(bytes.NewReader(object), jsontext.AllowDuplicateNames(true))
	if t, err := d.ReadToken(); err != nil || t.Kind() != '{' {
		return false
	}
	seen := map[string]bool{}
	for d.PeekKind() != '}' {
		t, err := d.ReadToken()
		if err != nil {
			return false
		}
		name := t.String() // before the next read, which reuses the token
		value, err := d.ReadValue()
		if err != nil || seen[name] {
			return false
		}
		seen[name] = true
		switch {
		case name != path[0]:
			// The default options refuse a repeated name at any depth.
			if !value.IsValid() {
				return false
			}
		case len(path) > 1:
			if !uniqueOutside(value, path[1:]...) {
				return false
			}
		}
	}
	return true
}
