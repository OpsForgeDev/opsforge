# 0005: Targets chosen by Terraform configuration

Status: **option B, with the AWS config as a source**, from the owner's answer of
2026-12-31. Accepted when the owner merges it.

## Decision

The owner's rule: read what is stored, such as the AWS config file; if there is no
default to be found, the person has to set the environment. Built as:

1. A configuration that uses AWS is refused if no `AWS_PROFILE` is confirmed,
   `~/.aws/config` has no `default`, and the configuration names no profile, key or
   file of its own.
2. Otherwise the region, account and role in `~/.aws/config` are read and shown.
3. They do not settle the target alone. A provider block wins over `AWS_PROFILE`, so
   `profile = "prod"` would pass. What the configuration names is part of the same
   list, and the person confirms the whole of it for an environment (option B).
4. A list that is not confirmed, or changed, makes the step production.

Chosen by the implementer, for the owner to check: production instead of a refusal
in 4; `~/.aws/credentials` is never read, because it holds keys; only AWS has such a
file read for now.

The confirmed digest is a new field, `places`, in the project record, written only
when it is set. 0.0.2 refuses a record that has it, also in a server that is still
running.

## Problem (M1)

"Not production" is what a person said about an environment's variables. A
`provider` or `backend` block can name another account or region, and the review
still says "not production".


## Limit of any answer here

OpsForge reads text. It cannot prove where a provider connects: a default profile,
a file in the home folder, a remote module or the provider itself can decide that.
Only credentials that cannot reach production enforce it. No option below may be
described as proof.

## Options that were considered

### A. Warn only

No new state or question. A person who skips the warning is not protected.

### B. Unconfirmed places are production (chosen)

S6 says that an unconfirmed target is production. Apply it to the places in the
configuration too:

- `opsforge project target` lists the places it finds and asks whether they belong
  to this environment. The answer is an approved change, like the variables.
- The environment keeps a digest of that list.
- At each Terraform step, a list with another digest makes the step production in
  the review, with the reason, until a person confirms it again.

It adds no refusal, so nobody is locked out, and it fails to the safe side. Costs: a
new field in the project record; every existing environment whose configuration
sets a region reads as production until it is confirmed once; and the text rules
have false matches, such as `tags = { project = "x" }`, whose changes ask again.

### C. Refuse a step whose places are not confirmed

Stronger, but the same false matches then block work, and people learn to confirm
without reading.

### D. Compare the account in the plan

`terraform show -json` holds the provider configuration, but it comes after `init`
and `plan` have connected, it does not hold the backend, and most providers do not
name an account there.
