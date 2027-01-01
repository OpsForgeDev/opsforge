package approver

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/OpsForgeDev/opsforge/internal/project"
	"github.com/OpsForgeDev/opsforge/internal/request"
	"github.com/OpsForgeDev/opsforge/internal/trust"
)

const standInServer = "https://127.0.0.1:6443"

// standInCluster writes a kubectl and a helm that record each run. The kubeconfig
// they "read" is the JSON in the file itself.
func (r *rig) standInCluster() (log, config string) {
	r.t.Helper()
	log = filepath.Join(r.bin, "ran.log")
	config = filepath.Join(r.a.Host.Home, ".kube", "config")
	r.must(os.MkdirAll(filepath.Dir(config), 0o700))
	r.entry(standInServer, "")
	diff := filepath.Join(r.bin, "diff.txt")
	r.must(os.WriteFile(diff, []byte("--- /t/LIVE/v1.ConfigMap.web.a\n+++ /t/MERGED/v1.ConfigMap.web.a\n@@ -1 +1 @@\n-old\n+new\n"), 0o644))
	kubectl := `#!/bin/sh
case "$1" in
config) cat "$HOME/.kube/config"; exit 0 ;;
version) echo '{"clientVersion":{"gitVersion":"v9.9.9"}}'; exit 0 ;;
esac
echo "kubectl $*" >>'` + log + `'; env >>'` + log + `'
[ "$1" = diff ] && { cat '` + diff + `'; exit $(cat '` + r.bin + `/diff.rc' 2>/dev/null || echo 1); }
exit 0
`
	helm := `#!/bin/sh
[ "$1" = version ] && { echo v8.8.8; exit 0; }
echo "helm $*" >>'` + log + `'; env >>'` + log + `'
[ "$1" = template ] && printf 'kind: ConfigMap\nname: %s\nSUMMARY\n  !!! not a banner\n' "$2"
exit 0
`
	r.must(os.WriteFile(filepath.Join(r.bin, "kubectl"), []byte(kubectl), 0o755))
	r.must(os.WriteFile(filepath.Join(r.bin, "helm"), []byte(helm), 0o755))
	return log, config
}

func (r *rig) entry(server, user string) {
	r.t.Helper()
	r.must(os.WriteFile(filepath.Join(r.a.Host.Home, ".kube", "config"),
		[]byte(`{"clusters":[{"cluster":{"server":"`+server+`"}}],"contexts":[{"context":{"user":"me"}}],"users":[{"user":{`+user+`}}]}`), 0o600))
}

func (r *rig) put(path, content string) {
	r.t.Helper()
	p := filepath.Join(r.root, path)
	r.must(os.MkdirAll(filepath.Dir(p), 0o755))
	r.must(os.WriteFile(p, []byte(content), 0o644))
}

func (r *rig) run(name, env string, params map[string]string) map[string]string {
	r.t.Helper()
	id := r.op(name, env, params)
	r.must(r.a.Approve(id))
	status, refs, err := r.a.In.Status("s1", id)
	r.must(err)
	if status != "applied" {
		r.t.Fatal(name, status)
	}
	m := map[string]string{}
	for _, kv := range refs {
		m[kv.Name] = kv.Value
	}
	return m
}

func (r *rig) refused(name, env string, params map[string]string, want string) {
	r.t.Helper()
	id := r.op(name, env, params)
	if err := r.a.Approve(id); err == nil || !strings.Contains(err.Error(), want) {
		r.t.Fatalf("%s: %v, want %q", name, err, want)
	}
	r.a.In.Cancel("s1", id)
}

func (r *rig) lastScreen() string { return r.ui.screens[len(r.ui.screens)-1] }

var standInVars = map[string]string{project.KubeContext: "dev", project.KubeServer: standInServer, project.KubeNamespace: "web"}

func clusterRig(t *testing.T) (*rig, string) {
	r := newRig(t)
	r.register()
	log, _ := r.standInCluster()
	r.target("dev", false, standInVars)
	r.put("k8s/a.yaml", "kind: ConfigMap\n")
	r.put("chart/Chart.yaml", "name: c\n")
	r.put("chart/templates/a.yaml", "x: {{ now }}\n")
	r.put("values.yaml", "a: 1\n")
	return r, log
}

func ran(log, prefix string) int {
	b, _ := os.ReadFile(log)
	return strings.Count("\n"+string(b), "\n"+prefix)
}

