# Uninstall

For the protected install, in the cloned repository:

    sh scripts/install.sh --uninstall

For an install made with `--user`, add `--user`. Without it the script removes
the protected files only (on Linux that includes the signer your copy needs) and
leaves your copy in `~/.local`:

    sh scripts/install.sh --user --uninstall

For Homebrew, remove the agent first, then the formula:

    opsforge agent remove
    brew uninstall opsforge

Keys, approvers and history are left in place. `opsforge agent remove`, which the
script runs too, leaves an `opsforge` MCP entry that is not your user entry for
that binary, and names the command to remove it.

**Uninstalling the protected install on macOS has not been tested**, and neither
has removing the agent from a Homebrew install.
