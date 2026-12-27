package changeset

import "testing"

func TestBehaviourFilesAreFlagged(t *testing.T) {
	for _, p := range []string{"CLAUDE.md", "CLAUDE.local.md", "sub/AGENTS.md", ".vscode/tasks.json", ".envrc", "a/.envrc",
		".husky/pre-commit", ".devcontainer/devcontainer.json", ".gitlab-ci.yml", "Makefile", "makefile", "GNUmakefile",
		".circleci/config.yml", "Jenkinsfile", ".claude/settings.json", ".github/workflows/a.yml", ".mcp.json"} {
		if !Flagged(p) {
			t.Error("not flagged:", p)
		}
	}
	for _, p := range []string{"main.tf", "docs/claude.txt", "makefile.md"} {
		if Flagged(p) {
			t.Error("flagged:", p)
		}
	}
}

func TestStateFilesAreRefused(t *testing.T) {
	for _, p := range []string{"prod.tfstate", "a/Prod.TFSTATE", "prod.tfstate.backup", "x.tfstate.1700000000.backup"} {
		if Validate([]Input{{Path: p, Content: "x"}}) == nil {
			t.Error("accepted", p)
		}
	}
	for _, p := range []string{"tfstate.md", "state.tf"} {
		if err := Validate([]Input{{Path: p, Content: "x"}}); err != nil {
			t.Error(p, err)
		}
	}
}
