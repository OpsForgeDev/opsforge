// Command opsforge is the console, the approver, the MCP server and the setup
// commands. There is no option that approves without a person.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/OpsForgeDev/opsforge/internal/agent"
	"github.com/OpsForgeDev/opsforge/internal/approval"
	"github.com/OpsForgeDev/opsforge/internal/approver"
	"github.com/OpsForgeDev/opsforge/internal/buildinfo"
	"github.com/OpsForgeDev/opsforge/internal/console"
	"github.com/OpsForgeDev/opsforge/internal/execution"
	"github.com/OpsForgeDev/opsforge/internal/intake"
	"github.com/OpsForgeDev/opsforge/internal/mcp"
	"github.com/OpsForgeDev/opsforge/internal/operation"
	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/signing"
	"github.com/OpsForgeDev/opsforge/internal/state"
	"github.com/OpsForgeDev/opsforge/internal/trust"
	"github.com/OpsForgeDev/opsforge/sdk"
)

const usage = `opsforge                         open the console
opsforge init                    register this folder
opsforge approve <id>            review and approve one request
opsforge approver create         make an approver key
opsforge approver enroll <id>    trust it (needs sudo; no id on Linux)
opsforge approver remove <id>    stop trusting it (needs sudo)
opsforge approver list
opsforge project list
opsforge project target <project> <environment>
opsforge mcp serve               MCP server for your assistant (stdio)
opsforge agent install|remove
opsforge audit verify
opsforge doctor
opsforge version
`

var errUsage = errors.New("usage")

func main() {
	err := run(os.Args[1:])
	switch {
	case errors.Is(err, errUsage):
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	case err != nil:
		report(os.Stderr, err)
		os.Exit(1)
	}
}

// lines is an error whose line breaks are printed: the agent commands join one
// error for each assistant.
type lines struct{ error }

// perLine marks an error as one; nil stays nil.
func perLine(err error) error {
	if err == nil {
		return nil
	}
	return lines{err}
}

// report prints an error, escaped. A line break in any other error is escaped
// too, so that a value in it cannot start a line of its own.
func report(w io.Writer, err error) {
	text := []string{err.Error()}
	if errors.As(err, new(lines)) {
		text = strings.Split(text[0], "\n")
	}
	for _, line := range text {
		fmt.Fprintln(w, "opsforge:", operation.Escape(line))
	}
}

// app is what every command needs.
type app struct {
	in        *intake.Intake
	self      string
	home      string
	protected bool

	// The person at the terminal. Set in setup and replaced only by tests:
	// no flag or variable reaches them.
	out      io.Writer
	ask      func(question string) (string, error)
	terminal func() error
	decide   func(id string) error
}

// setup locates OpsForge itself and opens the state directory.
func setup() (*app, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	root, err := state.DefaultRoot()
	if err != nil {
		return nil, err
	}
	d, err := state.Open(root)
	if err != nil {
		return nil, err
	}
	a := &app{in: intake.New(d), self: self, home: home, protected: trust.Policy{}.Check(self) == nil,
		out: os.Stdout, ask: ask, terminal: needTerminal}
	a.decide = a.approve
	return a, nil
}

func run(args []string) error {
	cmd := strings.Join(args, " ")
	if cmd == "version" {
		fmt.Println("opsforge", buildinfo.Version)
		return nil
	}
	if cmd == "help" || cmd == "--help" || cmd == "-h" {
		fmt.Print(usage)
		return nil
	}
	// Under sudo, HOME may be the user's: never leave root-owned files there.
	if os.Geteuid() == 0 {
		return errors.New("run opsforge as your own user, not as root")
	}
	a, err := setup()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0:
		return console.Run(sdk.New(a.in), !a.protected, a.self)
	case cmd == "init":
		return a.init()
	case len(args) == 2 && args[0] == "approve":
		return a.approve(args[1])
	case len(args) >= 2 && args[0] == "approver":
		return a.approver(args[1:])
	case cmd == "project list":
		return a.projects()
	case len(args) == 4 && args[0] == "project" && args[1] == "target":
		return a.target(args[2], args[3])
	case cmd == "mcp serve":
		// Claude Code and Copilot CLI start the server in the folder they were
		// started in. Without it no project is marked.
		dir, _ := os.Getwd()
		return (&mcp.Server{In: a.in, Version: buildinfo.Version, Dir: dir}).Serve(os.Stdin, os.Stdout)
	case cmd == "agent install":
		have, run, err := a.assistants()
		if err != nil {
			return err
		}
		return perLine(agent.Install(agent.Assistants(a.home, a.self), have, run, os.Stdout))
	case cmd == "agent remove":
		have, run, err := a.assistants()
		if err != nil {
			return err
		}
		return perLine(agent.Remove(agent.Assistants(a.home, a.self), have, run, os.Stdout))
	case cmd == "audit verify":
		events, err := a.in.Audit.Read()
		if err != nil {
			return err
		}
		fmt.Printf("audit log ok: %d events\n", len(events))
		return nil
	case cmd == "doctor":
		return a.doctor(os.Stdout)
	}
	return errUsage
}

