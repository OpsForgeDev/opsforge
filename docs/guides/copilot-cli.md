# Copilot CLI

`scripts/install.sh` runs `opsforge agent install` for you. From Homebrew, or after an upgrade, run it yourself.

It writes the agent file to `~/.copilot/agents/opsforge.agent.md` (under `COPILOT_HOME` if that is set) and, if there is no `opsforge` MCP entry, adds one for your user:

    copilot mcp add opsforge -- /usr/local/bin/opsforge mcp serve

A file from an earlier version that you did not edit is updated; one you edited is left alone.

## The MCP entry

An entry is OpsForge's only if `copilot mcp get opsforge --json` shows exactly the one above: your user entry, that binary, `mcp serve`, all tools, enabled, and no `timeout`, `cwd` or `env`. Anything else is another entry: `agent install` does not change it and `agent remove` leaves it. For a user entry the message names `copilot mcp remove opsforge`. That command does not reach a workspace entry: the message names the file to edit instead.

The match covers only the fields `copilot mcp get` shows. A field it does not show, for example a `note` you added yourself, is not seen: an entry for this binary with such a field counts as OpsForge's, and `agent remove` removes it, the field included.

`agent remove` says `removed` only after `copilot` no longer shows the entry. It says `not checked` and exits with an error when it could not look: the lookup failed, or a workspace entry hides your user entry. The same when `copilot` is not on your `PATH` but its agent file or `mcp-config.json` is there; with neither, `copilot` is skipped. `agent install` adds nothing when the lookup failed, and skips an assistant that is not installed.

The entry is read from what `copilot` writes to stdout, so warnings on stderr, for example about your settings file, do not change the answer. The match is on the output of `copilot` 1.0.129. A version that reports the entry differently makes your own entry look like another one: it is left in place.

## Use it

Start Copilot CLI in the project folder, ask it to use the `opsforge` agent and state the goal. It gives you a request ID; run `opsforge approve <request_id>` yourself. The agent is told never to approve and never to edit files or run commands directly. Those are instructions to it, not something OpsForge can enforce on an assistant that has its own shell.

## What has been run

- `agent install` and `remove` against `copilot` 1.0.129, in temporary home folders: the entry `install` adds; HTTP and environment entries; a workspace entry; corrupt, unreadable and wrong-shaped configs; settings files that make `copilot` print warnings; no CLI on `PATH`, with and without files left behind.
- **Not tested:** with a signed-in account, which may make `copilot` print more.
- macOS, checked by hand: started in a project folder, it proposed into that project without being given its name; the request was approved and applied.
- **Not tested:** the instructions for Kubernetes, Helm, Docker and Ansible, Copilot started outside any registered project, an in-place upgrade of the agent file outside tests, and use from a Homebrew install.
