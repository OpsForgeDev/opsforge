package execution

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The plan JSON does not list every provisioner (those in `removed` blocks are
// not part of a resource). HCL identifiers cannot be escaped, so a provisioner
// block is always the literal word at the start of a block: searching for it
// finds a superset.
var reProvisioner = regexp.MustCompile(`(?m)(^|[{};]|\*/)[ \t]*provisioner[ \t/"*a-zA-Z_{-]`)

// An external data source runs a program at plan and apply. Its type label can
// be bare or quoted; a quoted label with an escape could spell any type, so it
// counts too.
var reExternal = regexp.MustCompile(`(?m)(^|[{};]|\*/)[ \t]*data(?:[ \t]|/\*(?s:.*?)\*/)*(?:"external"|external\b|"[^"\n]*\\[^"\n]*")`)

// jsonNames reports whether any key or string in the document is name. It reads
// tokens, so a duplicated key cannot hide an earlier one, and escapes are
// decoded. Unreadable JSON counts as a match: Terraform may still read it.
func jsonNames(data []byte, name string) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	for {
		t, err := d.Token()
		if err == io.EOF {
			return false
		}
		if err != nil || t == name {
			return true
		}
	}
}

// configName reports whether Terraform could load a file of this name.
func configName(p string) bool {
	name := strings.ToLower(p)
	return strings.HasSuffix(name, ".tf") || strings.HasSuffix(name, ".tf.json")
}

// binariesOnly reports whether a link leads to a directory, as provider cache
// links do, that holds no configuration and no further link. Only names are
// read.
func binariesOnly(link string) bool {
	target, err := filepath.EvalSymlinks(link)
	if err != nil {
		return false
	}
	if fi, err := os.Stat(target); err != nil || !fi.IsDir() {
		return false
	}
	seen := 0
	return filepath.WalkDir(target, func(p string, d fs.DirEntry, err error) error {
		seen++
		if err != nil || seen > 1000 || d.Type()&fs.ModeSymlink != 0 || !d.IsDir() && configName(p) {
			return fs.ErrInvalid
		}
		return nil
	}) == nil
}

// ProvisionerFiles lists every configuration file under root that declares a
// provisioner and so may run commands on apply.
func ProvisionerFiles(rootDir string) ([]string, error) {
	return configFiles(rootDir, reProvisioner.Match, func(data []byte) bool { return jsonNames(data, "provisioner") })
}

// ExternalDataFiles lists every configuration file under root that declares an
// external data source.
func ExternalDataFiles(rootDir string) ([]string, error) {
	return configFiles(rootDir, reExternal.Match, func(data []byte) bool { return jsonNames(data, "data") && jsonNames(data, "external") })
}

// configFiles lists the files a test matches, and the links that cannot be ruled
// out. No directory is skipped: a module source can point anywhere in the
// project.
func configFiles(rootDir string, hcl, jsonForm func([]byte) bool) ([]string, error) {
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
			return nil
		}
		if !d.Type().IsRegular() {
			// A link may lead to configuration that is not read here, so it is
			// not ruled out. Provider caches are links by design.
			if !strings.Contains("/"+p, "/.terraform/providers/") || configName(p) || !binariesOnly(filepath.Join(rootDir, p)) {
				out = append(out, p)
			}
			return nil
		}
		if !configName(p) {
			return nil
		}
		isJSON := strings.HasSuffix(strings.ToLower(p), ".tf.json")
		data, err := root.ReadFile(p)
		if err != nil {
			return err
		}
		// Terraform skips a byte order mark; neither test may trip over it.
		data = bytes.TrimPrefix(data, []byte("\ufeff"))
		if isJSON && jsonForm(data) || !isJSON && hcl(data) {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}
