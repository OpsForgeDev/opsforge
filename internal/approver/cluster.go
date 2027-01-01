package approver

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/execution"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/project"
)

// maxOutput bounds what an apply, install or upgrade shows again in its review.
const maxOutput = 4 << 20

// stepRecord is what a diff or a rendered manifest was made from, and the digest
// of the text that the person saw. Request makes the reference of each run its
// own: the same text can be made again, and a reference is used only once.
type stepRecord struct {
	Request     string            `json:"request"`
	Project     string            `json:"project"`
	Environment string            `json:"environment"`
	Params      []operation.KV    `json:"params"`
	Inputs      []operation.Input `json:"inputs"`
	Target      string            `json:"target"`
	ToolSHA     string            `json:"tool_sha256"`
	Output      string            `json:"output"`
}

// stepOutput is the text of the earlier step in the review of the later one.
type stepOutput struct{ name, text string }

// indent escapes each line and marks it, so that no line of the text can pass for
// one of the review.
func indent(b *strings.Builder, text string) {
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		b.WriteString("  | " + operation.Escape(line) + "\n")
	}
}

func (s *stepOutput) write(b *strings.Builder) {
	fmt.Fprintf(b, "\n--- %s\n", s.title())
	if s.text == "" {
		b.WriteString("  (no differences)\n")
		return
	}
	indent(b, s.text)
}

func (s *stepOutput) title() string {
	if s.name == "diff" {
		return "the diff you reviewed"
	}
	return "the manifest you reviewed"
}

func (s *stepOutput) summarize(b *strings.Builder) {
	lines := strings.Count(s.text, "\n")
	if s.name == "manifest" {
		fmt.Fprintf(b, "  manifest: %d lines, shown in full above\n", lines)
		return
	}
	if s.text == "" {
		b.WriteString("  diff: no differences when it was made\n")
		return
	}
	counts, ok := execution.DiffCounts(s.text)
	if !ok {
		fmt.Fprintf(b, "  diff: %d lines, shown in full above\n", lines)
		return
	}
	for i, c := range counts {
		if i == maxDestroyed {
			fmt.Fprintf(b, "  and %d more objects, shown above\n", len(counts)-i)
			break
		}
		fmt.Fprintf(b, "  %s\n", operation.Escape(c))
	}
}

// steps names, for each operation that changes a cluster, the step before it.
var steps = map[string]struct{ name, ref string }{
	"kubernetes.apply": {"kubernetes.diff", "diff"},
	"helm.install":     {"helm.template", "manifest"},
	"helm.upgrade":     {"helm.template", "manifest"},
}

// keepOutput shows and stores the output of a step that a later one relies on.
func (a *Approver) keepOutput(p *prepared, stdout []byte, name string, ref func(name, sha string)) error {
	if len(stdout) > maxOutput {
		return fmt.Errorf("the %s is larger than %d MiB and cannot be reviewed", name, maxOutput>>20)
	}
	if !utf8.Valid(stdout) {
		return fmt.Errorf("the %s is not UTF-8 text", name)
	}
	var shown strings.Builder
	indent(&shown, string(stdout))
	if len(stdout) == 0 {
		shown.Reset()
		shown.WriteString("  (nothing)\n")
	}
	if _, err := fmt.Fprint(a.Stdout, shown.String()); err != nil {
		return err
	}
	store, op := a.artifacts(), p.op
	out, err := store.Put(stdout)
	if err != nil {
		return err
	}
	sha, err := store.PutJSON(stepRecord{Request: op.RequestID, Project: op.ProjectID, Environment: op.Environment, Params: op.Params, Inputs: op.Inputs,
		Target: targetDigest(op.Target), ToolSHA: op.Tool.SHA256, Output: out})
	if err != nil {
		return err
	}
	ref(name, sha)
	return nil
}

// noLinks refuses a path in the project that goes through a link.
func noLinks(root, rel string) error {
	if real, err := filepath.EvalSymlinks(filepath.Join(root, rel)); err != nil || real != filepath.Join(root, rel) {
		return fmt.Errorf("%s is missing or goes through a link", rel)
	}
	return nil
}

