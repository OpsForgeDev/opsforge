# Projects and targets

## Register a project

In the project folder:

    opsforge init

It asks for a name. Registering needs an approval; if you reject it or leave it
pending, `init` prints the request ID and ends with an error.

It then asks for environments until you press enter; each one you add or change
is a request you approve. In a folder that is already
registered, `init` goes straight to this step and lists the ones that are set. To
change one of those, type its name and then `edit`.

For each environment say whether it is production. Only a typed `no` marks a new
or unconfirmed one as not production. When you edit a confirmed one, its current
value is shown and enter keeps it. If nothing differs, no request is made.
Each answer is checked as you type it; see the
[formats](../reference/target-variables.md).

If you have a `~/.aws/config`, its profile names are listed, and for a new
environment its `default` profile and that profile's region are offered as the first
values. For an environment that is not production you are then asked to confirm the
places that the Terraform configuration names; see
[where a step acts](terraform.md#where-a-step-acts).

Target variables are `AWS_PROFILE`, `AWS_REGION`, `TF_WORKSPACE`, `KUBE_CONTEXT`,
`KUBECONFIG`, `KUBE_SERVER`, `KUBE_NAMESPACE`, `DOCKER_HOST`, `REGISTRY`, `ANSIBLE_INVENTORY` and `ANSIBLE_HOSTS`. Only
values you enter here reach a tool. Your shell's values do not, except the socket of your ssh
agent, for Ansible.

One environment is one cluster and one namespace; see
[Kubernetes](kubernetes.md#set-the-cluster). Pressing enter at `KUBE_CONTEXT` sets none:
no context is offered, so that the current one is never confirmed by accident. One
environment is also one Ansible inventory; see [Ansible](ansible.md#set-the-hosts).

`opsforge init` warns when the folder holds files that can replace your agent file or MCP entry.

To change one environment directly: `opsforge project target <project> <environment>`. It has been run on Linux in a container, not on macOS.

**"Not production" is checked against text, not against where Terraform connects.** See [known limits](../security/known-limits.md).
