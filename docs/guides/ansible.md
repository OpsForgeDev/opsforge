# Ansible

Two steps, one request and one approval each:

1. `ansible.check` runs the playbook with `--check --diff` and shows what would change.
2. `ansible.run` runs the same playbook, and needs the reference of that check. Its review
   shows the output of the check again, with the count of changes and skipped tasks for
   each host next to the question.

You need `ansible-core` 2.14 or later. The operations are in the
[operations reference](../reference/operations.md).

## Set the hosts

    opsforge project target <project> <environment>

Type the inventory, an INI or YAML file in the project. OpsForge reads where it leads and
offers the hosts for you to confirm:

    ANSIBLE_INVENTORY []: inventories/dev.ini
    ANSIBLE_HOSTS [deploy@10.0.0.4:2222,web2.example.com]:

Before each step it reads the inventory again. If it leads to other hosts, the step is
refused until you confirm them. Use one inventory for each environment.

Connect to each host once with `ssh` first: an unknown host key cannot be accepted during a
step.

## What is used

| Used | Not used |
|---|---|
| The project: playbooks, roles, variables, plugins | The project's `ansible.cfg`; the review says so |
| `roles/` and `collections/` next to the playbook | Roles, collections and plugins in `~/.ansible` |
| The keys and known hosts in `~/.ssh`, and your ssh agent | `~/.ssh/config` and `/etc/ssh/ssh_config` |
| `ansible_user`, `ansible_port`, `ansible_ssh_private_key_file` and the like in the inventory | `ANSIBLE_*` variables of your shell |

Put what you have in `~/.ssh/config`, such as a jump host, into the inventory as
`ansible_ssh_common_args`. The review then warns that it changes how ssh connects.

## What a check does not show

- **Tasks that run commands are skipped**: `command`, `shell`, `raw` and `script`. The
  review of the run says how many tasks were skipped.
- **A task with `check_mode: false` runs for real during the check**, and so does a `pipe`
  lookup, on this machine. The review names the files it finds them in.
- A task that depends on an earlier change can fail in a check and work in a run.
- **The hosts can change between the check and the run.** Nothing compares them again.

## Protected mode

Ansible is Python code in many files, and protected mode needs all of it to belong to root,
with its Python. `opsforge doctor` says whether it does. To make such an environment:

    sudo install -d -o 0 -g 0 -m 755 /usr/local/opsforge-tools
    sudo python3 -m venv /usr/local/opsforge-tools/ansible
    sudo /usr/local/opsforge-tools/ansible/bin/pip install ansible-core
    export PATH=/usr/local/opsforge-tools/ansible/bin:"$PATH"

`python3` must itself belong to root, as the one of a Linux distribution does. **The one from
Homebrew does not**, so on macOS you need another Python or unprotected mode.

## Limits

- No password can be typed. Vault, and `sudo` or ssh with a password, do not work. `become`
  works where the user needs no password.
- A failed run may have changed some hosts.
- A playbook can act on other machines than the confirmed ones, for example with
  `delegate_to`. The review warns from the text; see
  [known limits](../security/known-limits.md).
- A secret in a template is shown in the diff and stored with it. Use `no_log: true`.
- Links in the project are refused.
- No tags, limits or extra variables.

## What has been run

Each against a disposable container over ssh, and with planted plugins that did not run:

| Ansible | Where | Approval |
|---|---|---|
| `ansible-core` 2.22.1 | Linux arm64, protected mode | a test key |
| `ansible-core` 2.22.1 | macOS, Apple silicon, unprotected mode | a test key |
| `ansible-core` 2.19 | Linux arm64 and amd64 (Rosetta), protected install | `sudo` |

To run the first two yourself: `sh scripts/check-ansible.sh`.

**Not tested:** Touch ID, a protected install on macOS, `become`, an ssh agent, a jump host,
collections, more than one host, and a version older than 2.19.