// bindCluster resolves the confirmed context and adds what it leads to. The
// server must still be the one that a person confirmed (S6).
func (a *Approver) bindCluster(p *prepared, root, safe string) ([]operation.KV, error) {
	op := p.op
	fix := "opsforge project target " + op.ProjectName + " " + op.Environment
	v := func(n string) string { return catalog.Value(op.Target.Vars, n) }
	for _, n := range []string{project.KubeContext, project.KubeServer, project.KubeNamespace} {
		if v(n) == "" {
			return nil, fmt.Errorf("set a confirmed %s for %s first: %s", n, op.Environment, fix)
		}
	}
	config := v(project.KubeConfig)
	if config == "" {
		config = execution.DefaultKubeConfig(a.Host.Home)
		op.Target.Vars = append(op.Target.Vars, operation.KV{Name: project.KubeConfig, Value: config})
	}
	// Helm cannot show what a context leads to, so kubectl does for both.
	kubectl, err := execution.Find("kubectl", safe, root, a.In.Dir.Root)
	if err != nil {
		return nil, fmt.Errorf("%w: it reads the kubeconfig, also for Helm", err)
	}
	if err := a.Trust.Check(kubectl); err != nil && a.Protected {
		return nil, fmt.Errorf("%s can be changed without root, so protected mode does not run it: %v. %s", kubectl, err,
			execution.HowToProtect("kubectl", kubectl, safe, a.Trust.Check))
	}
	path := safe
	if a.Protected {
		path = execution.SystemPath
	}
	kube, err := execution.ReadKube(kubectl, execution.Env(a.Host, path, execution.Fixed("kubectl")), config, v(project.KubeContext))
	if err != nil {
		return nil, err
	}
	if kube.Server != v(project.KubeServer) {
		return nil, fmt.Errorf("the context %s now leads to %s, and you confirmed %s. If that is right: %s", v(project.KubeContext), kube.Server, v(project.KubeServer), fix)
	}
	if kube.Program != "" {
		if a.Protected {
			return nil, fmt.Errorf("the kubeconfig gets its credential from a program (%s), which any program running as you can change, so protected mode does not use this context", kube.Program)
		}
		op.Warnings = append(op.Warnings, "runs a program for the credential, which the kubeconfig names: "+kube.Program)
	}
	if kube.Insecure {
		op.Warnings = append(op.Warnings, "the kubeconfig turns off the check of the server's certificate: another machine can answer for the cluster")
	}
	if kube.Proxy != "" {
		op.Warnings = append(op.Warnings, "the kubeconfig sends the traffic to the cluster through "+kube.Proxy)
	}
	cluster := slices.Clone(op.Target.Vars)
	op.Target.Vars = append(op.Target.Vars, kube.Facts()...)
	return cluster, nil
}

func (a *Approver) buildCluster(p *prepared, root, safe string) error {
	op := p.op
	v := func(n string) string { return catalog.Value(op.Params, n) }
	op.WorkDir = root
	cluster, err := a.bindCluster(p, root, safe)
	if err != nil {
		return err
	}

	tree := v("path") // a file or a folder; a chart is a folder
	if tree == "" {
		tree = v("chart")
	}
	if err := noLinks(root, tree); err != nil {
		return err
	}
	in, err := fileInput(root, tree)
	if err != nil || v("chart") != "" {
		if in, err = treeInput(root, tree, nil); err != nil {
			return err
		}
	}
	op.Inputs = []operation.Input{in}
	if v("values") != "" {
		if err := noLinks(root, v("values")); err != nil {
			return err
		}
		if in, err = fileInput(root, v("values")); err != nil {
			return err
		}
		op.Inputs = append(op.Inputs, in)
	}
	if v("chart") != "" {
		dynamic, err := execution.DynamicTemplates(root, v("chart"))
		if err != nil {
			return err
		}
		if len(dynamic) > 0 {
			op.Warnings = append(op.Warnings, "what is installed can differ from the rendered manifest: "+strings.Join(dynamic, ", "))
		}
	}
	if step, ok := steps[op.Name]; ok {
		if err := a.bindStep(p, step.name, step.ref); err != nil {
			return err
		}
	}
	args, err := catalog.Argv(op.Name, op.Params, "", cluster)
	op.Argv = append([]string{op.Tool.Path}, args...)
	return err
}

// bindStep requires the reviewed step that the reference names: for the same
// files, parameters, environment, cluster and tool, and not used before (S7).
func (a *Approver) bindStep(p *prepared, stepName, refName string) error {
	op := p.op
	ref := operation.KV{Name: refName, Value: catalog.Value(op.Params, refName)}
	if err := a.reviewed(op.ProjectID, stepName, ref); err != nil {
		return err
	}
	var rec stepRecord
	if err := a.artifacts().GetJSON(ref.Value, &rec); err != nil {
		return err
	}
	again := "; run " + stepName + " again"
	same := func(got, want []operation.KV) bool {
		for _, kv := range want {
			if kv != ref && !slices.Contains(got, kv) {
				return false
			}
		}
		for _, kv := range got {
			if kv.Name == "action" {
				if op.Name != "helm."+kv.Value {
					return false
				}
			} else if !slices.Contains(want, kv) {
				return false
			}
		}
		return true
	}
	switch {
	case rec.Project != op.ProjectID:
		return fmt.Errorf("the %s belongs to another project", refName)
	case rec.Environment != op.Environment:
		return fmt.Errorf("the %s was made for another environment", refName)
	case !same(rec.Params, op.Params):
		return fmt.Errorf("the %s was made with other parameters%s", refName, again)
	case !slices.Equal(rec.Inputs, op.Inputs):
		return fmt.Errorf("files changed since the %s%s", refName, again)
	case rec.Target != targetDigest(op.Target):
		return fmt.Errorf("the cluster, or the kubeconfig entry for it, changed since the %s%s", refName, again)
	case rec.ToolSHA != op.Tool.SHA256:
		return fmt.Errorf("the %s binary changed since the %s%s", filepath.Base(op.Tool.Path), refName, again)
	}
	events, err := a.In.Audit.Read()
	if err != nil {
		return err
	}
	for _, e := range events {
		if e.Kind == "started" && e.Project == op.ProjectID && slices.Contains(e.Refs, ref) {
			return fmt.Errorf("this %s was already used: the cluster may have changed since%s", refName, again)
		}
	}
	text, err := a.artifacts().Get(rec.Output)
	if err != nil {
		return err
	}
	if len(text) > maxOutput {
		return errors.New("the stored output is too large")
	}
	p.output = &stepOutput{name: refName, text: string(text)}
	p.uses = []operation.KV{ref}
	op.Reviewed = []operation.KV{ref, {Name: refName + " text", Value: "sha256:" + rec.Output}}
	return nil
}
