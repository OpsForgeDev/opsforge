# When it refuses

OpsForge fails closed: when it cannot be sure, nothing runs. `opsforge doctor` shows what would stop or weaken an approval.

## Approving

| Message | What to do |
|---|---|
| `no approver is enrolled` | `opsforge approver create`, then `opsforge approver enroll <id>` (no id on Linux) |
| `this needs a person at a terminal` | Run it yourself, in your own terminal |
| `sudo does not ask for a password (NOPASSWD)` | Approval needs `sudo` to ask for a password |
| `Not approved: approval is offered after the last row` | Press enter through every page, then answer |
| `the request expired` | A request waits 15 minutes. Propose again |
| `the approval expired; nothing was run` | An approval lasts 5 minutes, counted from before the review is shown. Approve again, or propose again if the request is closed |
| `another operation is running for this project` | Approve again when it ends |

## Running

| Message | What to do |
|---|---|
| `something changed since the review` | A file, target or binary changed. Propose again |
| `project files changed since the plan` | Plan again |
| `can be changed without root` | The message names a root-owned copy later on `PATH`, or says how to make one. OpsForge never switches by itself |
| `Docker works only in unprotected mode` | Expected in 0.0.1 on a protected install. Do not work around it |
| `set a confirmed DOCKER_HOST` | `opsforge project target <project> <environment>` |
| `the current buildx builder is not the daemon's own` | `docker buildx use default` |
| `audit chain broken` | Nothing runs until you deal with the log. OpsForge does not repair it |
| status `unknown` | The process died mid-run. Check the real state yourself; it is never run again |
| `the target changed since the plan`, `the terraform binary changed since the plan` | Plan again |
| `a folder left out of the approval may not hold Terraform configuration` | Move the `.tf` or `.tf.json` file out of `.git` or `.terraform/providers`. A branch named like `x.tf` does this too |
| `links and special files are refused` | A project tree bound to Terraform or a build context may not contain them |

## Proposing and setup

| Message | What to do |
|---|---|
| `nothing to change: every file already has this content` | There is nothing to approve |
| `too many requests are waiting` | At most 16 wait. Approve or reject some, or let them expire |
| `... was changed and is not overwritten` | You edited the agent file; it is left as it is |
| `an MCP server named opsforge is not the user entry for this binary` | The message names the command that removes it; then run `opsforge agent install` |
