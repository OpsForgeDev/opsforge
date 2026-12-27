# File changes

The assistant proposes whole new files with `change_propose`. Nothing is written until you approve the request, and the review shows a diff.

- A change set in which every file already has the proposed content is refused
  by `change_propose` and at approval. In a mixed set such files are shown as
  unchanged and not written. `change_validate` checks format only: it takes no
  project.
- That refusal tells a caller whether its content matches a file it may write,
  without review or audit entry. See the [threat model](../security/threat-model.md).
- Change sets: at most 50 text files, 256 KiB each, 1 MiB in total; ASCII paths;
  nothing under `.git` or `.terraform`; no state files (`*.tfstate` and
  their backups); no deletions.
- The review flags files that change how these behave. Assistants: `.claude`,
  `CLAUDE.md`, `CLAUDE.local.md`, `AGENTS.md`, `AGENTS.override.md`,
  `GEMINI.md`, `.codex`, `.cursor`, `.cursorrules`, `.windsurf`,
  `.windsurfrules`, `.clinerules`, `.mcp.json`. Editors and shells: `.vscode`,
  `.idea`, `.zed`, `*.code-workspace`, `.devcontainer`, `.envrc`, `mise.toml`,
  `.mise.toml`, `flake.nix`. Build and CI: `.github`, `.gitlab`, `.gitlab-ci.yml`,
  `.circleci`, `.travis.yml`, `azure-pipelines.yml`, `bitbucket-pipelines.yml`,
  `Jenkinsfile`, `Makefile`, `GNUmakefile`, `*.mk`, `justfile`, `Taskfile.yml`,
  `Taskfile.yaml`, `package.json`,
  `.husky`, `.pre-commit-config.yaml`. Git: `.gitmodules`, `.gitattributes`.
  Letter case is ignored. Other files can do this too.

**Padding can bury a change from a person who does not read.** Read the line counts in the summary; see [known limits](../security/known-limits.md).
