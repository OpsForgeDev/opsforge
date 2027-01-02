package approver

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/catalog"
	"github.com/OpsForgeDev/opsforge/internal/changeset"
	"github.com/OpsForgeDev/opsforge/internal/execution"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/policy"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
)

// prepared is an operation with what is needed to run it.
type prepared struct {
	op        *operation.Operation
	bytes     []byte
	req       *request.Request
	project   *project.Project
	env       []string // child environment
	changes   []changeset.File
	originals []string
	summary   *execution.Summary
	output    *stepOutput    // what the earlier step showed
	uses      []operation.KV // references this run uses up
	// ansibleHome is the folder that one run of Ansible has for its home.
	ansibleHome string
}

// planInfo records what a plan was made from.
type planInfo struct {
	Project     string `json:"project"`
	Environment string `json:"environment"`
	Directory   string `json:"directory"`
	Tree        string `json:"tree"`
	Target      string `json:"target"`
	ToolSHA     string `json:"tool_sha256"`
	Plan        string `json:"plan"`
}

type summaryRecord struct {
	Plan        string            `json:"plan"`
	Info        string            `json:"info"`
	Project     string            `json:"project"`
	Environment string            `json:"environment"`
	Summary     execution.Summary `json:"summary"`
}

type buildRecord struct {
	Project     string `json:"project"`
	Environment string `json:"environment"`
	Tag         string `json:"tag"`
	ImageID     string `json:"image_id"`
	Context     string `json:"context"`
	Dockerfile  string `json:"dockerfile"`
	Daemon      string `json:"daemon"`
}

// build resolves the tool, files and target from current facts.
func (a *Approver) build(req *request.Request, nonce string, issued int64) (*prepared, error) {
	p := &prepared{req: req}
	op := &operation.Operation{
		Format: operation.FormatVersion, RequestID: req.ID, ProjectID: req.ProjectID, ProjectName: req.ProjectName,
		Environment: req.Environment, Name: req.Operation, Argv: []string{}, Params: req.Params,
		Inputs: []operation.Input{}, Env: []operation.KV{}, Reviewed: []operation.KV{}, Warnings: []string{},
		Nonce: nonce,
	}
	p.op = op
	if !a.Protected {
		op.Warnings = append(op.Warnings, unprotectedAlert)
	}
	var err error
	switch req.Operation {
	case catalog.ProjectRegister:
		err = a.buildRegister(p)
	case catalog.ProjectTarget:
		err = a.buildTarget(p)
	default:
		err = a.buildProject(p)
	}
	if err != nil {
		return nil, err
	}
	return p, p.stamp(issued)
}

// stamp sets when the approval starts and encodes the operation.
func (p *prepared) stamp(issued int64) (err error) {
	p.op.Issued, p.op.Expires = issued, issued+int64(operation.Lifetime.Seconds())
	p.bytes, err = p.op.Encode()
	return err
}

func (a *Approver) buildRegister(p *prepared) error {
	name, root, id := catalog.Value(p.req.Params, "name"), catalog.Value(p.req.Params, "root"), catalog.Value(p.req.Params, "project_id")
	if err := project.CheckName(name); err != nil {
		return err
	}
	if project.CheckName(id) != nil || id != p.req.ProjectID || name != p.req.ProjectName {
		return errors.New("the request is inconsistent")
	}
	real, err := project.ResolveRoot(root, a.In.Dir.Root)
	if err != nil || real != root {
		return errors.New("the folder moved or cannot be a project")
	}
	all, err := a.In.Projects.List()
	if err != nil {
		return err
	}
	for _, o := range all {
		if o.Name == name || o.Root == root || o.ID == id {
			return errors.New("already registered")
		}
	}
	p.op.Class, p.op.Root = 3, root
	return nil
}

func targetFromParams(params []operation.KV) (project.Environment, error) {
	e := project.Environment{Name: catalog.Value(params, "environment"), Confirmed: true, Vars: map[string]string{}}
	if err := project.CheckName(e.Name); err != nil {
		return e, err
	}
	var err error
	if e.Production, err = strconv.ParseBool(catalog.Value(params, "production")); err != nil {
		return e, errors.New("production must be true or false")
	}
	for _, kv := range params {
		if name, ok := strings.CutPrefix(kv.Name, "var."); ok {
			if err := project.CheckVar(name, kv.Value); err != nil {
				return e, err
			}
			e.Vars[name] = kv.Value
		} else if kv.Name == "places" {
			if err := project.CheckPlaces(kv.Value); err != nil {
				return e, err
			}
			e.Places = kv.Value
		} else if kv.Name != "environment" && kv.Name != "production" {
			return e, errors.New("unknown parameter")
		}
	}
	return e, nil
}

