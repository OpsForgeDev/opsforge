// Package project keeps the registry of projects, their roots, environments and
// confirmed targets.
package project

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/strictjson"
)

// Target variable names. Registry is a checked fact, never passed to a child.
var (
	TerraformVars = []string{"AWS_PROFILE", "AWS_REGION", "TF_WORKSPACE"}
	DockerVars    = []string{"DOCKER_HOST"}
	// KubernetesVars become flags of kubectl and helm, not their environment.
	KubernetesVars = []string{KubeContext, KubeConfig, KubeServer, KubeNamespace}
	// AnsibleVars do not reach the environment of Ansible either.
	AnsibleVars = []string{AnsibleInventory, AnsibleHosts}
)

// The machines that an environment stands for. AnsibleHosts is what a person
// confirmed: an inventory that leads elsewhere later is refused.
const (
	AnsibleInventory = "ANSIBLE_INVENTORY"
	AnsibleHosts     = "ANSIBLE_HOSTS"
)

// AllVars are the target variables in the order they are asked.
func AllVars() []string {
	return slices.Concat(TerraformVars, KubernetesVars, DockerVars, []string{RegistryVar}, AnsibleVars)
}

// The cluster that an environment stands for. KubeServer is what a person
// confirmed: a context that points elsewhere later is refused.
const (
	KubeContext   = "KUBE_CONTEXT"
	KubeConfig    = "KUBECONFIG"
	KubeServer    = "KUBE_SERVER"
	KubeNamespace = "KUBE_NAMESPACE"
)

const RegistryVar = "REGISTRY"

var rePlaces = regexp.MustCompile(`^[0-9a-f]{64}$`)

// CheckPlaces validates the digest of confirmed places.
func CheckPlaces(v string) error {
	if !rePlaces.MatchString(v) {
		return errors.New("places must be a SHA-256 digest")
	}
	return nil
}

var reName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// Environment holds the facts a person confirmed about one target.
type Environment struct {
	Name       string            `json:"name"`
	Confirmed  bool              `json:"confirmed"`
	Production bool              `json:"production"`
	Vars       map[string]string `json:"vars"`
	// Places is the digest of what the Terraform configuration and ~/.aws/config
	// say about where it acts, as a person confirmed it for this environment.
	Places string `json:"places,omitempty"`
}

// IsProduction is true unless a person confirmed otherwise.
func (e Environment) IsProduction() bool { return !e.Confirmed || e.Production }

// Project is one registered folder. Deny only restricts the compiled rules.
type Project struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Root         string        `json:"root"`
	Environments []Environment `json:"environments"`
	Deny         []string      `json:"deny"`
}

// Env returns the named environment.
func (p *Project) Env(name string) (Environment, bool) {
	for _, e := range p.Environments {
		if e.Name == name {
			return e, true
		}
	}
	return Environment{}, false
}

// SetEnv adds or replaces an environment.
func (p *Project) SetEnv(e Environment) {
	for i := range p.Environments {
		if p.Environments[i].Name == e.Name {
			p.Environments[i] = e
			return
		}
	}
	p.Environments = append(p.Environments, e)
}

// NewID returns a random project identifier.
func NewID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// CheckName validates a project or environment name.
func CheckName(n string) error {
	if !reName.MatchString(n) {
		return errors.New("name must be 1-63 characters of a-z, 0-9, _ or -, starting with a letter or digit")
	}
	return nil
}

// CheckVar validates one target fact.
func CheckVar(name, value string) error {
	if !slices.Contains(AllVars(), name) {
		return fmt.Errorf("unknown target variable %s", operation.Escape(name))
	}
	most := 256
	if name == AnsibleHosts {
		most = 4096 // a list
	}
	if value == "" || len(value) > most || operation.Escape(value) != value || strings.TrimSpace(value) != value {
		return fmt.Errorf("%s: empty, too long or contains non-printing characters", name)
	}
	if u, err := url.Parse(value); err == nil && u.User != nil {
		if _, has := u.User.Password(); has {
			return fmt.Errorf("%s: must not contain a password", name)
		}
	}
	if f := formats[name]; !f.ok(value) {
		return fmt.Errorf("%s: must be %s", name, f.want)
	}
	return nil
}

