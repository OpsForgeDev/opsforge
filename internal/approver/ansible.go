package approver

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/execution"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/project"
)

// maxNamed files are named in one warning.
const maxNamed = 10

func named(list []string) string {
	if len(list) > maxNamed {
		return strings.Join(list[:maxNamed], ", ") + fmt.Sprintf(" and %d more", len(list)-maxNamed)
	}
	return strings.Join(list, ", ")
}

// buildAnsible binds a playbook run: the whole project, the code of Ansible and the
// confirmed hosts that the inventory must still lead to (S6).
func (a *Approver) buildAnsible(p *prepared, root, tool, childPath string, fixed []operation.KV) error {
	op := p.op
	op.WorkDir = root
	warn := func(format string, args ...any) { op.Warnings = append(op.Warnings, fmt.Sprintf(format, args...)) }
	v := func(n string) string { return catalog.Value(op.Target.Vars, n) }
	fix := "opsforge project target " + op.ProjectName + " " + op.Environment
	for _, n := range project.AnsibleVars {
		if v(n) == "" {
			return fmt.Errorf("set a confirmed %s for %s first: %s", n, op.Environment, fix)
		}
	}
	if filepath.Base(tool) != execution.AnsibleTool {
		return fmt.Errorf("%s is a link to %s, which decides by its name what it does", execution.AnsibleTool, tool)
	}
	if a.Protected {
		// Before Ansible is started for anything.
		if err := execution.CheckAnsible(tool, a.Trust.Check); err != nil {
			return fmt.Errorf("protected mode does not run this Ansible: %w. %s", err, execution.ProtectAnsible)
		}
		fixed = append(fixed, operation.KV{Name: "PYTHONNOUSERSITE", Value: "1"})
	}
	if a.Host.SSHAgent != "" {
		fixed = append(fixed, operation.KV{Name: "SSH_AUTH_SOCK", Value: a.Host.SSHAgent})
	}

	// For reading, a folder of its own: two reviews can be prepared at once.
	home, err := os.MkdirTemp(a.In.Dir.Path("tmp"), "ansible-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	vars, err := execution.MakeAnsibleHome(home)
	if err != nil {
		return err
	}
	host := a.Host
	env := execution.Env(host, childPath, append(vars, fixed...))
	if op.Tool, err = execution.Identify(execution.AnsibleTool, tool, env); err != nil {
		return err
	}
	ansible, err := execution.ReadAnsible(tool, env, home)
	if err != nil {
		return err
	}

	if a.Protected {
		if err := ansible.Check(a.Trust.Check); err != nil {
			return fmt.Errorf("protected mode does not run this Ansible: %w. %s", err, execution.ProtectAnsible)
		}
	}

	inventory, playbook := v(project.AnsibleInventory), catalog.Value(op.Params, "playbook")
	for _, f := range []string{inventory, playbook} {
		if err := noLinks(root, f); err != nil {
			return err
		}
		if _, err := fileInput(root, f); err != nil {
			return err
		}
	}
	// Roles, variables, templates and plugins can be anywhere in the project.
	tree, err := treeInput(root, ".", func(p string, dir bool) bool { return dir && p == ".git" })
	if err != nil {
		return err
	}
	code, err := ansible.Inputs()
	if err != nil {
		return err
	}
	op.Inputs = append([]operation.Input{tree}, code...)

	hosts, err := execution.ReadInventory(tool, env, filepath.Join(root, inventory), home)
	if err != nil {
		return err
	}
	if hosts.String() != v(project.AnsibleHosts) {
		return fmt.Errorf("the inventory %s now leads to %s, and you confirmed %s. If that is right: %s", inventory, hosts, v(project.AnsibleHosts), fix)
	}
	if len(hosts.SSH) > 0 {
		warn("the inventory changes how ssh connects: %s", strings.Join(hosts.SSH, ", "))
	}

	notes, err := execution.ReadPlaybooks(root, inventory)
	if err != nil {
		return err
	}
	if len(notes.Elsewhere) > 0 {
		warn("may act on other machines than the confirmed hosts, or reach them another way: %s", named(notes.Elsewhere))
	}
	if len(notes.InCheck) > 0 {
		warn("runs for real, also in a check: %s", named(notes.InCheck))
	}
	if len(notes.Code) > 0 {
		warn("the project holds Python that Ansible can run on this machine, also in a check: %s", named(notes.Code))
	}
	if len(notes.Git) > 0 {
		warn("names a path in .git. Files in the project's .git are not covered by the approval, and a change there after this review is not noticed: %s", named(notes.Git))
	}
	if notes.Config {
		warn("the project's ansible.cfg is not used")
	}

	if step, ok := steps[op.Name]; ok {
		if err := a.bindStep(p, step); err != nil {
			return err
		}
		skipped := 0
		for _, r := range execution.ReadRecap(p.output.text) {
			skipped += r.Skipped
		}
		if skipped > 0 {
			warn("the check skipped %d tasks, so it does not show what they do: commands, and tasks whose condition was not met", skipped)
		}
	}

	p.ansibleHome = a.In.Dir.Path("tmp", op.RequestID+".ansible")
	p.env = execution.Env(host, childPath, append(execution.AnsibleHome(p.ansibleHome), fixed...))
	op.Env = execution.EnvDigests(p.env)
	args, err := catalog.Argv(op.Name, op.Params, "", op.Target.Vars)
	op.Argv = append([]string{op.Tool.Path}, args...)
	return err
}

// summarizeCheck repeats the counts of a check next to the question.
func summarizeCheck(b *strings.Builder, text string) {
	recap := execution.ReadRecap(text)
	for i, r := range recap {
		if i == maxDestroyed {
			fmt.Fprintf(b, "  and %d more hosts, shown above\n", len(recap)-i)
			return
		}
		fmt.Fprintf(b, "  check of %s: %d to change, %d skipped\n", operation.Escape(r.Host), r.Changed, r.Skipped)
	}
}