func (a *Approver) buildTarget(p *prepared) error {
	env, err := targetFromParams(p.req.Params)
	if err != nil {
		return err
	}
	proj, err := a.In.Projects.Get(p.req.ProjectID)
	if err != nil {
		return err
	}
	record, err := a.In.Dir.Read("projects", proj.ID+".json")
	if err != nil {
		return err
	}
	p.project = proj
	p.op.Class, p.op.Root, p.op.ProjectName, p.op.Environment = 3, proj.Root, proj.Name, env.Name
	p.op.Inputs = []operation.Input{{Path: "project record", SHA256: operation.Digest(record), Files: 1}}
	p.op.Target = &operation.Target{Production: env.Production, Confirmed: true, Vars: []operation.KV{}}
	if env.Production {
		return nil
	}
	places, err := execution.FindPlaces(proj.Root, a.Host.Home, env.Vars["AWS_PROFILE"])
	switch {
	case env.Places == "" && err != nil:
		return nil // every step finds this again, and stops
	case err != nil:
		return err
	case env.Places != "" && env.Places != places.Digest():
		return errors.New("the places changed since you confirmed them; set the target again")
	}
	listPlaces(p.op, places)
	if env.Places == "" && places.Digest() != "" {
		p.op.Warnings = append(p.op.Warnings, "these places are not confirmed: Terraform steps of "+env.Name+" are treated as production")
	}
	return nil
}

func listPlaces(op *operation.Operation, places execution.Places) {
	for _, s := range places.List() {
		op.Target.Vars = append(op.Target.Vars, operation.KV{Name: "place", Value: s})
	}
}

// bindPlaces adds where the configuration may act to the target of a step. A
// place that no person confirmed for this environment is production (S6).
func (a *Approver) bindPlaces(p *prepared, root string) error {
	op := p.op
	places, err := execution.FindPlaces(root, a.Host.Home, catalog.Value(op.Target.Vars, "AWS_PROFILE"))
	if err != nil {
		return err
	}
	fix := "opsforge project target " + op.ProjectName + " " + op.Environment
	if places.Unset {
		return fmt.Errorf("the configuration uses AWS and nothing says which account: no AWS_PROFILE is set for %s, and ~/.aws/config has no default profile. Set it with: %s", op.Environment, fix)
	}
	listPlaces(op, places)
	if e, _ := p.project.Env(op.Environment); !op.Target.Production && places.Digest() != e.Places {
		op.Target.Production = true
		op.Warnings = append(op.Warnings, "treated as PRODUCTION: you have not confirmed these places for "+op.Environment+". If they are right: "+fix)
	}
	return nil
}

