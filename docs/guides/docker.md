# Docker (experimental)

**Untested: an unprotected install, the only mode that runs Docker, has never been run end to end.**

Docker is **experimental** and in 0.0.1 works **only in unprotected mode**
(`install.sh --user` or Homebrew). The protected install refuses `docker.*`:
`docker` runs plugins and credential helpers from places any program running as
you can change, so a root-owned `docker` would not protect you. See
[decision record 0003](../decisions/0003-docker-in-protected-mode.md). Unprotected
mode has not been run end to end, so treat Docker as untested.

Without the buildx plugin, `docker build` uses Docker's **legacy builder, which
is deprecated**.

Docker operations, in unprotected mode, need `DOCKER_HOST`. `docker context ls` shows the socket of
your daemon.

Docker is experimental and, in 0.0.1, works **only in unprotected mode**. The
protected install refuses every `docker.*` operation, does not offer them to the
assistant and does not start `docker`: a root-owned `docker` still runs plugins
and credential helpers that any program running as you can change. See
[decision record 0003](../decisions/0003-docker-in-protected-mode.md). This covers
OpsForge's own operations: a Terraform provisioner or `external` data source can
still run `docker` once you approve the step that runs it.

Limits:

- Compose files pulled in by `include` or `extends` are not bound.
- A Dockerfile `# syntax=` line makes the build fetch and run that frontend.
- `docker.run` of a locally built image needs Docker's containerd image store.
