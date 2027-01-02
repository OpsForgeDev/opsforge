# Known limits

## Not protected

- **Docker in unprotected mode.** `docker`
  loads plugins and settings from `~/.docker`, and runs `docker-credential-*`
  helpers and `ssh` from your `PATH`. A program running as you can change these.
  What it plants runs with your approval, and can run while the review is being
  prepared. The protected install keeps `docker` away from them; see
  [decision record 0007](../decisions/0007-docker-in-protected-mode.md).
- **A program running as you can use the Docker daemon itself**, in both modes. It can
  build, run and replace images without OpsForge, and most daemons give it root on their
  machine. Protected mode makes sure that an approval starts nothing planted; it does
  not guard the daemon. During a protected build such a program could also write a
  builder into the folder that `buildx` uses for that build, and receive the context.
- **The list of places that `docker` reads was made from version 29.10.2.** A later
  version can add one.
- **Terraform can start `docker`, or any program, also in protected mode.** A
  provisioner or an `external` data source runs what it names, from your `PATH`
  and with your `HOME`, once you approve the step. So a planted Docker plugin can
  run under an approved Terraform step. The review warns about provisioners and
  `external` data sources; see [what the warning misses](../guides/terraform.md#programs-terraform-runs).
  That a planted plugin runs this way is read from the code, not tested.
- **A playbook can act on other machines than the confirmed hosts**, and run programs here.
  `delegate_to`, `add_host`, a connection or address set in a play, a role or a plugin all
  can. The review warns about the words it finds in the project's files. A name made by a
  template, also that of a lookup, or a file over 1 MiB, is not read. Your ssh keys decide what it can reach.
- **An Ansible check is not harmless.** Tasks with `check_mode: false`, `pipe` and `lines` lookups and the
  project's plugins run during a check. A check needs approval for that reason.
- **A playbook can use files from the project's `.git`, and these are not bound to the
  approval.** A change there between the check and the run is not noticed. The review warns
  when a file of the project names a path in `.git`, but not when a template makes that path.
  OpsForge itself refuses a playbook, an inventory or a proposed file in `.git`.
- **Files outside the project that a playbook reads are not bound to the approval.** In unprotected mode only the Ansible package and its Python are bound,
  not the other Python modules they load, nor the package's `__pycache__` folders.
- **Roles, collections and plugins in `/usr/share/ansible`, and roles in `/etc/ansible/roles`,
  are used and not bound to the approval.** A change there between the check and the run is
  not detected. Protected mode refuses Ansible if anyone but root can change these folders;
  unprotected mode does not look. Keep roles and collections in the project.
- **A program running as you can write to the folder that Ansible has for its home** during a
  run, and so add a plugin, in both modes.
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

- **"Not production" is checked against text, not against where Terraform
  connects.** A Terraform step on such an environment is treated as production until
  you confirm the places that the configuration and `~/.aws/config` name, and again
  when one of them changes; see
  [the guide](../guides/terraform.md#where-a-step-acts). It is no proof: credentials
  that cannot reach production are the only real protection. In particular:
  - **You can confirm a wrong place.** OpsForge asks; it does not know which account
    is production.
  - **`~/.aws/credentials` is never read**, so an account that only its keys decide
    is not shown. A program running as you can change both files.
  - **The project list, the console and `project_list` show what you said** about
    the environment. Only the review of a step knows about unconfirmed places.
  - **`validate` and `show_plan` name no environment**, so they have the warning
    only.
  - **It asks about harmless code**, such as `tags = { project = "x" }`, and most
    provider blocks set `region`. A question that is usually harmless is
    easy to answer without reading.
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
- **The cluster can change between `kubernetes.diff` and `kubernetes.apply`**, or
  between `helm.template` and the install. Nothing compares it again. A reference
  works once, and the manifests, the kubeconfig entry and the tool must be the same.
- **A rendered Helm manifest is not always what is installed.** Template functions
  such as `randAlphaNum`, `now`, `genCA` and `lookup` give another result each time. The
  review names those it finds in the text of the templates. It does not read packaged
  subcharts (`.tgz`), which it names.
- **A Helm chart can write outside the confirmed namespace**, with a `namespace` in
  a template, and both tools can change objects that have no namespace. The credential's
  rights are the only limit. `kubectl` refuses a manifest that names another namespace.
- **A kubeconfig can name a program that provides the credential**, as those of EKS,
  GKE and AKS do. In unprotected mode it runs, and the review shows its command. The
  protected install refuses such a context.
- **`helm.template` shows a `Secret` in full**, on your terminal and in the state folder.
  It reaches neither the assistant nor the audit log. In a `kubernetes.diff`, `kubectl`
  masks the data of a `Secret`, and OpsForge leaves out the copy of its manifest that an
  earlier `kubectl apply` kept in an annotation. A secret value in any other object, such
  as a `ConfigMap`, is shown.
- **`applied` is not "running".** OpsForge does not wait for pods.
- **A program running as you can change your kubeconfig.** Another server is refused. A
  proxy or a switched-off certificate check is a warning, and anything else, such as
  another certificate authority or user, shows only as another user name or digest.
- `kubectl` keeps a discovery cache in `~/.kube/cache`, which a program running as you
  can change.
- **Proposals are not rate limited and nothing is pruned.** An assistant that
  proposes and cancels in a loop grows the state folder without bound: 120
  cycles of 1 MiB left about 120 MiB. The audit log grows by about 700 bytes a
  cycle and can be read only up to 64 MiB.
  - An assistant's proposals are refused when the audit log reaches 48 MiB. The
    16 MiB above that are for people: about 47,000 decisions. By arithmetic, about
    70,000 cycles reach the limit. Assistants then stay stopped until you
    [start a new log](../guides/console.md#when-the-audit-log-is-nearly-full). No tool
    rotates the log. 0.0.1 has no such limit; there, a full log stops everything.
  - An assistant with its own shell is not held by the limit: it can run
    `opsforge init`, or change the log itself.
- **A decision takes longer as the audit log grows.** Each approve and reject
  verifies the whole log: about 0.6 s at 49 MiB on Linux arm64. Calls of an assistant
  verify only the last entry, so they add little to that; see
  [decision record 0004](../decisions/0004-approval-time-and-waiting.md).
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
  may hold a hundred thousand lines around the one that matters. The review shows
  all of it, so approval is possible only after the last page, but holding enter
  gets there. The summary has the line counts and flags 50 or more
  added blank lines in a row. Padding with anything else, such as comments, is not
  flagged.
- **A request waits 15 minutes in all**, the time you read included. The
  five minutes of the approval start when you answer `a`.
- **The summary names at most 20 resources that a plan deletes or replaces**,
  deletions first (N3). The rest is counted there and listed in the plan block near
  the top.
- A project folder that holds OpsForge state is refused by comparing folders,
  including the macOS data volume path. Other second paths to the same files,
  such as a bind or network mount, are not checked.
- Paging shows that a review reached the screen, not that it was read.
- Unprotected mode (Homebrew, user folder): a program running as the user can
  replace OpsForge itself.
- A fake `sudo` prompt can capture the password.
- An assistant with its own shell can act outside OpsForge.
- **An assistant can propose for another project than the folder it works in.** The agent is
  told to stop in a folder that is not registered; nothing enforces it. The review shows the
  project's root: read it before you approve.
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

- Terraform with any provider, and any cloud account. What is read from
  `~/.aws/config` was tested with sample files;
- Kubernetes and Helm with a managed cluster, a credential program, a proxy or an
  older `kubectl` or Helm than the [guide](../guides/kubernetes.md#what-has-been-run) names;
- the agent with Copilot CLI for Kubernetes, Helm, Docker and Ansible, and Copilot CLI
  started outside any registered project;
- Ansible with `ansible-core` 2.14.0 to 2.14.17, become plugins from collections, and a
  host that is not a container;
- a Touch ID approval from a `--user` (unprotected) install;
- `buildx` and Compose on a protected install on macOS, and a registry that needs a login;
- an approval with a published release on Linux arm64. The install itself was run;
- the agent and a Touch ID approval from the published Homebrew formula. They were
  tested with the same formula and a local archive;
- uninstalling on macOS.