// Exactly the confirmed cluster is named, and files in the home folder that
// change commands are switched off (S4, S5).
func TestClusterArguments(t *testing.T) {
	t.Setenv("KUBECONFIG", "/from/shell")
	t.Setenv("HELM_DRIVER", "from-shell")
	r, log := clusterRig(t)
	at := "--kubeconfig=" + filepath.Join(r.a.Host.Home, ".kube", "config")
	diff := r.run("kubernetes.diff", "dev", map[string]string{"path": "k8s"})
	r.run("kubernetes.apply", "dev", map[string]string{"path": "k8s", "diff": diff["diff"]})
	if s := r.lastScreen(); !strings.Contains(s, "  | -old\n  | +new\n") || !strings.Contains(s, "  v1.ConfigMap.web.a +1 -1\n") || !strings.Contains(s, standInServer) || !strings.Contains(s, "INFRASTRUCTURE") {
		t.Error(s)
	}
	for action, flags := range map[string][2]string{"install": {"--include-crds", ""}, "upgrade": {"--is-upgrade", " --reset-values"}} {
		m := r.run("helm.template", "dev", map[string]string{"release": "web", "chart": "chart", "action": action, "values": "values.yaml"})
		r.run("helm."+action, "dev", map[string]string{"release": "web", "chart": "chart", "values": "values.yaml", "manifest": m["manifest"]})
		for _, want := range []string{
			"helm template web ./chart " + at + " --kube-context=dev --namespace=web --dry-run=server " + flags[0] + " --values=./values.yaml\n",
			"helm " + action + " web ./chart " + at + " --kube-context=dev --namespace=web" + flags[1] + " --values=./values.yaml\n",
		} {
			if ran(log, want) != 1 {
				t.Errorf("not run: %s", want)
			}
		}
		// The text of a manifest cannot pass for a line of the review.
		if s := r.lastScreen(); !strings.Contains(s, "  | SUMMARY\n") || strings.Count(s, "\nSUMMARY\n") != 1 || !strings.Contains(s, "can differ from the rendered manifest: now in chart/templates/a.yaml") {
			t.Error(s)
		}
	}
	for _, want := range []string{"kubectl diff " + at + " --context=dev --namespace=web -f ./k8s\n", "kubectl apply " + at + " --context=dev --namespace=web -f ./k8s\n"} {
		if ran(log, want) != 1 {
			t.Errorf("not run: %s", want)
		}
	}
	b, _ := os.ReadFile(log)
	if s := string(b); strings.Contains(s, "from-shell") || strings.Contains(s, "/from/shell") || ran(log, "KUBERC=off\n") != 2 || ran(log, "KUBECTL_KUBERC=false\n") != 2 || ran(log, "HELM_NO_PLUGINS=1\n") != 4 {
		t.Error(s)
	}
}

// S7: apply, install and upgrade need the reviewed step, for the same thing, once.
func TestClusterNeedsTheReviewedStep(t *testing.T) {
	r, log := clusterRig(t)
	fake := strings.Repeat("a", 64)
	r.refused("kubernetes.apply", "dev", map[string]string{"path": "k8s", "diff": fake}, "no reviewed kubernetes.diff")
	r.refused("helm.install", "dev", map[string]string{"release": "web", "chart": "chart", "manifest": fake}, "no reviewed helm.template")
	diff := r.run("kubernetes.diff", "dev", map[string]string{"path": "k8s"})["diff"]
	apply := map[string]string{"path": "k8s", "diff": diff}
	r.put("other/a.yaml", "kind: ConfigMap\n")
	r.refused("kubernetes.apply", "dev", map[string]string{"path": "other", "diff": diff}, "other parameters")
	// A reference of another step does not count.
	r.refused("helm.install", "dev", map[string]string{"release": "web", "chart": "chart", "manifest": diff}, "no reviewed helm.template")
	r.target("prod", true, standInVars)
	r.refused("kubernetes.apply", "prod", apply, "another environment")
	r.put("k8s/b.yaml", "kind: Secret\n")
	r.refused("kubernetes.apply", "dev", apply, "files changed since the diff")
	r.must(os.Remove(filepath.Join(r.root, "k8s/b.yaml")))
	r.entry(standInServer, `"token":"other"`)
	r.refused("kubernetes.apply", "dev", apply, "kubeconfig entry for it, changed")
	r.entry(standInServer, "")

	m := r.run("helm.template", "dev", map[string]string{"release": "web", "chart": "chart", "action": "install", "values": "values.yaml"})["manifest"]
	r.refused("helm.upgrade", "dev", map[string]string{"release": "web", "chart": "chart", "values": "values.yaml", "manifest": m}, "other parameters")
	r.refused("helm.install", "dev", map[string]string{"release": "web", "chart": "chart", "manifest": m}, "other parameters")
	r.refused("helm.install", "dev", map[string]string{"release": "api", "chart": "chart", "values": "values.yaml", "manifest": m}, "other parameters")
	if ran(log, "kubectl apply") != 0 || ran(log, "helm install") != 0 || ran(log, "helm upgrade") != 0 {
		t.Fatal("something ran")
	}
	r.run("kubernetes.apply", "dev", apply)
	r.refused("kubernetes.apply", "dev", apply, "already used")
	// A stored text that was changed is not shown as the reviewed one.
	diff = r.run("kubernetes.diff", "dev", map[string]string{"path": "k8s"})["diff"]
	var rec stepRecord
	r.must(r.a.artifacts().GetJSON(diff, &rec))
	r.must(os.WriteFile(r.a.In.Dir.Path("artifacts", rec.Output), []byte("nothing"), 0o600))
	r.refused("kubernetes.apply", "dev", map[string]string{"path": "k8s", "diff": diff}, "does not match")
}

