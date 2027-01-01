# Kubernetes

Two steps, one request and one approval each:

1. `kubernetes.diff` asks the cluster what would change and shows it. It changes nothing.
2. `kubernetes.apply` applies the same manifests, and needs the reference of that diff.
   Its review shows the diff again, with the lines added and removed for each object
   next to the question.

`path` is one manifest file or one folder in the project. Of a folder, `kubectl` uses the
`.yaml`, `.yml` and `.json` files directly in it, not those in folders below.

You need `kubectl`. The operations are in the
[operations reference](../reference/operations.md).

## Set the cluster

    opsforge project target <project> <environment>

Type the context; OpsForge lists the ones in your kubeconfig. It then offers the
server and namespace of that context for you to confirm. With Colima the context is
`colima`.

Before each step OpsForge reads the context again:

| What it finds | What happens |
|---|---|
| Another server than the one you confirmed | The step is refused |
| A program that provides the credential (EKS, GKE, AKS) | Protected mode refuses; otherwise the review names the command |
| A proxy, or a server certificate that is not checked | The review warns |
| Another credential or certificate than at the review | The step is refused, or the diff has to be made again |

The review shows the context, server, namespace and user. "Production" is what you
said about the environment.

## What is checked

`kubernetes.apply` is refused when the diff was made for other files, another path,
environment, cluster or `kubectl`, and when it was used before, whether that apply
worked or not.

`~/.kube/kuberc`, which can add flags such as `--force` or `--dry-run` to a command, is
switched off.

## Limits

- **The cluster can change between the diff and the apply.** Nothing compares it again.
- `applied` means that the cluster accepted the objects, not that pods run.
- Nothing is deleted. An object whose manifest you remove stays in the cluster.
- All objects go to the confirmed namespace. `kubectl` refuses a manifest that names
  another one. Use one environment for each namespace.
- The namespace must exist before `diff`. A `Namespace` and objects in it, or a custom
  resource and its definition, need two rounds.
- No Kustomize.
- A secret value outside a `Secret` is shown; see [known limits](../security/known-limits.md).

## What has been run

`kubectl` 1.37.4 and 1.34.1 against k3s 1.37.4 on Linux amd64: a new and a changed object, no
difference, a manifest for another namespace, a broken manifest, and a planted `kuberc`.
And `kubectl` 1.38.0 with Colima on macOS, Apple silicon.

Most of this used a test key in place of a person. On a protected install, diff and apply of
a deployment were approved with `sudo` on Linux and with Touch ID on macOS, where its pod
started.

**Not tested:** a managed cluster and a credential program.
