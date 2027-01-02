# Operations

| Operation | Class | Parameters | Runs |
|---|---|---|---|
| `terraform.init` | 2 | `directory` | `init -input=false` |
| `terraform.validate` | 2 | `directory` | `validate` |
| `terraform.plan` | 2 | `directory` | `plan -input=false -out=<artifact>` |
| `terraform.show_plan` | 2 | `directory`, `plan`, `info` | `show -json <plan>` |
| `terraform.apply` | 4 | `directory`, `plan`, `summary` | `apply -input=false <plan>` |
| `kubernetes.diff` | 2 | `path` | `diff -f <path>` |
| `kubernetes.apply` | 4 | `path`, `diff` | `apply -f <path>` |
| `helm.template` | 2 | `release`, `chart`, `action`; optional `values` | `template <release> <chart> --dry-run=server`, with `--include-crds` for `install` or `--is-upgrade` for `upgrade` |
| `helm.install` | 4 | `release`, `chart`, `manifest`; optional `values` | `install <release> <chart>` |
| `helm.upgrade` | 4 | `release`, `chart`, `manifest`; optional `values` | `upgrade <release> <chart> --reset-values` |
| `ansible.check` | 2 | `playbook` | `ansible-playbook --diff --check <playbook>` |
| `ansible.run` | 4 | `playbook`, `check` | `ansible-playbook --diff <playbook>` |
| `docker.compose_config` | 2 | `file` | `compose -f <file> config` |
| `docker.build` | 4 | `file`, `tag`, `context` | `build -f <file> -t <tag> <context>` |
| `docker.run` | 4 | `image` (`name@sha256:...`) | `run --rm --pull=never <image ID>` |
| `docker.push` | 4 | `image`, `build` | `push <image>` |

Classes: 1 in-process read, 2 external tool without intended change, 3 file
change, 4 infrastructure change. Every class needs approval. No operation accepts
a flag. There is no destroy operation: remove the resource from the
configuration, and the plan summary shows the delete.

Every `kubectl` and `helm` step also gets the confirmed cluster: `--kubeconfig`,
`--context` (`--kube-context` for Helm) and `--namespace`. A `values` file is passed
with `--values`. There is no delete, rollback or uninstall operation.

Every `ansible-playbook` step also gets the confirmed inventory, with `--inventory`.

What a protected install leaves out for Docker: [Docker](../guides/docker.md#protected-mode).
