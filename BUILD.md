# Build state

Updated 2026-12-26. Nothing has been pushed, published or changed on GitHub.

A step is done only when its exit test passes (roadmap, "Building it in one
session"). "Waiting" means the code exists and some of the exit test can only be
run by the owner.

## Summary

| Step | State | What is missing |
|---|---|---|
| M0 Foundation | Exit test passes | Board and GitHub items: prepared below, waiting |
| M1 Engine core | **Done** | |
| M2 Approval | Waiting | Touch ID on macOS has never run |
| M3 File changes and MCP | Waiting | No real assistant has proposed anything |
| M4 Console | Waiting | Passed on Linux; not run by a person on macOS |
| M5 Install and agent | Waiting | No clean macOS install; neither assistant has listed the agent |
| M6 Terraform | Waiting | Passes on Linux arm64; macOS approval with Touch ID not run |
| M7 Docker and release | **Not done** | Docker untested; docs not written; nothing published |

## Where M6 (Terraform) stands

Exit test: "Real plan and apply approved on macOS and Linux."

| Platform | Result |
|---|---|
| Linux arm64 | **Passed** in a throwaway container: protected install, real `sudo` password, root-owned signer, terraform 1.17.3, init, validate, plan, show plan, apply, each approved |
| macOS arm64 | init to apply ran with the real terraform 1.17.3, but the signature came from a **test key**, not Touch ID. The exit test is **not** met |
| Linux amd64 | The Terraform flow has **not** run |

Limits of what ran: the only resource was the built-in `terraform_data` (with a
`local-exec` provisioner on macOS). No provider was downloaded, no remote state
backend, no cloud account, no workspace other than default. The linux container
tests skip `TestTerraformFlow` because they have no terraform.

On this Mac, protected mode refuses Homebrew's `terraform` because your user can
change it. See check 3.

## Each step

### M0 Foundation

Exit test: the verify script passes on macOS, Linux arm64 and amd64.

- Built: Go module, `CLAUDE.md`, `LICENSE`, `scripts/verify.sh`,
  `scripts/scan.sh`, `docs/threat-model.md`, decision records 0001 and 0002.
- Tested: `sh scripts/verify.sh` passes on all three (amd64 is emulated).
- Not done: board and GitHub items (list below).

### M1 Engine core

Exit test: S4, S8 and tamper tests pass; an unapproved operation never runs.

- Built: operation and digest, catalog, policy, project registry, audit log,
  request states, change sets, state directory.
- Tested: unit tests on all three platforms.
- Not tested directly: `internal/state`, `internal/request` and
  `internal/project` have no tests of their own; they are covered through the
  approver, intake and MCP tests.

### M2 Approval

Exit test: S1, S2, S10 pass on both systems.

- Built: approval records, approvers file, Linux signer, Swift Secure Enclave
  helper, approver.
- Tested on Linux arm64 (end to end): enroll, sign through `sudo -k`, refusal
  with `NOPASSWD`, refusal of a world-writable signer, cached `sudo` credentials
  ignored, no approval without a terminal, user cannot read the key.
- Tested on macOS: the helper compiles; it created a Secure Enclave key once.
- **Not tested on macOS:** signing, the Touch ID prompt, verification of a real
  Enclave signature, `approver create`, `enroll`, `remove` (they need `sudo`).

### M3 File changes and MCP

Exit test: a proposal from a real assistant is approved and written.

- Built: change sets, saved requests, MCP server with the eight tools of
  contract v1, both protocol eras.
- Tested: unit tests; a scripted client over a pipe in the Linux run.
- **Not tested:** Claude Code or Copilot CLI calling any tool.

### M4 Console

Exit test: the whole flow runs in the console with no ID typed.

- Built: `opsforge` console, `init`, review, approve, reject with reason,
  history, help, register a folder, SDK.
- Tested: model tests; on Linux, open project, open request, approve with `a`.
- **Not tested on a real terminal:** reject, history and register from the
  console; anything on macOS.

### M5 Install and agent

Exit test: after a clean install both assistants list the agent.

- Built: `scripts/install.sh`, Homebrew formula template, `scripts/release.sh`,
  `opsforge agent install|remove`, `doctor`.
- Tested: protected install and uninstall on Linux (no assistants present);
  agent install and remove against a fake CLI.
- **Not tested:** `install.sh` on macOS, `--user` mode, download from a release,
  the Homebrew formula, `agent install` against the real `claude` and `copilot`.

### M6 Terraform

See above.

### M7 Docker and release

Exit test: release published from the public `opsforge` repository.

- Built: compose config, build, run and push operations; release script; licence
  and secret scan.
- Tested: parameter refusals and argument templates; the scan.
- **Not tested at all:** any Docker operation against a daemon, the buildx
  builder check, image records, push.
- **Not written:** user documentation.
- Not done: publication (needs you).

## Security requirements

| # | Tests | Not covered |
|---|---|---|
| S1 | `TestS1CannotApprove`, `TestS1ImportBoundary` (host only), Linux run | |
| S2 | `TestS2DigestCoversFields`, `TestS2Verify`, `TestS2Consume`, `TestConcurrentApprovals` | |
| S3 | `TestS3ChangedAfterReview` | |
| S4 | `TestS4Refusals`, `TestS4Argv`, `TestS4LocalContext` | |
| S5 | `TestS5Environment`, `TestS5S6Target` | |
| S6 | `TestS6UnconfirmedIsProduction`, `TestS5S6Target` | |
| S7 | `TestTerraformFlow` (apply) | Docker run and push |
| S8 | `TestS8Concurrent`, `TestS8Tamper`, `TestUnapprovedNeverRuns/broken_audit`, `TestUnrecordedOutcomeIsUnknown` | |
| S9 | `TestS9AuditHasNoSecrets`, `TestS9NoValuesToAssistant`, `TestS9SummaryHasNoValues` | |
| S10 | `TestS10Check`, `TestSigner`, Linux run | |

## Open findings (not fixed)

From the automated commit review, in this order of work:

1. A `.tf.json` file with a duplicated key can hide a provisioner from the warning.
2. The provisioner scan skips some directories Terraform could load files from.
3. `doctor` and `agent install` start `claude` and `copilot` from an unfiltered `PATH`.
4. Refused names (`.git`, state files) are compared with `ToLower`, which misses
   some Unicode spellings that a case-insensitive filesystem treats as equal.

Also open: `internal_agent` failed once under emulated amd64. It did not recur in
100 isolated runs or 3 full runs, and the output of that failure was not kept.

## Your checks, in order

Run from the repository folder. Stop at the first failure.

1. **Git identity.** Commits are authored as the placeholder `_username_`.

       git config user.name "Your Name"
       git config user.email "you@example.com"
       git rebase -r --root --exec 'git commit --amend --no-edit --reset-author'

2. **Old approvers file.** `/etc/opsforge/approvers` already exists in a format
   OpsForge does not read, so enrolling is refused until it is moved.

       sudo mv /etc/opsforge/approvers /etc/opsforge/approvers.old

3. **Install (M5).** Protected install, plus a root-owned copy of terraform.
   `install.sh` also adds the agent to your Claude Code and Copilot settings.

       sh scripts/release.sh
       sh scripts/install.sh --from dist
       sudo install -o 0 -g 0 -m 755 "$(realpath /opt/homebrew/bin/terraform)" /usr/local/bin/terraform
       export PATH=/usr/local/bin:$PATH

4. **Touch ID (M2).**

       opsforge approver create
       opsforge approver enroll <id printed by create>
       opsforge doctor

5. **Both assistants list the agent (M5).**

       claude mcp get opsforge
       claude agents --help   # then check /agents inside claude
       copilot mcp get opsforge

6. **Real assistant, console and Terraform (M3, M4, M6).**

       mkdir -p ~/opsforge-check && cd ~/opsforge-check
       opsforge init          # environment dev, answer "no" to production
       claude                 # "Use the opsforge agent: add a terraform_data resource in main.tf"
       opsforge               # open the project, review, press a, use Touch ID

   Then ask the agent for init, validate, plan, show plan and apply, approving
   each in `opsforge`. Also check: cancel the Touch ID prompt once and confirm
   nothing runs. End with `opsforge audit verify`. Repeat the proposal with
   `copilot`.

7. **Docker (M7).** The CLI does not see Homebrew's compose and buildx plugins.
   Add to `~/.docker/config.json`:

       "cliPluginsExtraDirs": ["/opt/homebrew/lib/docker/cli-plugins"]

   Set `DOCKER_HOST` for an environment with
   `opsforge project target <project> dev` to
   `unix://$HOME/.colima/opsforge-lab/docker.sock` (type the path in full).

8. **Before anything is published.** Decide whether `opsforge-roadmap.md` (it has
   Pro pricing) and the two agent source files go into the repository; they are
   not committed.

## Board and GitHub items (M0, waiting for your approval)

None of these has been done.

1. Create the private repository `OpsForgeDev/opsforge-next`; add it as remote.
2. Create a board with columns To do, In progress, Waiting for owner, Done.
3. Create one issue for each step M0 to M7, with its exit test.
4. Create one issue for each open finding above.
5. Protect `main`: pull requests only.
6. At M7: move to the public `opsforge` repository, enable immutable releases,
   publish 0.0.1 with the archives and `SHA256SUMS`, then the Homebrew tap.

## Commands

    sh scripts/verify.sh               # format, vet, tests on three platforms, scans
    sh scripts/e2e-linux.sh [arm64]    # end to end in a throwaway container
    sh scripts/release.sh              # build archives into dist/

## Next step

Fix the four open findings, then test the Docker operations against the local
daemon, then write the user documentation.
