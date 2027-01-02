# Install

These pages follow what has been run: a protected install on macOS (Apple
silicon) with Touch ID, and on Linux (arm64, and amd64 under emulation) in a
container. Terraform has been run with the built-in `terraform_data` resource
only: **no provider and no cloud account has been tested.**

You need macOS on Apple silicon, or Linux on arm64 or amd64.

    git clone --branch v0.0.6 https://github.com/OpsForgeDev/opsforge
    cd opsforge
    sh scripts/install.sh

The script downloads the archive and `SHA256SUMS` from the 0.0.6 release and
checks one against the other. That catches a damaged download, not a replaced
release.

The script has been run from a published release on an Apple silicon Mac and on Linux
amd64. **On Linux arm64 only the install was run from a published release, not an
approval;** approvals there were tested with a local archive.

This is the **protected** install: root-owned files in `/usr/local`.

Protected mode only runs tools that you cannot change without root. A tool your
user can change is refused; install a root-owned copy in a folder that comes
first on your `PATH`. `kubectl`, `helm` and `docker` from Homebrew are such tools. The
refusal prints the commands that make the copy, and so does `opsforge doctor`. Ansible is not one file to copy; see
[Ansible](../guides/ansible.md#protected-mode).

## Build from source

To build from source instead, with Go 1.27 and on macOS the Xcode command line
tools:

    sh scripts/release.sh
    sh scripts/install.sh --from dist

That is the macOS form. On Linux name your platform, or `release.sh` stops with
`the macOS helper needs a Mac`:

    PLATFORMS=linux/arm64 sh scripts/release.sh   # or linux/amd64
    sh scripts/install.sh --from dist

The binaries are not notarized. macOS is expected to block an archive downloaded
with a browser; use the script.

## Upgrade

Run the install of the new version; there is no need to uninstall. Approvers, keys,
projects and the audit log are kept. Then run `opsforge agent install` and restart
your assistant, so that it starts the new server. Do that before you confirm places
for an environment: a 0.0.2 server cannot read a project that has them.

Installing over the published 0.0.5 was tested on Linux, arm64 and amd64: a request saved by
0.0.5 is approved with the key enrolled then. On macOS a local build was installed over
0.0.5.

## Homebrew

Homebrew (`brew install OpsForgeDev/tap/opsforge`) installs in **unprotected
mode**, where a program running as you can replace OpsForge. `brew install` was
run from the published formula on an Apple silicon Mac. The agent and a Touch ID approval
were tested with the same formula and a local archive.

What each kind of install protects: [protected and unprotected mode](../concepts/protected-and-unprotected.md).

Next: [your first approval](first-approval.md).
