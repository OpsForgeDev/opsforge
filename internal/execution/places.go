package execution

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

// Places are where a configuration may act: what it names itself, and what
// ~/.aws/config says about the profiles it uses. They are read from text and are
// no proof of where a provider connects.
type Places struct {
	found []place
	// Unset: the configuration uses AWS, and nothing that was read says which
	// account.
	Unset bool
}

type place struct{ what, where string }

// List is for a person: each place and where it is. Past maxPlaces the rest is
// counted, with a digest that changes with it.
func (p Places) List() []string {
	var out []string
	for _, f := range p.found {
		out = append(out, f.what+f.where)
	}
	if len(out) > maxPlaces {
		rest := out[maxPlaces:]
		out = append(out[:maxPlaces:maxPlaces], fmt.Sprintf("%d more, not listed %s", len(rest), content([]byte(strings.Join(rest, "\n")))))
	}
	return out
}

// Digest identifies the places a person confirms, without the lines they are on,
// or is "" when there are none.
func (p Places) Digest() string {
	if len(p.found) == 0 {
		return ""
	}
	var b strings.Builder
	for _, f := range p.found {
		fmt.Fprintf(&b, "%q\n", f.what)
	}
	return operation.Digest([]byte(b.String()))
}

// reAWS finds more than the use of the provider: a comment counts too.
var reAWS = regexp.MustCompile(`"aws"|provider\W+aws\b|\baws_[a-z]|\bhashicorp/aws\b|terraform-aws-modules/|/aws"|\bbackend\W+s3\b`)

// reProfile is a profile that the configuration names, as value shows it.
var reProfile = regexp.MustCompile(`^profile = "([^"\\$%]+)"$`)

// ownAccount are the arguments with which a configuration brings its own
// credentials or files.
var ownAccount = []string{"access_key", "assume_role_with_web_identity", "secret_key", "shared_config_files", "shared_credentials_file", "shared_credentials_files"}

// FindPlaces reads the configuration and, if it seems to use AWS, ~/.aws/config.
// profile is the confirmed AWS_PROFILE, or "". An argument in the configuration
// wins over it, so profiles named there are read too.
func FindPlaces(rootDir, home, profile string) (Places, error) {
	p, aws, err := ownPlaces(rootDir)
	if err != nil || !aws {
		return p, err
	}
	config, err := ReadAWSConfig(home)
	if err != nil {
		return Places{}, err
	}
	_, hasDefault := config["default"]
	p.Unset = profile == "" && !hasDefault
	names := map[string]bool{}
	if profile != "" {
		names[profile] = true
	} else if hasDefault {
		names["default"] = true
	}
	for _, f := range p.found {
		name, _, _ := strings.Cut(f.what, " ")
		if slices.Contains(ownAccount, name) {
			p.Unset = false
		}
		if name != "profile" {
			continue
		}
		p.Unset = false
		if m := reProfile.FindStringSubmatch(f.what); m != nil {
			names[m[1]] = true
		} else {
			names[""] = true // which one cannot be read
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if name == "" {
			p.found = append(p.found, place{what: "all profiles of ~/.aws/config " + content([]byte(config.all()))})
			continue
		}
		p.found = append(p.found, config.describe(name)...)
	}
	slices.SortFunc(p.found, func(a, b place) int { return strings.Compare(a.what, b.what) })
	p.found = slices.Compact(p.found)
	return p, nil
}

// AWSConfig holds the settings of each profile that say where it leads. No
// credential is kept.
type AWSConfig map[string]map[string]string

// awsKeys are kept, in the order they are shown.
var awsKeys = []string{"region", "sso_account_id", "sso_role_name", "role_arn", "source_profile", "credential_source",
	"sso_session", "endpoint_url", "credential_process"}

const maxAWSConfig = 1 << 20

// ReadAWSConfig reads ~/.aws/config, never ~/.aws/credentials. The place is fixed:
// AWS_CONFIG_FILE does not reach a tool that OpsForge starts. A missing file is
// empty; any other that cannot be read is an error.
func ReadAWSConfig(home string) (AWSConfig, error) {
	unreadable := errors.New("cannot read ~/.aws/config, so it is not known where AWS is used")
	path := filepath.Join(home, ".aws", "config")
	fi, err := os.Stat(path) // before opening: a pipe would wait
	if errors.Is(err, fs.ErrNotExist) {
		return AWSConfig{}, nil
	}
	if err != nil || !fi.Mode().IsRegular() {
		return nil, unreadable
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, unreadable
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxAWSConfig+1))
	if err != nil || len(data) > maxAWSConfig {
		return nil, unreadable
	}
	out := AWSConfig{}
	var section map[string]string
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		text := strings.TrimSpace(line)
		switch {
		case text == "" || text[0] == '#' || text[0] == ';':
		case text[0] == '[':
			section = nil
			title, _, _ := strings.Cut(text[1:], "]")
			name, isProfile := strings.CutPrefix(strings.ReplaceAll(strings.TrimSpace(title), "\t", " "), "profile ")
			name = strings.Trim(strings.TrimSpace(name), `"'`)
			if name == "default" || isProfile && name != "" {
				if out[name] == nil {
					out[name] = map[string]string{}
				}
				section = out[name]
			}
		case section == nil || line[0] == ' ' || line[0] == '\t': // nested under a setting
		default:
			key, v, ok := strings.Cut(text, "=")
			if key = strings.ToLower(strings.TrimSpace(key)); !ok || !slices.Contains(awsKeys, key) {
				continue
			}
			for _, comment := range []string{" #", " ;", "\t#", "\t;"} {
				v, _, _ = strings.Cut(v, comment)
			}
			section[key] = strings.ToValidUTF8(strings.TrimSpace(v), "?")
		}
	}
	return out, nil
}

// describe lists a profile and those it takes its credentials from.
func (c AWSConfig) describe(name string) (out []place) {
	for seen := map[string]bool{}; name != "" && !seen[name]; name = c[name]["source_profile"] {
		seen[name] = true
		settings, ok := c[name]
		if !ok {
			return append(out, place{what: "AWS profile " + name + ": not in ~/.aws/config"})
		}
		var parts []string
		for _, k := range awsKeys {
			if v := settings[k]; k == "credential_process" && v != "" {
				parts = append(parts, k+" "+content([]byte(v))) // a command, which may hold a secret
			} else if v != "" {
				parts = append(parts, k+" "+v)
			}
		}
		if parts == nil {
			parts = []string{"no region or account"}
		}
		out = append(out, place{what: "AWS profile " + name + ": " + strings.Join(parts, ", ")})
	}
	return out
}

func (c AWSConfig) all() string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(c)) {
		for _, p := range c.describe(name) {
			b.WriteString(p.what + "\n")
		}
	}
	return b.String()
}