var (
	reHost    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)
	reRegion  = regexp.MustCompile(`^[a-z]{2,4}(-[a-z]+)+-[0-9]{1,2}$`)
	reProfile = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@+=,:/-]{0,127}$`)
	reContext = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@+=,:/-]*$`)
	reHosts   = regexp.MustCompile(`^[A-Za-z0-9_.@:\[\]-]+(,[A-Za-z0-9_.@:\[\]-]+)*$`)
	reLabel   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

var formats = map[string]struct {
	ok   func(string) bool
	want string
}{
	"AWS_PROFILE":    {reProfile.MatchString, "a profile name: letters, digits and _ . @ + = , : / -, not starting with punctuation other than _"},
	"AWS_REGION":     {reRegion.MatchString, "a region such as eu-central-1"},
	"TF_WORKSPACE":   {workspace, "a Terraform workspace name: URL-safe characters, not . or .. and not starting with -"},
	"DOCKER_HOST":    {dockerHost, "unix:///path/to/docker.sock, tcp://host[:port] or ssh://[user@]host[:port]"},
	KubeContext:      {reContext.MatchString, "the name of a context in the kubeconfig: letters, digits and _ . @ + = , : / -, not starting with punctuation other than _"},
	KubeConfig:       {kubeConfig, "the absolute path of one kubeconfig file, without : or . and .. steps"},
	KubeServer:       {kubeServer, "the server of the cluster as the kubeconfig has it, https://host[:port][/path]"},
	KubeNamespace:    {reLabel.MatchString, "a namespace: up to 63 of a-z, 0-9 and -, starting and ending with a letter or digit"},
	AnsibleInventory: {inventory, "an inventory file, as a clean relative path inside the project, without : # @ or ,"},
	AnsibleHosts:     {reHosts.MatchString, "the hosts as the inventory leads to them: local or [user@]host[:port], separated by commas"},
	RegistryVar:      {registry, "a registry host[:port] as it starts an image name, such as ghcr.io or localhost:5000"},
}

// workspace applies Terraform's own rule, a URL path segment, and also refuses
// names that are path steps or look like a flag.
func workspace(v string) bool {
	return url.PathEscape(v) == v && v != "." && v != ".." && !strings.HasPrefix(v, "-")
}

func port(p string) bool {
	n, err := strconv.ParseUint(p, 10, 16)
	return err == nil && n > 0
}

// host accepts an IP address or a lower-case host name.
func host(h string) bool {
	if net.ParseIP(h) != nil {
		return true
	}
	// A name whose last label is a number is a mistyped address.
	last := h[strings.LastIndexByte(h, '.')+1:]
	_, err := strconv.ParseUint(last, 10, 64)
	return reHost.MatchString(h) && err != nil
}

// registry accepts what can be the first part of an image reference: without a
// dot or a port, Docker reads that part as a Docker Hub name.
func registry(v string) bool {
	h, p, hasPort := strings.Cut(v, ":")
	if hasPort && !port(p) {
		return false
	}
	return host(h) && (hasPort || h == "localhost" || strings.Contains(h, "."))
}

func dockerHost(v string) bool {
	scheme, rest, ok := strings.Cut(v, "://")
	if !ok || strings.ContainsAny(rest, "?#") {
		return false
	}
	if scheme == "unix" {
		return len(rest) > 1 && rest[0] == '/' && filepath.Clean(rest) == rest
	}
	u, err := url.Parse(v)
	if err != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || u.Port() != "" && !port(u.Port()) {
		return false
	}
	if !host(strings.ToLower(u.Hostname())) {
		return false
	}
	switch scheme {
	case "tcp":
		return u.User == nil && u.Path == ""
	case "ssh":
		return true
	}
	return false
}