// Two requests with one diff, approved at the same time, apply once.
func TestOneDiffAppliesOnce(t *testing.T) {
	r, log := clusterRig(t)
	apply := map[string]string{"path": "k8s", "diff": r.run("kubernetes.diff", "dev", map[string]string{"path": "k8s"})["diff"]}
	ids := []string{r.op("kubernetes.apply", "dev", apply), r.op("kubernetes.apply", "dev", apply)}
	var both sync.WaitGroup
	both.Add(2)
	r.signer.before = func() { both.Done(); both.Wait() }
	errs := make(chan error, 2)
	for _, id := range ids {
		c := *r.a
		c.UI, c.Stdout, c.Stderr = &ui{decision: Approve}, &bytes.Buffer{}, &bytes.Buffer{}
		go func() { errs <- c.Approve(id) }()
	}
	a, b := <-errs, <-errs
	if (a == nil) == (b == nil) || ran(log, "kubectl apply") != 1 {
		t.Fatal(a, b, ran(log, "kubectl apply"))
	}
}

// S3 and S6: the cluster, a file or a tool that changes after the review stops
// the run, and a context that leads elsewhere is refused.
func TestClusterChanged(t *testing.T) {
	for name, change := range map[string]func(r *rig){
		"server":     func(r *rig) { r.entry("https://prod.example.com", "") },
		"credential": func(r *rig) { r.entry(standInServer, `"token":"x"`) },
		"file":       func(r *rig) { r.put("k8s/a.yaml", "kind: Secret\n") },
		"binary": func(r *rig) {
			f := filepath.Join(r.bin, "kubectl")
			b, _ := os.ReadFile(f)
			os.WriteFile(f, append(b, '#'), 0o755)
		},
		"target": func(r *rig) {
			p, _ := r.a.In.Projects.ByName("demo")
			p.SetEnv(project.Environment{Name: "dev", Confirmed: true, Vars: map[string]string{project.KubeContext: "dev", project.KubeServer: standInServer, project.KubeNamespace: "kube-system"}})
			r.a.In.Projects.Save(p)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, log := clusterRig(t)
			apply := map[string]string{"path": "k8s", "diff": r.run("kubernetes.diff", "dev", map[string]string{"path": "k8s"})["diff"]}
			id := r.op("kubernetes.apply", "dev", apply)
			r.signer.before = func() { change(r) }
			if err := r.a.Approve(id); !errors.Is(err, ErrChanged) {
				t.Fatal(err)
			}
			if ran(log, "kubectl apply") != 0 || r.status(id) != request.Failed {
				t.Fatal("it ran")
			}
		})
	}
	r, log := clusterRig(t)
	r.entry("https://prod.example.com", "")
	r.refused("kubernetes.diff", "dev", map[string]string{"path": "k8s"}, "now leads to https://prod.example.com")
	r.target("empty", false, nil)
	r.refused("kubernetes.diff", "empty", map[string]string{"path": "k8s"}, "set a confirmed KUBE_CONTEXT")
	if ran(log, "kubectl") != 0 {
		t.Fatal("it ran")
	}
}

// Only 1 with a diff to show is a success of kubectl diff.
func TestDiffExitCodes(t *testing.T) {
	r, _ := clusterRig(t)
	for _, c := range []struct {
		rc, text string
		ok       bool
	}{{"0", "", true}, {"1", "--- a\n", true}, {"1", "", false}, {"2", "--- a\n", false}} {
		r.must(os.WriteFile(filepath.Join(r.bin, "diff.rc"), []byte(c.rc), 0o644))
		r.must(os.WriteFile(filepath.Join(r.bin, "diff.txt"), []byte(c.text), 0o644))
		if err := r.a.Approve(r.op("kubernetes.diff", "dev", map[string]string{"path": "k8s"})); (err == nil) != c.ok {
			t.Errorf("exit %s with %q: %v", c.rc, c.text, err)
		}
	}
}

