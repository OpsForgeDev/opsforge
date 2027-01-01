# 0006: Kubernetes and Helm

Status: **accepted** on 2027-01-01, 0.0.5

## Context

`terraform apply` runs a saved plan. `kubectl` and Helm have no such file: both work out
the change again when they run. What a person reviewed has to be tied to what runs in
another way.

Both also take their target and behaviour from files in the home folder that any program
running as the user can change. Checked with `kubectl` 1.37.4 and Helm 4.3.3:

| File or default | Effect |
|---|---|
| `~/.kube/kuberc` | Adds flags to a command. A planted one turned `apply` into a dry run that still reported success |
| A context in the kubeconfig | The same name can lead to another cluster later |
| `exec` in the kubeconfig | Runs a program for the credential |
| Helm plugins | Loaded at each start |
| `helm upgrade` without values | Takes the values of the last release, which the rendered manifest does not show |

## Decision

1. An earlier step is required for each change: `kubernetes.diff` before `apply`,
   `helm.template` before `install` and `upgrade`. Its record holds the project,
   environment, parameters, digests of the files, target, tool and output. The later step
   compares all of them, and its review shows the output again.
2. A reference is used once. The entry `started` in the audit log uses it up, so a failed
   or interrupted run does too.
3. The cluster is four confirmed values: context, kubeconfig file, server and namespace.
   They are passed as flags. The server in the kubeconfig must equal the confirmed one.
4. `kubectl config view` resolves the context while the review is prepared. It reads the
   file only: no connection, no credential program. A digest of the whole entry is bound.
   Helm has no such command, so Helm steps need `kubectl` too.
5. `kuberc` and Helm plugins are switched off. `upgrade` always gets `--reset-values`.
6. Protected mode refuses a context with a credential program, and gives both tools the
   system's `PATH`, from which `kubectl` starts `diff`.
7. Helm charts are folders in the project.
8. In the diff of a `Secret`, the line with its manifest as last applied is left out before
   the diff is shown or stored. `kubectl` masks the data, but not that copy. No other
   object is touched, because leaving out a line could hide a change.

## Alternatives

- *Confirm a digest of the places, as for Terraform (0005).* A server address can be read
  by a person; a digest cannot. There is one server, not a list found in text.
- *Parse the kubeconfig in OpsForge.* It is YAML: a new dependency, or a partial parser that
  reads a file differently from `kubectl`.
- *Apply the rendered manifest with `kubectl` instead of `helm install`.* Exactly the
  reviewed text would run, but there would be no release, no hooks and no upgrade.
- *`helm template` without the cluster.* It needs no credential, but renders for the
  version built into Helm, and `lookup` finds nothing.
- *Server-side apply.* No annotation would keep secrets, but objects that were applied
  another way before give ownership conflicts. It can be added later.
- *Run the diff again when apply is approved.* It would contact the cluster before the
  approval.

## Consequences

- The cluster can change between the two steps. This is a known limit.
- A chart that renders differently each time installs something else than was shown. The
  review names the functions it finds.
- EKS, GKE and AKS contexts need unprotected mode, unless the kubeconfig holds a token.
- A renewed certificate or token in the kubeconfig asks for a new diff.
- One environment stands for one namespace.
