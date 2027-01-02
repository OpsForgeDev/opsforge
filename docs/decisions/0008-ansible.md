# 0008: Ansible

Status: **accepted** on 2027-01-02, 0.0.6

## Context

`ansible-playbook` has no saved plan. `--check` says what would change, and the run works
it out again. A playbook can also name other machines than its inventory, and run any
program here.

Checked with `ansible-core` 2.22.1:

| What | What happened |
|---|---|
| A callback plugin in `~/.ansible/plugins` | It runs in every command. With `ANSIBLE_HOME` set to another folder it does not |
| `ANSIBLE_CONFIG=/dev/null` | Ansible stops: it wants a file named `.cfg`. Where the file is missing, it takes the one in the working directory or the home folder |
| `ansible-inventory --list` outside the project, `ini` and `yaml` plugins only | Plugins planted in the project did not run, nor did an inventory that is a script |
| `ansible-playbook` in the project | The project's own plugins run, also with `--check` |
| `--check` | `command` tasks are skipped. A task with `check_mode: false` ran for real |
| A play that matches no host | Exit status 0 |

The program itself is a script of a few lines: what runs is a folder of Python code.

## Decision

1. `ansible.run` needs an `ansible.check` of the same project files, playbook, environment,
   hosts and Ansible, and uses it once, as in [0006](0006-kubernetes-and-helm.md). Its
   review shows the output of the check, and says how many tasks were skipped.
2. An environment has two confirmed values: the inventory file, and the hosts it leads to
   as `[user@]host[:port]`. The inventory is read again before each step. Other hosts are
   refused.
3. Only INI and YAML inventories, and only ssh and local connections. An address that is a
   template is refused.
4. Ansible gets an empty home and an empty configuration, made for each run and removed.
   ssh gets no configuration file. The project's `ansible.cfg` is not used, and the review
   says so.
5. The whole project is bound, without `.git`, and so are the Ansible package and its Python.
6. The review names, from the text of the project, what may act on other machines, what
   runs for real in a check, Python files, and a path in `.git`.
7. Protected mode checks the interpreter and every folder it loads modules from, before
   anything is started. Each file must be changeable by root only.
8. The socket of the ssh agent is passed on. It is the only way to use a key with a
   passphrase, because nothing can be typed.
9. A check that matched no host has failed.

## Alternatives

- *The inventory as a parameter.* The assistant would choose the machines.
- *Confirm a digest of the inventory.* A person can read a list of hosts, not a digest.
- *Use the project's `ansible.cfg`.* It can name plugins, a password program and an ssh
  program outside the project, which are not bound. Filtering it needs a list of what is
  harmless, which changes with each version.
- *Use `~/.ssh/config`.* It can lead a name to another machine and start a program.
- *Treat a playbook with `delegate_to` as production.* It is common and mostly harmless; a
  warning that always shows is not read.
- *Refuse Ansible in protected mode.* That is the default install, so most people would have
  no Ansible.
- *A YAML parser.* A new dependency, and it would still not see what a template makes.

## Consequences

- The hosts can change between the two steps.
- Where a playbook acts is not enforced, only its inventory. This is a known limit.
- Vault, and passwords for `sudo` and ssh, do not work.
- Roles and collections belong in the project: only those are bound to the approval. Ansible
  also loads them, and plugins, from `/usr/share/ansible`, and roles from
  `/etc/ansible/roles`. A change there between the check and the run is not detected.
  Protected mode checks that only root can change these folders. This is a known limit.
  (Corrected on 2027-01-02: this line said that they must be in the project.)
- On macOS, protected mode needs a Python that root owns. The one from Homebrew is not.
  Apple's is, but it is 3.9, which limits `ansible-core` to 2.15.
- Any change to a file of the project asks for a new check.