func (a *Approver) buildProject(p *prepared) error {
	req, op := p.req, p.op
	proj, err := a.In.Projects.Get(req.ProjectID)
	if err != nil {
		return errors.New("the project is no longer registered")
	}
	p.project, op.ProjectName, op.Root = proj, proj.Name, proj.Root
	root, err := project.ResolveRoot(proj.Root, a.In.Dir.Root)
	if err != nil || root != proj.Root {
		return errors.New("the project folder moved or is missing")
	}

	if req.Operation == catalog.FileChange {
		op.Class, op.WorkDir = 3, root
		p.changes = req.Changes
		in := make([]changeset.Input, len(p.changes))
		for i, f := range p.changes {
			in[i] = changeset.Input{Path: f.Path, Content: f.Content}
		}
		if err := changeset.Validate(in); err != nil {
			return err
		}
		if p.originals, err = changeset.Originals(root, p.changes); err != nil {
			return err
		}
		for _, f := range p.changes {
			op.Inputs = append(op.Inputs, operation.Input{Path: f.Path, Before: f.Original, SHA256: operation.Digest([]byte(f.Content)), Files: 1})
			if changeset.Flagged(f.Path) && !f.Unchanged() {
				op.Warnings = append(op.Warnings, f.Path+" changes how assistants or CI behave")
			}
		}
		return nil
	}

	spec, ok := catalog.Lookup(req.Operation)
	if !ok {
		return policy.ErrDenied
	}
	params := map[string]string{}
	for _, kv := range req.Params {
		if _, dup := params[kv.Name]; dup {
			return errors.New("repeated parameter")
		}
		params[kv.Name] = kv.Value
	}
	if op.Params, err = spec.Check(params, nil); err != nil {
		return err
	}
	if err := policy.Check(proj, spec, req.Environment); err != nil {
		return err
	}
	op.Class = spec.Class

	var vars []operation.KV
	if spec.Target != "" {
		e, _ := proj.Env(req.Environment)
		op.Target = &operation.Target{Production: e.IsProduction(), Confirmed: e.Confirmed, Vars: []operation.KV{}}
		names := project.TerraformVars
		switch spec.Target {
		case "docker":
			names = project.DockerVars
		case "kubernetes":
			names = project.KubernetesVars
		case "ansible":
			names = project.AnsibleVars
		}
		// Only facts a person confirmed reach the child.
		if e.Confirmed {
			for _, n := range append(slices.Clone(names), project.RegistryVar) {
				v, ok := e.Vars[n]
				if !ok || n == project.RegistryVar && req.Operation != "docker.push" {
					continue
				}
				if err := project.CheckVar(n, v); err != nil {
					return fmt.Errorf("the saved target of %s is not valid: %w; fix it with: opsforge project target %s %s", e.Name, err, proj.Name, e.Name)
				}
				op.Target.Vars = append(op.Target.Vars, operation.KV{Name: n, Value: v})
				if n != project.RegistryVar && spec.Target != "kubernetes" && spec.Target != "ansible" {
					vars = append(vars, operation.KV{Name: n, Value: v})
				}
			}
		}
		if spec.Target == "docker" && catalog.Value(vars, "DOCKER_HOST") == "" {
			return fmt.Errorf("set a confirmed DOCKER_HOST for %s first: opsforge project target %s %s", e.Name, proj.Name, e.Name)
		}
	}

	safe := execution.SafePath(a.Host.Path, root, a.In.Dir.Root)
	tool, err := execution.Find(spec.Tool, safe, root, a.In.Dir.Root)
	if err != nil {
		return err
	}
	if err := a.Trust.Check(tool); err != nil {
		if a.Protected {
			return fmt.Errorf("%s can be changed without root, so protected mode does not run it: %v. %s", tool, err,
				execution.HowToProtect(spec.Tool, tool, safe, a.Trust.Check))
		}
		op.Warnings = append(op.Warnings, tool+" can be changed without root")
	}
	host, childPath := a.Host.For(spec.Tool, safe, a.Protected)
	fixed := execution.Fixed(spec.Tool)
	if spec.Tool == "docker" && a.Protected {
		// Before docker is started for anything.
		if err := execution.CheckDockerHome(host.Home, a.Trust.Check); err != nil {
			return err
		}
		if err := execution.CheckPlugins(host.DockerPlugins, a.Trust.Check); err != nil {
			switch req.Operation {
			case "docker.compose_config":
				return fmt.Errorf("protected mode cannot use the Compose plugin: %w", err)
			case "docker.build":
				// The legacy builder is part of docker: it looks for no plugin.
				fixed = append(fixed, operation.KV{Name: "DOCKER_BUILDKIT", Value: "0"})
				op.Warnings = append(op.Warnings, "uses Docker's legacy builder and no plugin: "+err.Error())
			}
		}
		if execution.RemoteBySSH(catalog.Value(vars, "DOCKER_HOST")) {
			return errors.New("protected mode does not use a DOCKER_HOST with ssh://: ssh runs what your ~/.ssh/config names")
		}
		fixed = append(fixed, operation.KV{Name: "DOCKER_CONFIG", Value: host.Home}, operation.KV{Name: "BUILDX_CONFIG", Value: a.buildxPath(req)},
			operation.KV{Name: "BUILDX_GIT_INFO", Value: "false"})
	}
	if spec.Tool == execution.AnsibleTool {
		return a.buildAnsible(p, root, tool, childPath, fixed)
	}
	if op.Tool, err = execution.Identify(spec.Tool, tool, execution.Env(host, childPath, fixed)); err != nil {
		return err
	}
	p.env = execution.Env(host, childPath, append(fixed, vars...))
	op.Env = execution.EnvDigests(p.env)

	switch spec.Domain() {
	case "terraform":
		return a.buildTerraform(p, root)
	case "kubernetes", "helm":
		return a.buildCluster(p, root, safe)
	}
	return a.buildDocker(p, root)
}

