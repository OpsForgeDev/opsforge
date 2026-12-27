# OpsForge

OpsForge is a local-first engine that lets an AI system propose infrastructure
and file changes. Nothing runs until you approve it in your own terminal.

The engine holds no AI. You use your own assistant (Claude Code or Copilot CLI).

**Status: 0.0.1, a public beta.** Read the
[release notes](docs/release-notes/0.0.1.md) before you use it. `BUILD.md` says
what has been tested and what has not.

```
// Eraser.io cloud architecture
direction right
Developer [icon: user]
Assistant [icon: bot, label: "OpsForge agent in Claude Code or Copilot CLI"]
Engine host [icon: monitor] {
  MCP server [icon: plug]
  Console [icon: terminal]
  Approver [icon: shield]
  Signer [icon: key, label: "Touch ID helper or sudo signer"]
  State [icon: database]
}
Tools [icon: tool, label: "terraform, docker"]

Developer > Assistant: goal
Assistant > MCP server: propose (stdio)
MCP server > State: saved request
Developer > Console: review
Console > Approver: same terminal
Approver > Signer: canonical operation
Approver > State: audit, single use
Approver > Tools: approved operation
```

## Install

macOS on Apple silicon, or Linux on arm64 or amd64:

    git clone --branch v0.0.1 https://github.com/OpsForgeDev/opsforge
    cd opsforge
    sh scripts/install.sh

This has been run from the published release on an Apple silicon Mac, giving a
protected install; Touch ID approval from that install has not been run. It has
not been run from the release on Linux.

## Limits to know first

- **"Not production" is not enforced on where Terraform connects.**
- A program running as you can swap a saved plan before `apply`.
- The binaries are not notarized.
- A Homebrew install is unprotected mode. Adding the agent and approving with
  Touch ID from a Homebrew install are untested.

In 0.0.1 Docker works only in unprotected mode, and is untested there. `docker` runs plugins and
credential helpers that any program running as you can change, so the protected
install does not run it.

- [Install](docs/getting-started/install.md) and [your first approval](docs/getting-started/first-approval.md).
- [Reference](docs/reference/commands.md): commands, MCP tools, operations, files, limits.
- [Threat model](docs/security/threat-model.md) and [known limits](docs/security/known-limits.md).
- [All pages, in order](docs/index.json).

Licence: Apache 2.0, Mirko Lantieri. The binaries include third-party code;
see [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).
