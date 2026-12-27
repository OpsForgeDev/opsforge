# Terraform

**Terraform has been run with the built-in `terraform_data` resource only: no provider and no cloud account has been tested.**

Terraform is one request and one approval per step: `init`, `validate`, `plan`,
`show_plan`, `apply`. `apply` runs only a plan whose summary you reviewed, and
refuses if project files, the target or the `terraform` binary changed since the
plan.

The operations and their parameters are in the [operations reference](../reference/operations.md). There is no destroy operation: remove the resource from the configuration, and the plan summary shows the delete.

## Targets set in Terraform configuration

The target and the production banner come from the confirmed environment
variables. **"Not production" is not enforced**: a configuration can choose otherwise, for example with `profile` or
`region` in a `provider` block, or a `backend`. The review of every Terraform
step warns, naming the argument and file. It reads text, so it does **not**
prove where a step goes:

- a changed value gives the same warning as before;
- with no `AWS_PROFILE` or region set anywhere, the tool's default profile and
  region are used and nothing is warned;
- other providers name their target in other arguments, which may not be
  listed. `environment` (the Azure cloud) is left out on purpose: it is common
  in resources and would warn about most of them;
- credentials files in your home folder, a module outside the project, and a
  remote module that `init` has not downloaded are not read;
- it errs towards warning: a resource argument with one of these names counts.

## Programs Terraform runs

The review of every Terraform step names the configuration files that declare a
provisioner or an `external` data source. The review of `apply` also counts both
in the reviewed plan, and lists each in the summary.

The warning does not show what will be run, and it can miss:

- a provider that runs programs itself. Providers are programs; none is
  inspected.
- at `plan` and earlier, a module outside the project folder, and a remote module
  that `init` has not yet downloaded. The `apply` review reads them from the plan.
- anything a named program goes on to start.

It errs towards warning: a module that is never used, a link that cannot be ruled
out, and a type written with an escape are all listed.
