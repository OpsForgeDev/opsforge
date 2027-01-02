# OpsForge

OpsForge is a local-first engine that lets an AI system propose infrastructure
and file changes. Nothing runs until you approve it in your own terminal.

The engine holds no AI. You use your own assistant (Claude Code or Copilot CLI).

**Status: 0.0.6, a public beta.** Read the
[release notes](docs/release-notes/0.0.6.md) before you use it. `BUILD.md` says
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
Tools [icon: tool, label: "terraform, kubectl, helm, ansible, docker"]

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

    git clone --branch v0.0.6 https://github.com/OpsForgeDev/opsforge
    cd opsforge
    sh scripts/install.sh

On macOS you can also use Homebrew, which is an unprotected install; see
[Install](docs/getting-started/install.md).

## Limits to know first

- **"Not production" is checked against text, not against where Terraform connects.**
- A program running as you can swap a saved plan before `apply`.
- A cluster can change between `kubernetes.diff` and `kubernetes.apply`, and a host between
  `ansible.check` and `ansible.run`.
- An Ansible check skips commands, and a playbook can act on other machines than the
  confirmed hosts.
- The binaries are not notarized.
- A Homebrew install is unprotected mode.

The protected install runs `docker` without your registry logins, plugins and builders:
any program running as you can change those. In unprotected mode they are used.

- [Install](docs/getting-started/install.md) and [your first approval](docs/getting-started/first-approval.md).
- [Reference](docs/reference/commands.md): commands, MCP tools, operations, files, limits.
- [Threat model](docs/security/threat-model.md) and [known limits](docs/security/known-limits.md).
- [All pages, in order](docs/index.json).

Licence: Apache 2.0, Mirko Lantieri. The binaries include third-party code;
see [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).
