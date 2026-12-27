# Known limits

## Not protected

- **Docker, in unprotected mode, the only mode that runs it.** `docker`
  loads plugins and settings from `~/.docker`, and runs `docker-credential-*`
  helpers and `ssh` from your `PATH`. A program running as you can change these.
  What it plants runs with your approval, and can run while the review is being
  prepared. The protected install refuses Docker for this reason; see
  [decision record 0003](../decisions/0003-docker-in-protected-mode.md).
- **Terraform can start `docker`, or any program, also in protected mode.** A
  provisioner or an `external` data source runs what it names, from your `PATH`
  and with your `HOME`, once you approve the step. So a planted Docker plugin can
  run under an approved Terraform step. The review warns about provisioners and
  `external` data sources; see [what the warning misses](../guides/terraform.md#programs-terraform-runs).
  That a planted plugin runs this way is read from the code, not tested.
- Terraform also reads settings from your home folder (`~/.terraformrc`), which
  can redirect providers. Not tested.
- **The "nothing to change" refusal is a content check.** `change_propose` tells a
  caller whether its content equals a file, with no review and nothing recorded: a
  matching guess leaves no request and no audit entry. A wrong guess leaves a
  pending request, which the caller can cancel. It applies only to paths that
  `change_propose` may write (not `.git`, `.terraform`, state files, links or
  anything outside the project). Those paths include `.env`, `*.tfvars` and keys
  in the project, so an assistant that may not read such a file could confirm a
  short secret by guessing.

- **"Not production" is not enforced.** It is what you said about the
  environment's variables. Nothing checks that Terraform works there: a
  `provider` or `backend` block can choose another account or region, and the
  banner still says "not production", with or without a warning.

  The warning reads the text of the configuration for a
  [list of argument names](../guides/terraform.md#targets-set-in-terraform-configuration)
  and is a hint only:
  - **A changed value gives the same warning.** It names the argument and file,
    not the value, line or number of uses: `region = "eu-central-1"` changed to
    `region = "us-east-1"` reads the same. Only the diff of the file change shows
    it, and that review has no target warning.
  - **It fires on harmless code**, such as `tags = { project = "x" }`, and most
    provider blocks set `region`. A warning that is usually there is easy to
    ignore.
  - **It misses**, among others: `allowed_account_ids`, `https_proxy`,
    `custom_ca_bundle`, `ec2_metadata_service_endpoint` and `sts_region` (AWS);
    `address`, `endpoint`, `owner`, `base_url`, `api_url`,
    `compute_custom_endpoint`, `environment`, `client_certificate`,
    `client_key`, `client_secret`, `proxy_url` and `msi_endpoint` (other
    providers); an ARN or other identifier of another account written into a
    resource; an object key written as an escaped or parenthesised string.
  - It also cannot see a default account when none is set, settings in files in
    your home folder, a module outside the project or one not yet downloaded,
    or what a provider or a program run by Terraform picks itself.

  Read the diff and the plan.
- **The saved plan can be swapped just before `apply`.** The plan is checked
  when the operation is rebuilt, then `terraform` opens it again from a folder
  you can write. A program running as you can replace it in between, and what it
  puts there runs under your approval. Not tested. It is not closed: a file you
  can write can be changed by any program running as you.
- **Proposals are not rate limited and nothing is pruned.** An assistant that
  proposes and cancels in a loop grows the state folder without bound: 120
  cycles of 1 MiB left about 120 MiB. The audit log grows by about 700 bytes a
  cycle and can be read only up to 64 MiB.
  - **From 0.0.2**, an assistant's proposals are refused when the audit log
    reaches 48 MiB. The 16 MiB above that are for people: about 47,000
    decisions. By arithmetic, about 70,000 cycles reach the limit. Assistants
    then stay stopped until you [start a new log](../guides/console.md#when-the-audit-log-is-nearly-full).
    No tool rotates the log.
  - **In 0.0.1 there is no such limit.** About 94,000 cycles, by arithmetic,
    pass 64 MiB. Then nothing can be proposed, approved, rejected or run, and the
    history cannot be read. Nothing runs without approval because of this. It
    was reproduced with a log filled by a test. To recover, stop the assistants
    and move `audit.log` out of the [state folder](../reference/files-and-limits.md)
    while nothing is running; keep it, it is your record. A new log starts, and
    earlier plans and builds no longer count.
  - An assistant with its own shell is not held by the limit: it can run
    `opsforge init`, or change the log itself.
- **An assistant can make your approve and reject wait.** Every propose and
  status call reads all saved requests while it holds the queue lock, and yours
  wait for that lock. Requests are never deleted, so the wait grows with them,
  and with the number of MCP servers calling. The 48 MiB limit does not stop it:
  a proposal is refused only after that read. Measured on macOS arm64 with a
  full log, 40 cancelled 1 MiB proposals and 6 servers calling in a loop: a
  reject took about 5 s, and so did the read that starts an approval, against
  about 15 ms in an empty state folder. No approval failed in that test. Whether
  enough records can make one outlast its 5 minutes is not tested. Nothing runs
  without approval because of this. It is in 0.0.1 too. To shorten the wait,
  stop the assistants.
- **An unknown outcome is an alert for 7 days only.** Open the console after a
  run that died. The history keeps the event. If the outcome could not be
  recorded at all, the history ends at `started`.
- **An unknown alert can go before its 7 days**, and the console then shows
  `applied` or `failed`. All of this must happen: the outcome reaches the audit
  log; saving the request fails; saving it again as `unknown` works, and the
  person is told to treat it as unknown; then newer requests that ran fill
  [what the console reads](../guides/console.md#what-it-shows). The console
  reads such a request only while there is room, the latest first, and past
  that shows what the log says. In a test, ten later 1 MiB file changes were
  enough. The save failure was injected; a real disk failure is not tested. The
  saved request stays `unknown`, and an assistant cannot cause this alone.
- **A narrow console can cut the project name in the expiring line.** Below 80
  columns, one request about to expire is one line, and the name gets what is
  left. At 40 columns that is 8 characters for `terraform.apply` on production,
  and 7 at the least, so `payments-prod` and `payments-test` can read the same.
  The console's list and review do not show the whole name either. The heading
  of the project's requests does, and so does the `opsforge approve` screen:
  read the name there before you approve.
- **Some folders are not part of the tree bound to a Terraform step:** `.git`,
  `<directory>/.terraform/providers` and the `.git` folders of downloaded
  modules. They may hold no `.tf` or `.tf.json` file, so no module runs from
  them. A file that configuration reads from there, for example with `file()`,
  is not bound.
- **Padding can bury a change from a person who does not read** (N1). A new file
  may hold a hundred thousand blank lines around one line that matters. The
  review shows all of it, so approval is possible only after the last page, but
  holding enter gets there. The line counts in the summary are the only signal.
  Nothing collapses or flags the padding.
- **A long review can outlast the approval** (N2). The five minutes start before
  the review is shown. If reading takes longer, the approval is refused after
  Touch ID or `sudo`, and the next attempt starts at the first page. Nothing
  runs, but it pushes a person to page without reading.
- **The summary counts deletions but does not name them** (N3). The addresses of
  resources a plan deletes or replaces are in the plan block near the top, in
  plan order. In a long plan they are on a middle page.
- A project folder that holds OpsForge state is refused by comparing folders,
  including the macOS data volume path. Other second paths to the same files,
  such as a bind or network mount, are not checked.
- Paging shows that a review reached the screen, not that it was read.
- Unprotected mode (Homebrew, user folder): a program running as the user can
  replace OpsForge itself.
- A fake `sudo` prompt can capture the password.
- An assistant with its own shell can act outside OpsForge.
- With `NOPASSWD` sudo, a program running as the user can enroll its own
  approver key. Linux approval is refused; on macOS `doctor` cannot detect it.
- The audit chain has no external anchor: someone who can write the file can
  rewrite the whole chain, or drop its last lines, undetected.
- Project records are user files. A program running as the user can edit a
  confirmed target; the value is shown again at every approval.
- `terraform plan` and `init` run providers, modules and `external` data sources
  chosen by the configuration. That is why they need approval.
- A file changed during `terraform plan` and restored is not detected.
- A tool is hashed just before start; a swap in the gap between hash and exec is
  not detected.
- Probing a tool's version runs that binary before the approval.

## Not yet tested

Do not rely on these yet:

- Terraform with any provider, and any cloud account;
- an assistant started outside any registered project;
- `agent install` updating a file from an earlier version, outside tests;
- a Touch ID approval from a `--user` (unprotected) install, and any Docker
  operation on one;
- `opsforge agent install` and a Touch ID approval from a Homebrew install;
- `scripts/install.sh` downloading from the 0.0.2 release, and from any release
  on Linux;
- a Touch ID approval from a macOS install made from a release;
- installing 0.0.2 over 0.0.1;
- the console's themes, and approving and registering from it, on a real
  terminal;
- `opsforge project target` on macOS, and `approver remove`;
- uninstalling on macOS.