func needTerminal() error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("this needs a person at a terminal")
	}
	return nil
}

var stdin = bufio.NewReader(os.Stdin)

// ask reads one line that answers the question. What was typed ahead is dropped
// before the question is shown, never after: an answer to it could be lost.
func ask(question string) (string, error) {
	if err := dropInput(); err != nil {
		return "", err
	}
	fmt.Print(question)
	stdin.Reset(os.Stdin)
	s, err := stdin.ReadString('\n')
	return strings.TrimSpace(s), err
}

// dropInput is replaced only by tests.
var dropInput = flushInput

func flushInput() error {
	fd := int(os.Stdin.Fd())
	if runtime.GOOS == "darwin" {
		// TIOCFLUSH takes a pointer to FREAD (1).
		return unix.IoctlSetPointerInt(fd, ioctlFlush, 1)
	}
	return unix.IoctlSetInt(fd, ioctlFlush, 0) // TCIFLUSH
}

type prompt struct{ app *app }

func (p prompt) Review(screen string) (approver.Decision, string, error) {
	size := func() (int, int) {
		w, h, err := term.GetSize(int(os.Stdout.Fd()))
		if err != nil {
			return 0, 0
		}
		return w, h
	}
	return review(screen, !p.app.protected, size, ask, os.Stdout)
}

func (a *app) helper() (string, error) {
	installed := filepath.Join("/usr/local/libexec", signing.HelperName)
	candidates := []string{installed}
	if !a.protected {
		dir := filepath.Dir(a.self)
		candidates = []string{filepath.Join(dir, signing.HelperName), filepath.Join(dir, "..", "libexec", signing.HelperName)}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err != nil {
			continue
		}
		if a.protected {
			if err := (trust.Policy{}).Check(c); err != nil {
				return "", fmt.Errorf("the helper is not protected: %w", err)
			}
		}
		return c, nil
	}
	return "", fmt.Errorf("%s is not installed", signing.HelperName)
}

func (a *app) manager() (signing.Manager, error) {
	m := signing.Manager{Dir: a.in.Dir, Path: approval.DefaultPath}
	if runtime.GOOS != "darwin" {
		return m, nil
	}
	var err error
	m.Helper, err = a.helper()
	return m, err
}

func (a *app) keys() ([]approval.Key, error) {
	return approval.Load(approval.DefaultPath, trust.Policy{})
}

func (a *app) signer() (signing.Signer, error) {
	switch runtime.GOOS {
	case "linux":
		return signing.Sudo{}, nil
	case "darwin":
		m, err := a.manager()
		if err != nil {
			return nil, err
		}
		blob, err := m.LocalBlob()
		if err != nil {
			return nil, err
		}
		return signing.Enclave{Helper: m.Helper, Blob: blob}, nil
	}
	return nil, errors.New("approval is supported on macOS and Linux only")
}

func (a *app) approve(id string) error {
	if err := needTerminal(); err != nil {
		return err
	}
	keys, err := a.keys()
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		return errors.New("no approver is enrolled: run `opsforge approver create`, then `opsforge approver enroll <id>`")
	}
	return (&approver.Approver{
		In: a.in, Signer: a.signer, Keys: a.keys, Protected: a.protected,
		Host: execution.Host{Path: os.Getenv("PATH"), Home: a.home, Docker: execution.DockerHome, DockerPlugins: execution.DockerPlugins,
			SSHAgent: os.Getenv("SSH_AUTH_SOCK")},
		UI: prompt{a}, Stdout: os.Stdout, Stderr: os.Stderr,
	}).Approve(id)
}

