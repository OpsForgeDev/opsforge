# Threat model (0.0.1)

## What is protected

The developer's files, infrastructure and credentials, and the meaning of an
approval: what was shown is what runs.

## Actors

| Actor | Trust |
|---|---|
| The developer at their terminal | Trusted |
| root | Trusted |
| The assistant (through MCP) | Untrusted. May be prompt-injected |
| Project files, tool output, MCP input | Untrusted data |
| A program running as the developer | Partly: it cannot approve, see limits below |

## Threats and controls

| Threat | Control | Requirement |
|---|---|---|
| Assistant approves its own request | Signature needs presence (Secure Enclave) or a sudo password; no flag or variable | S1 |
| Approval reused or applied to something else | Canonical operation digest, nonce, 5 minute expiry | S2 |
| Change between review and run | Operation rebuilt and compared just before start | S3 |
| Injection through parameters | Closed catalog, per-parameter validation, argument lists, no shell | S4 |
| Hostile environment redirects a tool | Allowlisted child environment, confirmed targets | S5 |
| Production treated as test | Unconfirmed is production | S6 |
| Unreviewed artifact applied | Reference must match a successful audited step | S7 |
| Action without a trace | Hash-chained audit; no record, no run | S8 |
| Secrets leak into logs or to the assistant | No output, content or values are logged or returned | S9 |
| Signer or key replaced | Root-owned paths checked before use | S10 |
| A change is buried in a long or badly compared review | Minimal diff, paging before approval, summary next to the question | S2 |
| Terminal escape sequences hide what is approved | All shown text is escaped, including bidirectional controls | S2 |

## Not protected (known limits)

- **Docker, in unprotected mode, the only mode that runs it in 0.0.1.** `docker`
  loads plugins and settings from `~/.docker`, and runs `docker-credential-*`
  helpers and `ssh` from your `PATH`. A program running as you can change these.
  What it plants runs with your approval, and can run while the review is being
  prepared. The protected install refuses Docker for this reason; see
  [decision record 0003](decisions/0003-docker-in-protected-mode.md).
- **Terraform can start `docker`, or any program, also in protected mode.** A
  provisioner or an `external` data source runs what it names, from your `PATH`
  and with your `HOME`, once you approve the step. So a planted Docker plugin can
  run under an approved Terraform step. The review warns about provisioners and
  `external` data sources; see [what the warning misses](reference.md#programs-terraform-runs).
  That a planted plugin runs this way is read from the code, not tested.
- Terraform also reads settings from your home folder (`~/.terraformrc`), which
  can redirect providers. Not tested.
- **The "nothing to change" refusal is a content check.** `change_propose` tells a
  caller whether its content equals a file, with no review and nothing recorded: a
  matching guess leaves no request and no audit entry. A wrong guess leaves a
  pending request, which the caller can cancel. It applies only to paths that
  `change_propose` may write (not `.git`, `.terraform`, state files, links or
  anything outside the project). Those paths include `.env`, `*.tfvars` and keys
  in the project, so an assistant that may not read such a file could confirm a
  short secret by guessing.

- **"Not production" describes the confirmed target, not what Terraform does.**
  The banner and target come from environment variables. A `provider` or
  `backend` block can name another account. The review warns about the arguments
  it [knows](reference.md#targets-set-in-terraform-configuration). It does not
  prove where a step goes, and these pass without a warning:
  - no profile or region set anywhere: the tool's default account is used;
  - an argument that is not in the list, including `environment` (the Azure
    cloud), and arguments of providers not considered;
  - settings in credentials and configuration files in your home folder;
  - a module outside the project, or a remote one that `init` has not yet
    downloaded;
  - a provider that picks an account itself, or a program run by a provisioner
    or `external` data source.

  Read the diff and the plan.
- **The saved plan can be swapped just before `apply`.** The plan is checked
  when the operation is rebuilt, then `terraform` opens it again from a folder
  you can write. A program running as you can replace it in between, and what it
  puts there runs under your approval. Not tested. It is not closed: a file you
  can write can be changed by any program running as you.
- **Proposals are not rate limited and nothing is pruned.** An assistant that
  proposes and cancels in a loop grows the state folder without bound: 120
  cycles of 1 MiB left about 120 MiB. The audit log grows by about 680 bytes a
  cycle and is read whole, up to 64 MiB. By arithmetic, roughly 99,000 cycles
  pass that limit, after which nothing can run. No tool rotates the log.
- **`.git` is not part of the tree bound to a Terraform step.** A step cannot
  run in `.git`, but a `module` whose source points into it is not bound.
  Another program writing there can change it after the review.
- Paging shows that a review reached the screen, not that it was read.
- Unprotected mode (Homebrew, user folder): a program running as the user can
  replace OpsForge itself.
- A fake `sudo` prompt can capture the password.
- An assistant with its own shell can act outside OpsForge.
- With `NOPASSWD` sudo, a program running as the user can enroll its own
  approver key. Linux approval is refused; on macOS `doctor` cannot detect it.
- The audit chain has no external anchor: someone who can write the file can
  rewrite the whole chain, or drop its last lines, undetected.
- Project records are user files. A program running as the user can edit a
  confirmed target; the value is shown again at every approval.
- `terraform plan` and `init` run providers, modules and `external` data sources
  chosen by the configuration. That is why they need approval.
- A file changed during `terraform plan` and restored is not detected.
- A tool is hashed just before start; a swap in the gap between hash and exec is
  not detected.
- Probing a tool's version runs that binary before the approval.
