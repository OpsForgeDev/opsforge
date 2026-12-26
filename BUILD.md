# Build state

Updated 2026-12-26. `origin` is the private repository `OpsForgeDev/opsforge`.
The owner rewrote history to fix the commit author and set it up. Commits made
after that are **local only**: they are pushed only when the owner asks.

**`origin/main` at `fc09287` does not build.** `.gitignore` also excluded the
embedded agent files in `internal/agent/files`. Fixed locally in `7db225e`.

A step is done only when its exit test passes (roadmap, "Building it in one
session"). "Waiting" means the code exists and some of the exit test can only be
run by the owner.

## Summary

| Step | State | What is missing |
|---|---|---|
| M0 Foundation | Exit test passes, see the emulator note | Board and issues |
| M1 Engine core | **Done** | |
| M2 Approval | Waiting | Touch ID on macOS has never run |
| M3 File changes and MCP | Waiting | No real assistant has proposed anything |
| M4 Console | Waiting | Passed on Linux; not run by a person on macOS |
| M5 Install and agent | Waiting | No clean macOS install; agent not listed by a person |
| M6 Terraform | Waiting | Passes on Linux; macOS approval with Touch ID not run |
| M7 Docker and release | Waiting | Docker and docs done; nothing published |

## Where M6 (Terraform) stands

Exit test: "Real plan and apply approved on macOS and Linux."

| Platform | Result |
|---|---|
| Linux arm64 | **Passed** in a throwaway container: protected install, real `sudo` password, root-owned signer, terraform 1.17.3, init, validate, plan, show plan, apply, each approved |
| macOS arm64 | init to apply ran with the real terraform 1.17.3, but the signature came from a **test key**, not Touch ID. The exit test is **not** met |
| Linux amd64 (emulated) | **Passed**, same flow as arm64 |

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
- `internal/state`, `internal/request` and `internal/project` have direct tests.

### M2 Approval

Exit test: S1, S2, S10 pass on both systems.

- Built: approval records, approvers file, Linux signer, Swift Secure Enclave
  helper, approver.
- Tested on Linux arm64 and amd64 (end to end): enroll, sign through `sudo -k`, refusal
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
- Tested: protected install and uninstall on Linux (no assistants present).
  In a temporary home on this Mac: `agent install` twice, `doctor`, `agent
  remove` against the real `claude` 2.1.352 and `copilot` 1.0.129; Claude Code
  reported the MCP entry connected.
- **Not tested:** `install.sh` on macOS, `--user` mode, download from a release,
  the Homebrew formula, the agent appearing inside a running assistant.

### M6 Terraform

See above.

### M7 Docker and release

Exit test: release published from the public `opsforge` repository.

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

## Open: segfaults under emulated amd64

A test binary sometimes dies with `Segmentation fault` before any test starts.
Reproduced: the old `internal_agent` test 3 times in 300 runs, the current one 0
in 300; the whole amd64 suite failed 4 times in 40 runs, each time a different
package. A Go program that only prints a line died 19 times in 3000 under
`qemu-x86_64` 7.0.0, and 0 times in 3000 as native arm64. So the fault is in the
emulation, not in OpsForge. The output of the first `internal_agent` failure was
not kept, so that it was the same fault is an inference.

Effect: `verify.sh` can fail on linux/amd64 for no reason. Rerun it; a real
failure prints test output. The script does not retry by itself. The fix is to
run amd64 on real hardware (CI) or a newer emulator.

## Your checks, in order

Run from the repository folder. Stop at the first failure.

1. **Old approvers file.** `/etc/opsforge/approvers` already exists in a format
   OpsForge does not read, so enrolling is refused until it is moved.

       sudo mv -n /etc/opsforge/approvers /etc/opsforge/approvers.old

2. **Install (M5).** Protected install. `install.sh` also adds the agent to your
   Claude Code and Copilot settings.

       sh scripts/release.sh
       sh scripts/install.sh --from dist

3. **Terraform copy.** Look first; do not overwrite what is there.

       ls -l /usr/local/bin/terraform

   On 2026-12-26 it existed: root-owned, 1.17.3, darwin_arm64. Keep it. Only if
   it is missing:

       sudo install -o 0 -g 0 -m 755 "$(realpath /opt/homebrew/bin/terraform)" /usr/local/bin/terraform

   Then `export PATH=/usr/local/bin:$PATH`.

4. **Touch ID (M2).**

       opsforge approver create
       opsforge approver enroll <id printed by create>
       opsforge doctor

5. **Both assistants have the agent (M5).**

       claude --agent opsforge
       copilot --agent opsforge

6. **Real assistant, console and Terraform (M3, M4, M6).**

       mkdir -p ~/opsforge-check && cd ~/opsforge-check
       opsforge init                # environment dev, answer "no" to production
       claude --agent opsforge      # "add a terraform_data resource in main.tf"
       opsforge                     # open the project, review, press a, use Touch ID

   Then ask the agent for init, validate, plan, show plan and apply, approving
   each in `opsforge`. Cancel the Touch ID prompt once and confirm nothing runs.
   End with `opsforge audit verify`. Repeat the proposal with
   `copilot --agent opsforge`.

7. **Docker (M7).** The CLI does not see Homebrew's compose and buildx plugins.
   Add to `~/.docker/config.json`:

       "cliPluginsExtraDirs": ["/opt/homebrew/lib/docker/cli-plugins"]

   Set `DOCKER_HOST` with `opsforge project target <project> dev` to
   `unix:///Users/<you>/.colima/opsforge-lab/docker.sock`. Protected mode also
   needs a root-owned `docker`; check `ls -l /usr/local/bin/docker` first.

8. **Before anything is published.** Decide whether `opsforge-roadmap.md` (it has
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

    sh scripts/verify.sh               # format, vet, tests on three platforms, scans
    sh scripts/e2e-linux.sh [arm64]    # end to end in a throwaway container
    sh scripts/release.sh              # build archives into dist/

## Next step

The owner checks above. Then push when asked, and publication.
