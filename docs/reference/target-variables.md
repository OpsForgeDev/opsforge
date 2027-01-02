# Target variables

Checked when typed, when a request is saved and again before anything runs. All
must also be printable, at most 256 characters (`ANSIBLE_HOSTS` 4096), without surrounding spaces or a
password.

| Variable | Accepts | Refuses, for example |
|---|---|---|
| `AWS_PROFILE` | up to 128 of letters, digits and `_ . @ + = , : / -`, starting with a letter, digit or `_` | spaces, `-x`, `a;b`, `.hidden` |
| `AWS_REGION` | the shape `eu-central-1`, `us-gov-west-1`, `eusc-de-east-1` | `us-east`, `US-EAST-1`, `us-east-1a`, `auto` |
| `TF_WORKSPACE` | URL-safe names (Terraform's own rule), such as `dev`, `a.b`, `0` | `.`, `..`, `-x`, spaces, `/ % , ? #`, non-ASCII |
| `KUBE_CONTEXT` | the name of a context: letters, digits and `_ . @ + = , : / -`, starting with a letter, digit or `_` | spaces, `-x` |
| `KUBECONFIG` | the absolute path of one file; without it `~/.kube/config` is used | a relative path, a list with `:` |
| `KUBE_SERVER` | `https://host[:port][/path]`, exactly as the kubeconfig has it | `http://`, a user, a query or `#` |
| `KUBE_NAMESPACE` | up to 63 of `a-z`, `0-9` and `-` | `Web`, `a.b`, `-x` |
| `DOCKER_HOST` | `unix:///absolute/path`, `tcp://host[:port]`, `ssh://[user@]host[:port][/path]` | a bare path, `unix://relative`, `fd://`, `npipe://`, `http://`, a query or `#` |
| `REGISTRY` | `host[:port]` with a dot or a port, or `localhost`; lower case | `0`, `registry` (means Docker Hub), `ghcr.io/org`, `https://...`, IPv6 |
| `ANSIBLE_INVENTORY` | an INI or YAML file, as a path relative to the project | an absolute path, `..`, `-x`, `a,b`, `.git/hosts` |
| `ANSIBLE_HOSTS` | where the inventory leads: `local` or `[user@]host[:port]`, separated by commas, as OpsForge offers it | spaces, `/` |

The two Ansible values are needed by `ansible.*` and are not put into the environment.
`ANSIBLE_HOSTS` is asked only if you name an inventory.

The four Kubernetes values are used by `kubernetes.*` and `helm.*`, which need all but
`KUBECONFIG`. They become flags and are not put into the environment. `opsforge
project target` asks for the last three only if you name a context. If `kubectl` is
found, it lists the contexts and offers the server and namespace of the one you type.

`tcp://` is accepted but carries no TLS: the TLS variables are not passed to
Docker, so the connection is not authenticated or encrypted.

A target saved earlier that no longer passes stops the operation that needs it
and names the command that fixes it. `REGISTRY` is only needed by `docker.push`.
A protected install refuses a `DOCKER_HOST` with `ssh://` when a step needs it.
