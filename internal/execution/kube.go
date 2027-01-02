package execution

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/OpsForgeDev/opsforge/internal/operation"
)

// SystemPath holds only folders of the operating system. Protected mode gives it
// to tools that look up other programs by name, such as kubectl its diff.
const SystemPath = "/usr/bin:/bin:/usr/sbin:/sbin"

// Fixed are settings every run of a tool gets, whatever the target. They switch
// off files in the home folder that change what a command does.
func Fixed(tool string) []operation.KV {
	switch tool {
	case "kubectl":
		// ~/.kube/kuberc sets default flags for commands. The second name is
		// the one older versions know.
		return []operation.KV{{Name: "KUBERC", Value: "off"}, {Name: "KUBECTL_KUBERC", Value: "false"}}
	case "helm":
		return []operation.KV{{Name: "HELM_NO_PLUGINS", Value: "1"}}
	case AnsibleTool:
		return slices.Clone(ansibleFixed)
	case "docker":
		// The daemon's own builder, whichever one is selected. Compose files
		// from elsewhere could not be bound to an approval.
		return []operation.KV{{Name: "BUILDX_BUILDER", Value: "default"},
			{Name: "COMPOSE_EXPERIMENTAL_GIT_REMOTE", Value: "false"}, {Name: "COMPOSE_EXPERIMENTAL_OCI_REMOTE", Value: "false"}}
	}
	return nil
}

// Kube is what a kubeconfig says about one context.
type Kube struct {
	Server    string
	Namespace string
	User      string
	Proxy     string
	As        string
	// Program is the command that kubectl and helm run for a credential, or "".
	Program string
	// Insecure: the certificate of the server is not checked.
	Insecure bool
	// Digest covers the whole entry, credentials and certificates included.
	Digest string
}

// DefaultKubeConfig is the file used when no other one was confirmed.
func DefaultKubeConfig(home string) string { return filepath.Join(home, ".kube", "config") }

// kubeConfigFile refuses what kubectl would wait for, or take for empty.
func kubeConfigFile(path string) error {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("the kubeconfig %s is missing or not a file", path)
	}
	return nil
}

// KubeContexts lists the names of the contexts in a kubeconfig. kubectl only
// reads the file: it connects nowhere and starts no credential program.
func KubeContexts(kubectl string, env []string, config string) ([]string, error) {
	if err := kubeConfigFile(config); err != nil {
		return nil, err
	}
	out, err := Output(kubectl, []string{"config", "get-contexts", "--kubeconfig=" + config, "-o", "name"}, "/", env)
	if err != nil {
		return nil, fmt.Errorf("kubectl cannot read %s", config)
	}
	return strings.Fields(string(out)), nil
}

// ReadKube resolves one context the same way.
func ReadKube(kubectl string, env []string, config, context string) (Kube, error) {
	if err := kubeConfigFile(config); err != nil {
		return Kube{}, err
	}
	out, err := Output(kubectl, []string{"config", "view", "--raw", "--minify", "--flatten", "--kubeconfig=" + config, "--context=" + context, "-o", "json"}, "/", env)
	if err != nil {
		return Kube{}, fmt.Errorf("kubectl cannot read the context %s from %s", context, config)
	}
	return parseKube(out)
}

