package approver

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/execution"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/project"
)

type outcome struct {
	refs    []operation.KV
	written []string
}

func (a *Approver) execute(p *prepared) (outcome, error) {
	out := outcome{refs: []operation.KV{}, written: []string{}}
	op := p.op
	switch op.Name {
	case catalog.FileChange:
		written, err := changeset.Apply(op.Root, p.changes)
		out.written = append(out.written, written...)
		return out, err
	case catalog.ProjectRegister:
		return out, a.In.Projects.Save(&project.Project{ID: op.ProjectID, Name: op.ProjectName, Root: op.Root,
			Environments: []project.Environment{}, Deny: []string{}})
	case catalog.ProjectTarget:
		env, err := targetFromParams(op.Params)
		if err != nil {
			return out, err
		}
		p.project.SetEnv(env)
		return out, a.In.Projects.Save(p.project)
	}

	plan := a.planPath(p.req)
	if op.Name == "terraform.plan" {
		if err := os.Remove(plan); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return out, err
		}
		defer os.Remove(plan) // gone after Adopt; removes a rejected plan
	}
	if op.Name == "docker.build" && a.Protected {
		dir := a.buildxPath(p.req)
		if err := os.RemoveAll(dir); err != nil {
			return out, err
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			return out, err
		}
		defer os.RemoveAll(dir)
	}
	if p.ansibleHome != "" {
		if err := os.RemoveAll(p.ansibleHome); err != nil {
			return out, err
		}
		if err := os.Mkdir(p.ansibleHome, 0o700); err != nil {
			return out, err
		}
		defer os.RemoveAll(p.ansibleHome)
		if _, err := execution.MakeAnsibleHome(p.ansibleHome); err != nil {
			return out, err
		}
	}
	capture := op.Name == "ansible.check" || op.Name == "terraform.show_plan" || op.Name == "kubernetes.diff" || op.Name == "helm.template"
	stdout, err := execution.Run(op.Argv[0], op.Argv[1:], op.WorkDir, p.env, capture, a.Stdout, a.Stderr)
	// kubectl diff ends with 1 when there are differences, and with more when it
	// failed. Without a difference to show, 1 is a failure too.
	if exit := (*exec.ExitError)(nil); op.Name == "kubernetes.diff" && errors.As(err, &exit) && exit.ExitCode() == 1 && len(stdout) > 0 {
		err = nil
	}
	if err != nil {
		if op.Name == "ansible.check" {
			// What failed is in the output, next to the task it belongs to.
			var shown strings.Builder
			indent(&shown, string(stdout))
			fmt.Fprint(a.Stdout, shown.String())
		}
		return out, err
	}

	store := a.artifacts()
	v := func(n string) string { return catalog.Value(op.Params, n) }
	ref := func(name, sha string) { out.refs = append(out.refs, operation.KV{Name: name, Value: sha}) }
	switch op.Name {
	case "terraform.plan":
		after, _, err := execution.Tree(op.Root, ".", execution.TerraformSkip(v("directory")))
		if err != nil {
			return out, err
		}
		if after != op.Inputs[0].SHA256 {
			return out, errors.New("project files changed while planning; the plan was discarded")
		}
		// The digest does not cover these folders, so check them again too.
		if err := execution.CheckSkipped(op.Root, execution.TerraformSkip(v("directory"))); err != nil {
			return out, fmt.Errorf("the plan was discarded: %w", err)
		}
		sha, err := store.Adopt(plan)
		if err != nil {
			return out, err
		}
		info, err := store.PutJSON(planInfo{Project: op.ProjectID, Environment: op.Environment, Directory: v("directory"),
			Tree: after, Target: targetDigest(op.Target), ToolSHA: op.Tool.SHA256, Plan: sha})
		if err != nil {
			return out, err
		}
		ref("plan", sha)
		ref("info", info)
	case "terraform.show_plan":
		summary, err := execution.Summarize(stdout)
		if err != nil {
			return out, err
		}
		var info planInfo
		if err := store.GetJSON(v("info"), &info); err != nil {
			return out, err
		}
		sha, err := store.PutJSON(summaryRecord{Plan: v("plan"), Info: v("info"), Project: op.ProjectID,
			Environment: info.Environment, Summary: summary})
		if err != nil {
			return out, err
		}
		fmt.Fprint(a.Stdout, "\nplan summary: "+summary.String())
		ref("plan", v("plan"))
		ref("summary", sha)
	case "kubernetes.diff":
		err := a.keepOutput(p, []byte(execution.HideAppliedSecrets(string(stdout))), "diff", ref)
		return out, err
	case "ansible.check":
		err := a.keepOutput(p, stdout, "check", ref)
		if err == nil && len(execution.ReadRecap(string(stdout))) == 0 {
			out.refs, err = out.refs[:0], errors.New("the playbook matches no host of the inventory, so nothing was checked")
		}
		return out, err
	case "helm.template":
		err := a.keepOutput(p, stdout, "manifest", ref)
		return out, err
	case "docker.build":
		id, err := a.imageID(p, v("tag"))
		if err != nil {
			return out, err
		}
		sha, err := store.PutJSON(buildRecord{Project: op.ProjectID, Environment: op.Environment, Tag: v("tag"), ImageID: id,
			Context: op.Inputs[1].SHA256, Dockerfile: op.Inputs[0].SHA256,
			Daemon: operation.Digest([]byte(catalog.Value(op.Target.Vars, "DOCKER_HOST")))})
		if err != nil {
			return out, err
		}
		fmt.Fprintf(a.Stdout, "image: %s@%s\n", repository(v("tag")), id)
		ref("build", sha)
	}
	return out, nil
}
