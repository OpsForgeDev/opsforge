# 0002: Gaps in the high level design, filled

Status: recorded during the build. None changes scope or a product decision.
Each closes a gap; the owner may overturn any of them.

1. **The signer asks for confirmation after rendering.** `sudo` takes the
   password before the signer shows anything, so the password alone cannot mean
   "I reviewed this". The signer prints the operation, flushes typed-ahead input
   and requires `yes`.
2. **The engine computes original digests.** The assistant has no way to hash a
   file. `change_propose` takes path and content; the stored change set holds the
   original's digest.
3. **Changes under `.git` and `.terraform` are refused**, not flagged: both make
   a later tool run code that was never reviewed.
4. **Registering a project and changing a target are signed approvals**
   (`project.register`, `project.target`, class 3). The roadmap says folders are
   registered "approved", and a target feeds S5 and S6.
5. **State changes are compare-and-set.** A nonce alone does not stop two
   approvers, each with its own nonce. Under the queue lock a request moves from
   `pending` once.
6. **Apply, show plan, run and push also check the audit log**: the reference
   must come from a successful, recorded step (S7). The artifact directory is
   user-writable, so its existence proves nothing.
7. **Directory digests cover the whole project root**, not only the working
   directory, so local modules are bound. Skipped: `.git`,
   `.terraform/providers` (checked by Terraform against the lock file) and state
   files.
8. **MCP serves both protocol eras**: `server/discover` with per-request `_meta`
   (2026-07-28) and the `initialize` handshake (2025-11-25 and earlier). Tool
   arguments are strict; the protocol envelope accepts the fields the
   specification defines.
9. **`/etc/opsforge/approvers` is one file** with a version header. A file
   without it is neither read nor overwritten.
10. **`docker.build` requires the buildx builder driver `docker`** when buildx is
    present, so the context goes only to the confirmed daemon. The child
    environment is unchanged.
11. **`terraform.destroy` does not exist and `plan` takes no `-destroy` flag**:
    the roadmap lists neither. Resources are destroyed by removing them from the
    configuration, which the plan summary shows as deletes.
12. **The embedded agent files differ from the supplied text in two bullets**,
    because of D1: references come from `operation_status`, not from pasting.
13. **Change sets accept ASCII paths only.** A case-insensitive filesystem can
    treat other letters and ligatures as ASCII ones, which would get past the
    refused names.
