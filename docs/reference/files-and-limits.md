# Files and limits

## Files

| Path | Holds |
|---|---|
| `~/Library/Application Support/opsforge` (macOS), `~/.local/state/opsforge` (Linux; `$XDG_STATE_HOME/opsforge` if that is set to an absolute path) | Projects, requests, artifacts, audit log; on macOS also the wrapped Secure Enclave key |
| `/etc/opsforge/approvers` | Enrolled public keys |
| `/etc/opsforge/keys` (Linux) | Signer keys, root only |
| `/usr/local/libexec/opsforge-docker/config.json` | The only home and config that `docker` gets from a protected install |
| `/usr/local/libexec/opsforge-signer`, `opsforge-helper` | Signer (Linux), Touch ID helper (macOS). A `--user` install on macOS has the helper in `~/.local/libexec` |

The file `theme` in that state directory holds the name of the console's theme,
and nothing else. `OPSFORGE_THEME` overrides it; see [themes](../guides/console.md#themes).

The folder `open` there holds an empty file for each request that is not closed. It
is a list, not a record: nothing is approved because of it.

Saved requests hold proposed file contents. Saved plans, diffs, checks and rendered manifests
can hold secrets.
The state directory is readable only by you.

## Limits

See [known limits](../security/known-limits.md). In addition:

- Change sets: at most 50 text files, 256 KiB each, 1 MiB in total; ASCII paths;
  nothing under `.git` or `.terraform`; no state files (`*.tfstate` and
  their backups); no deletions.
- The audit log takes entries caused by an assistant up to 48 MiB, apart from
  cancels of its waiting requests, and is read up to 64 MiB.
- A step's `directory`, `file` and `context` cannot be in `.git`. A Terraform
  step is refused when `.git`, `.terraform/providers` or the `.git` folder of a
  downloaded module holds a `.tf` or `.tf.json` file: those folders are not
  bound to the approval. A branch named like `x.tf` does this too.
- A diff, check or rendered manifest is at most 4 MiB. A chart or manifest folder has the
  limits of a build context and may not contain links.
- A project tree bound to Terraform or Ansible, or a Docker build context, is at most 50,000
  files and 2 GiB, and may not contain links.
- Terraform plans with actions, deferred changes or unknown properties are
  refused.
- Local modules outside the project root are not bound to the approval.
