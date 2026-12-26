// Package strictjson decodes untrusted or persisted JSON: unknown members,
// duplicate members, case-mismatched names, invalid UTF-8 and trailing data
// are all errors.
package strictjson

import (
	"encoding/json/v2"
	"errors"
)

// MaxBytes bounds any decoded document.
const MaxBytes = 64 << 20

// Unmarshal decodes data into v strictly.
func Unmarshal(data []byte, v any) error {
	if len(data) > MaxBytes {
		return errors.New("document too large")
	}
	return json.Unmarshal(data, v, json.RejectUnknownMembers(true))
}
