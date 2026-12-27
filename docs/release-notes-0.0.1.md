# OpsForge 0.0.1

A public beta. An AI assistant proposes Terraform and file changes; nothing runs
until you approve it in your own terminal.

## Read before you use it

- **"Not production" is not enforced on where Terraform connects.** It is what
  you said about the environment's variables. A `provider` or `backend` block can
  choose another account or region. The warning about this is a hint: it misses
  many cases and looks the same when a value changes.
- **A program running as you can swap a saved plan before `apply`.** What it puts
  there runs under your approval.
- **Docker works only in unprotected mode, and is untested there.** Its
  operations have passed tests against a local daemon at an earlier commit, but
  an unprotected install has never been run end to end.
- **The binaries are not notarized.** macOS is expected to block an archive
  downloaded with a browser.
- **A Homebrew install is unprotected mode.** `brew install` and `brew test`
  passed on an Apple silicon Mac. **Adding the agent and approving with Touch ID
  from a Homebrew install are untested.**
- No Terraform provider and no cloud account has been tested.
- A review that takes longer than five minutes to read is refused at approval.
- On an Apple silicon Mac, `git clone` of `v0.0.1` and `sh scripts/install.sh`
  downloaded from this release, installed, and `opsforge doctor` said protected.
  **Touch ID approval from that install has not been run.**
- **On Linux, installing from this release has not been run.**
- `SHA256SUMS` is unsigned and comes from the same place as the archives.

The [threat model](https://github.com/OpsForgeDev/opsforge/blob/v0.0.1/docs/threat-model.md)
lists every known limit.

## Install

macOS on Apple silicon, or Linux on arm64 or amd64:

    git clone --branch v0.0.1 https://github.com/OpsForgeDev/opsforge
    cd opsforge
    sh scripts/install.sh

Then follow the [guide](https://github.com/OpsForgeDev/opsforge/blob/v0.0.1/docs/guide.md).
