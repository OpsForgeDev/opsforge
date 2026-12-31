package execution

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestOwnTarget(t *testing.T) {
	for content, want := range map[string]string{
		`provider "aws" { profile = "prod" }`:                              "profile",
		"provider \"aws\" {\n  region = var.r\n}":                          "region",
		"provider \"aws\" {\n  assume_role {\n  }\n}":                      "assume_role",
		"provider \"aws\" {\n  profile /* x */ = \"prod\"\n}":              "profile",
		"terraform {\n  backend \"s3\" {\n    bucket = \"b\"\n  }\n}":      "backend",
		"terraform {\n  cloud {\n  }\n}":                                   "cloud",
		"resource \"google_x\" \"y\" {\n  project = \"other\"\n}":          "project",
		"\ufeffprovider \"aws\" {\n  profile = \"prod\"\n}":                "profile",
		"terraform {\n  backend gcs {\n    bucket = \"b\"\n  }\n}":         "backend",
		"terraform {\n  backend /* c */ local {}\n}":                       "backend",
		`provider "kubernetes" { config_paths = ["prod"] }`:                "config_paths",
		`provider "kubernetes" { config_context_cluster = "prod" }`:        "config_context_cluster",
		`provider "google" { credentials = "k.json" }`:                     "credentials",
		`provider "google" { impersonate_service_account = "a" }`:          "impersonate_service_account",
		`provider "google" { zone = "z" }`:                                 "zone",
		`provider "x" { token = "t" }`:                                     "token",
		`provider "aws" { secret_key = "k" }`:                              "secret_key",
		"provider \"aws\" {\n  dynamic \"assume_role\" {\n  }\n}":          "assume_role",
		"provider \"aws\" {\n  dynamic assume_role {\n  }\n}":              "assume_role",
		`provider "google" { access_token = "t" }`:                         "access_token",
		`provider "azurerm" { metadata_host = "h" }`:                       "metadata_host",
		"provider \"kubernetes\" {\n  exec {\n    command = \"c\"\n  }\n}": "exec",
		"provider \"aws\" {\n  dynamic \"assume\\u005frole\" {\n  }\n}":    "a dynamic block with an escaped name",
		"resource \"terraform_data\" \"x\" {\n  input = \"region\"\n}":     "",
		"variable \"a\" { default = var.profile == \"x\" }":                "",
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "main.tf"), []byte(content), 0o644)
		got, err := OwnTarget(dir)
		// The name starts the entry; TestOwnTargetShowsValues has the rest.
		if err != nil || want == "" && len(got) != 0 || want != "" && (len(got) != 1 || !strings.HasPrefix(got[0], want+" ") ||
			!strings.Contains(got[0], " at main.tf:")) {
			t.Errorf("%q: %q %v", content, got, err)
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.tf.json"), []byte(`{"provider":{"aws":{"pro\u0066ile":"prod"}}}`), 0o644)
	if got, err := OwnTarget(dir); err != nil || len(got) != 1 || !strings.HasPrefix(got[0], "profile in a.tf.json (content ") {
		t.Error(got, err)
	}
}

func ownTarget(t *testing.T, content string) []string {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "main.tf"), []byte(content), 0o644)
	got, err := OwnTarget(dir)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The review shows the value and the line, so that a changed one reads
// differently.
func TestOwnTargetShowsValues(t *testing.T) {
	for content, want := range map[string][]string{
		"provider \"aws\" {\n  region = \"us-east-1\"\n}":         {`region = "us-east-1" at main.tf:2`},
		`provider "aws" { profile = "prod" }`:                     {`profile = "prod" at main.tf:1`},
		"provider \"aws\" {\n  region  =   var.r # note\n}":       {`region = var.r # note at main.tf:2`},
		"x {\n  region = \"a\"\n}\ny {\n  region = \"a\"\n}":      {`region = "a" at main.tf:2 and 1 more`},
		"x {\n  region = \"a\"\n}\ny {\n  region = \"b\"\n}":      {`region = "a" at main.tf:2`, `region = "b" at main.tf:5`},
		"x = {region = \"a\", zone = f(\"b\", 1)}":                {`region = "a" at main.tf:1`, `zone = f("b", 1) at main.tf:1`},
		"provider \"k\" {\n  config_paths = [\n    \"p\"\n  ]\n}": {`config_paths = [ "p" ] at main.tf:2`},
	} {
		if got := ownTarget(t, content); !slices.Equal(got, want) {
			t.Errorf("%q:\n got %q\nwant %q", content, got, want)
		}
	}
}

// What is too long, a block or a credential is not shown, but a change to it is.
func TestOwnTargetMarksWhatItDoesNotShow(t *testing.T) {
	for name, pair := range map[string][2]string{
		"backend":    {"terraform {\n  backend \"s3\" {\n    bucket = \"a\"\n  }\n}", "terraform {\n  backend \"s3\" {\n    bucket = \"b\"\n  }\n}"},
		"role":       {"provider \"aws\" {\n  assume_role {\n    role_arn = \"a\"\n  }\n}", "provider \"aws\" {\n  assume_role {\n    role_arn = \"b\"\n  }\n}"},
		"dynamic":    {"x {\n  dynamic \"assume_role\" {\n    for_each = a\n  }\n}", "x {\n  dynamic \"assume_role\" {\n    for_each = b\n  }\n}"},
		"credential": {`provider "aws" { secret_key = "hunter2" }`, `provider "aws" { secret_key = "hunter3" }`},
		"long":       {`x { host = "` + strings.Repeat("a", 200) + `1" }`, `x { host = "` + strings.Repeat("a", 200) + `2" }`},
		"heredoc":    {"x {\n  host = <<E\na\nE\n}", "x {\n  host = <<E\nb\nE\n}"},
		"unended":    {"x {\n  assume_role {\n a", "x {\n  assume_role {\n b"},
	} {
		a, b := ownTarget(t, pair[0]), ownTarget(t, pair[1])
		if len(a) != 1 || len(b) != 1 || a[0] == b[0] || !strings.Contains(a[0], "(content ") {
			t.Errorf("%s: %q and %q", name, a, b)
		}
		if strings.Contains(strings.Join(a, ""), "hunter") {
			t.Errorf("a credential is shown: %q", a)
		}
	}
}

// Many entries cannot push one out of sight unnoticed: the rest is counted, and
// its digest changes with it.
func TestOwnTargetManyEntries(t *testing.T) {
	config := func(last string) string {
		var b strings.Builder
		for i := range 200 {
			fmt.Fprintf(&b, "x {\n  region = \"r%03d\"\n}\n", i)
		}
		return b.String() + "x {\n  region = \"" + last + "\"\n}\n"
	}
	a, b := ownTarget(t, config("z1")), ownTarget(t, config("z2"))
	if len(a) != maxPlaces+1 || !strings.HasPrefix(a[maxPlaces], "151 more, not listed (content ") || a[maxPlaces] == b[maxPlaces] {
		t.Fatal(len(a), a[len(a)-1], b[len(b)-1])
	}
}

// Bytes that are not text must not stop a review that worked before.
func TestOwnTargetInvalidText(t *testing.T) {
	if got := ownTarget(t, "x { region = \"\xff\" }"); len(got) != 1 || !utf8.ValidString(got[0]) {
		t.Fatalf("%q", got)
	}
}
