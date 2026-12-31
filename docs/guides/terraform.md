# Terraform

**Terraform has been run with the built-in `terraform_data` resource only: no provider and no cloud account has been tested.**

Terraform is one request and one approval per step: `init`, `validate`, `plan`,
`show_plan`, `apply`. `apply` runs only a plan whose summary you reviewed, and
refuses if project files, the target or the `terraform` binary changed since the
plan.

The operations and their parameters are in the [operations reference](../reference/operations.md). There is no destroy operation: remove the resource from the configuration, and the plan summary shows the delete.

## Where a step acts

You say whether an environment is production. A configuration can choose another
place, for example with `profile` or `region` in a `provider` block, or a
`backend`. So before `init`, `plan` and `apply` OpsForge reads:

- the configuration, for arguments that choose a place;
- `~/.aws/config`, if the configuration uses AWS: region, account, role and source
  profile of the profiles in use. That is your `AWS_PROFILE`, else `default`, and any
  profile that the configuration names, because a provider block wins over
  `AWS_PROFILE`. `~/.aws/credentials` is never read.

What it finds is in the review, one `target place` line for each. Then:

| What it finds | What happens |
|---|---|
| AWS is used, no `AWS_PROFILE` is set, there is no `default` profile and the configuration names none | The step is refused. Run `opsforge project target <project> <environment>` |
| Places you have not confirmed, or one that changed since | The review says `PRODUCTION TARGET` and why |
| Places you confirmed | The review shows them, without the banner |
| The environment is production | The review shows them, with the banner |

`opsforge project target` offers what `~/.aws/config` holds as the first values,
lists the places and asks you to confirm them with `yes`. That is a request you
approve, like any other target. Moving a line does not ask again. A new or changed
place does, and so can `init`, when it downloads a module that names one.

If your default account is only in `~/.aws/credentials`, set `AWS_PROFILE` to
`default`.

A place is shown like `region = "us-east-1" at main.tf:3`. A block, a long value, a
credential and a `credential_process` are shown as `(content 1a2b3c4d)`, which
changes when they do. This reads text, so it does **not** prove where a step goes:

- other providers name their target in other arguments, which may not be listed.
  `environment` (the Azure cloud) is left out on purpose: it is common in resources;
- only AWS has a file that is read. For another provider, a default account in your
  home folder is not seen;
- a module outside the project, and a remote module that `init` has not downloaded,
  are not read;
- it errs towards asking: a resource argument with one of these names counts, and so
  does an AWS resource in a comment.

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
