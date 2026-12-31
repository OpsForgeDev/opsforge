# 0005: Targets chosen by Terraform configuration

Status: **accepted**, 0.0.3

## Context

An environment is production or not because a person says so. A `provider` or
`backend` block can name another account or region, and a provider block wins over
`AWS_PROFILE`. The designation alone therefore says nothing about where a step acts.

OpsForge reads text. It cannot prove where a provider connects: a default profile, a
file in the home folder, a remote module or the provider itself can decide that. Only
credentials that cannot reach production enforce it.

## Decision

1. The places are read before `init`, `plan` and `apply`: the arguments in the
   configuration that choose one, and, if it uses AWS, the region, account and role in
   `~/.aws/config` of the profiles in use.
2. A configuration that uses AWS is refused if no `AWS_PROFILE` is confirmed,
   `~/.aws/config` has no `default`, and the configuration names no profile, key or
   file of its own.
3. A person confirms the list for an environment with `opsforge project target`, as a
   request that is approved. The environment keeps a digest of it.
4. A list that is not confirmed, or changed, makes the step production in the review.
   S6 says that an unconfirmed target is production; this applies it to places.

`~/.aws/credentials` is never read, because it holds keys. Only AWS has a file that is
read.

## Alternatives

- *Warn only.* A person who skips the warning is not protected.
- *Refuse a step whose places are not confirmed.* The text rules have false matches,
  such as `tags = { project = "x" }`. A refusal would block work on those, and teach
  people to confirm without reading.
- *Compare the account in the plan.* `terraform show -json` holds the provider
  configuration, but it comes after `init` and `plan` have connected, it does not hold
  the backend, and most providers do not name an account there.
- *Trust `~/.aws/config` alone.* `profile = "prod"` in a provider block would pass.

## Consequences

- An environment that is not production, and whose configuration names a region or
  account, shows as production until it is confirmed once. A new or changed place asks
  again; moving a line does not.
- The digest is the field `places` in the project record, written only when it is set.
  0.0.2 refuses a record that has it, also in a server that is still running.
- The project list, the console and `project_list` show the designation. Only the
  review of a step knows about unconfirmed places.
