package execution

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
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
		var expect []string
		if want != "" {
			expect = []string{want + " in main.tf"}
		}
		if err != nil || !slices.Equal(got, expect) {
			t.Errorf("%q: %q %v", content, got, err)
		}
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.tf.json"), []byte(`{"provider":{"aws":{"pro\u0066ile":"prod"}}}`), 0o644)
	if got, err := OwnTarget(dir); err != nil || !slices.Equal(got, []string{"profile in a.tf.json"}) {
		t.Error(got, err)
	}
}
