# Protected and unprotected mode

| Mode | How you get it | What it means |
|---|---|---|
| Protected | `sh scripts/install.sh` | Root-owned files in `/usr/local`. Only tools you cannot change without root are run |
| Unprotected | `install.sh --user`, or Homebrew | A program running as you can replace OpsForge or the tools it runs. The review says so |

`opsforge doctor` says which mode you are in.

**The `--user` install has not been tested.** Docker runs only in unprotected mode; see [Docker](../guides/docker.md).
