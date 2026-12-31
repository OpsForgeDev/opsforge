# Your first approval

## Set up the approver

An approver is the key that proves a person was present.

    opsforge approver create
    opsforge approver enroll <id>     # macOS: the id that create printed
    opsforge approver enroll          # Linux: no id
    opsforge doctor

- macOS: the key lives in the Secure Enclave. Enrolling and approving use Touch
  ID. Cancelling the prompt approves nothing.
- Linux: the key is root-only. Each approval asks for your `sudo` password, shows
  the operation again, and waits for `yes`. If `sudo` does not ask for a password
  (`NOPASSWD`), approval is refused.

Enrolling writes `/etc/opsforge/approvers` with `sudo`. If that file exists in a
format OpsForge does not read, OpsForge refuses to touch it. Move it aside first.

`opsforge agent install` adds the agent file and the MCP entry for Claude Code
and Copilot CLI. After upgrading OpsForge run it again: a file from an earlier
version that you did not edit is updated, and one you edited is left alone.

## Register the project

In the project folder, run `opsforge init`. See [projects and targets](../guides/projects-and-targets.md).

## A change, end to end

1. Ask your assistant to use the `opsforge` agent and state the goal. This has
   been run with Claude Code and with Copilot CLI.
2. It proposes a change without writing it and returns a request ID. Run
   `opsforge approve <request_id>`. Or run `opsforge`, open the project and the
   request, and press `a`.
3. Read what is shown. Every value that will be bound is listed, and files are
   shown as a diff. A long review is paged, and can be approved only after the
   last page; the summary above the question lists files and warnings.
4. Approve with Touch ID or `sudo`.

A request waits 15 minutes. An approval lasts 5, from when you answer `a`.

More: [Claude Code](../guides/claude-code.md), [Copilot CLI](../guides/copilot-cli.md), [the review screen](../concepts/approvals-and-review.md).
