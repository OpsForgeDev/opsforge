package execution

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

const awsConfig = `# comment
[default]
region = eu-west-1
sso_account_id=111111111111
[profile dev]
role_arn = arn:aws:iam::222222222222:role/dev
source_profile = base
s3 =
  region = not-this-one
aws_secret_access_key = hunter2
[profile base]
region = eu-central-1 ; inline
sso_account_id = 333333333333
credential_process = /bin/get --token hunter2
[profile loop]
source_profile = loop
[sso-session x]
sso_region = us-east-1
`

func placesOf(t *testing.T, config, aws, profile string) Places {
	t.Helper()
	root, home := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(root, "main.tf"), []byte(config), 0o644)
	if aws != "" {
		os.Mkdir(filepath.Join(home, ".aws"), 0o755)
		os.WriteFile(filepath.Join(home, ".aws", "config"), []byte(aws), 0o600)
	}
	p, err := FindPlaces(root, home, profile)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const usesAWS = "resource \"aws_s3_bucket\" \"b\" {}\n"

func TestPlacesReadTheAWSConfig(t *testing.T) {
	for name, c := range map[string]struct {
		config, profile string
		want            []string
	}{
		"default":           {usesAWS, "", []string{"AWS profile default: region eu-west-1, sso_account_id 111111111111"}},
		"confirmed profile": {usesAWS, "base", []string{"AWS profile base: region eu-central-1, sso_account_id 333333333333, credential_process (content "}},
		"source profile":    {usesAWS, "dev", []string{"AWS profile base: region eu-central-1", "AWS profile dev: role_arn arn:aws:iam::222222222222:role/dev, source_profile base"}},
		"loop":              {usesAWS, "loop", []string{"AWS profile loop: source_profile loop"}},
		"not described":     {usesAWS, "gone", []string{"AWS profile gone: not in ~/.aws/config"}},
		// A provider block wins over the environment.
		"named in the configuration": {`provider "aws" { profile = "base" }`, "", []string{"AWS profile base: ", "AWS profile default: ", `profile = "base" at main.tf:1`}},
		"chosen by an expression":    {`provider "aws" { profile = var.p }`, "base", []string{"AWS profile base: ", "all profiles of ~/.aws/config (content ", "profile = var.p at main.tf:1"}},
		"no AWS":                     {`resource "terraform_data" "a" {}`, "", nil},
	} {
		got := placesOf(t, c.config, awsConfig, c.profile).List()
		if !slices.EqualFunc(got, c.want, strings.HasPrefix) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, c.want)
		}
		if s := strings.Join(got, "\n"); strings.Contains(s, "hunter2") || strings.Contains(s, "not-this-one") {
			t.Errorf("%s shows a secret or a nested setting: %s", name, s)
		}
	}
}

// Nothing says which account: the person has to set it.
func TestPlacesUnset(t *testing.T) {
	const only = "[profile dev]\nregion = eu-west-1\n"
	for name, c := range map[string]struct {
		config, aws, profile string
		want                 bool
	}{
		"no file": {usesAWS, "", "", true}, "no default": {usesAWS, only, "", true},
		"provider block": {`provider "aws" { region = "eu-west-1" }`, "", "", true}, "bare label": {"provider aws {}", "", "", true},
		"s3 backend": {"terraform {\n backend \"s3\" {}\n}", "", "", true}, "module": {`module "m" { source = "terraform-aws-modules/vpc/aws" }`, "", "", true},
		"has default": {usesAWS, awsConfig, "", false}, "confirmed": {usesAWS, "", "dev", false},
		"named": {`provider "aws" { profile = "dev" }`, only, "", false}, "keys": {`provider "aws" { access_key = var.k }`, "", "", false},
		"no AWS": {`provider "google" { project = "x" }`, "", "", false},
	} {
		if got := placesOf(t, c.config, c.aws, c.profile).Unset; got != c.want {
			t.Errorf("%s: unset %v", name, got)
		}
	}
}

// The digest that a person confirms follows the places, not the lines they are on.
func TestPlacesDigest(t *testing.T) {
	base := placesOf(t, "provider \"aws\" {\n region = \"a\"\n}\n", awsConfig, "").Digest()
	same := placesOf(t, "\n\n# moved\nprovider \"aws\" {\n region = \"a\"\n}\nx {\n region = \"a\"\n}\n", awsConfig, "").Digest()
	if base == "" || base != same {
		t.Fatal("moving a line asks again")
	}
	for name, p := range map[string]Places{
		"region":     placesOf(t, "provider \"aws\" {\n region = \"b\"\n}\n", awsConfig, ""),
		"aws config": placesOf(t, "provider \"aws\" {\n region = \"a\"\n}\n", strings.Replace(awsConfig, "111111111111", "999999999999", 1), ""),
		"profile":    placesOf(t, "provider \"aws\" {\n region = \"a\"\n}\n", awsConfig, "base"),
	} {
		if p.Digest() == base {
			t.Errorf("a changed %s has the same digest", name)
		}
	}
	if d := placesOf(t, "", awsConfig, "").Digest(); d != "" {
		t.Error("no places, digest", d)
	}
}

// A file that cannot be read stops the step. It must not hang on a pipe.
func TestPlacesUnreadableAWSConfig(t *testing.T) {
	for name, make := range map[string]func(path string) error{
		"pipe":      func(p string) error { return syscall.Mkfifo(p, 0o600) },
		"directory": func(p string) error { return os.Mkdir(p, 0o700) },
		"too large": func(p string) error { return os.WriteFile(p, []byte(strings.Repeat("#\n", 1<<20)), 0o600) },
	} {
		root, home := t.TempDir(), t.TempDir()
		os.WriteFile(filepath.Join(root, "main.tf"), []byte(usesAWS), 0o644)
		os.Mkdir(filepath.Join(home, ".aws"), 0o755)
		if err := make(filepath.Join(home, ".aws", "config")); err != nil {
			t.Fatal(err)
		}
		if _, err := FindPlaces(root, home, ""); err == nil {
			t.Error(name, "accepted")
		}
	}
}
