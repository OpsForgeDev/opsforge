# OpsForge

OpsForge is a local-first engine that lets an AI system propose infrastructure
and file changes. Nothing runs until you approve it in your own terminal.

The engine holds no AI. You use your own assistant (Claude Code or Copilot CLI).

**Status: 0.0.1 in development. Not released.** `BUILD.md` says what has been
tested and what has not.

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

In 0.0.1 Docker works only in unprotected mode. `docker` runs plugins and
credential helpers that any program running as you can change, so the protected
install does not run it.

- [Guide](docs/guide.md): install, set up, first change.
- [Reference](docs/reference.md): commands, operations, files, limits.
- [Threat model](docs/threat-model.md): what is and is not protected.

Licence: Apache 2.0, Mirko Lantieri. The binaries include third-party code;
see [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES).
