package execution

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseKube(t *testing.T) {
	entry := func(cluster, user string) string {
		return `{"clusters":[{"cluster":{` + cluster + `}}],"contexts":[{"context":{"user":"me","namespace":"n"}}],"users":[{"user":{` + user + `}}]}`
	}
	k, err := parseKube([]byte(entry(`"server":"https://a:1","insecure-skip-tls-verify":true,"proxy-url":"http://p"`,
		`"as":"admin","token":"s3cret","exec":{"command":"aws","args":["eks","get-token"]}`)))
	if err != nil || k.Server != "https://a:1" || !k.Insecure || k.Proxy != "http://p" || k.As != "admin" || k.Program != "aws eks get-token" || k.Namespace != "n" || k.User != "me" {
		t.Fatalf("%+v %v", k, err)
	}
	for _, kv := range k.Facts() {
		if strings.Contains(kv.Value, "s3cret") {
			t.Error("a credential is shown", kv)
		}
	}
	if k, _ = parseKube([]byte(entry(`"server":"https://a:1"`, `"auth-provider":{"name":"oidc"}`))); k.Program != "auth-provider oidc" {
		t.Errorf("%+v", k)
	}
	// Any change to the entry changes the digest.
	a, _ := parseKube([]byte(entry(`"server":"https://a:1"`, `"token":"1"`)))
	b, _ := parseKube([]byte(entry(`"server":"https://a:1"`, `"token":"2"`)))
	if a.Digest == b.Digest {
		t.Error("another credential has the same digest")
	}
	for _, bad := range []string{"", "{}", `{"clusters":[],"contexts":[]}`} {
		if _, err := parseKube([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestDiffCounts(t *testing.T) {
	const two = "diff -u -N /tmp/LIVE-1/v1.ConfigMap.ns.a /tmp/MERGED-1/v1.ConfigMap.ns.a\n" +
		"--- /tmp/LIVE-1/v1.ConfigMap.ns.a\t2027-01-01\n+++ /tmp/MERGED-1/v1.ConfigMap.ns.a\t2027-01-01\n@@ -1,3 +1,3 @@\n a\n-b\n+c\n d\n" +
		"--- /tmp/LIVE-1/v1.Secret.ns.s\n+++ /tmp/MERGED-1/v1.Secret.ns.s\n@@ -0,0 +1 @@\n+x\n"
	got, ok := DiffCounts(two)
	if !ok || !slices.Equal(got, []string{"v1.ConfigMap.ns.a +1 -1", "v1.Secret.ns.s +1 -0"}) {
		t.Fatal(got, ok)
	}
	// Content that looks like the header of another object is content.
	got, ok = DiffCounts("--- a/real\n+++ b/real\n@@ -1,2 +1,2 @@\n--- a/fake\n-x\n+++ b/fake\n+y\n")
	if !ok || !slices.Equal(got, []string{"real +2 -2"}) {
		t.Fatal(got, ok)
	}
	for _, bad := range []string{"", "no diff", "--- a\n+++ b\n@@ -1,9 +1,9 @@\n a\n", "--- a\n+++ b\n@@ x @@\n"} {
		if got, ok := DiffCounts(bad); ok && len(got) > 0 {
			t.Errorf("%q: %v", bad, got)
		}
	}
}

// kubectl masks the data of a Secret, but not the copy of its manifest that an
// earlier apply left in an annotation. Only that line, and only in a Secret, goes.
func TestHideAppliedSecrets(t *testing.T) {
	const applied = `{"apiVersion":"v1","kind":"Secret","stringData":{"password":"hunter2"}}`
	object := func(name, body string) string {
		return "--- /t/LIVE-1/" + name + "\n+++ /t/MERGED-1/" + name + "\n@@ -1,2 +1,3 @@\n a: b\n" + body + "\n+c: d\n"
	}
	for _, sign := range []string{" ", "+", "-"} {
		got := HideAppliedSecrets(object("v1.Secret.web.s", sign+"      "+applied))
		if strings.Contains(got, "hunter2") || !strings.Contains(got, "\n"+sign+"      (left out") || !strings.Contains(got, "+c: d\n") {
			t.Errorf("%q: %s", sign, got)
		}
	}
	// The same text elsewhere is shown: leaving it out could hide a change.
	for _, text := range []string{object("v1.ConfigMap.web.s", "+      "+applied),
		object("v1.ConfigMap.web.s", "+++ /t/MERGED-1/v1.Secret.web.s") + "@@ -9 +9 @@\n+      " + applied + "\n", "", "no diff"} {
		if got := HideAppliedSecrets(text); got != text {
			t.Errorf("changed:\n%s\n%s", text, got)
		}
	}
}

func TestDynamicTemplates(t *testing.T) {
	root := t.TempDir()
	write := func(p, s string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o755)
		os.WriteFile(filepath.Join(root, p), []byte(s), 0o644)
	}
	write("c/templates/a.yaml", "a: {{ randAlphaNum 5 }}\nb: {{ lookup \"v1\" \"Secret\" \"n\" \"s\" }}\nc: now is text\n")
	write("c/templates/b.yaml", "a: {{ .Values.a }}\n")
	write("c/charts/sub/templates/_h.tpl", "{{- define \"x\" -}}\n{{ genCA \"a\" 1 }}{{- end }}")
	write("c/charts/p-1.0.0.tgz", "x")
	write("c/README.md", "{{ now }}")
	got, err := DynamicTemplates(root, "c")
	want := []string{"genCA in c/charts/sub/templates/_h.tpl", "lookup in c/templates/a.yaml", "packaged chart, not read: c/charts/p-1.0.0.tgz", "randAlphaNum in c/templates/a.yaml"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%q %v", got, err)
	}
}
