# Console

Run `opsforge` with no arguments. It lists projects and pending requests, shows a review, rejects with a reason, and shows the history from the audit log. To approve, it starts `opsforge approve` on the same terminal, so the [review screen](../concepts/approvals-and-review.md) and Touch ID or `sudo` are the same. In unprotected mode it shows a warning first.

| Key | Does |
|---|---|
| arrows or `h j k l` | Move; `l` or enter opens, `h` or esc goes back |
| `a` | Approve the request on screen. Only from the review |
| `r` | Reject with a reason |
| `n` | Register a folder, from the project list |
| `H` | History |
| `?` | Help |
| `q` | Quit |

A rejection reason stays on your machine: it is not returned to the assistant.

## What has been run

- Linux: open a project, open a request, approve with `a`, in the end-to-end checks.
- macOS: the owner ran the console check; its result is not recorded.
- **Not tested on a real terminal:** rejecting, history and registering from the console.
