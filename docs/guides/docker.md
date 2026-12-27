# Docker (experimental)

**Untested: an unprotected install, the only mode that runs Docker, has never been run end to end.**

Docker is **experimental** and in 0.0.1 works **only in unprotected mode**
(`install.sh --user` or Homebrew). The protected install refuses `docker.*`:
`docker` runs plugins and credential helpers from places any program running as
you can change, so a root-owned `docker` would not protect you. See
[decision record 0003](../decisions/0003-docker-in-protected-mode.md). This covers
OpsForge's own operations: a Terraform provisioner or `external` data source can
still run `docker` once you approve the step that runs it. The protected install
also does not offer `docker.*` to the assistant.

Without the buildx plugin, `docker build` uses Docker's **legacy builder, which
is deprecated**.

`docker.build`, `docker.run` and `docker.push` need `DOCKER_HOST` set for the
environment; `docker.compose_config` takes no environment. `docker context ls`
shows the socket of your daemon.

Limits:

- Compose files pulled in by `include` or `extends` are not bound.
- A Dockerfile `# syntax=` line makes the build fetch and run that frontend.
- `docker.run` of a locally built image needs Docker's containerd image store.

What these limits and the legacy-builder note say about Docker's own behaviour
was not re-checked for this page.
