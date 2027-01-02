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
| Roles, collections and plugins in `/usr/share/ansible`, and roles in `/etc/ansible/roles`; not bound to the approval | |
| The keys and known hosts in `~/.ssh`, and your ssh agent | `~/.ssh/config` and `/etc/ssh/ssh_config` |
| `ansible_user`, `ansible_port`, `ansible_ssh_private_key_file` and the like in the inventory | `ANSIBLE_*` variables of your shell |

Put what you have in `~/.ssh/config`, such as a jump host, into the inventory as
`ansible_ssh_common_args`. The review warns about each setting that can change how ssh, `sftp`
or `scp` connects or what it starts here.

## What a check does not show

- **Tasks that run commands are skipped**: `command`, `shell`, `raw` and `script`. The
  review of the run says how many tasks were skipped.
- **A task with `check_mode: false` runs for real during the check**, and so does a `pipe`
  or `lines` lookup, on this machine, also one in the inventory. The review names the files it finds them in.
- A task that depends on an earlier change can fail in a check and work in a run.
- **The hosts can change between the check and the run.** Nothing compares them again.

## Protected mode

Ansible is Python code in many files, and protected mode needs all of it to belong to root,
with its Python. `opsforge doctor` says whether it does. To make such an environment:

    sudo install -d -o 0 -g 0 -m 755 /usr/local/opsforge-tools
    sudo /usr/bin/python3 -I -m venv /usr/local/opsforge-tools/ansible
    sudo -H /usr/local/opsforge-tools/ansible/bin/python3 -I -m pip install ansible-core
    export PATH=/usr/local/opsforge-tools/ansible/bin:"$PATH"

The Python must itself belong to root, as `/usr/bin/python3` does. **The one from Homebrew does
not.** On macOS `/usr/bin/python3` comes with Apple's Command Line Tools. It is Python 3.9, so
`pip` installs `ansible-core` 2.15, which gets no more fixes. For a newer one you need another
Python that root owns, or unprotected mode.

Refused are a package installed with `pip install --editable`, a `.pth` file that leads to a
folder others can change, and one that changes how Python finds modules.

`-I` matters: without it, Python run with `sudo` first looks for code in the folder you are in.

## Limits

- No password can be typed. Vault, and `sudo` or ssh with a password, do not work. `become`
  works where the user needs no password.
- A failed run may have changed some hosts.
- A playbook can act on other machines than the confirmed ones, for example with
  `delegate_to`. The review warns from the text; see
  [known limits](../security/known-limits.md).
- A playbook can use files from the project's `.git`, which the approval does not cover. The
  review warns when a file names a path there. Do not run such a playbook if you did not
  expect it.
- A secret in a template is shown in the diff and stored with it. Use `no_log: true`.
- Links in the project are refused.
- No tags, limits or extra variables.

## What has been run

Each against disposable containers over ssh, on Linux arm64 unless it says otherwise:

| Ansible | Where | Approval |
|---|---|---|
| `ansible-core` 2.16.20, 2.17.14, 2.18.20, 2.22.1, and 2.14.18 as Debian 12 packages it | protected mode | a test key |
| `ansible-core` 2.15.13 and 2.22.1 | macOS, Apple silicon, unprotected mode | a test key |
| `ansible-core` 2.19 | Linux arm64 and amd64 (Rosetta), protected install | `sudo` |
| `ansible-core` 2.15.13 on Apple's Python 3.9 | macOS, Apple silicon, protected install | a person, through the Touch ID helper |

The first two and the last also cover two hosts at once, one of them behind a jump host, a key that only
an ssh agent has, `become` with `sudo` without a password, and a
collection in the project. The first two also cover `su`. On Linux
also one in `/usr/share/ansible/collections`.

To run them yourself: `sh scripts/check-ansible.sh`, `--old` for the older versions, and
`--touch` for the last one.

A version before 2.14 is refused; tried with 2.13.13.

**Not tested:** 2.14.0 to 2.14.17, and become plugins from collections, such as `doas`.