func (a *app) approver(args []string) error {
	if len(args) == 1 && args[0] == "list" {
		keys, err := a.keys()
		if err != nil {
			return err
		}
		for _, k := range keys {
			fmt.Println(k.ID)
		}
		if len(keys) == 0 {
			fmt.Println("no approver is enrolled")
		}
		return nil
	}
	if err := needTerminal(); err != nil {
		return err
	}
	m, err := a.manager()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 1 && args[0] == "create":
		id, err := m.Create()
		if err == nil && id != "" {
			fmt.Printf("created approver %s\nnow trust it: opsforge approver enroll %s\n", id, id)
		} else if err == nil {
			fmt.Println("now trust it: opsforge approver enroll")
		}
		return err
	case runtime.GOOS == "linux" && len(args) <= 2 && args[0] == "enroll":
		return m.Enroll("") // one key per user; the signer knows which
	case len(args) == 2 && args[0] == "enroll":
		return m.Enroll(args[1])
	case len(args) == 2 && args[0] == "remove":
		return m.Remove(args[1])
	}
	return errUsage
}

func (a *app) warnOverrides(root string) {
	for _, w := range agent.Overrides(root) {
		fmt.Fprintln(a.out, "WARNING:", w)
	}
}

func (a *app) init() error {
	if err := a.terminal(); err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	a.warnOverrides(cwd)
	name, err := a.registered(cwd)
	if err != nil {
		return err
	}
	if name == "" {
		if name, err = a.register(cwd); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(a.out, "this folder is already registered as %s\n", name)
	}
	return a.environments(name)
}

// environments adds environments until the person presses enter. One that is
// already set is changed only on request.
func (a *app) environments(projectName string) error {
	for {
		p, err := a.in.Projects.ByName(projectName)
		if err != nil {
			return err
		}
		if len(p.Environments) > 0 {
			fmt.Fprintln(a.out, "environments already set:")
			for _, e := range p.Environments {
				fmt.Fprintf(a.out, "  %s  %s\n", operation.Escape(e.Name), mark(e))
			}
		}
		env, err := a.ask("environment to add (name, or enter to finish): ")
		if err != nil || env == "" {
			return err
		}
		if err := project.CheckName(env); err != nil {
			fmt.Fprintln(a.out, err)
			continue
		}
		if _, set := p.Env(env); set {
			answer, err := a.ask(env + " is already set. Type edit to change it [no]: ")
			if err != nil {
				return err
			}
			if answer != "edit" {
				continue
			}
		}
		if err := a.target(projectName, env); err != nil {
			return err
		}
	}
}

func mark(e project.Environment) string {
	if e.IsProduction() {
		return "PRODUCTION"
	}
	return "not production"
}

// registered is the name of the project whose root is this folder, or "".
func (a *app) registered(dir string) (string, error) {
	projects, err := a.in.Projects.List()
	if err != nil {
		return "", err
	}
	// A folder that cannot be resolved is refused when it is proposed.
	real, err := project.ResolveRoot(dir, a.in.Dir.Root)
	if err != nil {
		return "", nil
	}
	for _, p := range projects {
		if p.Root == real {
			return p.Name, nil
		}
	}
	return "", nil
}

// register proposes the folder and returns the project name once approved.
func (a *app) register(cwd string) (string, error) {
	def := strings.ToLower(filepath.Base(cwd))
	name, err := a.ask(fmt.Sprintf("project name [%s]: ", operation.Escape(def)))
	if err != nil {
		return "", err
	}
	if name == "" {
		name = def
	}
	id, err := a.in.ProposeRegister("cli", name, cwd)
	if err != nil {
		return "", err
	}
	failed := a.decide(id)
	r, err := a.in.Requests.Get(id)
	if err != nil {
		return "", errors.Join(failed, err)
	}
	if r.Status != request.Applied {
		msg := fmt.Sprintf("the project is not registered: request %s is %s", id, r.Status)
		if r.Status == request.Pending {
			msg += " (review it with: opsforge approve " + id + ")"
		}
		if failed != nil {
			return "", fmt.Errorf("%s: %w", msg, failed)
		}
		return "", errors.New(msg)
	}
	if failed != nil {
		return "", failed
	}
	return name, nil
}

