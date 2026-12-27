# Claude Code

`scripts/install.sh` runs `opsforge agent install` for you. From Homebrew, or after an upgrade, run it yourself.

It writes the agent file to `~/.claude/agents/opsforge.md` (under `CLAUDE_CONFIG_DIR` if that is set) and, if there is no `opsforge` MCP entry, adds one for your user:

    claude mcp add --scope user opsforge -- /usr/local/bin/opsforge mcp serve

A file from an earlier version that you did not edit is updated; one you edited is left alone.

## The MCP entry

An entry is OpsForge's only if `claude mcp get opsforge` shows exactly the one above: user scope, `stdio`, that binary, `mcp serve`, and nothing else. Another command, transport, scope or an environment variable makes it another entry: `agent install` does not change it and `agent remove` leaves it. The message gives a command only where it removes that entry and no other:

| Entry shown | Command |
|---|---|
| your user entry | `claude mcp remove --scope user opsforge` |
| local to your home folder, or in its `.mcp.json` | `cd ~ && claude mcp remove --scope local opsforge` (or `project`) |
| anything else | none: edit it by hand |

`agent remove` says `removed` only after `claude` no longer shows the entry. It says `not checked` and exits with an error when it could not look: `claude` is not on your `PATH`, the lookup failed, `.claude.json` cannot be read, or an entry of your home folder hides your user entry. `agent install` adds nothing when the lookup failed or the file cannot be read, and skips an assistant that is not installed.

The match is on the output of `claude` 2.1.352. A version that words it differently makes your own entry look like another one: it is left in place. That output does not show every field of an entry, and shows one argument `mcp serve` the same as two.

## Use it

Start Claude Code in the project folder, ask it to use the `opsforge` agent and state the goal. It gives you a request ID; run `opsforge approve <request_id>` yourself. The agent is told never to approve and never to edit files or run commands directly. Those are instructions to it, not something OpsForge can enforce on an assistant that has its own shell.

## What has been run

- `agent install` and `remove` against `claude` 2.1.352, in temporary home folders: the entry `install` adds; HTTP and environment entries; local and project entries of the home folder; corrupt, unreadable and wrong-shaped configs; no CLI on `PATH`.
- macOS: the agent proposed `main.tf` without writing it (reported by the owner).
- **Not tested:** an in-place upgrade of the agent file outside tests, and use from a Homebrew install.