func targetDigest(t *operation.Target) string {
	var b strings.Builder
	if t != nil {
		for _, kv := range t.Vars {
			fmt.Fprintf(&b, "%q=%q\n", kv.Name, kv.Value)
		}
	}
	return operation.Digest([]byte(b.String()))
}

// reviewed requires that a successful, audited step produced these references.
func (a *Approver) reviewed(projectID, opName string, refs ...operation.KV) error {
	events, err := a.In.Audit.Read()
	if err != nil {
		return err
	}
	for _, e := range events {
		if e.Kind == "applied" && e.Project == projectID && e.Operation == opName &&
			!slices.ContainsFunc(refs, func(r operation.KV) bool { return !slices.Contains(e.Refs, r) }) {
			return nil
		}
	}
	return fmt.Errorf("no reviewed %s step produced this reference", opName)
}

func (a *Approver) planPath(req *request.Request) string {
	return a.In.Dir.Path("tmp", req.ID+".tfplan")
}

// buildxPath is where buildx keeps its state during one protected build.
func (a *Approver) buildxPath(req *request.Request) string {
	return a.In.Dir.Path("tmp", req.ID+".buildx")
}

func treeInput(root, rel string, skip func(string, bool) bool) (operation.Input, error) {
	sum, n, err := execution.Tree(root, rel, skip)
	return operation.Input{Path: rel + "/", SHA256: sum, Files: n}, err
}

func (a *Approver) buildTerraform(p *prepared, root string) error {
	req, op := p.req, p.op
	v := func(n string) string { return catalog.Value(op.Params, n) }
	dir := v("directory")
	real, err := filepath.EvalSymlinks(filepath.Join(root, dir))
	if err != nil || real != filepath.Join(root, dir) {
		return errors.New("the directory is missing or goes through a link")
	}
	op.WorkDir = real
	// The whole project, so local modules outside the directory are bound too.
	tree, err := treeInput(root, ".", execution.TerraformSkip(dir))
	if err != nil {
		return err
	}
	op.Inputs = []operation.Input{tree}
	if err := execution.CheckSkipped(root, execution.TerraformSkip(dir)); err != nil {
		return err
	}
	runs, err := execution.ProvisionerFiles(root)
	if err != nil {
		return err
	}
	if len(runs) > 0 {
		op.Warnings = append(op.Warnings, "apply may run commands: provisioner blocks in "+strings.Join(runs, ", "))
	}
	if runs, err = execution.ExternalDataFiles(root); err != nil {
		return err
	}
	if len(runs) > 0 {
		op.Warnings = append(op.Warnings, "plan and apply may run programs: external data sources in "+strings.Join(runs, ", "))
	}
	if op.Target != nil {
		if err := a.bindPlaces(p, root); err != nil {
			return err
		}
	} else if runs, err = execution.OwnTarget(root); err != nil {
		return err
	} else if len(runs) > 0 {
		op.Warnings = append(op.Warnings, "the configuration may choose its own account or place, which the target and the production banner do not reflect: "+strings.Join(runs, "; "))
	}

	var planPath string
	store := a.artifacts()
	switch req.Operation {
	case "terraform.plan":
		planPath = a.planPath(req)
	case "terraform.show_plan":
		var info planInfo
		refs := []operation.KV{{Name: "plan", Value: v("plan")}, {Name: "info", Value: v("info")}}
		if err := a.reviewed(op.ProjectID, "terraform.plan", refs...); err != nil {
			return err
		}
		if err := store.GetJSON(v("info"), &info); err != nil {
			return err
		}
		if info.Project != op.ProjectID || info.Directory != dir || info.Plan != v("plan") {
			return errors.New("the plan belongs to another project or directory")
		}
		if planPath, err = store.Path(v("plan")); err != nil {
			return err
		}
		op.Reviewed = refs
	case "terraform.apply":
		var sum summaryRecord
		if err := a.reviewed(op.ProjectID, "terraform.show_plan",
			operation.KV{Name: "plan", Value: v("plan")}, operation.KV{Name: "summary", Value: v("summary")}); err != nil {
			return err
		}
		if err := store.GetJSON(v("summary"), &sum); err != nil {
			return err
		}
		var info planInfo
		if err := store.GetJSON(sum.Info, &info); err != nil {
			return err
		}
		switch {
		case sum.Plan != v("plan") || info.Plan != v("plan"):
			return errors.New("the summary is for another plan")
		case info.Project != op.ProjectID || info.Directory != dir:
			return errors.New("the plan belongs to another project or directory")
		case info.Environment != req.Environment:
			return errors.New("the plan was made for another environment")
		case info.Tree != tree.SHA256:
			return errors.New("project files changed since the plan; plan again")
		case info.Target != targetDigest(op.Target):
			return errors.New("the target changed since the plan; plan again")
		case info.ToolSHA != op.Tool.SHA256:
			return errors.New("the terraform binary changed since the plan; plan again")
		}
		if planPath, err = store.Path(v("plan")); err != nil {
			return err
		}
		p.summary = &sum.Summary
		c := sum.Summary.Counts
		op.Reviewed = []operation.KV{{Name: "plan", Value: v("plan")}, {Name: "summary", Value: v("summary")},
			{Name: "changes", Value: fmt.Sprintf("create %d, update %d, delete %d, replace %d", c.Create, c.Update, c.Delete, c.Replace)}}
		op.Warnings = append(op.Warnings, summaryWarnings(sum.Summary)...)
		if c.Delete+c.Replace > 0 {
			op.Warnings = append(op.Warnings, fmt.Sprintf("this plan DELETES %d and REPLACES %d resources", c.Delete, c.Replace))
		}
	}
	args, err := catalog.Argv(req.Operation, op.Params, planPath, nil)
	op.Argv = append([]string{op.Tool.Path}, args...)
	return err
}

