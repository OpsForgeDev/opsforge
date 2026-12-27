# Copilot CLI

`scripts/install.sh` runs `opsforge agent install` for you. From Homebrew, or after an upgrade, run it yourself.

It writes the agent file to `~/.copilot/agents/opsforge.agent.md` (under `COPILOT_HOME` if that is set) and, if there is no `opsforge` MCP entry, adds one for your user:

    copilot mcp add opsforge -- /usr/local/bin/opsforge mcp serve

A file from an earlier version that you did not edit is updated; one you edited is left alone. An `opsforge` MCP entry that is not yours for this binary is not changed, and the message names the command to remove it. `opsforge agent remove` deletes an unchanged agent file, and the `opsforge` MCP entry only if it is your user entry for this binary. Any other entry is left in place, and the message names the command to remove it.

## Use it

Start Copilot CLI in the project folder, ask it to use the `opsforge` agent and state the goal. It gives you a request ID; run `opsforge approve <request_id>` yourself. The agent is told never to approve and never to edit files or run commands directly. Those are instructions to it, not something OpsForge can enforce on an assistant that has its own shell.

## What has been run

- `agent install` and `remove` against `copilot` 1.0.129.
- macOS: started in a project folder, it proposed into that project without being given its name; approved and applied (reported by the owner).
- **Not tested:** Copilot started outside any registered project, an in-place upgrade of the agent file outside tests, and use from a Homebrew install.
