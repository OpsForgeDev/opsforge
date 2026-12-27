# Reference

## Commands

The [guide](guide.md#not-yet-tested) lists what has not been tested.

| Command | Does |
|---|---|
| `opsforge` | Console: projects, requests, review, approve, reject, history |
| `opsforge init` | Register this folder |
| `opsforge approve <id>` | Review and approve one request. Needs a terminal |
| `opsforge approver create\|enroll\|remove\|list` | Approver keys |
| `opsforge project list` | Projects and environments |
| `opsforge project target <project> <environment>` | Set a target |
| `opsforge mcp serve` | MCP server over stdio |
| `opsforge agent install\|remove` | Agent files and MCP entry for your user |
| `opsforge audit verify` | Check the audit chain |
| `opsforge doctor` | What would stop or weaken an approval |

Console keys: arrows or `h j k l` move, `a` approve, `r` reject, `n` register a
folder, `H` history, `?` help, `q` quit.

## Target variables

Checked when typed, when a request is saved and again before anything runs. All
must also be printable, at most 256 characters, without surrounding spaces or a
password.

| Variable | Accepts | Refuses, for example |
|---|---|---|
| `AWS_PROFILE` | up to 128 of letters, digits and `_ . @ + = , : / -`, starting with a letter, digit or `_` | spaces, `-x`, `a;b`, `.hidden` |
| `AWS_REGION` | the shape `eu-central-1`, `us-gov-west-1`, `eusc-de-east-1` | `us-east`, `US-EAST-1`, `us-east-1a`, `auto` |
| `TF_WORKSPACE` | URL-safe names (Terraform's own rule), such as `dev`, `a.b`, `0` | `.`, `..`, `-x`, spaces, `/ % , ? #`, non-ASCII |
| `DOCKER_HOST` | `unix:///absolute/path`, `tcp://host[:port]`, `ssh://[user@]host[:port][/path]` | a bare path, `unix://relative`, `fd://`, `npipe://`, `http://`, a query or `#` |
| `REGISTRY` | `host[:port]` with a dot or a port, or `localhost`; lower case | `0`, `registry` (means Docker Hub), `ghcr.io/org`, `https://...`, IPv6 |

`tcp://` is accepted but carries no TLS: the TLS variables are not passed to
Docker, so the connection is not authenticated or encrypted.

A target saved earlier that no longer passes stops the operation that needs it
and names the command that fixes it. `REGISTRY` is only needed by `docker.push`.
On a protected install, which does not run Docker, `init` and `project target`
do not ask for `DOCKER_HOST` or `REGISTRY`; values already set are kept.

## Operations

| Operation | Class | Parameters | Runs |
|---|---|---|---|
| `terraform.init` | 2 | `directory` | `init -input=false` |
| `terraform.validate` | 2 | `directory` | `validate` |
| `terraform.plan` | 2 | `directory` | `plan -input=false -out=<artifact>` |
| `terraform.show_plan` | 2 | `directory`, `plan`, `info` | `show -json <plan>` |
| `terraform.apply` | 4 | `directory`, `plan`, `summary` | `apply -input=false <plan>` |
| `docker.compose_config` | 2 | `file` | `compose -f <file> config` |
| `docker.build` | 4 | `file`, `tag`, `context` | `build -f <file> -t <tag> <context>` |
| `docker.run` | 4 | `image` (`name@sha256:...`) | `run --rm <image>` |
| `docker.push` | 4 | `image`, `build` | `push <image>` |

Classes: 1 in-process read, 2 external tool without intended change, 3 file
change, 4 infrastructure change. Every class needs approval. No operation accepts
a flag. There is no destroy operation: remove the resource from the
configuration, and the plan summary shows the delete.

Docker is experimental and, in 0.0.1, works **only in unprotected mode**. The
protected install refuses every `docker.*` operation, does not offer them to the
assistant and does not start `docker`: a root-owned `docker` still runs plugins
and credential helpers that any program running as you can change. See
[decision record 0003](decisions/0003-docker-in-protected-mode.md). This covers
OpsForge's own operations: a Terraform provisioner or `external` data source can
still run `docker` once you approve the step that runs it.

## MCP tools

`project_list`, `project_inspect`, `operation_catalog`, `change_validate`,
`change_propose`, `operation_propose`, `operation_status`, `request_cancel`.

`project_list` marks a project `current` when the server was started inside its
folder. The assistant asks if none or several are marked.

`operation_status` returns `pending`, `applied`, `closed` or `expired`, and for an
applied step the stored references (identifiers only). Command output and
rejection reasons are never returned. At most 16 requests wait at once.

## Files

| Path | Holds |
|---|---|
| `~/Library/Application Support/opsforge` (macOS), `~/.local/state/opsforge` (Linux) | Projects, requests, artifacts, audit log |
| `/etc/opsforge/approvers` | Enrolled public keys |
| `/etc/opsforge/keys` (Linux) | Signer keys, root only |
| `/usr/local/libexec/opsforge-signer`, `opsforge-helper` | Signer (Linux), Touch ID helper (macOS) |

Saved requests hold proposed file contents, and saved plans can hold secrets.
The state directory is readable only by you.

## The review screen

- A screen taller than the terminal is shown a page at a time: enter goes on,
  `r` rejects, anything else leaves the request pending. `a` is offered only
  after the last page. That shows the text reached the screen, not that anyone
  read it. The terminal size is read once, so shrinking the window during a
  review can push rows into the scrollback.
- Long lines are broken by OpsForge; each continuation starts with `~`.
- The screen ends with a summary next to the question: each file with its added
  and removed line counts, plan counts, and every warning. A paged review also
  starts with it.
- Diffs show only the changed lines and their context. A file too different to
  compare (a large rewrite of a large file) is shown as all old lines then all
  new ones, and says so, on the screen and in the summary.

## Targets set in Terraform configuration

The target and the production banner come from the confirmed environment
variables. **"Not production" is not enforced**: a configuration can choose otherwise, for example with `profile` or
`region` in a `provider` block, or a `backend`. The review of every Terraform
step warns, naming the argument and file. It reads text, so it does **not**
prove where a step goes:

- a changed value gives the same warning as before;
- with no `AWS_PROFILE` or region set anywhere, the tool's default profile and
  region are used and nothing is warned;
- other providers name their target in other arguments, which may not be
  listed. `environment` (the Azure cloud) is left out on purpose: it is common
  in resources and would warn about most of them;
- credentials files in your home folder, a module outside the project, and a
  remote module that `init` has not downloaded are not read;
- it errs towards warning: a resource argument with one of these names counts.

## Programs Terraform runs

The review of every Terraform step names the configuration files that declare a
provisioner or an `external` data source. The review of `apply` also counts both
in the reviewed plan, and lists each in the summary.

The warning does not show what will be run, and it can miss:

- a provider that runs programs itself. Providers are programs; none is
  inspected.
- at `plan` and earlier, a module outside the project folder, and a remote module
  that `init` has not yet downloaded. The `apply` review reads them from the plan.
- anything a named program goes on to start.

It errs towards warning: a module that is never used, a link that cannot be ruled
out, and a type written with an escape are all listed.

## Limits

See the [threat model](threat-model.md). In addition:

- A change set in which every file already has the proposed content is refused
  by `change_propose` and at approval. In a mixed set such files are shown as
  unchanged and not written. `change_validate` checks format only: it takes no
  project.
- That refusal tells a caller whether its content matches a file it may write,
  without review or audit entry. See the [threat model](threat-model.md).
- Change sets: at most 50 text files, 256 KiB each, 1 MiB in total; ASCII paths;
  nothing under `.git` or `.terraform`; no state files (`*.tfstate` and
  their backups); no deletions.
- A step's `directory`, `file` and `context` cannot be in `.git`. A Terraform
  step is refused when `.git`, `.terraform/providers` or the `.git` folder of a
  downloaded module holds a `.tf` or `.tf.json` file: those folders are not
  bound to the approval. A branch named like `x.tf` does this too.
- The review flags files that change how these behave. Assistants: `.claude`,
  `CLAUDE.md`, `CLAUDE.local.md`, `AGENTS.md`, `AGENTS.override.md`,
  `GEMINI.md`, `.codex`, `.cursor`, `.cursorrules`, `.windsurf`,
  `.windsurfrules`, `.clinerules`, `.mcp.json`. Editors and shells: `.vscode`,
  `.idea`, `.zed`, `*.code-workspace`, `.devcontainer`, `.envrc`, `mise.toml`,
  `flake.nix`. Build and CI: `.github`, `.gitlab`, `.gitlab-ci.yml`,
  `.circleci`, `.travis.yml`, `azure-pipelines.yml`, `bitbucket-pipelines.yml`,
  `Jenkinsfile`, `Makefile`, `*.mk`, `justfile`, `Taskfile.yml`, `package.json`,
  `.husky`, `.pre-commit-config.yaml`. Git: `.gitmodules`, `.gitattributes`.
  Other files can do this too.
- A project tree bound to Terraform, or a Docker build context, is at most 50,000
  files and 2 GiB, and may not contain links.
- Terraform plans with actions, deferred changes or unknown properties are
  refused.
- Local modules outside the project root are not bound to the approval.
- Compose files pulled in by `include` or `extends` are not bound.
- A Dockerfile `# syntax=` line makes the build fetch and run that frontend.
- `docker.run` of a locally built image needs Docker's containerd image store.
