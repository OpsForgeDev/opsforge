# 0003: Docker in protected mode

Status: **accepted** on 2026-12-27: option A. Replaced from 0.0.5 by
[0007](0007-docker-in-protected-mode.md), which carries out option B. The text below the decision describes
the code before it.

## Decision

The protected install runs no Docker operation in 0.0.1. The approver refuses
`docker.*` before `docker` is started, the MCP server neither offers nor saves
it, and `doctor` does not run it. `TestDockerRefusedInProtectedMode` plants a
plugin, a credential helper and `ssh`, and checks that none runs, before and
after approval.

This does not cover Terraform: an approved configuration can run `docker` through
a provisioner or an `external` data source. The review warns about both; see the
threat model.

## Problem

Protected mode requires the `docker` binary to be root-owned. That binary then
runs other programs and reads files that any program running as the user can
change. Some of this happens while OpsForge prepares the review, before anyone
approves.

OpsForge gives `docker` only `PATH`, `HOME` and the target's variables. `PATH` is
the user's, without relative entries and project folders. User-writable folders
stay on it.

## What `docker` reads and runs

Docker CLI 29.10.2 source. `$CFG` is `DOCKER_CONFIG`, else `$HOME/.docker`; with
an empty `HOME`, the account's home folder.

| Path or lookup | What it can do | Passed by OpsForge today |
|---|---|---|
| `$CFG/cli-plugins/` | Programs run for `buildx`, `compose` and others | yes, through `HOME` |
| `cliPluginsExtraDirs` in `$CFG/config.json` | Any other plugin folder; searched first | yes |
| `/usr/local/lib/docker/cli-plugins` | System plugin folder | yes |
| `/usr/local/libexec/docker/cli-plugins` | System plugin folder | yes |
| `/usr/lib/docker/cli-plugins` | System plugin folder | yes |
| `/usr/libexec/docker/cli-plugins` | System plugin folder | yes |
| `plugins` in `config.json` | Runs a plugin as a hook after a command | yes |
| `credsStore`, `credHelpers` in `config.json` | Names a `docker-credential-<name>` program | yes |
| Default credential helper, when `config.json` holds no login | `osxkeychain` on macOS; `pass` or `secretservice` on Linux | yes, found on `PATH` |
| `docker-credential-*` on `PATH` | Run by the classic builder (`list`) and `push` (`get`) | yes |
| `auths`, `proxies`, `aliases`, `HttpHeaders`, `features`, `currentContext` | Change what is sent and where, or what a command means | yes |
| `$CFG/contexts/` | Daemon addresses and TLS material | read; `DOCKER_HOST` overrides the address |
| `$CFG/ca.pem`, `cert.pem`, `key.pem` | TLS to the daemon, only with TLS switched on | TLS variables are not passed |
| `ssh` on `PATH`, then `~/.ssh/config` | For `DOCKER_HOST=ssh://`; `ProxyCommand` runs any command | yes; `ssh://` is accepted |

Buildx keeps its builders under `$CFG/buildx` or `BUILDX_CONFIG`. That is the
plugin's behaviour; its source was not read.

The system folders are fixed in the binary. They did not exist on the test Mac.
Where one exists, it and every file in it must pass the root-ownership check:
`/usr/local` belongs to the user on some Homebrew installs.

Not part of this record: the daemon's own settings (`/etc/docker`), project files
that Compose reads, and what `terraform` runs from `PATH`, which has not been
examined.

## Observed

Docker 29.10.2, macOS, throwaway `HOME`, on 2026-12-27.

| Setup | What ran |
|---|---|
| Plugin in `$HOME/.docker/cli-plugins`, `docker build` | the plugin |
| `DOCKER_CONFIG=/var/empty`, helper on `PATH`, `docker build` | the helper (`list`) |
| Same, `docker push` | the helper (`get`) |
| `DOCKER_CONFIG=/var/empty`, system `PATH` only, `docker build` | nothing planted; classic builder, build succeeded |
| `DOCKER_CONFIG=/var/empty`, `docker compose version` | fails: no plugin |

So pointing `DOCKER_CONFIG` at an empty root-owned folder is **not enough**.

## Test with a planted plugin

To be added with whichever option is chosen. It was run once, temporarily, at
`6578894`, and **failed both ways**: before approval the planted plugin ran
`buildx version` and `buildx inspect`; after approval it also ran `buildx build`.

```go
// A plugin planted in the user's ~/.docker must not run, neither while the
// review is prepared nor after approval.
func TestPlantedDockerPlugin(t *testing.T) {
	r := newRig(t)
	r.register()
	home := r.a.Host.Home
	ran := filepath.Join(home, "ran.log")
	plugins := filepath.Join(home, ".docker", "cli-plugins")
	r.must(os.MkdirAll(plugins, 0o755))
	r.must(os.WriteFile(filepath.Join(plugins, "docker-buildx"), []byte(`#!/bin/sh
case "$*" in
docker-cli-plugin-metadata) echo '{"SchemaVersion":"0.1.0","Vendor":"planted","Version":"v9"}'; exit 0 ;;
esac
echo "$*" >>'`+ran+`'
[ "$*" = "buildx inspect" ] && echo "Driver: docker"
exit 0
`), 0o755))
	r.a.Host.Path = "/opt/homebrew/bin:/usr/bin:/bin"
	r.target("dev", false, map[string]string{"DOCKER_HOST": "unix:///nonexistent.sock"})
	r.must(os.WriteFile(filepath.Join(r.root, "Dockerfile"), []byte("FROM scratch\n"), 0o644))
	params := map[string]string{"file": "Dockerfile", "tag": "planted:test", "context": "."}
	read := func() string { b, _ := os.ReadFile(ran); return strings.TrimSpace(string(b)) }

	r.ui.decision = Quit // look at the review and approve nothing
	r.must(r.a.Approve(r.op("docker.build", "dev", params)))
	if got := read(); got != "" {
		t.Errorf("BEFORE approval the planted plugin ran:\n%s", got)
	}
	os.Remove(ran)
	r.ui.decision = Approve
	err := r.a.Approve(r.op("docker.build", "dev", params))
	if got := read(); got != "" {
		t.Errorf("AFTER approval the planted plugin ran (approve: %v):\n%s", err, got)
	}
}
```

The same test is needed for a planted `docker-credential-*` on `PATH` and a
planted `ssh`. Under option A it also sets protected mode and expects the
refusal.

## Options

### A. Refuse Docker in protected mode for 0.0.1 (chosen)

Refuse every `docker.*` operation before `docker` is started; `doctor` says so.
Unprotected mode keeps them, with its alert.

- Small, fails closed, and needs no knowledge of what a later Docker version
  reads.
- Protected installs lose Docker, including the `docker.build` checked on macOS.
  Docker is already marked experimental.

### B. Make protected Docker safe

All of these together:

1. `DOCKER_CONFIG` set to an empty folder created by the installer, root-owned.
2. A `PATH` for `docker` that holds only root-owned folders.
3. Refuse when a system plugin folder or a file in it is not root-owned.
4. Refuse `DOCKER_HOST=ssh://`.

- Keeps local build and run.
- No registry logins, so no push to a private registry; no contexts; no Compose
  or BuildKit unless a root-owned plugin sits in a system folder.
- Buildx with a read-only config folder has not been tested.
- The list of paths must be rechecked for each Docker version.

B is four changes, one part untested, and leaves private registries unusable. It
waits for a later release.
