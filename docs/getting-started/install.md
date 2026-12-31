# Install

These pages follow what has been run: a protected install on macOS (Apple
silicon) with Touch ID, and on Linux (arm64, and amd64 under emulation) in a
container. Terraform has been run with the built-in `terraform_data` resource
only: **no provider and no cloud account has been tested.**

You need macOS on Apple silicon, or Linux on arm64 or amd64.

    git clone --branch v0.0.2 https://github.com/OpsForgeDev/opsforge
    cd opsforge
    sh scripts/install.sh

The script downloads the archive and `SHA256SUMS` from the 0.0.2 release and
checks one against the other. That catches a damaged download, not a replaced
release.

These commands were run against the published 0.0.2 release on an Apple silicon
Mac: the script installed from the release, and `opsforge doctor` said
protected, without a Touch ID approval from that install. **They have not been
run on Linux.**

This is the **protected** install: root-owned files in `/usr/local`.

Protected mode only runs tools that you cannot change without root. A tool your
user can change is refused; install a root-owned copy in a folder that comes
first on your `PATH`.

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

Installing a 0.0.3 development build over the published 0.0.2 was run on Linux
amd64: a request saved by 0.0.2 was approved with the key enrolled then. **It has
not been run on macOS.**

## Homebrew

Homebrew (`brew install OpsForgeDev/tap/opsforge`) installs in **unprotected
mode**, where a program running as you can replace OpsForge. `brew install` and
`brew test` passed for 0.0.2 on an Apple silicon Mac; the test only prints the
version.
**Adding the agent and approving with Touch ID from a Homebrew install are
untested.**

What each kind of install protects: [protected and unprotected mode](../concepts/protected-and-unprotected.md).

Next: [your first approval](first-approval.md).