func (a *app) target(projectName, envName string) error {
	if err := a.terminal(); err != nil {
		return err
	}
	p, err := a.in.Projects.ByName(projectName)
	if errors.Is(err, state.ErrNotFound) {
		return fmt.Errorf("unknown project %s", projectName)
	}
	if err != nil {
		return err
	}
	if err := project.CheckName(envName); err != nil {
		return fmt.Errorf("environment %s: %w", envName, err)
	}
	current, _ := p.Env(envName)
	// Only "no" marks a target not production. Enter keeps what a person
	// confirmed; anything unconfirmed is production.
	question := "is this a production target? Type no to mark it as not production [yes]: "
	switch {
	case current.Confirmed && current.Production:
		question = "production target, now yes. Type no to mark it as not production; enter keeps it [yes]: "
	case current.Confirmed:
		question = "production target, now no. Type yes to mark it as production; enter keeps it [no]: "
	}
	answer, err := a.ask(question)
	if err != nil {
		return err
	}
	production := answer != "no"
	if answer == "" && current.Confirmed {
		production = current.Production
	}
	env := project.Environment{Name: envName, Production: production, Vars: map[string]string{}}
	var names []string
	fmt.Fprintln(a.out, "target variables; enter keeps the shown value, - removes it")
	aws, err := execution.ReadAWSConfig(a.home)
	if err != nil {
		return err
	}
	if len(aws) > 0 {
		fmt.Fprintf(a.out, "  profiles in ~/.aws/config: %s\n", operation.Escape(strings.Join(slices.Sorted(maps.Keys(aws)), ", ")))
	}
	var kube *execution.Kube
	for _, n := range project.AllVars() {
		v := current.Vars[n]
		if slices.Contains(project.KubernetesVars, n) {
			// Without a context the others say nothing.
			if n != project.KubeContext && env.Vars[project.KubeContext] == "" {
				continue
			}
			v = a.kubeOffer(n, v, env.Vars, &kube)
		}
		if n == project.AnsibleHosts {
			if env.Vars[project.AnsibleInventory] == "" {
				continue
			}
			v = a.hostsOffer(p.Root, env.Vars[project.AnsibleInventory], v)
		}
		if v == "" && !current.Confirmed {
			v = stored(aws, n, env.Vars["AWS_PROFILE"])
		}
		if v, err = a.variable(n, v); err != nil {
			return err
		}
		if v != "" {
			env.Vars[n] = v
			names = append(names, n)
		}
	}
	if !env.Production {
		if env.Places, err = a.places(p, env, current); err != nil {
			return err
		}
	}
	if current.Confirmed && current.Production == env.Production && current.Places == env.Places && maps.Equal(current.Vars, env.Vars) {
		fmt.Fprintf(a.out, "no change to %s: no request created\n", env.Name)
		return nil
	}
	id, err := a.in.ProposeTarget("cli", projectName, env, names)
	if err != nil {
		return err
	}
	return a.decide(id)
}

// kubeOffer shows what the kubeconfig holds and returns the value to offer for one
// variable. A context is never offered: the person types the one that is meant,
// and then accepts the server it leads to.
func (a *app) kubeOffer(name, current string, vars map[string]string, kube **execution.Kube) string {
	config := vars[project.KubeConfig]
	if config == "" {
		config = execution.DefaultKubeConfig(a.home)
	}
	note := func(err error) string {
		fmt.Fprintf(a.out, "  %s\n", operation.Escape(err.Error()))
		return current
	}
	switch name {
	case project.KubeContext:
		if _, err := os.Stat(config); err != nil {
			return current // nothing to list, and nothing to say
		}
		kubectl, env, err := a.kubectl()
		if err != nil {
			return current
		}
		names, err := execution.KubeContexts(kubectl, env, config)
		if err != nil {
			return note(err)
		}
		if len(names) > 0 {
			fmt.Fprintf(a.out, "  contexts in %s: %s\n", operation.Escape(config), operation.Escape(strings.Join(names, ", ")))
		}
	case project.KubeServer:
		kubectl, env, err := a.kubectl()
		if err != nil {
			return note(err)
		}
		k, err := execution.ReadKube(kubectl, env, config, vars[project.KubeContext])
		if err != nil {
			return note(err)
		}
		*kube = &k
		if current == "" {
			return k.Server
		}
		if current != k.Server {
			fmt.Fprintf(a.out, "  the context now leads to another server: %s\n", operation.Escape(k.Server))
		}
	case project.KubeNamespace:
		if current == "" && *kube != nil {
			if (*kube).Namespace != "" {
				return (*kube).Namespace
			}
			return "default"
		}
	}
	return current
}

