# How it works

OpsForge is a local-first engine that lets an AI system propose infrastructure
and file changes. Nothing runs until you approve it in your own terminal. The
engine holds no AI: you use your own assistant (Claude Code or Copilot CLI).

The diagram is in Eraser.io syntax.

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

1. The assistant proposes a change through the [MCP tools](../reference/mcp-tools.md). It is saved as a request; nothing is written or run.
2. You review it in your terminal, with `opsforge approve <id>` or the [console](../guides/console.md).
3. You prove you are present, with Touch ID or `sudo`.
4. The engine checks that nothing changed, records the step in the audit log and runs it.