// kubeConfig accepts one file. kubectl reads a list separated by colons.
func kubeConfig(v string) bool {
	return len(v) > 1 && filepath.IsAbs(v) && filepath.Clean(v) == v && !strings.Contains(v, ":")
}

// inventory accepts one file in the project. Ansible reads a comma as a list.
func inventory(v string) bool {
	return v != "." && filepath.IsLocal(v) && filepath.Clean(v) == v && !strings.HasPrefix(v, "-") && !strings.ContainsAny(v, ":#@,") &&
		!slices.ContainsFunc(strings.Split(v, "/"), func(part string) bool { return strings.EqualFold(part, ".git") })
}

// kubeServer requires TLS: without it, anyone on the way can answer.
func kubeServer(v string) bool {
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.ContainsAny(v, "?#") || strings.HasSuffix(u.Host, ":") {
		return false
	}
	return host(strings.ToLower(u.Hostname())) && (u.Port() == "" || port(u.Port()))
}

// ResolveRoot returns the real path of a folder that may be a project.
// forbidden is the state directory.
func ResolveRoot(path, forbidden string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	fi, err := os.Stat(real)
	if err != nil || !fi.IsDir() {
		return "", errors.New("project root must be a directory")
	}
	home, _ := os.UserHomeDir()
	if h, err := filepath.EvalSymlinks(home); err == nil {
		home = h
	}
	if real == "/" || holds(home, real) && holds(real, home) || slices.ContainsFunc(spellings(forbidden), func(s string) bool { return holds(real, s) }) || holds(forbidden, real) {
		return "", errors.New("this folder cannot be a project: it is /, your home or holds OpsForge state")
	}
	return real, nil
}

// spellings lists the paths that lead to dir: macOS also shows its data volume,
// where a person's files are, under /System/Volumes/Data.
func spellings(dir string) []string {
	out := []string{dir}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return out
	}
	alias := filepath.Join("/System/Volumes/Data", real)
	a, errA := os.Stat(alias)
	b, errB := os.Stat(real)
	if errA == nil && errB == nil && os.SameFile(a, b) {
		out = append(out, alias)
	}
	return out
}

// holds reports whether path is dir or lies below it. Folders are compared as
// files too, so the letter case of a case-insensitive filesystem does not matter.
func holds(dir, path string) bool {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if rel, err := filepath.Rel(dir, path); err == nil && filepath.IsLocal(rel) {
		return true
	}
	want, err := os.Stat(dir)
	if err != nil {
		return false
	}
	for {
		if got, err := os.Stat(path); err == nil && os.SameFile(want, got) {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

// Registry reads and writes projects/<id>.json.
type Registry struct{ Dir *state.Dir }

// List returns every project, sorted by name. One unreadable record fails all.
func (r Registry) List() ([]Project, error) {
	entries, err := os.ReadDir(r.Dir.Path("projects"))
	if err != nil {
		return nil, err
	}
	var out []Project
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		p, err := r.Get(id)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Project) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// Get loads one project by ID.
func (r Registry) Get(id string) (*Project, error) {
	if !reName.MatchString(id) {
		return nil, state.ErrNotFound
	}
	b, err := r.Dir.Read("projects", id+".json")
	if err != nil {
		return nil, err
	}
	var p Project
	if err := strictjson.Unmarshal(b, &p); err != nil || p.ID != id {
		return nil, fmt.Errorf("project record %s is unreadable", id)
	}
	return &p, nil
}

// ByName finds a project.
func (r Registry) ByName(name string) (*Project, error) {
	all, err := r.List()
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		if p.Name == name {
			return &p, nil
		}
	}
	return nil, state.ErrNotFound
}

// Save writes a project.
func (r Registry) Save(p *Project) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return r.Dir.Write(b, "projects", p.ID+".json")
}
