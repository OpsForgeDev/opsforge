# Target variables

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