// kubectl finds the kubectl that reads the kubeconfig, by the rules of any tool.
func (a *app) kubectl() (string, []string, error) {
	safe, exclude, err := a.searchPath()
	if err != nil {
		return "", nil, err
	}
	path, err := execution.Find("kubectl", safe, exclude...)
	if err != nil {
		return "", nil, err
	}
	if a.protected {
		if err := (trust.Policy{}).Check(path); err != nil {
			return "", nil, fmt.Errorf("%s can be changed without root, so protected mode does not run it", path)
		}
	}
	host, safe := execution.Host{Home: a.home}.For("kubectl", safe, a.protected)
	return path, execution.Env(host, safe, execution.Fixed("kubectl")), nil
}

// hostsOffer reads where the inventory leads, for the person to accept.
func (a *app) hostsOffer(root, inventory, current string) string {
	hosts, err := a.inventoryHosts(root, inventory)
	if err != nil {
		fmt.Fprintf(a.out, "  %s\n", operation.Escape(err.Error()))
		return current
	}
	if current != "" && current != hosts.String() {
		fmt.Fprintf(a.out, "  the inventory now leads to other hosts: %s\n", operation.Escape(hosts.String()))
	}
	if current == "" {
		return hosts.String()
	}
	return current
}

func (a *app) inventoryHosts(root, inventory string) (execution.Hosts, error) {
	safe, exclude, err := a.searchPath()
	if err != nil {
		return execution.Hosts{}, err
	}
	tool, err := execution.Find(execution.AnsibleTool, safe, exclude...)
	if err != nil {
		return execution.Hosts{}, err
	}
	env, home, done, err := a.ansible(tool, safe)
	if err != nil {
		return execution.Hosts{}, err
	}
	defer done()
	return execution.ReadInventory(tool, env, filepath.Join(root, inventory), home)
}

// ansible checks an Ansible by the rules of a step and returns an environment to
// ask it something, its empty home, and what removes that.
func (a *app) ansible(tool, safe string) (env []string, home string, done func(), err error) {
	fixed := execution.Fixed(execution.AnsibleTool)
	if a.protected {
		check := trust.Policy{}.Check
		if err := check(tool); err != nil {
			return nil, "", nil, fmt.Errorf("%s can be changed without root, so protected mode does not run it. %s", tool, execution.ProtectAnsible)
		}
		if err := execution.CheckAnsible(tool, check); err != nil {
			return nil, "", nil, fmt.Errorf("protected mode does not run this Ansible: %w. %s", err, execution.ProtectAnsible)
		}
		fixed = append(fixed, operation.KV{Name: "PYTHONNOUSERSITE", Value: "1"})
	}
	if home, err = os.MkdirTemp(a.in.Dir.Path("tmp"), "ansible-"); err != nil {
		return nil, "", nil, err
	}
	vars, err := execution.MakeAnsibleHome(home)
	if err != nil {
		os.RemoveAll(home)
		return nil, "", nil, err
	}
	host, path := execution.Host{Home: a.home}.For(execution.AnsibleTool, safe, a.protected)
	env = execution.Env(host, path, append(vars, fixed...))
	// An old one takes plugins from the real home folder, whatever it is told.
	found, err := execution.ReadAnsible(tool, env, home)
	if err == nil && a.protected {
		if err = found.Check(trust.Policy{}.Check); err != nil {
			err = fmt.Errorf("protected mode does not run this Ansible: %w. %s", err, execution.ProtectAnsible)
		}
	}
	if err != nil {
		os.RemoveAll(home)
		return nil, "", nil, err
	}
	return env, home, func() { os.RemoveAll(home) }, nil
}

