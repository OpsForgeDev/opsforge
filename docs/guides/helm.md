# Helm

Two steps, one request and one approval each:

1. `helm.template` renders the chart with the cluster and shows the manifest. It
   changes nothing. `action` says what the manifest is for: `install` or `upgrade`.
2. `helm.install` or `helm.upgrade` needs the reference of that manifest, for the same
   release, chart and values. Its review shows the manifest again, in full.

The cluster is set as for [Kubernetes](kubernetes.md#set-the-cluster). You need `helm`,
and `kubectl`, which reads the kubeconfig. The operations are in the
[operations reference](../reference/operations.md).

## Charts

The chart is a folder in the project. Repositories, `oci://` addresses and packaged
charts are refused, because their content could not be bound to the approval.
Dependencies must be in the chart's `charts/` folder: run `helm dependency build`
yourself first.

`values` is one file in the project. Without it only the chart's defaults are used.

## Upgrade drops earlier values

`helm.upgrade` runs with `--reset-values`. Without that flag, Helm silently takes the
values of the last release when none are given, and what it installs is not the manifest
you reviewed. So the result is always the chart's defaults plus the file named.
**Values set before with `--set` or another file are dropped.** For a release that
OpsForge did not install, put them in a file first: `helm get values <release>`.

## What is checked

The second step is refused when the chart, values, release, action, environment, cluster
or `helm` differ from the first, and when the manifest was used before, whether that run
worked or not. Helm plugins are switched off.

## Limits

- **What is installed can differ from the manifest** if a template uses `randAlphaNum`,
  `now`, `genCA`, `lookup` or the like. The review names those it finds.
- A chart can write to another namespace than the confirmed one: read the manifest.
- Hooks run during install and upgrade. They are in the manifest, marked `helm.sh/hook`.
- `upgrade` does not change the custom resource definitions in a chart's `crds` folder.
  That is Helm's own rule.
- A failed install leaves a failed release behind. There is no rollback or uninstall
  operation: run `helm` yourself.
- `applied` means that Helm ended without an error. It does not mean that pods run.
- `helm.template` shows the content of a `Secret`.

## What has been run

Helm 4.3.3 against k3s 1.37.4 on Linux amd64: install with a values file, upgrade
without one, and an upgrade of a release that does not exist. The same with Helm 3.19.5 and
Colima on macOS.

Most of this used a test key in place of a person. On a protected install, template, install
and upgrade were approved with `sudo` on Linux (Helm 4.3.3) and with Touch ID on macOS
(Helm 3.19.5).

**Not tested:** hooks.
