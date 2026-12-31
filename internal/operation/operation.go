// Package operation defines everything a person approves, its one canonical
// encoding, and how it is shown to them.
package operation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/OpsForgeDev/opsforge/internal/strictjson"
)

// FormatVersion identifies the canonical encoding.
const FormatVersion = 1

// Lifetime is how long an approval stays valid.
const Lifetime = 5 * time.Minute

// KV is an ordered name and value.
type KV struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Input binds a file or directory tree. Before is the digest a file change
// replaces; it is empty for a new file and for read-only inputs.
type Input struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	SHA256 string `json:"sha256"`
	Files  int    `json:"files"`
}

// Tool is the identity of the binary that will run.
type Tool struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Version string `json:"version"`
}

// Target is where the operation acts. Vars holds the confirmed variables, and as
// "place" what else was found about where a Terraform step acts: with places that
// nobody confirmed, Production is true.
type Target struct {
	Production bool `json:"production"`
	Confirmed  bool `json:"confirmed"`
	Vars       []KV `json:"vars"`
}

// Operation is encoded with the fields in this order. Do not reorder them
// without raising FormatVersion.
type Operation struct {
	Format      int      `json:"format"`
	RequestID   string   `json:"request_id"`
	ProjectID   string   `json:"project_id"`
	ProjectName string   `json:"project_name"`
	Root        string   `json:"root"`
	Environment string   `json:"environment"`
	Name        string   `json:"operation"`
	Class       int      `json:"class"`
	Argv        []string `json:"argv"`
	WorkDir     string   `json:"working_directory"`
	Params      []KV     `json:"params"`
	Inputs      []Input  `json:"inputs"`
	Tool        Tool     `json:"tool"`
	Env         []KV     `json:"env_digests"`
	Target      *Target  `json:"target"`
	Reviewed    []KV     `json:"reviewed"`
	Warnings    []string `json:"warnings"`
	Nonce       string   `json:"nonce"`
	Issued      int64    `json:"issued"`
	Expires     int64    `json:"expires"`
}

// Encode returns the canonical bytes.
func (o *Operation) Encode() ([]byte, error) {
	if err := o.check(); err != nil {
		return nil, err
	}
	return json.Marshal(o)
}

// Parse accepts only the canonical encoding.
func Parse(data []byte) (*Operation, error) {
	var o Operation
	if err := strictjson.Unmarshal(data, &o); err != nil {
		return nil, fmt.Errorf("operation: %w", err)
	}
	again, err := o.Encode()
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(again, data) {
		return nil, errors.New("operation: encoding is not canonical")
	}
	return &o, nil
}

func (o *Operation) check() error {
	if o.Format != FormatVersion {
		return errors.New("operation: unknown format version")
	}
	if o.Name == "" || o.RequestID == "" || o.Nonce == "" || o.Class < 1 || o.Class > 4 {
		return errors.New("operation: incomplete")
	}
	if o.Expires <= o.Issued || o.Expires-o.Issued > int64(Lifetime/time.Second) {
		return errors.New("operation: lifetime out of range")
	}
	// json.Marshal replaces invalid UTF-8, which would let two inputs share a digest.
	s := []string{o.RequestID, o.ProjectID, o.ProjectName, o.Root, o.Environment, o.Name, o.WorkDir, o.Nonce, o.Tool.Path, o.Tool.Version}
	s = append(append(s, o.Argv...), o.Warnings...)
	kvs := append(append(append([]KV{}, o.Params...), o.Env...), o.Reviewed...)
	if o.Target != nil {
		kvs = append(kvs, o.Target.Vars...)
	}
	for _, kv := range kvs {
		s = append(s, kv.Name, kv.Value)
	}
	for _, in := range o.Inputs {
		s = append(s, in.Path)
	}
	for _, v := range s {
		if !utf8.ValidString(v) {
			return errors.New("operation: invalid UTF-8")
		}
	}
	return nil
}