func fileInput(root, rel string) (operation.Input, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return operation.Input{}, err
	}
	defer r.Close()
	fi, err := r.Lstat(rel)
	if err != nil || !fi.Mode().IsRegular() {
		return operation.Input{}, fmt.Errorf("%s must be a regular file in the project", rel)
	}
	data, err := r.ReadFile(rel)
	return operation.Input{Path: rel, SHA256: operation.Digest(data), Files: 1}, err
}

// repository strips the tag from name:tag.
func repository(tag string) string {
	if i := strings.LastIndex(tag, ":"); i > strings.LastIndex(tag, "/") {
		return tag[:i]
	}
	return tag
}

func registryOf(ref string) string {
	first, _, ok := strings.Cut(ref, "/")
	if ok && (strings.ContainsAny(first, ".:") || first == "localhost") {
		return first
	}
	return "docker.io"
}

func (a *Approver) imageID(p *prepared, tag string) (string, error) {
	out, err := execution.Output(p.op.Tool.Path, []string{"image", "inspect", "--format", "{{.Id}}", tag}, p.op.Root, p.env)
	id := strings.TrimSpace(string(out))
	if err != nil || !strings.HasPrefix(id, "sha256:") {
		return "", errors.New("the image is not on this daemon")
	}
	return id, nil
}

// buildRecords returns the successful builds of a project, newest first.
func (a *Approver) buildRecords(projectID string) (map[string]buildRecord, []string, error) {
	events, err := a.In.Audit.Read()
	if err != nil {
		return nil, nil, err
	}
	records, order := map[string]buildRecord{}, []string{}
	for _, e := range slices.Backward(events) {
		ref := catalog.Value(e.Refs, "build")
		if e.Kind != "applied" || e.Project != projectID || e.Operation != "docker.build" || ref == "" {
			continue
		}
		var b buildRecord
		if err := a.artifacts().GetJSON(ref, &b); err != nil {
			return nil, nil, err
		}
		records[ref] = b
		order = append(order, ref)
	}
	return records, order, nil
}