// stored is the value that ~/.aws/config gives a variable that is not set yet, or
// "". The person still accepts or changes it.
func stored(aws execution.AWSConfig, name, profile string) string {
	v := ""
	switch _, ok := aws["default"]; {
	case name == "AWS_PROFILE" && ok:
		v = "default"
	case name == "AWS_REGION":
		v = aws[profile]["region"]
	}
	if v == "" || project.CheckVar(name, v) != nil {
		return ""
	}
	return v
}

// places asks whether what the configuration and ~/.aws/config name belongs to an
// environment that is not production. It returns the digest to save, or "".
func (a *app) places(p *project.Project, env, current project.Environment) (string, error) {
	found, err := execution.FindPlaces(p.Root, a.home, env.Vars["AWS_PROFILE"])
	if err != nil {
		return "", err
	}
	digest := found.Digest()
	if digest == "" || current.Confirmed && !current.Production && digest == current.Places {
		return digest, nil
	}
	fmt.Fprintln(a.out, "the Terraform configuration and ~/.aws/config name these places:")
	for _, s := range found.List() {
		fmt.Fprintf(a.out, "  %s\n", operation.Escape(s))
	}
	answer, err := a.ask(fmt.Sprintf("do all of them belong to %s, and is none of them production? Type yes to confirm [no]: ", env.Name))
	if err != nil {
		return "", err
	}
	if answer != "yes" {
		fmt.Fprintf(a.out, "not confirmed: Terraform steps of %s will be shown as production\n", env.Name)
		return "", nil
	}
	return digest, nil
}

// variable asks for one target variable until the answer is valid. It returns
// "" if the variable is to be left unset.
func (a *app) variable(name, current string) (string, error) {
	for {
		v, err := a.ask(fmt.Sprintf("  %s [%s]: ", name, operation.Escape(current)))
		if err != nil {
			return "", err
		}
		kept := v == ""
		if kept {
			v = current
		}
		if v == "" || v == "-" {
			return "", nil
		}
		if err := project.CheckVar(name, v); err != nil {
			hint := ""
			if kept {
				hint = " (the saved value: type a new one, or - removes it)"
			}
			fmt.Fprintf(a.out, "  %s%s\n", operation.Escape(err.Error()), hint)
			continue
		}
		return v, nil
	}
}

func (a *app) projects() error {
	list, err := a.in.Projects.List()
	if err != nil {
		return err
	}
	for _, p := range list {
		fmt.Fprintf(a.out, "%s  %s\n", p.Name, operation.Escape(p.Root))
		for _, e := range p.Environments {
			fmt.Fprintf(a.out, "  %s  %s", e.Name, mark(e))
			for _, n := range slices.Sorted(maps.Keys(e.Vars)) {
				fmt.Fprintf(a.out, "  %s=%s", n, operation.Escape(e.Vars[n]))
			}
			fmt.Fprintln(a.out)
		}
	}
	return nil
}

// searchPath is PATH without the folders that must not supply a binary: OpsForge
// state, every registered project and the folder we are in.
func (a *app) searchPath() (string, []string, error) {
	exclude := []string{a.in.Dir.Root}
	projects, err := a.in.Projects.List()
	if err != nil {
		return "", nil, err
	}
	for _, p := range projects {
		exclude = append(exclude, p.Root)
	}
	if cwd, err := os.Getwd(); err == nil && cwd != a.home && cwd != "/" {
		exclude = append(exclude, cwd)
	}
	return execution.SafePath(os.Getenv("PATH"), exclude...), exclude, nil
}

// assistants resolves claude and copilot the same way as any tool.
func (a *app) assistants() (func(string) bool, agent.Run, error) {
	safe, exclude, err := a.searchPath()
	if err != nil {
		return nil, nil, err
	}
	have, run := agent.Locate(func(name string) (string, error) { return execution.Find(name, safe, exclude...) }, safe)
	return have, run, nil
}

