package changeset

import "testing"

func TestBehaviourFilesAreFlagged(t *testing.T) {
	for _, p := range []string{"CLAUDE.md", "CLAUDE.local.md", "sub/AGENTS.md", ".vscode/tasks.json", ".envrc", "a/.envrc",
		".husky/pre-commit", ".devcontainer/devcontainer.json", ".gitlab-ci.yml", "Makefile", "makefile", "GNUmakefile",
		".circleci/config.yml", "Jenkinsfile",
		"GEMINI.md", "AGENTS.override.md", ".codex/config.toml", ".cursorrules", ".cursor/rules/a.mdc", ".windsurfrules",
		".windsurf/rules/a.md", ".clinerules", ".idea/workspace.xml", ".zed/tasks.json", "a.code-workspace", "mise.toml",
		".mise.toml", "flake.nix", "justfile", "Taskfile.yml", "Taskfile.yaml", "rules.mk", "package.json",
		".pre-commit-config.yaml", ".travis.yml", "azure-pipelines.yml", "bitbucket-pipelines.yml", ".gitlab/ci.yml",
		".gitmodules", ".gitattributes", ".claude/settings.json", ".github/workflows/a.yml", ".mcp.json"} {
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
