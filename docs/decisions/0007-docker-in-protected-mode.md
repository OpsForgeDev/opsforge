# 0007: Docker in protected mode

Status: **accepted** on 2027-01-01, 0.0.5. Replaces [0003](0003-docker-in-protected-mode.md).

## Context

0003 refused Docker in protected mode, because `docker` runs programs and reads files that
any program running as the user can change, and named four changes that would make it
possible (option B). One was untested: `buildx` with a config folder it cannot write to.

Checked with Docker 29.10.2 and `buildx` 0.39.1 on Linux:

| Setup | What happened |
|---|---|
| `DOCKER_CONFIG` that the user cannot write to | `buildx` stops: it makes its folder there |
| The same with `BUILDX_CONFIG` set to a folder that can be written | Builds |
| A config without any login, planted `docker-credential-pass` on `PATH`, `docker push` | The helper runs |
| A config with one login entry, same `PATH` | No helper runs |
| `BUILDX_BUILDER=default`, and a file `instances/default` in the buildx folder | The file wins: another builder gets the context |
| A plugin planted in `/usr/local/lib/docker/cli-plugins`: `docker build`, Compose | It runs |
| The same: `--version`, `image inspect`, `run`, `push`, and `build` with `DOCKER_BUILDKIT=0` | It does not run |
| `docker run name@sha256:...` of a local image, older image store | Not found; Docker asks a registry for it |

## Decision

In protected mode:

1. `HOME` and `DOCKER_CONFIG` are `/usr/local/libexec/opsforge-docker`, made by the
   installer and owned by root. It holds one file, whose login entry for a name that cannot
   exist keeps `docker` from choosing a credential helper.
2. `PATH` has the system's folders only.
3. `BUILDX_CONFIG` is a new, empty folder for each build, removed afterwards.
4. Before `docker` is started for anything, also for its version, the folder must be
   exactly as installed. The system plugin folders and every file in them must be
   changeable by root only; where such a folder does not exist, its nearest parent must.
   If they are not, a build gets `DOCKER_BUILDKIT=0` and a warning in the review, and
   Compose is refused.
5. `DOCKER_HOST=ssh://` is refused.

In both modes:

6. `BUILDX_BUILDER=default`. Unprotected, the builder is still inspected, because a file
   can replace it.
7. `docker.run` names the image by ID, with `--pull=never`.
8. Compose does not fetch files from Git or a registry.

The refusal of Docker by kind of install is removed from the policy, the MCP server and
`init`.

## Alternatives

- *Refuse Docker when a plugin folder can be changed.* This was built first. It stopped on
  the first real Mac, where `/usr/local/lib` is writable by its group, and for `run` and
  `push`, which use no plugin.
- *Ask for `/usr/local/lib` to be given to root.* Other installers may rely on it.
- *Keep refusing.* Protected mode is the default, so most people would have no Docker.
- *`/var/empty` in place of a folder of our own.* Linux does not always have it, and with
  an empty config `docker` chooses a helper.
- *Copy the registry logins into a root-owned config.* OpsForge would handle credentials,
  and the copy goes stale.
- *Talk to the daemon's API directly.* No `docker` binary to protect, but OpsForge would
  have to implement building.

## Consequences

- No registry logins in protected mode, so no private base images and no push that needs a
  login.
- On macOS the legacy builder is used unless root owns a `buildx` in a system folder.
- An upgrade needs the new `install.sh`, which makes the folder. Without it every Docker
  step is refused.
- The places that `docker` reads were taken from one version. Check them again for a new
  major version.
- The daemon stays open to every program of the user. This closes what runs under an
  approval, not the daemon.
