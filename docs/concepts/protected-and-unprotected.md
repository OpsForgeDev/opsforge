# Protected and unprotected mode

| Mode | How you get it | What it means |
|---|---|---|
| Protected | `sh scripts/install.sh` | Root-owned files in `/usr/local`. Only tools you cannot change without root are run |
| Unprotected | `install.sh --user`, or Homebrew | A program running as you can replace OpsForge or the tools it runs. The review says so |

`opsforge doctor` says which mode you are in.

The `--user` install and uninstall have been run on Linux arm64 in a container,
and on macOS from a local build in a temporary home folder. **No approval has
been made from a `--user` install on macOS.** Docker runs in
both modes, with less of your setup in the protected one; see
[Docker](../guides/docker.md#protected-mode).