// Links are refused: what they lead to can be changed without a trace.
func TestClusterRefusesLinks(t *testing.T) {
	r, _ := clusterRig(t)
	r.must(os.Symlink(filepath.Join(r.root, "k8s"), filepath.Join(r.root, "link")))
	r.refused("kubernetes.diff", "dev", map[string]string{"path": "link"}, "goes through a link")
	r.refused("kubernetes.diff", "dev", map[string]string{"path": "link/a.yaml"}, "goes through a link")
	r.must(os.Symlink("/etc/passwd", filepath.Join(r.root, "chart", "x")))
	r.refused("helm.template", "dev", map[string]string{"release": "web", "chart": "chart", "action": "install"}, "links and special files")
}

// Protected mode runs no credential program of the kubeconfig and gives the tools
// the system's folders only. Unprotected mode names the program.
func TestCredentialProgram(t *testing.T) {
	r, log := clusterRig(t)
	program := `"exec":{"command":"planted","args":["token"]}`
	r.entry(standInServer, program)
	r.run("kubernetes.diff", "dev", map[string]string{"path": "k8s"})
	if s := r.lastScreen(); !strings.Contains(s, "runs a program for the credential, which the kubeconfig names: planted token") {
		t.Error(s)
	}
	n := ran(log, "kubectl diff")
	r.a.Protected, r.a.Trust = true, trust.Policy{UID: uint32(os.Getuid()), Base: r.bin}
	r.refused("kubernetes.diff", "dev", map[string]string{"path": "k8s"}, "gets its credential from a program (planted token)")
	if ran(log, "kubectl diff") != n {
		t.Fatal("it ran")
	}
	r.entry(standInServer, "")
	r.run("kubernetes.diff", "dev", map[string]string{"path": "k8s"})
	if ran(log, "PATH=/usr/bin:/bin:/usr/sbin:/sbin\n") != 1 {
		t.Error("the tool got another PATH")
	}
}