func parseKube(raw []byte) (Kube, error) {
	var c struct {
		Clusters []struct {
			Cluster struct {
				Server   string `json:"server"`
				Insecure bool   `json:"insecure-skip-tls-verify"`
				Proxy    string `json:"proxy-url"`
			} `json:"cluster"`
		} `json:"clusters"`
		Contexts []struct {
			Context struct {
				User      string `json:"user"`
				Namespace string `json:"namespace"`
			} `json:"context"`
		} `json:"contexts"`
		Users []struct {
			User struct {
				As   string `json:"as"`
				Exec *struct {
					Command string   `json:"command"`
					Args    []string `json:"args"`
				} `json:"exec"`
				Provider *struct {
					Name string `json:"name"`
				} `json:"auth-provider"`
			} `json:"user"`
		} `json:"users"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return Kube{}, errors.New("unexpected output from kubectl config view")
	}
	if len(c.Clusters) != 1 || len(c.Contexts) != 1 || len(c.Users) > 1 {
		return Kube{}, errors.New("the context does not name one cluster and one user")
	}
	k := Kube{Server: c.Clusters[0].Cluster.Server, Insecure: c.Clusters[0].Cluster.Insecure, Proxy: c.Clusters[0].Cluster.Proxy,
		User: c.Contexts[0].Context.User, Namespace: c.Contexts[0].Context.Namespace, Digest: operation.Digest(raw)}
	if len(c.Users) == 1 {
		u := c.Users[0].User
		k.As = u.As
		if u.Exec != nil {
			k.Program = strings.Join(append([]string{u.Exec.Command}, u.Exec.Args...), " ")
		} else if u.Provider != nil {
			k.Program = "auth-provider " + u.Provider.Name
		}
	}
	return k, nil
}

// Facts are what a person sees about the entry, and what the approval binds,
// next to the confirmed variables.
func (k Kube) Facts() []operation.KV {
	out := []operation.KV{{Name: "cluster user", Value: k.User}}
	for _, kv := range []operation.KV{{Name: "cluster impersonates", Value: k.As}, {Name: "cluster proxy", Value: k.Proxy},
		{Name: "credential program", Value: k.Program}} {
		if kv.Value != "" {
			out = append(out, kv)
		}
	}
	return append(out, operation.KV{Name: "kubeconfig entry", Value: "sha256:" + k.Digest})
}

// reDynamic are template functions whose result is not the same each time, or
// comes from the cluster.
var reDynamic = regexp.MustCompile(`\b(lookup|now|uuidv4|randBytes|randInt|rand(?:Alpha|Numeric|Ascii|AlphaNum)|gen(?:PrivateKey|CA|CAWithKey|SelfSignedCert|SelfSignedCertWithKey|SignedCert|SignedCertWithKey)|htpasswd|bcrypt|encryptAES)\b`)

var reAction = regexp.MustCompile(`(?s)\{\{.*?\}\}`)

const maxTemplate = 1 << 20

// DynamicTemplates lists, as "function in file", why what a chart installs can
// differ from the manifest rendered before. It reads text: a packaged subchart is
// named, not read.
func DynamicTemplates(rootDir, chart string) ([]string, error) {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var found []string
	err = fs.WalkDir(root.FS(), chart, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() {
			return err
		}
		if strings.HasSuffix(p, ".tgz") {
			found = append(found, "packaged chart, not read: "+p)
			return nil
		}
		if !strings.Contains("/"+p, "/templates/") {
			return nil
		}
		f, err := root.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxTemplate+1))
		if err != nil {
			return err
		}
		if len(data) > maxTemplate {
			found = append(found, "large template, not read: "+p)
			return nil
		}
		for _, action := range reAction.FindAll(data, -1) {
			for _, m := range reDynamic.FindAll(action, -1) {
				found = append(found, string(m)+" in "+p)
			}
		}
		return nil
	})
	slices.Sort(found)
	return slices.Compact(found), err
}

// DiffCounts reads a unified diff and returns "object +added -removed" for each
// file. Lines inside a hunk are counted by its header, so content that looks like
// a header is not taken for one. ok is false if the text is anything else.
func DiffCounts(text string) (out []string, ok bool) {
	name, added, removed := "", 0, 0
	flush := func() {
		if name != "" {
			out = append(out, fmt.Sprintf("%s +%d -%d", name, added, removed))
		}
		name, added, removed = "", 0, 0
	}
	oldLeft, newLeft := 0, 0
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, `\`): // "\ No newline at end of file"
		case oldLeft > 0 || newLeft > 0:
			switch {
			case strings.HasPrefix(line, "+"):
				added, newLeft = added+1, newLeft-1
			case strings.HasPrefix(line, "-"):
				removed, oldLeft = removed+1, oldLeft-1
			case strings.HasPrefix(line, " ") || line == "":
				oldLeft, newLeft = oldLeft-1, newLeft-1
			default:
				return nil, false
			}
			if oldLeft < 0 || newLeft < 0 {
				return nil, false
			}
		case strings.HasPrefix(line, "diff "), strings.HasPrefix(line, "--- "):
			flush()
		case strings.HasPrefix(line, "+++ "):
			path, _, _ := strings.Cut(line[4:], "\t")
			name = filepath.Base(path)
		case strings.HasPrefix(line, "@@ "):
			m := reHunk.FindStringSubmatch(line)
			if m == nil || name == "" {
				return nil, false
			}
			oldLeft, newLeft = hunkLines(m[1]), hunkLines(m[2])
		default:
			return nil, false
		}
	}
	flush()
	return out, oldLeft == 0 && newLeft == 0
}

var reHunk = regexp.MustCompile(`^@@ -\d+(?:,(\d{1,9}))? \+\d+(?:,(\d{1,9}))? @@`)

// hunkLines reads a length, which is 1 when left out.
func hunkLines(s string) int {
	n := 1
	if s != "" {
		fmt.Sscanf(s, "%d", &n)
	}
	return n
}

// HideAppliedSecrets takes out of a diff the manifest of a Secret that an earlier
// kubectl apply kept in the annotation last-applied-configuration. kubectl masks
// the data of a Secret, but not that copy. Nothing is hidden in any other object.
func HideAppliedSecrets(text string) string {
	lines := strings.Split(text, "\n")
	secret, oldLeft, newLeft := false, 0, 0
	for i, line := range lines {
		switch {
		case oldLeft > 0 || newLeft > 0: // by length, so content is no header
			if line == "" || line[0] == '\\' {
				continue
			}
			if line[0] != '+' {
				oldLeft--
			}
			if line[0] != '-' {
				newLeft--
			}
			body := strings.TrimLeft(line[1:], " ")
			if secret && strings.HasPrefix(body, "{") && strings.Contains(body, `"kind":"Secret"`) {
				lines[i] = line[:len(line)-len(body)] + "(left out: the secret's manifest, as last applied)"
			}
		case strings.HasPrefix(line, "+++ "):
			path, _, _ := strings.Cut(line[4:], "\t")
			secret = strings.HasPrefix(filepath.Base(path), "v1.Secret.")
		default:
			if m := reHunk.FindStringSubmatch(line); m != nil {
				oldLeft, newLeft = hunkLines(m[1]), hunkLines(m[2])
			}
		}
	}
	return strings.Join(lines, "\n")
}
