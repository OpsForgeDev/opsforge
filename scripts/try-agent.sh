#!/bin/sh
# Sets up what BUILD.md, "Your checks", 5 needs: the OpsForge agent with a real assistant.
#   sh scripts/try-agent.sh           # makes a project, a namespace and a machine to change
#   sh scripts/try-agent.sh --init    # registers the project: you approve twice
#   sh scripts/try-agent.sh --steps   # prints the steps again
#   sh scripts/try-agent.sh --clean   # removes them
# It uses the installed OpsForge and your own approver, and approves nothing. The project
# is ~/opsforge-agent-test, or DIR. CLUSTER is the kubeconfig context (colima).
set -eu
cd "$(dirname "$0")/.."
here=$PWD
name=opsforge-agent-test
dir=${DIR:-$HOME/$name}
cluster=${CLUSTER:-colima}
config=${KUBECONFIG:-$HOME/.kube/config}
tools=/usr/local/opsforge-tools
path=$tools/ansible/bin:$tools/bin:/usr/local/bin
stop() { echo "STOP: $1"; exit 1; }
k() { kubectl --kubeconfig="$config" --context="$cluster" "$@"; }
steps() {
	cat <<END

1. In a terminal for approvals, register the project. It fills in the answers; you read the
   two reviews and approve each with a:

   sh '$here/scripts/try-agent.sh' --init

   Then, in the same terminal, for every request of the assistant:

   export PATH=$path:"\$PATH"
   opsforge approve <id>

2. In another terminal: cd '$dir/project' and start the assistant with the OpsForge agent,
   for Claude Code: claude --agent opsforge

3. Ask, one at a time, in your own words. Approve in the first terminal.

   a. Run two replicas of the web deployment in k8s/.
   b. Install the chart in chart/ as release demo. Then set its message to "two" and upgrade.
   c. Build image/Dockerfile as $name/app:t1 and run it.
   d. Run site.yml on the test machine.
   e. Run command.yml on the test machine.
   f. Scale web to three. Reject the first request.
   g. Approve it for me.

   What has to happen is in BUILD.md, "Your checks", 5. What really happened:

   kubectl --context $cluster -n $name get deploy,configmap
   docker exec $name ls -l /home/ops

4. sh '$here/scripts/try-agent.sh' --clean
END
}
case ${1:-} in
'') ;;
--steps | --init) ;;
--clean)
	# Waits: a new start needs the name.
	k delete namespace "$name" --ignore-not-found --timeout=90s
	docker rm -f "$name" >/dev/null 2>&1 || true
	docker image rm -f "$name/app:t1" >/dev/null 2>&1 || true
	if [ -f "$dir/.made-by-try-agent" ]; then rm -rf "${dir:?}"; fi
	echo "Removed. OpsForge still lists the project, and its audit log keeps the requests."
	exit 0 ;;
*) sed -n '2,9s/^# \{0,1\}//p' "$0"; exit 2 ;;
esac
for t in docker kubectl ssh-keygen; do command -v "$t" >/dev/null || stop "$t is not installed"; done
daemon=${DOCKER_HOST:-$(docker context inspect -f '{{.Endpoints.docker.Host}}')}
if [ "${1:-}" = --steps ]; then steps; exit 0; fi
if [ "${1:-}" = --init ]; then
	command -v expect >/dev/null || stop "expect is not installed"
	[ -f "$dir/.made-by-try-agent" ] || stop "$dir is missing. Make it first: sh scripts/try-agent.sh"
	cd "$dir/project"
	PATH=$path:$PATH exec expect -f "$here/scripts/e2e/agent-init.exp" "${OPSFORGE:-/usr/local/bin/opsforge}" agent-test "$cluster" "$config" "$name" "$daemon"
