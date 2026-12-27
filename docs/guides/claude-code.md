# Claude Code

`scripts/install.sh` runs `opsforge agent install` for you. From Homebrew, or after an upgrade, run it yourself.

It writes the agent file to `~/.claude/agents/opsforge.md` (under `CLAUDE_CONFIG_DIR` if that is set) and, if there is no `opsforge` MCP entry, adds one for your user:

    claude mcp add --scope user opsforge -- /usr/local/bin/opsforge mcp serve

A file from an earlier version that you did not edit is updated; one you edited is left alone. An `opsforge` MCP entry that is not yours for this binary is not changed, and the message names the command to remove it. The named command removes a user entry; if `claude` says there is none, the entry is local to your home folder: `cd ~ && claude mcp remove --scope local opsforge`. `opsforge agent remove` deletes an unchanged agent file, and the `opsforge` MCP entry only if it is your user entry for this binary. Any other entry is left in place, and the message names the command to remove it. An entry of your home folder hides your user entry from `claude mcp get`: then neither is removed. Remove the hidden one with the named command.

## Use it

Start Claude Code in the project folder, ask it to use the `opsforge` agent and state the goal. It gives you a request ID; run `opsforge approve <request_id>` yourself. The agent is told never to approve and never to edit files or run commands directly. Those are instructions to it, not something OpsForge can enforce on an assistant that has its own shell.

## What has been run

- `agent install` and `remove` against `claude` 2.1.352.
- macOS: the agent proposed `main.tf` without writing it (reported by the owner).
- **Not tested:** an in-place upgrade of the agent file outside tests, and use from a Homebrew install.
