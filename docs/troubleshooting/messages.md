# When it refuses

OpsForge fails closed: when it cannot be sure, nothing runs. `opsforge doctor` shows what would stop or weaken an approval.

Messages marked † were read from the code and not triggered. The others were
triggered, most on Linux arm64 in a container; those about the agent file and
MCP entry on macOS in temporary home folders.

## Approving

| Message | What to do |
|---|---|
| `no approver is enrolled` | `opsforge approver create`, then `opsforge approver enroll <id>` (no id on Linux) |
| `approvers file has an unknown format` | Move `/etc/opsforge/approvers` aside, then enroll again |
| `this needs a person at a terminal` | Run it yourself, in your own terminal |
| `sudo does not ask for a password (NOPASSWD)` | Remove the `NOPASSWD` rule for your user: approval needs `sudo` to ask |
| `Not approved: approval is offered after the last row` | Run `opsforge approve <id>` again, press only enter at each page, then answer |
| `the request is expired`, or `(status is expired)` if it expired while Touch ID or `sudo` was asked | A request waits 15 minutes, reading included. Propose again |
| `the request expired` † | The same limit, reached just as the approval was recorded. Nothing ran. Propose again |
| `the project is not registered: request ... is expired` † (`opsforge init`) | The request lapsed before it was approved. Run `opsforge init` again |
| `operation has expired`, then `the signer did not sign` (Linux) | An approval lasts 5 minutes from your answer `a`. The request stays pending: approve again |
| `approval has expired` (macOS) †, `the approval expired; nothing was run` † | The same limit. Approve again, or propose again if the request is closed |
| `another operation is running for this project` | Approve again when it ends |

## Running

