# Docker

| Step | Needs | Does |
|---|---|---|
| `docker.compose_config` | the Compose plugin | Shows the resolved Compose file |
| `docker.build` | `DOCKER_HOST` | Builds an image with the confirmed daemon |
| `docker.run` | an image built through OpsForge | Runs it once, in the foreground, and removes the container |
| `docker.push` | the reference of that build, and `REGISTRY` | Pushes it to the confirmed registry |

Each is one request and one approval. The parameters are in the
[operations reference](../reference/operations.md).

Set the daemon with `opsforge project target <project> <environment>`.
`docker context ls` shows its socket. With Colima it is
`unix:///Users/<you>/.colima/default/docker.sock`.

`docker.build` prints `name@sha256:...`. That is what `docker.run` takes. It is run by its
ID and never pulled, so what runs is the image that was built. `docker.run` sets no
ports, volumes or environment: it checks an image, and is no way to run a service.

## Protected mode

`docker` starts plugins and credential helpers and reads settings from your home folder,
which any program running as you can change. The protected install therefore gives it:

- a home and config folder that root owns, `/usr/local/libexec/opsforge-docker`;
- the system's `PATH`: `/usr/bin:/bin:/usr/sbin:/sbin`;
- an empty folder for the state of `buildx`, removed after the build.

Before it starts `docker`, it checks that only root can change this folder. So on a
protected install:

| | |
|---|---|
| Registry logins | None. A private base image, or a push that needs a login, fails |
| `docker` itself | Must be owned by root. `opsforge doctor` says how to make a copy |
| `buildx` and Compose | Only if nobody but root can change any of the system's plugin folders (below) |
| `DOCKER_HOST=ssh://` | Refused |

`docker` looks for plugins in `/usr/local/lib/docker/cli-plugins`,
`/usr/local/libexec/docker/cli-plugins`, `/usr/lib/docker/cli-plugins` and
`/usr/libexec/docker/cli-plugins`. If another user or group can change one of them, or
make it, as with a group-writable `/usr/local/lib`, no plugin is used: the build gets
`DOCKER_BUILDKIT=0`, the review says so, and Compose is refused. `opsforge doctor` names
the folder. `docker.run` and `docker.push` use no plugin.

Without `buildx`, Docker uses its **legacy builder, which is deprecated**. To add
`buildx` from a copy you trust, where `/usr/local/lib` belongs to root alone:

    sudo install -d -o 0 -g 0 -m 755 /usr/local/lib/docker /usr/local/lib/docker/cli-plugins
    sudo install -o 0 -g 0 -m 755 /opt/homebrew/lib/docker/cli-plugins/docker-buildx /usr/local/lib/docker/cli-plugins/

Why it works this way: [decision record 0007](../decisions/0007-docker-in-protected-mode.md).

## Unprotected mode

Your own config, logins and plugins are used. What a program running as you plants there
runs with your approval, and can run while the review is being prepared.

## Limits

- **Any program running as you can use the daemon without OpsForge.** See
  [known limits](../security/known-limits.md).
- The daemon's own builder is always used, whichever one is selected.
- Compose files pulled in by `include` or `extends` are not bound. Those from Git or
  an OCI registry are switched off.
- A Dockerfile `# syntax=` line makes the build fetch and run that frontend, and `RUN`
  lines run with the network.

## What has been run

Docker 29.10.2 on Linux amd64:

- build, run and push to a local registry, in both modes, with `buildx` 0.39.1 and with
  the legacy builder; build and run with the older image store too;
- in protected mode with a planted plugin, credential helpers, `ssh` and `git`: none
  ran;
- build and run on a real protected install, approved with `sudo`.

With Colima on macOS, Apple silicon: build, run and push to a local registry in both modes,
with a test key; build and run on a protected install, approved with Touch ID. That used the
legacy builder, because `/usr/local/lib` was writable by its group.

**Not tested:** `buildx` and Compose on a protected install on macOS, and a registry that
needs a login.
