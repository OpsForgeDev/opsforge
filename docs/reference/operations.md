# Operations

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

Docker operations work only in unprotected mode; see [Docker](../guides/docker.md).
