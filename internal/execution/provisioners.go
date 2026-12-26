package execution

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
)

// The plan JSON does not list every provisioner (those in `removed` blocks are
// not part of a resource). HCL identifiers cannot be escaped, so a provisioner
// block is always the literal word at the start of a block: searching for it
// finds a superset.
var reProvisioner = regexp.MustCompile(`(?m)(^|[{};]|\*/)[ \t]*provisioner[ \t/"*a-zA-Z_{-]`)

// jsonHasKey decodes first: a JSON key can be written with escapes.
func jsonHasKey(v any, key string) bool {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if k == key || jsonHasKey(child, key) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(x, func(c any) bool { return jsonHasKey(c, key) })
	}
	return false
}

// ProvisionerFiles lists the configuration files under root, fetched modules
// included, that declare a provisioner and so may run commands on apply.
func ProvisionerFiles(rootDir string) ([]string, error) {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var out []string
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "providers" && strings.HasSuffix(p, ".terraform/providers") {
				return fs.SkipDir
			}
			return nil
		}
		isJSON := strings.HasSuffix(p, ".tf.json")
		if !d.Type().IsRegular() || !isJSON && !strings.HasSuffix(p, ".tf") {
			return nil
		}
		data, err := root.ReadFile(p)
		if err != nil {
			return err
		}
		found := false
		if isJSON {
			var v any
			// Unreadable JSON is listed: Terraform may still read it.
			found = json.Unmarshal(bytes.TrimPrefix(data, []byte("\ufeff")), &v) != nil || jsonHasKey(v, "provisioner")
		} else {
			found = reProvisioner.Match(data)
		}
		if found {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}