| Message | What to do |
|---|---|
| `... changed since the proposal` | A file of a change set was edited after it was proposed. Propose again |
| `something changed since the review` | A file, target or binary changed during the review. Propose again |
| `project files changed since the plan` | Plan, show the plan and apply again |
| `the configuration uses AWS and nothing says which account` | Run the command it names and set `AWS_PROFILE`; see [where a step acts](../guides/terraform.md#where-a-step-acts) |
| `treated as PRODUCTION: you have not confirmed these places` | A warning. Check the `target place` lines. If they are right, run the command it names |
| `the places changed since you confirmed them` | Run `opsforge project target` again |
| `cannot read ~/.aws/config` | It must be a readable file of at most 1 MiB |
| `the target changed since the plan`, `the terraform binary changed since the plan` | Plan, show the plan and apply again |
| `set a confirmed KUBE_CONTEXT`, `KUBE_SERVER` or `KUBE_NAMESPACE` | `opsforge project target <project> <environment>` |
| `the context ... now leads to` | The kubeconfig changed since you confirmed the server. If the new one is right, run the command it names |
| `kubectl cannot read the context` | `kubectl config get-contexts` shows the names |
| `it reads the kubeconfig, also for Helm` | Install `kubectl`: Helm steps need it too |
| `the kubeconfig gets its credential from a program` | Expected on a protected install. Use a context with a certificate or token |
| `no reviewed kubernetes.diff`, `no reviewed helm.template`, `no reviewed ansible.check` | Run that step first and use the reference it gives |
| `was already used` | A diff, manifest or check works once. Run the step it names again |
| `was made with other parameters`, `files changed since the` | The path, chart, release, values or action differ. Run the step it names again |
| `the cluster, or the kubeconfig entry for it, changed` | A renewed credential counts too. Run the step it names again |
| `is missing or goes through a link` | Name the real file or folder |
| `set a confirmed ANSIBLE_INVENTORY`, `set a confirmed ANSIBLE_HOSTS` | `opsforge project target <project> <environment>` |
| `the inventory ... now leads to` | Compare the two lists. If the new one is right, run the command in the message |
| `the inventory, host ...` | Only ssh and local connections to a fixed address work. Write the address, port and user as plain values |
| `Ansible cannot read the inventory` † | It must be an INI or YAML file. `ansible-inventory -i <file> --list` says what is wrong |
| `is missing: it reads the inventory` † | `ansible-inventory` must be in the same folder as `ansible-playbook`. Install `ansible-core` again |
| `protected mode does not run this Ansible` | A file of Ansible or its Python can be changed without root. The message names it; see [Ansible](../guides/ansible.md#protected-mode) |
| `this Ansible does not keep to the home and configuration it is given` | Install `ansible-core` 2.14 or later |
| `the playbook matches no host of the inventory` | `hosts:` in the playbook names no group or host of the confirmed inventory |
| `Host key verification failed` | Connect to the host once with `ssh`, and compare its key |
| `can be changed without root` | The message names a root-owned copy later on `PATH`, or says how to make one. OpsForge never switches by itself |
| `the Docker folder of the protected install is missing or can be changed`, `does not hold exactly what the protected install put there` | Run `scripts/install.sh` of this version again. If the message names another file in the folder, remove that file with `sudo` |
| `protected mode cannot use the Compose plugin` | The message names the folder or file that others can change. Root alone must be able to. Builds do without plugins; see [Docker](../guides/docker.md#protected-mode) |
| `protected mode does not use a DOCKER_HOST with ssh://` | Use a local socket: `opsforge project target <project> <environment>` |
| `... is a development version and has no release` | `install.sh` of a branch cannot download. Build with `scripts/release.sh` and use `--from`, or check out a release tag |
| `set a confirmed DOCKER_HOST` | `opsforge project target <project> <environment>` |
| `the buildx builder named default is not the daemon's own` | Remove the file `instances/default` from your buildx folder, usually `~/.docker/buildx` |
| `the last entry of the audit log is broken` | The same as the next row, found when an assistant proposed or cancelled |
| `audit chain broken` | Nothing runs while the log is broken, and OpsForge does not repair it. Keep a copy as evidence and move `audit.log` out of the [state folder](../reference/files-and-limits.md). A new log starts, and earlier plans and builds no longer count: plan or build again |
| `audit.log: record too large` | The audit log passed 64 MiB. [Start a new one](../guides/console.md#when-the-audit-log-is-nearly-full) |
| `the request is unknown` | The process died mid-run. The assistant sees `closed`. Check the real state yourself; it is never run again |
| `a folder left out of the approval may not hold Terraform configuration` | Move or rename the `.tf` or `.tf.json` file named. It is in `.git`, in `.terraform/providers` or in the `.git` of a downloaded module. A branch named like `x.tf` does this too |
| `links and special files are refused` | Replace the link named with a real file or folder. A project tree bound to Terraform or Ansible, or a build context may not contain links |

## Proposing and setup

| Message | What to do |
|---|---|
| `nothing to change: every file already has this content` | There is nothing to approve |
| `too many requests are waiting` | At most 16 wait. Approve or reject some, or let them expire |
| `OpsForge accepts no more proposals from assistants` | The audit log is nearly full. [Start a new one](../guides/console.md#when-the-audit-log-is-nearly-full) |
| `this operation has no target; do not name an environment` | Propose it again without an environment |
| `... was changed and is not overwritten` | You edited the agent file; it is left as it is. To get the shipped one, move yours away and run `opsforge agent install` |
| `an MCP server named opsforge is not the user entry for this binary; not changed` (`agent install`) | Remove the entry as the message says, then `opsforge agent install` |
| `... not the user entry for this binary; left in place` (`agent remove`) | The entry was not removed. If you want it gone, do what the message says |
| `your user MCP entry is not checked` | An entry of your home folder hides it, or the output is not one OpsForge knows. Remove the hiding entry as the message says, then run `opsforge agent remove` again |
| `MCP entry not checked: ... failed` | Run the named command in your home folder and repair what it reports |
| `MCP entry not checked: cannot read ...` | The file must be readable and hold a JSON object. `claude` replaces some damaged files when it runs: check that your servers are still in it |
| `MCP entry not checked: ... has an opsforge entry that claude does not show` | Correct or delete `mcpServers.opsforge` in that file |
| `not on PATH; MCP entry not checked` | The assistant's agent file or MCP config is there, but not its CLI. Put the CLI on your `PATH` and run `opsforge agent remove` again, or delete the entry by hand |
| `removing the MCP server failed: ...` or `... but an opsforge entry is still shown` † | The entry is still there. Remove it with the assistant's own command |