func (a *Approver) buildDocker(p *prepared, root string) error {
	req, op := p.req, p.op
	v := func(n string) string { return catalog.Value(op.Params, n) }
	op.WorkDir = root
	daemon := ""
	if op.Target != nil {
		daemon = operation.Digest([]byte(catalog.Value(op.Target.Vars, "DOCKER_HOST")))
	}
	switch req.Operation {
	case "docker.compose_config":
		in, err := fileInput(root, v("file"))
		if err != nil {
			return err
		}
		op.Inputs = []operation.Input{in}
		// Compose reads .env from the project directory.
		envFile := filepath.Join(filepath.Dir(v("file")), ".env")
		if in, err := fileInput(root, envFile); err == nil {
			op.Inputs = append(op.Inputs, in)
		} else if _, serr := os.Lstat(filepath.Join(root, envFile)); !errors.Is(serr, fs.ErrNotExist) {
			return err
		}
	case "docker.build":
		file, err := fileInput(root, v("file"))
		if err != nil {
			return err
		}
		context, err := treeInput(root, v("context"), nil)
		if err != nil {
			return fmt.Errorf("build context: %w", err)
		}
		op.Inputs = []operation.Input{file, context}
		// A protected build gets an empty folder in place of the person's builders.
		if !a.Protected {
			if err := a.checkBuilder(p); err != nil {
				return err
			}
		}
	case "docker.run", "docker.push":
		records, order, err := a.buildRecords(op.ProjectID)
		if err != nil {
			return err
		}
		ref := v("build")
		if req.Operation == "docker.run" {
			name, id, _ := strings.Cut(v("image"), "@")
			for _, r := range order {
				if records[r].ImageID == id && repository(records[r].Tag) == name && records[r].Daemon == daemon {
					ref = r
					break
				}
			}
		}
		b, ok := records[ref]
		if !ok {
			return errors.New("no reviewed build produced this image on this daemon")
		}
		if b.Daemon != daemon {
			return errors.New("the image was built on another daemon")
		}
		if req.Operation == "docker.push" {
			if b.Tag != v("image") {
				return errors.New("the build reference is for another tag")
			}
			if reg := catalog.Value(op.Target.Vars, project.RegistryVar); reg == "" || registryOf(v("image")) != reg {
				return fmt.Errorf("the image's registry %s is not the confirmed REGISTRY of this environment", registryOf(v("image")))
			}
		}
		check := b.Tag
		if req.Operation == "docker.run" {
			check = b.ImageID // what runs; see catalog.Argv
		}
		id, err := a.imageID(p, check)
		if err != nil {
			return err
		}
		if id != b.ImageID {
			return errors.New("the image changed since it was built")
		}
		op.Reviewed = []operation.KV{{Name: "build", Value: ref}, {Name: "image id", Value: b.ImageID}}
	}
	args, err := catalog.Argv(req.Operation, op.Params, "", nil)
	op.Argv = append([]string{op.Tool.Path}, args...)
	return err
}

// checkBuilder keeps the build context on the confirmed daemon. The builder
// "default" is the daemon's own, unless a file in the home folder says otherwise.
func (a *Approver) checkBuilder(p *prepared) error {
	if _, err := execution.Output(p.op.Tool.Path, []string{"buildx", "version"}, p.op.Root, p.env); err != nil {
		return nil // no plugin: the classic builder uses DOCKER_HOST
	}
	out, err := execution.Output(p.op.Tool.Path, []string{"buildx", "inspect"}, p.op.Root, p.env)
	if err != nil {
		return errors.New("cannot read the buildx builder named default")
	}
	for _, line := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && k == "Driver" {
			if strings.TrimSpace(v) == "docker" {
				return nil
			}
			break
		}
	}
	return errors.New("the buildx builder named default is not the daemon's own (driver docker): a file instances/default in your buildx folder replaces it")
}

// summaryWarnings says what apply runs, from the reviewed plan.
func summaryWarnings(s execution.Summary) []string {
	var out []string
	if n := len(s.Provisioners); n > 0 {
		out = append(out, fmt.Sprintf("apply runs commands: %d provisioner(s)", n))
	}
	if n := len(s.Externals); n > 0 {
		out = append(out, fmt.Sprintf("apply runs programs: %d external data source(s)", n))
	}
	return out
}
