# Threat model (0.0.6)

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
| Approval reused or applied to something else | Canonical operation digest, nonce, expiry 5 minutes after the person approves | S2 |
| Change between review and run | Operation rebuilt and compared just before start | S3 |
| Injection through parameters | Closed catalog, per-parameter validation, argument lists, no shell | S4 |
| Hostile environment redirects a tool | Allowlisted child environment, confirmed targets | S5 |
| A production target marked as test | Unconfirmed is production, and so is a place in the configuration or `~/.aws/config` that was not confirmed. Read from text: no proof of where Terraform connects | S6 |
| A context that later leads to another cluster | The server is confirmed by a person and compared before each step; the whole kubeconfig entry is bound | S2, S6 |
| Home folder files change what `kubectl` or `helm` does | `kuberc` and Helm plugins are switched off | S4 |
| An inventory that later leads to other hosts | The hosts are confirmed by a person and compared before each step | S2, S6 |
| Home folder files change what Ansible does | An empty home and configuration for each run, no ssh configuration. In protected mode the interpreter, the program that reads the inventory and every module folder belong to root | S2, S5 |
| A playbook acts on other machines than its inventory | A warning from the text only; see known limits | S6 |
| `docker` starts plugins, credential helpers or `ssh` that the user can change | In protected mode: a root-owned home and config, the system's `PATH`, no plugin from a system folder that others can change, no `ssh://` | S2, S5 |
| Unreviewed artifact applied | Reference must match a successful audited step | S7 |
| Action without a trace | Hash-chained audit; no record, no run | S8 |
| Secrets leak into logs or to the assistant | No output, content or values are logged or returned | S9 |
| Signer or key replaced | Root-owned paths checked before use | S10 |
| A change is buried in a long or badly compared review | Minimal diff, paging before approval, summary next to the question | S2 |
| Terminal escape sequences hide what is approved | All shown text is escaped, including bidirectional controls | S2 |

What is not protected: [known limits](known-limits.md).