// doctor reports what would stop an approval or weaken it.
func (a *app) doctor(out io.Writer) error {
	problems := 0
	line := func(ok bool, format string, args ...any) {
		mark := "ok  "
		if !ok {
			mark, problems = "WARN", problems+1
		}
		fmt.Fprintf(out, "%s %s\n", mark, operation.Escape(fmt.Sprintf(format, args...)))
	}
	line(true, "opsforge %s at %s", buildinfo.Version, a.self)
	line(a.protected, "install: %s", map[bool]string{true: "protected (root-owned)",
		false: "UNPROTECTED: a program running as you can replace OpsForge"}[a.protected])
	keys, err := a.keys()
	switch {
	case err != nil:
		line(false, "approvers: %v", err)
	default:
		line(len(keys) > 0, "approvers enrolled: %d", len(keys))
	}
	switch runtime.GOOS {
	case "darwin":
		h, err := a.helper()
		line(err == nil, "Touch ID helper: %s", orErr(h, err))
	case "linux":
		err := trust.Policy{}.Check(signing.SignerPath)
		line(err == nil, "signer: %s", orErr(signing.SignerPath+" is root-owned", err))
		if err == nil {
			open, err := signing.PasswordlessSudo()
			line(err == nil && !open, "sudo asks for a password: %v (approval is refused with NOPASSWD)", err == nil && !open)
		}
	}
	safe, exclude, err := a.searchPath()
	line(err == nil, "search path: %s", orErr("project folders excluded", err))
	for _, name := range []string{"terraform", "kubectl", "helm", "docker", execution.AnsibleTool} {
		path, err := execution.Find(name, safe, exclude...)
		if err != nil {
			// Nobody needs every tool; each step says when its own is missing.
			line(name != "terraform", "%s: not found", name)
			continue
		}
		owned := trust.Policy{}.Check(path) == nil
		// Reading the version runs the binary: not one protected mode refuses.
		if !owned && a.protected {
			line(false, "%s at %s can be changed without root: protected mode will not run it. %s", name, path,
				execution.HowToProtect(name, path, safe, trust.Policy{}.Check))
			continue
		}
		host, childPath := execution.Host{Home: a.home, Docker: execution.DockerHome}.For(name, safe, a.protected)
		if name == "docker" && a.protected {
			if err := execution.CheckDockerHome(host.Home, trust.Policy{}.Check); err != nil {
				line(false, "docker: %v", err)
				continue
			}
			if err := execution.CheckPlugins(execution.DockerPlugins, trust.Policy{}.Check); err != nil {
				line(true, "docker: builds use the legacy builder, and Compose is refused: %v", err)
			}
		}
		env, done := execution.Env(host, childPath, execution.Fixed(name)), func() {}
		if name == execution.AnsibleTool {
			var err error
			if env, _, done, err = a.ansible(path, safe); err != nil {
				line(false, "%s: %v", name, err)
				continue
			}
		}
		tool, err := execution.Identify(name, path, env)
		done() // Ansible still needed its home.
		if err != nil {
			line(false, "%s: %v", name, err)
			continue
		}
		note := ""
		if !owned {
			note = ", can be changed without root"
		}
		line(true, "%s %s at %s%s", name, tool.Version, path, note)
	}
	have, run := agent.Locate(func(name string) (string, error) { return execution.Find(name, safe, exclude...) }, safe)
	for _, as := range agent.Assistants(a.home, a.self) {
		if !have(as.CLI) {
			if as.Present() {
				line(false, "%s: not installed; MCP entry not checked", as.CLI)
			} else {
				line(true, "%s: not installed", as.CLI)
			}
			continue
		}
		s, err := as.State()
		if s == "outdated" {
			s = "outdated: run `opsforge agent install`"
		}
		line(err == nil && s == "installed", "%s agent file: %s", as.CLI, orErr(s, err))
		exists, err := as.Entry(run)
		line(exists && err == nil, "%s MCP entry: %s", as.CLI, orErr(map[bool]string{true: "points to this opsforge", false: "missing"}[exists], err))
	}
	if cwd, err := os.Getwd(); err == nil && cwd != a.home {
		for _, w := range agent.Overrides(cwd) {
			line(false, "%s", w)
		}
	}
	events, err := a.in.Audit.Read()
	line(err == nil, "audit log: %s", orErr(fmt.Sprintf("%d events", len(events)), err))
	if problems > 0 {
		fmt.Fprintf(out, "%d warning(s)\n", problems)
	}
	return nil
}

func orErr(s string, err error) string {
	if err != nil {
		return err.Error()
	}
	return s
}
