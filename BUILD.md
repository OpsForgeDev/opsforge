# Build state

Updated 2026-12-26. `origin` is the private repository `OpsForgeDev/opsforge`,
with history rewritten by the owner to fix the commit author. The local tracking
ref shows `origin/main` at `35ee79f`. Later commits are **local only**: they are
pushed only when the owner asks.

A step is done only when its exit test passes (roadmap, "Building it in one
session"). "Waiting" means the code exists and some of the exit test can only be
run by the owner.

## Summary

| Step | State | What is missing |
|---|---|---|
| M0 Foundation | Exit test passes (amd64 under Rosetta) | Board and issues |
| M1 Engine core | **Done** | |
| M2 Approval | **Done** | |
| M3 File changes and MCP | **Done** | |
| M4 Console | Waiting | Passed on Linux; no console run reported on macOS |
| M5 Install and agent | Waiting | Copilot has not listed the agent |
| M6 Terraform | **Done** | |
| M7 Docker and release | Waiting | Docker and docs done; nothing published |

## Owner checks on macOS, 2026-12-26

Run and reported by the owner; not observed by the agent that writes this file.

- Protected install. Approver enrolled with Touch ID.
- The Claude Code `opsforge` agent proposed `main.tf` without writing it.
- A rejected request could not be approved.
- A cancelled Touch ID prompt wrote nothing.
- Terraform 1.17.3: init, validate, plan, show plan and apply, each approved
  with Touch ID, on `terraform_data` only.
- `opsforge audit verify` was ok at 43 events.

No provider and no cloud account was tested.

Docker, same day, also reported by the owner:

- `docker.build` approved and applied with Touch ID, with a root-owned `docker`
  29.10.2 in `/usr/local/opsforge-tools/bin`, a Colima daemon and the legacy
  builder.
- **Not tested on macOS:** buildx/BuildKit, `compose_config`, `run`, `push`.

Docker stays experimental.

## Where M6 (Terraform) stands

Exit test: "Real plan and apply approved on macOS and Linux."

| Platform | Result |
|---|---|
| Linux arm64 | **Passed** in a throwaway container: protected install, real `sudo` password, root-owned signer, terraform 1.17.3, init, validate, plan, show plan, apply, each approved |
| Linux amd64 (emulated) | **Passed**, same flow as arm64 |
| macOS arm64 | **Passed**, reported by the owner: the same five steps, each approved with Touch ID |

Limits of what ran: the only resource was the built-in `terraform_data` (with a
`local-exec` provisioner in the macOS test-key run). No provider was downloaded, no remote state
backend, no cloud account, no workspace other than default. The linux container
tests skip `TestTerraformFlow` because they have no terraform.

On this Mac, protected mode refuses Homebrew's `terraform` because your user can
change it. See check 3.

## Each step

### M0 Foundation

Exit test: the verify script passes on macOS, Linux arm64 and amd64.

- Built: Go module, `CLAUDE.md`, `LICENSE`, `scripts/verify.sh`,
  `scripts/scan.sh`, `docs/threat-model.md`, decision records 0001 and 0002.
- Tested: `sh scripts/verify.sh` passes on all three (amd64 under Rosetta).
- Not done: board and GitHub items (list below).

### M1 Engine core

Exit test: S4, S8 and tamper tests pass; an unapproved operation never runs.

- Built: operation and digest, catalog, policy, project registry, audit log,
  request states, change sets, state directory.
- Tested: unit tests on all three platforms.
- `internal/state`, `internal/request` and `internal/project` have direct tests.

### M2 Approval

Exit test: S1, S2, S10 pass on both systems.

- Built: approval records, approvers file, Linux signer, Swift Secure Enclave
  helper, approver.
- Tested on Linux arm64 and amd64 (end to end): enroll, sign through `sudo -k`, refusal
  with `NOPASSWD`, refusal of a world-writable signer, cached `sudo` credentials
  ignored, no approval without a terminal, user cannot read the key.
- Tested on macOS by the owner: protected install, enrolment with Touch ID,
  approvals with Touch ID, a cancelled prompt writes nothing, a rejected request
  cannot be approved.
- **Not tested on macOS:** `approver remove`; approving with the password
  instead of the fingerprint.

### M3 File changes and MCP

Exit test: a proposal from a real assistant is approved and written.

- Built: change sets, saved requests, MCP server with the eight tools of
  contract v1, both protocol eras.
- Tested: unit tests; a scripted client over a pipe in the Linux run; the owner's
  run with the Claude Code `opsforge` agent proposing `main.tf`.
- A change set that changes nothing is refused by `change_propose` and at
  approval (tests only). `change_validate` does not check it: it takes no
  project.
- **Not tested:** Copilot CLI calling any tool.

### M4 Console

Exit test: the whole flow runs in the console with no ID typed.

- Built: `opsforge` console, `init`, review, approve, reject with reason,
  history, help, register a folder, SDK.
- Tested: model tests; on Linux, open project, open request, approve with `a`.
- **Not tested on a real terminal:** reject, history and register from the
  console. No console run on macOS has been reported.

### M5 Install and agent

Exit test: after a clean install both assistants list the agent.

- Built: `scripts/install.sh`, Homebrew formula template, `scripts/release.sh`,
  `opsforge agent install|remove`, `doctor`.
- Tested: protected install and uninstall on Linux (no assistants present).
  In a temporary home on this Mac: `agent install` twice, `doctor`, `agent
  remove` against the real `claude` 2.1.352 and `copilot` 1.0.129; Claude Code
  reported the MCP entry connected.
- Tested by the owner: protected install on macOS; the Claude Code `opsforge`
  agent working.
- **Open:** Copilot listing the agent. The owner saw Copilot CLI get "arguments
  do not match the schema" from the MCP server; which call was refused is not
  known. The message now names the tool, the field and the accepted fields, and
  the agent files and the tool description say `change_validate` takes no
  `project`. Not yet retried with Copilot: run `opsforge agent install` again
  after installing this build.
- **Not tested:** `--user` mode, download from a release, the Homebrew formula,
  uninstall on macOS.

### M6 Terraform

See above.

### M7 Docker and release

Exit test: release published from the public `opsforge` repository, and an edit
to `docs/` appears on opsforgedev.com after one site build.

- **Public docs on the website, not started.** `docs/` in this repository is the
  only source; there is no GitHub wiki. The website work is done in
  `opsforge-website`, not here. `docs/guide.md` and `docs/reference.md` hold no
  raw HTML and no internal plans or pricing.

- Built: compose config, build, run and push operations; release script; licence
  and secret scan.
- Tested against the `opsforge-lab` daemon (Docker 29.5.2, containerd image
  store), with the buildx plugin and with the classic builder: compose config,
  build, run, push to a throwaway local registry; refusals; inputs changed after
  review; unreviewed images; S7. Test images and containers were removed. The
  signature came from a test key.
- **Not tested:** the classic (non-containerd) image store, a remote daemon, a
  registry with login, approval of a Docker operation with a real signer.
- Written: `README.md`, `docs/guide.md`, `docs/reference.md`.
- Not done: publication (needs you).

Command:

    docker run -d --rm -p 127.0.0.1:5055:5000 registry:3
    OPSFORGE_TEST_DOCKER_HOST=unix://... OPSFORGE_TEST_REGISTRY=localhost:5055 \
    OPSFORGE_TEST_PLUGINS=/opt/homebrew/lib/docker/cli-plugins \
    go test -run Docker -v ./internal/approver

## CLI fixes to init and target

Nine problems fixed, each with a test in `cmd/opsforge`, `internal/project` or
`internal/approver` that failed first: `init` in a registered folder and its
environment list; no request without a change; the production value is shown and
kept; answers checked when typed; a format rule per variable
(`docs/reference.md`); an unsettled registration exits non-zero; lookup errors
are kept; `project list` is sorted.

The `cmd/opsforge` tests script the answers and stand in for the approval step.
**Not tested:** these changes with a person at a real terminal; the new edit,
"no change" and re-ask paths in the end-to-end run; `ssh://` and `tcp://`
daemons; region and profile rules against AWS itself.

Related gaps, not changed:

- Console, `n` to register: it cannot add environments; a registered folder only
  gets an error; a rejected or pending registration says nothing; `.` and a
  folder name with spaces are refused after both questions, and `~` is not
  expanded; pressing `n` again makes a second pending request for the folder
  (the CLI can too).
- `project target` and `approve` exit 0 when the request is rejected or left
  pending. In the `init` loop a rejected environment is not mentioned.
- `init` asks for the project name once; a bad one ends the command.

## Fixes after the owner's use

- `project_list` marks the project of the folder the MCP server was started in.
  Verified with a probe server: Claude Code 2.1.352 and Copilot CLI 1.0.129 both
  start it in the folder the assistant was started in (non-interactive `-p` mode
  only). **Not tested:** an assistant choosing the project with this build.
- A diff prints `\ No newline at end of file`. Content lines always have a
  prefix, so they cannot produce it; a very long line that wraps in the terminal
  can still look like it.
- `agent install` updates an unedited file from an earlier version. New versions
  must be added to `internal/agent/versions.go`; a test fails otherwise.
- A tool refused in protected mode now comes with where a root-owned copy is, or
  how to make one. Tested with a stand-in ownership rule, not as root.

## Test run at `54241a7`, 2026-12-26

| Run | Result |
|---|---|
| `verify.sh` | passed |
| `e2e-linux.sh arm64` | passed, 17 of 17 |
| `e2e-linux.sh amd64` under QEMU | **hung** after 9 of 17; not retried |
| Docker tests, buildx and classic builder | passed, no image left |

The amd64 hang was at the console step: the console had redrawn and was waiting
for a key, and `expect` neither matched it nor reached its 60 second timeout. It
was released with `SIGQUIT`. Blaming QEMU is an inference from that state.

## Known limits

**Open defect: Docker is not protected by a root-owned `docker`.** `docker` loads
CLI plugins and settings from the user's `~/.docker`, which any program running
as the user can write. Verified on 2026-12-26: a planted
`~/.docker/cli-plugins/docker-buildx` ran on `docker build` with only `HOME`
set. OpsForge also runs `docker buildx version` while preparing the review, so a
planted plugin can run before approval. Waiting for the owner's decision.

**The "nothing to change" refusal is a content check.** `change_propose` tells a
caller whether its content equals a file, with no review and nothing recorded: a
matching guess leaves no request and no audit entry. A wrong guess leaves a
pending request, which the caller can cancel. It applies only to paths that
`change_propose` may write (not `.git`, `.terraform`, state files, links or
anything outside the project). Those paths include `.env`, `*.tfvars` and keys
in the project, so an assistant that may not read such a file could confirm a
short secret by guessing.

## Security requirements

| # | Tests | Not covered |
|---|---|---|
| S1 | `TestS1CannotApprove`, `TestS1ImportBoundary` (host only), Linux run | |
| S2 | `TestS2DigestCoversFields`, `TestS2Verify`, `TestS2Consume`, `TestConcurrentApprovals` | |
| S3 | `TestS3ChangedAfterReview` | |
| S4 | `TestS4Refusals`, `TestS4Argv`, `TestS4LocalContext` | |
| S5 | `TestS5Environment`, `TestS5S6Target` | |
| S6 | `TestS6UnconfirmedIsProduction`, `TestS5S6Target` | |
| S7 | `TestTerraformFlow` (apply), `TestDockerFlow` (run, push) | |
| S8 | `TestS8Concurrent`, `TestS8Tamper`, `TestUnapprovedNeverRuns/broken_audit`, `TestUnrecordedOutcomeIsUnknown` | |
| S9 | `TestS9AuditHasNoSecrets`, `TestS9NoValuesToAssistant`, `TestS9SummaryHasNoValues` | |
| S10 | `TestS10Check`, `TestSigner`, Linux run | |

## Review findings

The four open findings are fixed, each with a test (`Finding` in the name) that
fails on the code before the fix: duplicate JSON key, skipped directories,
assistant taken from a project folder, Unicode spellings of refused names. The
fixes were written before these tests; the failure was shown afterwards against
`df29483`, the commit before the first of the fixes.

A later review found that a link named like configuration, inside the provider
cache, could be left out of the scan. Fixed in `810aee2`.

## Closed: crashes under QEMU amd64

Under `qemu-x86_64` 7.0.0, Go programs on this Mac crash at random: a bare
`Segmentation fault` before any test starts, and once a `SIGSEGV` in
`internal_state` during `TempDir` cleanup in `TestCreateExclusive`, with fault
address `0x62626262626262`, the bytes an earlier test had written (seen by the
owner). The whole amd64 suite failed 4 times in 40 runs, and a program that only
prints a line 19 times in 3000.

To rule out a fault of ours, on 2026-12-26:

| Run | Failures |
|---|---|
| `internal/state`, macOS arm64, `-race` | 0 of 500 |
| `internal/state`, Linux arm64, `-race` | 0 of 500 |
| `internal/state`, amd64 under Rosetta | 0 of 500 |
| Whole amd64 suite under Rosetta | 0 of 40 |
| Print-only program under Rosetta | 0 of 3000 |

So it does not happen outside QEMU. `verify.sh` now runs amd64 under Rosetta, in
a separate Colima profile, and fails if it cannot. There are no retries. On an
amd64 daemon it runs natively.

    colima start opsforge-rosetta --vm-type vz --vz-rosetta --activate=false

Limits: Rosetta is also a translation, so amd64 on real hardware has not been
run. `e2e-linux.sh amd64` still uses the current daemon, which means QEMU here,
and can crash for this reason.

## Your checks, in order

Run from the repository folder. Stop at the first failure.

1. **Copilot lists the agent (M5).**

       copilot --agent opsforge

2. **Console on macOS (M4),** if the approvals so far did not go through it: run
   `opsforge` in a registered folder, open a request, press `a`, use Touch ID.
   Also reject one and open the history.

3. **The new `init` and `target` behaviour.** Run `opsforge init` again in a
   registered folder, edit an environment, and check that pressing enter
   throughout says "no change".

4. **The rest of Docker on macOS (M7):** `compose_config`, `run`, `push`, and
   buildx/BuildKit. Read the plugin limit under "Known limits" first. Do not add
   Homebrew's plugin folder to `cliPluginsExtraDirs` for protected use.

5. **Before anything is published.** Decide whether `opsforge-roadmap.md` (it has
   Pro pricing) and the two agent source files at the root go into the
   repository; they are not committed. The embedded copies of the agent files
   are.

## Board and GitHub items (M0, waiting for your approval)

None of these has been done by me.

1. Create a board with columns To do, In progress, Waiting for owner, Done.
2. Create one issue for each step M0 to M7, with its exit test, and one for the
   emulator segfaults. The rules want an issue before each change; the work so
   far has none.
3. At M7: make the repository public, enable immutable releases, protect `main`,
   publish 0.0.1 with the archives and `SHA256SUMS`, then the Homebrew tap.

Branch protection is not listed for now: the organization is on the free plan and
GitHub refuses it for a private repository.

## Commands

    sh scripts/verify.sh               # format, vet, tests on three platforms, scans;
                                       # needs the opsforge-rosetta profile
    sh scripts/e2e-linux.sh [arm64]    # end to end in a throwaway container
    sh scripts/release.sh              # build archives into dist/

## Next step

The owner checks above. Then push when asked, and publication.