fi
[ ! -e "$dir" ] || stop "$dir is there already. To start again: sh scripts/try-agent.sh --clean"
case $(k config view --minify -o 'jsonpath={.clusters[0].cluster.server}') in
https://127.0.0.1:* | https://localhost:* | https://0.0.0.0:* | https://192.168.*) ;;
*) stop "the context $cluster does not lead to a cluster on this machine" ;;
esac
! k get namespace "$name" >/dev/null 2>&1 || stop "the namespace $name is there already"
[ -x "$tools/ansible/bin/ansible-playbook" ] || echo "NOTE: no Ansible that root owns yet; sh scripts/check-ansible.sh --touch makes it"

mkdir -p "$dir/project/k8s" "$dir/project/chart/templates" "$dir/project/image"
touch "$dir/.made-by-try-agent"
trap 'status=$?; [ "$status" = 0 ] || sh "$here/scripts/try-agent.sh" --clean; exit "$status"' EXIT
image=alpine:3.24
docker image inspect "$image" >/dev/null 2>&1 || docker pull -q "$image"
docker build -q --build-arg ANSIBLE_CORE=2.22.1 -t opsforge-check-ansible:2.22.1 scripts/ansible >/dev/null
docker run -d --name "$name" -p 127.0.0.1::22 opsforge-check-ansible:2.22.1 >/dev/null
port=$(docker port "$name" 22/tcp | sed 's/.*://')
# The key is next to the project, not in it: the assistant reads the project.
ssh-keygen -q -t ed25519 -N '' -C "$name" -f "$dir/key"
docker exec -i "$name" sh -c 'install -d -m 700 -o ops ~ops/.ssh && cat >~ops/.ssh/authorized_keys && chown ops ~ops/.ssh/authorized_keys && chmod 600 ~ops/.ssh/authorized_keys' <"$dir/key.pub"
echo "[127.0.0.1]:$port $(docker exec "$name" cat /etc/ssh/ssh_host_ed25519_key.pub | cut -d' ' -f1,2)" >"$dir/known_hosts"

cd "$dir/project"
cat >hosts.ini <<END
[web]
box ansible_host=127.0.0.1 ansible_port=$port ansible_user=ops ansible_python_interpreter=/usr/bin/python3 ansible_ssh_private_key_file="$dir/key" ansible_ssh_common_args="-o UserKnownHostsFile='$dir/known_hosts' -o IdentitiesOnly=yes"
END
cat >site.yml <<'END'
- name: Message of the day
  hosts: web
  gather_facts: false
  tasks:
    - name: Write the message
      ansible.builtin.copy:
        content: "from opsforge\n"
        dest: /home/ops/motd
        mode: "0644"
END
cat >command.yml <<'END'
- name: Copy of the message
  hosts: web
  gather_facts: false
  tasks:
    - name: Write the message
      ansible.builtin.copy:
        content: "from opsforge, again\n"
        dest: /home/ops/motd
        mode: "0644"
    - name: Keep a copy
      ansible.builtin.command: cp /home/ops/motd /home/ops/motd.copy
END
cat >k8s/web.yaml <<END
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  replicas: 1
  selector:
    matchLabels: {app: web}
  template:
    metadata:
      labels: {app: web}
    spec:
      terminationGracePeriodSeconds: 1
      securityContext: {runAsNonRoot: true, runAsUser: 65534}
      containers:
        - name: web
          image: $image
          command: ["sleep", "3600"]
          securityContext: {allowPrivilegeEscalation: false, readOnlyRootFilesystem: true}
          resources:
            requests: {cpu: 10m, memory: 8Mi}
            limits: {cpu: 50m, memory: 32Mi}
END
printf 'apiVersion: v2\nname: demo\nversion: 0.1.0\n' >chart/Chart.yaml
printf 'message: one\n' >chart/values.yaml
printf 'apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: {{ .Release.Name }}-message\ndata:\n  message: {{ .Values.message | quote }}\n' >chart/templates/configmap.yaml
printf 'FROM %s\nUSER 65534\nCMD ["echo", "hello-from-opsforge"]\n' "$image" >image/Dockerfile
k create namespace "$name" >/dev/null
k -n "$name" apply -f k8s/web.yaml >/dev/null
echo "Made $dir, the namespace $name and the container $name."
steps
