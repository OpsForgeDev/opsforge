# OpsForge Homebrew tap

[OpsForge](https://github.com/OpsForgeDev/opsforge) lets an AI assistant propose
infrastructure and file changes. Nothing runs until you approve it in your own
terminal.

    brew install OpsForgeDev/tap/opsforge

macOS on Apple silicon only. On Linux use the
[install script](https://github.com/OpsForgeDev/opsforge/blob/main/docs/getting-started/install.md).

## This is an unprotected install

Homebrew's files belong to your user. **A program running as you can replace
OpsForge, or a tool it runs, and then an approval means nothing.** OpsForge says so
each time the console starts and at every approval. If that is not acceptable, use
the
[protected install](https://github.com/OpsForgeDev/opsforge/blob/main/docs/getting-started/install.md),
which is root-owned. Do not keep both: the one that comes first on your `PATH` runs.

## Set up

    opsforge approver create
    opsforge approver enroll <id>     # the id that create printed; asks for sudo
    opsforge agent install            # Claude Code and Copilot CLI
    opsforge doctor

`doctor` warns that the install is unprotected. That is expected here. Then follow
[your first approval](https://github.com/OpsForgeDev/opsforge/blob/main/docs/getting-started/first-approval.md).

## Upgrade

    brew upgrade opsforge
    opsforge agent install

Restart your assistant afterwards, so that it starts the new version.

## Remove

    opsforge agent remove
    brew uninstall opsforge

Your keys, approvers and history are left in place.