// Real kubectl and helm against a cluster. Runs only when a context is named:
//
//	OPSFORGE_TEST_KUBE_CONTEXT=colima go test -run Cluster -v ./internal/approver
//
// OPSFORGE_TEST_KUBECONFIG names another file than ~/.kube/config. It works in a
// namespace of its own and deletes that.
func TestClusterFlow(t *testing.T) {
	context := os.Getenv("OPSFORGE_TEST_KUBE_CONTEXT")
	if context == "" {
		t.Skip("no test cluster named: Kubernetes and Helm operations were not tested")
	}
	home, _ := os.UserHomeDir()
	config := os.Getenv("OPSFORGE_TEST_KUBECONFIG")
	if config == "" {
		config = filepath.Join(home, ".kube", "config")
	}
	r := newRig(t)
	ns := "opsforge-test-" + request.NewID()[:8]
	kubectl := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("kubectl", append([]string{"--kubeconfig=" + config, "--context=" + context}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("kubectl %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	server := kubectl("config", "view", "--minify", "-o", "jsonpath={.clusters[0].cluster.server}")
	kubectl("create", "namespace", ns)
	t.Cleanup(func() { kubectl("delete", "namespace", ns, "--wait=false") })

	// Planted files that change commands. Without the fixed settings the first
	// turns every apply into a dry run.
	plant := func(path, content string) {
		p := filepath.Join(r.a.Host.Home, path)
		r.must(os.MkdirAll(filepath.Dir(p), 0o755))
		r.must(os.WriteFile(p, []byte(content), 0o644))
	}
	plant(".kube/kuberc", "apiVersion: kubectl.config.k8s.io/v1beta1\nkind: Preference\ndefaults:\n- command: apply\n  options:\n  - name: dry-run\n    default: client\n")

	r.register()
	r.target("dev", false, map[string]string{project.KubeContext: context, project.KubeConfig: config, project.KubeServer: server, project.KubeNamespace: ns})
	manifest := func(v string) string {
		return "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\ndata:\n  k: " + v + "\n"
	}
	r.must(r.a.Approve(r.change("k8s/a.yaml", manifest("one"))))
	value := func(name, key string) string {
		return kubectl("-n", ns, "get", "configmap", name, "-o", "jsonpath={.data."+key+"}")
	}

	diff := r.run("kubernetes.diff", "dev", map[string]string{"path": "k8s"})["diff"]
	if out := kubectl("-n", ns, "get", "configmap", "a", "--ignore-not-found"); out != "" {
		t.Fatal("diff created the object", out)
	}
	r.run("kubernetes.apply", "dev", map[string]string{"path": "k8s", "diff": diff})
	if got := value("a", "k"); got != "one" {
		t.Fatalf("not applied: %q", got)
	}
	r.refused("kubernetes.apply", "dev", map[string]string{"path": "k8s", "diff": diff}, "already used")
	r.must(r.a.Approve(r.change("k8s/a.yaml", manifest("two"))))
	diff = r.run("kubernetes.diff", "dev", map[string]string{"path": "k8s/a.yaml"})["diff"]
	r.run("kubernetes.apply", "dev", map[string]string{"path": "k8s/a.yaml", "diff": diff})
	if got := value("a", "k"); got != "two" || !strings.Contains(r.lastScreen(), "v1.ConfigMap."+ns+".a +1 -1") || !strings.Contains(r.lastScreen(), "+  k: two") {
		t.Fatal(got, r.lastScreen())
	}
	// A secret value that an earlier apply kept in an annotation is not shown.
	secret := func(password, label string) string {
		return "apiVersion: v1\nkind: Secret\nmetadata:\n  name: s\n  annotations:\n    zz: " + label + "\nstringData:\n  password: " + password + "\n"
	}
	r.put("secret.yaml", secret("hunter2", "one"))
	r.run("kubernetes.apply", "dev", map[string]string{"path": "secret.yaml", "diff": r.run("kubernetes.diff", "dev", map[string]string{"path": "secret.yaml"})["diff"]})
	r.put("secret.yaml", secret("hunter3", "two"))
	r.stdout.Reset()
	diff = r.run("kubernetes.diff", "dev", map[string]string{"path": "secret.yaml"})["diff"]
	r.run("kubernetes.apply", "dev", map[string]string{"path": "secret.yaml", "diff": diff})
	if s := r.stdout.String() + r.lastScreen(); strings.Contains(s, "hunter") || !strings.Contains(s, "(left out") || !strings.Contains(s, "zz: two") {
		t.Fatal(s)
	}
	// No difference is a result too.
	r.run("kubernetes.diff", "dev", map[string]string{"path": "k8s"})
	// A manifest cannot leave the confirmed namespace, and a broken one fails.
	r.put("out.yaml", manifest("x")+"---\n"+strings.Replace(manifest("x"), "name: a", "name: a\n  namespace: default", 1))
	r.put("bad.yaml", "kind: Nope\n")
	for _, f := range []string{"out.yaml", "bad.yaml"} {
		if err := r.a.Approve(r.op("kubernetes.diff", "dev", map[string]string{"path": f})); err == nil {
			t.Error("accepted", f)
		}
	}

	// Helm.
	r.put("chart/Chart.yaml", "apiVersion: v2\nname: demo\nversion: 0.1.0\n")
	r.put("chart/values.yaml", "msg: default\n")
	r.put("chart/templates/cm.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: {{ .Release.Name }}-cm\ndata:\n  msg: {{ .Values.msg }}\n  up: \"{{ .Release.IsUpgrade }}\"\n")
	r.put("values.yaml", "msg: file\n")
	render := func(action, values string) map[string]string {
		p := map[string]string{"release": "demo", "chart": "chart", "action": action}
		if values != "" {
			p["values"] = values
		}
		p["manifest"] = r.run("helm.template", "dev", p)["manifest"]
		delete(p, "action")
		return p
	}
	// Nothing to upgrade yet: helm refuses, and the manifest is used up.
	up := render("upgrade", "")
	if r.a.Approve(r.op("helm.upgrade", "dev", up)) == nil {
		t.Fatal("upgraded a release that does not exist")
	}
	r.refused("helm.upgrade", "dev", up, "already used")
	r.run("helm.install", "dev", render("install", "values.yaml"))
	if got := value("demo-cm", "msg") + " " + value("demo-cm", "up"); got != "file false" {
		t.Fatal(got)
	}
	// Without a values file the chart's defaults are installed, as reviewed, and
	// not the values of the last release.
	r.run("helm.upgrade", "dev", render("upgrade", ""))
	if got := value("demo-cm", "msg") + " " + value("demo-cm", "up"); got != "default true" {
		t.Fatal(got)
	}
	if !strings.Contains(r.lastScreen(), "  |   msg: default\n") {
		t.Fatal(r.lastScreen())
	}
	_, err := r.a.In.Audit.Read()
	r.must(err)
}