// Digest returns the SHA-256 of data in hex.
func Digest(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// blank lists runes that are graphic by category yet show nothing, or change
// how neighbours look without being visible.
var blank = []*unicode.RangeTable{unicode.Cf, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector,
	{R16: []unicode.Range16{{Lo: 0x034f, Hi: 0x034f, Stride: 1}, {Lo: 0x115f, Hi: 0x1160, Stride: 1},
		{Lo: 0x2800, Hi: 0x2800, Stride: 1}, {Lo: 0x3164, Hi: 0x3164, Stride: 1}, {Lo: 0xffa0, Hi: 0xffa0, Stride: 1}}}}

func visible(r rune) bool {
	return r == ' ' || r != utf8.RuneError && unicode.IsGraphic(r) && !unicode.IsSpace(r) && !unicode.In(r, blank...)
}

// Printable reports whether every rune of s is visible as written.
func Printable(s string) bool {
	return utf8.ValidString(s) && strings.IndexFunc(s, func(r rune) bool { return !visible(r) }) < 0
}

// Escape makes text safe to print on a terminal: control, format (including
// bidirectional overrides), blank and ignorable runes become \u sequences and a
// literal backslash is doubled, so the output has one reading.
func Escape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case visible(r):
			b.WriteRune(r)
		default:
			q := strconv.QuoteRuneToASCII(r)
			b.WriteString(q[1 : len(q)-1])
		}
	}
	return b.String()
}

// Render lists every field, escaped.
func (o *Operation) Render() string {
	var b strings.Builder
	line := func(k, v string) { fmt.Fprintf(&b, "  %-18s %s\n", Escape(k), Escape(v)) }
	if o.Target != nil && o.Target.Production {
		b.WriteString("  !!! PRODUCTION TARGET !!!\n")
	}
	line("operation", o.Name)
	line("class", classText(o.Class))
	line("request", o.RequestID)
	line("project", o.ProjectName+" ("+o.ProjectID+")")
	line("root", o.Root)
	line("environment", o.Environment)
	if o.Target != nil {
		designation := "not production"
		if o.Target.Production {
			designation = "production"
		}
		if !o.Target.Confirmed {
			designation += " (unconfirmed)"
		}
		line("target", designation)
		for _, kv := range o.Target.Vars {
			line("target "+kv.Name, kv.Value)
		}
	}
	for i, a := range o.Argv {
		line(fmt.Sprintf("argv[%d]", i), a)
	}
	line("working directory", o.WorkDir)
	for _, kv := range o.Params {
		line("param "+kv.Name, kv.Value)
	}
	for _, in := range o.Inputs {
		d := "sha256:" + in.SHA256
		if in.Before != "" {
			d = "sha256:" + in.Before + " -> " + in.SHA256
		}
		if in.Files > 1 {
			d += fmt.Sprintf(" (%d files)", in.Files)
		}
		line("input "+in.Path, d)
	}
	if o.Tool.Path != "" {
		line("tool", o.Tool.Path)
		line("tool sha256", o.Tool.SHA256)
		line("tool version", o.Tool.Version)
	}
	for _, kv := range o.Env {
		line("env "+kv.Name, "sha256:"+kv.Value)
	}
	for _, kv := range o.Reviewed {
		line("reviewed "+kv.Name, kv.Value)
	}
	line("nonce", o.Nonce)
	if o.Issued == 0 { // not approved yet
		line("valid", fmt.Sprintf("%d minutes from your approval", int(Lifetime.Minutes())))
	} else {
		line("issued", time.Unix(o.Issued, 0).UTC().Format(time.RFC3339))
		line("expires", time.Unix(o.Expires, 0).UTC().Format(time.RFC3339))
	}
	for _, w := range o.Warnings {
		line("WARNING", w)
	}
	return b.String()
}

func classText(c int) string {
	switch c {
	case 1:
		return "1 (in-process read)"
	case 2:
		return "2 (external tool, no intended change)"
	case 3:
		return "3 (file change)"
	case 4:
		return "4 (INFRASTRUCTURE CHANGE)"
	}
	return strconv.Itoa(c)
}
