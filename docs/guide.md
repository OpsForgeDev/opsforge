# Guide

Platforms: macOS on Apple silicon; Linux on arm64 and amd64.

## Install

There is no release yet, so build the archives and install from them. This needs
Go 1.27, and on macOS the Xcode command line tools.

    sh scripts/release.sh
    sh scripts/install.sh --from dist

The default is the **protected** install: root-owned files in `/usr/local`.
`--user` installs into `~/.local` in **unprotected** mode, where any program
running as you can replace OpsForge. OpsForge says so each time you open the
console or approve. A Homebrew install is also unprotected.

Protected mode only runs tools that you cannot change without root. Homebrew's
`terraform` and `docker` can be changed by your user, so protected mode refuses
them. Either use unprotected mode, or install a root-owned copy of the tool in a
folder that comes first on your `PATH`.

## Set up the approver

An approver is the key that proves a person was present.

    opsforge approver create
    opsforge approver enroll <id>     # macOS: the id that create printed
    opsforge approver enroll          # Linux: no id
    opsforge doctor

- macOS: the key lives in the Secure Enclave and each signature asks for Touch ID
  or your password.
- Linux: the key is root-only. Each approval asks for your `sudo` password, shows
  the operation again, and waits for `yes`. If `sudo` does not ask for a password
  (`NOPASSWD`), approval is refused.

Enrolling writes `/etc/opsforge/approvers` with `sudo`. If that file exists from
an earlier installation in another format, OpsForge refuses to touch it. Move it
aside first.

## Register a project

In the project folder:

    opsforge init

It asks for a name, then for environments. For each one say whether it is
production; anything not confirmed as not production is treated as production.
Target variables are `AWS_PROFILE`, `AWS_REGION`, `TF_WORKSPACE`, `DOCKER_HOST`
and `REGISTRY`. Only values you enter here reach a tool. Your shell's values do
not. Both registering and changing a target need an approval.

Docker operations need `DOCKER_HOST`. `docker context ls` shows the socket of
your daemon.

## A change, end to end

1. Ask your assistant to use the `opsforge` agent and state the goal.
2. It proposes a file change and gives you `opsforge approve <request_id>`. Or
   run `opsforge`, open the project and the request, and press `a`.
3. Read what is shown. Every value that will be bound is listed, and files are
   shown as a diff.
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
| `can be changed without root` | See protected mode above |
| `set a confirmed DOCKER_HOST` | `opsforge project target <project> <environment>` |
| `the current buildx builder is not the daemon's own` | `docker buildx use default` |
| `audit chain broken` | Nothing runs until you deal with the log. OpsForge does not repair it |
| status `unknown` | The process died mid-run. Check the real state yourself; it is never run again |

## Uninstall

    sh scripts/install.sh --uninstall          # add --user for that install

Keys, approvers and history are left in place.
