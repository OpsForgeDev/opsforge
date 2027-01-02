// Package catalog is the closed list of operations, their classes, parameters
// and argument templates. Anything not listed here is refused.
package catalog

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/project"
)

// Internal operations are never proposed by name through the engine API.
const (
	FileChange      = "file.change"
	ProjectRegister = "project.register"
	ProjectTarget   = "project.target"
)

// Param describes one accepted parameter.
type Param struct {
	Name        string `json:"name"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
	check       func(string) error
}

// Spec is one operation.
type Spec struct {
	Name   string  `json:"operation"`
	Class  int     `json:"class"`
	Target string  `json:"target_kind"` // "", "terraform", "kubernetes", "docker", "ansible"
	Tool   string  `json:"tool"`
	Params []Param `json:"parameters"`
}

var (
	reDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// reImage is a lower-case image reference with a tag, no leading dash.
	reImage = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(:[0-9]+)?(/[a-z0-9][a-z0-9._-]*)*:[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
	// reRelease is Helm's own rule for the name of a release.
	reRelease = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,51}[a-z0-9])?$`)
	reAction  = regexp.MustCompile(`^(install|upgrade)$`)
	rePinned  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(:[0-9]+)?(/[a-z0-9][a-z0-9._-]*)*@sha256:[0-9a-f]{64}$`)
)

func relPath(s string) error {
	if s == "." {
		return nil
	}
	if s == "" || len(s) > 512 || filepath.IsAbs(s) || !filepath.IsLocal(s) || filepath.Clean(s) != s || strings.HasPrefix(s, "-") || strings.ContainsAny(s, ":#@") {
		return errors.New("must be a clean relative path inside the project, without : # or @")
	}
	// The tree digest bound to an approval leaves .git out.
	if slices.ContainsFunc(strings.Split(s, "/"), func(part string) bool { return strings.EqualFold(part, ".git") }) {
		return errors.New("must not be in .git")
	}
	return nil
}

func playbook(s string) error {
	if ext := filepath.Ext(s); ext != ".yml" && ext != ".yaml" {
		return errors.New("must be a .yml or .yaml file")
	}
	return relPath(s)
}

func match(re *regexp.Regexp, what string) func(string) error {
	return func(s string) error {
		if len(s) > 512 || !re.MatchString(s) {
			return errors.New("must be " + what)
		}
		return nil
	}
}

var (
	pDir      = Param{Name: "directory", Description: "Terraform directory relative to the project root; default .", check: relPath}
	pPlan     = Param{Name: "plan", Required: true, Description: "plan stored reference", check: match(reDigest, "a stored reference")}
	pInfo     = Param{Name: "info", Required: true, Description: "plan info reference", check: match(reDigest, "a stored reference")}
	pSummary  = Param{Name: "summary", Required: true, Description: "summary stored reference", check: match(reDigest, "a stored reference")}
	pFile     = Param{Name: "file", Required: true, Description: "file relative to the project root", check: relPath}
	pContext  = Param{Name: "context", Required: true, Description: "build context directory relative to the project root", check: relPath}
	pTag      = Param{Name: "tag", Required: true, Description: "name:tag", check: match(reImage, "name:tag")}
	pPinned   = Param{Name: "image", Required: true, Description: "name@sha256:digest of an image built through OpsForge", check: match(rePinned, "name@sha256:...")}
	pImage    = Param{Name: "image", Required: true, Description: "name:tag built through OpsForge", check: match(reImage, "name:tag")}
	pPath     = Param{Name: "path", Required: true, Description: "manifest file, or folder of manifests, relative to the project root", check: relPath}
	pDiff     = Param{Name: "diff", Required: true, Description: "diff stored reference", check: match(reDigest, "a stored reference")}
	pRelease  = Param{Name: "release", Required: true, Description: "name of the Helm release", check: match(reRelease, "a release name: up to 53 of a-z, 0-9 and -")}
	pChart    = Param{Name: "chart", Required: true, Description: "chart folder relative to the project root, with its dependencies in charts/", check: relPath}
	pAction   = Param{Name: "action", Required: true, Description: "what the rendered manifest is for: install or upgrade", check: match(reAction, "install or upgrade")}
	pValues   = Param{Name: "values", Description: "one values file relative to the project root; without it only the chart's defaults are used", check: relPath}
	pManifest = Param{Name: "manifest", Required: true, Description: "manifest stored reference", check: match(reDigest, "a stored reference")}
	pPlaybook = Param{Name: "playbook", Required: true, Description: "playbook file, .yml or .yaml, relative to the project root", check: playbook}
	pCheck    = Param{Name: "check", Required: true, Description: "check stored reference", check: match(reDigest, "a stored reference")}
	pBuild    = Param{Name: "build", Required: true, Description: "build stored reference", check: match(reDigest, "a stored reference")}
)

var specs = []Spec{
	{"terraform.init", 2, "terraform", "terraform", []Param{pDir}},
	{"terraform.validate", 2, "", "terraform", []Param{pDir}},
	{"terraform.plan", 2, "terraform", "terraform", []Param{pDir}},
	{"terraform.show_plan", 2, "", "terraform", []Param{pDir, pPlan, pInfo}},
	{"terraform.apply", 4, "terraform", "terraform", []Param{pDir, pPlan, pSummary}},
	{"kubernetes.diff", 2, "kubernetes", "kubectl", []Param{pPath}},
	{"kubernetes.apply", 4, "kubernetes", "kubectl", []Param{pPath, pDiff}},
	{"helm.template", 2, "kubernetes", "helm", []Param{pRelease, pChart, pAction, pValues}},
	{"helm.install", 4, "kubernetes", "helm", []Param{pRelease, pChart, pValues, pManifest}},
	{"helm.upgrade", 4, "kubernetes", "helm", []Param{pRelease, pChart, pValues, pManifest}},
	{"ansible.check", 2, "ansible", "ansible-playbook", []Param{pPlaybook}},
	{"ansible.run", 4, "ansible", "ansible-playbook", []Param{pPlaybook, pCheck}},
	{"docker.compose_config", 2, "", "docker", []Param{pFile}},
	{"docker.build", 4, "docker", "docker", []Param{pFile, pTag, pContext}},
	{"docker.run", 4, "docker", "docker", []Param{pPinned}},
	{"docker.push", 4, "docker", "docker", []Param{pImage, pBuild}},
}

// Domain is the part of the name before the dot.
func (s Spec) Domain() string {
	d, _, _ := strings.Cut(s.Name, ".")
	return d
}

// List returns the operations an assistant may propose.
func List() []Spec { return slices.Clone(specs) }

// Lookup finds a proposable operation.
func Lookup(name string) (Spec, bool) {
	for _, s := range specs {
		if s.Name == name {
			return s, true
		}
	}
	return Spec{}, false
}

// Check validates parameters and flags and returns them in catalog order with
// defaults applied. Version 0.0.1 accepts no flags.
func (s Spec) Check(params map[string]string, flags []string) ([]operation.KV, error) {
	if len(flags) > 0 {
		return nil, errors.New("unknown flag: no operation accepts flags")
	}
	known := map[string]bool{}
	var out []operation.KV
	for _, p := range s.Params {
		known[p.Name] = true
		v, ok := params[p.Name]
		if !ok && p.Name == "directory" {
			v, ok = ".", true
		}
		if !ok {
			if p.Required {
				return nil, fmt.Errorf("missing parameter %s", p.Name)
			}
			continue
		}
		if err := p.check(v); err != nil {
			return nil, fmt.Errorf("parameter %s %w", p.Name, err)
		}
		out = append(out, operation.KV{Name: p.Name, Value: v})
	}
	for name := range params {
		if !known[name] {
			return nil, errors.New("unknown parameter")
		}
	}
	return out, nil
}

// Value returns the named parameter.
func Value(params []operation.KV, name string) string {
	for _, kv := range params {
		if kv.Name == name {
			return kv.Value
		}
	}
	return ""
}

// local makes a checked relative path unambiguous: docker reads a bare
// "github.com/org/repo" as a remote build context.
func local(p string) string {
	if p == "." {
		return p
	}
	return "./" + p
}

// Argv builds the argument list after the tool path. planPath is the artifact
// the operation writes or reads. target holds the confirmed facts that become
// arguments: the cluster or the inventory.
func Argv(name string, params []operation.KV, planPath string, target []operation.KV) ([]string, error) {
	v := func(n string) string { return Value(params, n) }
	// The cluster is always named in full: nothing is left to the kubeconfig's
	// current context or to a default namespace.
	at := func(contextFlag string) []string {
		return []string{"--kubeconfig=" + Value(target, project.KubeConfig), contextFlag + "=" + Value(target, project.KubeContext),
			"--namespace=" + Value(target, project.KubeNamespace)}
	}
	helm := func(verb string, flags ...string) []string {
		args := append(append([]string{verb, v("release"), local(v("chart"))}, at("--kube-context")...), flags...)
		if f := v("values"); f != "" {
			args = append(args, "--values="+local(f))
		}
		return args
	}
	switch name {
	case "terraform.init":
		return []string{"init", "-input=false"}, nil
	case "terraform.validate":
		return []string{"validate"}, nil
	case "terraform.plan":
		return []string{"plan", "-input=false", "-out=" + planPath}, nil
	case "terraform.show_plan":
		return []string{"show", "-json", planPath}, nil
	case "terraform.apply":
		return []string{"apply", "-input=false", planPath}, nil
	case "kubernetes.diff":
		return append(append([]string{"diff"}, at("--context")...), "-f", local(v("path"))), nil
	case "kubernetes.apply":
		return append(append([]string{"apply"}, at("--context")...), "-f", local(v("path"))), nil
	case "helm.template":
		// Rendered with the cluster, as install and upgrade do, and without a
		// change to it. Upgrade leaves the crds folder of a chart alone.
		extra := "--include-crds"
		if v("action") == "upgrade" {
			extra = "--is-upgrade"
		}
		return helm("template", "--dry-run=server", extra), nil
	case "helm.install":
		return helm("install"), nil
	case "helm.upgrade":
		// Without this, an upgrade that names no values takes those of the last
		// release, which are not in the manifest that was reviewed.
		return helm("upgrade", "--reset-values"), nil
	case "ansible.check":
		return []string{"--inventory=" + local(Value(target, project.AnsibleInventory)), "--diff", "--check", local(v("playbook"))}, nil
	case "ansible.run":
		return []string{"--inventory=" + local(Value(target, project.AnsibleInventory)), "--diff", local(v("playbook"))}, nil
	case "docker.compose_config":
		return []string{"compose", "-f", local(v("file")), "config"}, nil
	case "docker.build":
		return []string{"build", "-f", local(v("file")), "-t", v("tag"), local(v("context"))}, nil
	case "docker.run":
		// By ID alone: an older image store does not know a local image by
		// name@ID and would ask a registry for it. Never pull.
		_, id, _ := strings.Cut(v("image"), "@")
		return []string{"run", "--rm", "--pull=never", id}, nil
	case "docker.push":
		return []string{"push", v("image")}, nil
	}
	return nil, errors.New("unknown operation")
}
