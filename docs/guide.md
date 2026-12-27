# Guide

This guide follows what has been run: a protected install on macOS (Apple
silicon) with Touch ID, and on Linux (arm64, and amd64 under emulation) in a
container. Terraform has been run with the built-in `terraform_data` resource
only: **no provider and no cloud account has been tested.**

## Install

You need macOS on Apple silicon, or Linux on arm64 or amd64.

    git clone --branch v0.0.1 https://github.com/OpsForgeDev/opsforge
    cd opsforge
    sh scripts/install.sh

The script downloads the archive and `SHA256SUMS` from the 0.0.1 release and
checks one against the other. That catches a damaged download, not a replaced
release.

These commands have been run from the published release on an Apple silicon Mac:
the script downloaded from the release, installed, and `opsforge doctor` said
protected. **Touch ID approval from that install has not been run, and the
install has not been run from the release on Linux.**

To build from source instead, with Go 1.27 and on macOS the Xcode command line
tools:

    sh scripts/release.sh
    sh scripts/install.sh --from dist

The binaries are not notarized. macOS is expected to block an archive downloaded
with a browser; use the script.

Homebrew (`brew install OpsForgeDev/tap/opsforge`) installs in **unprotected
mode**, where a program running as you can replace OpsForge. `brew install` and
`brew test` passed on an Apple silicon Mac; the test only prints the version.
**Adding the agent and approving with Touch ID from a Homebrew install are
untested.**

This is the **protected** install: root-owned files in `/usr/local`.

Protected mode only runs tools that you cannot change without root. A tool your
user can change is refused; install a root-owned copy in a folder that comes
first on your `PATH`.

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

## Register a project

In the project folder:

    opsforge init

It asks for a name. Registering needs an approval; if you reject it or leave it
pending, `init` prints the request ID and ends with an error.

It then asks for environments until you press enter. In a folder that is already
registered, `init` goes straight to this step and lists the ones that are set. To
change one of those, type its name and then `edit`.

For each environment say whether it is production. Only a typed `no` marks a new
or unconfirmed one as not production. When you edit a confirmed one, its current
value is shown and enter keeps it. If nothing differs, no request is made.
Each answer is checked as you type it; see the
[formats](reference.md#target-variables).

Target variables are `AWS_PROFILE`, `AWS_REGION`, `TF_WORKSPACE`, `DOCKER_HOST`
and `REGISTRY`. Only values you enter here reach a tool. Your shell's values do
not. Registering needs an approval. A protected install does not ask for
`DOCKER_HOST` or `REGISTRY`, which only Docker uses.

Docker is **experimental** and in 0.0.1 works **only in unprotected mode**
(`install.sh --user` or Homebrew). The protected install refuses `docker.*`:
`docker` runs plugins and credential helpers from places any program running as
you can change, so a root-owned `docker` would not protect you. See
[decision record 0003](decisions/0003-docker-in-protected-mode.md). Unprotected
mode has not been run end to end, so treat Docker as untested.

Without the buildx plugin, `docker build` uses Docker's **legacy builder, which
is deprecated**.

Docker operations, in unprotected mode, need `DOCKER_HOST`. `docker context ls` shows the socket of
your daemon.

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

Terraform is one request and one approval per step: `init`, `validate`, `plan`,
`show_plan`, `apply`. `apply` runs only a plan whose summary you reviewed, and
refuses if project files, the target or the `terraform` binary changed since the
plan.

A request waits 15 minutes. An approval lasts 5.

## When it refuses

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

## Uninstall

    sh scripts/install.sh --uninstall

Keys, approvers and history are left in place.

## Not yet tested

Do not rely on these yet:

- Terraform with any provider, and any cloud account;
- an assistant started outside any registered project;
- `agent install` updating a file from an earlier version, outside tests;
- the `--user` (unprotected) install;
- `opsforge agent install` and a Touch ID approval from a Homebrew install;
- `scripts/install.sh` downloading from the release on Linux;
- a Touch ID approval from the macOS install made from the release;
- `opsforge project target`, `approver list` and `approver remove` as commands;
- rejecting, history and registering from the console on a real terminal;
- uninstalling on macOS.
