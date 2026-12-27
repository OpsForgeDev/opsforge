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
script runs too, leaves an `opsforge` MCP entry that is not the one it adds, and
says how to remove it. It exits with an error where it says `not checked`, for
example when an assistant left an agent file or MCP config but its CLI is not on
your `PATH`. An assistant that left neither is skipped. After an error the script
reports that the agent removal is not complete and goes on: once the binary is
gone, remove a leftover entry with the assistant's own command.

**Uninstalling the protected install on macOS has not been tested**, and neither
has removing the agent from a Homebrew install.
