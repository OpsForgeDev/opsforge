#!/bin/sh
# ansible.check, then ansible.run, over ssh on a disposable machine: a container that is
# removed at the end. Needs Go, a Docker daemon and, for the image, the network.
#   sh scripts/check-ansible.sh            # with a test key in place of a person
#   sh scripts/check-ansible.sh --touch    # the installed OpsForge, and your approval
#   sh scripts/check-ansible.sh --old      # the older Ansible versions, in containers only
# It uses the Ansible on PATH, in unprotected mode, and without --touch also one that
# root owns, in protected mode, in a second container. --touch uses the one in
# /usr/local/opsforge-tools/ansible, and offers to make it with sudo; it stays there. It
# adds one key to /etc/opsforge/approvers with sudo, and removes it at the end.
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
cd "$here"
stop() { echo "ANSIBLE: $1"; exit 1; }
touch=0 old=0
case ${1:-} in '') ;; --touch) touch=1 ;; --old) old=1 ;; *) stop "unknown option $1" ;; esac
version=${ANSIBLE_CORE:-2.22.1}
image=opsforge-check-ansible:$version
tests='TestAnsibleFlow TestAnsibleReach'
case $version in 2.13.*) tests=TestAnsibleTooOld tooold=1 ;; esac
if [ "$old" = 1 ]; then
	pids='' failed=0
	# 2.13 has to be refused. Debian 12 has the Python that these versions accept, and 2.14 as its own package.
	for v in 2.13.13 debian 2.16.20 2.17.14 2.18.20; do
		ANSIBLE_CORE=$v DEBIAN=bookworm ONLY_LINUX=1 sh "$0" & pids="$pids $!"
	done
	for p in $pids; do wait "$p" || failed=1; done
	[ "$failed" = 0 ] || stop "an older version failed"
	exit 0
fi
name=opsforge-check-ansible-$$
tmp=$(mktemp -d "${TMPDIR:-/tmp}/opsforge-ansible.XXXXXX")
key=''
cleanup() {
	status=$?
	if [ -n "$key" ] && o approver list | grep -qx "$key"; then
		echo "== remove the key of this check"
		o approver remove "$key" || { status=1; echo "NOT REMOVED: opsforge approver remove $key"; }
	fi
	docker rm -f "$name" "$name-2" "$name-3" "$name-far" "$name-far2" >/dev/null 2>&1 || true
	[ -z "${agent:-}" ] || kill "$agent" 2>/dev/null || true
	docker network rm "$name" "$name-inner" >/dev/null 2>&1 || true
	rm -rf "${tmp:?}"
	[ "$status" = 0 ] || echo "ANSIBLE: FAILED"
	exit "$status"
}
trap cleanup EXIT
trap 'exit 1' INT TERM
# --touch changes HOME, where Docker keeps which daemon is selected.
daemon=${DOCKER_HOST:-$(docker context inspect -f '{{.Endpoints.docker.Host}}')}
docker version >/dev/null 2>&1 || stop "Docker does not answer. With Colima: colima start"
command -v ssh-keygen >/dev/null || stop "ssh-keygen is missing"
local=1
tools=/usr/local/opsforge-tools
if [ "$touch" = 1 ]; then
	[ -t 0 ] && [ -t 1 ] || stop "--touch needs a person at a terminal"
	if [ ! -x "$tools/ansible/bin/ansible-playbook" ]; then
		echo "Protected mode needs an Ansible that root owns. With sudo, this makes $tools/ansible"
		echo "from /usr/bin/python3 and installs ansible-core there, from PyPI. It stays."
		printf 'Make it? [y/N] '
		read -r answer
		[ "$answer" = y ] || stop "not made"
		sudo install -d -o 0 -g 0 -m 755 "$tools"
		sudo /usr/bin/python3 -I -m venv "$tools/ansible"
		sudo -H "$tools/ansible/bin/python3" -I -m pip install -q ansible-core
	fi
	PATH=$tools/ansible/bin:$PATH
fi
ansible-playbook --version >"$tmp/version" 2>/dev/null || local=0
[ -z "${ONLY_LINUX:-}" ] || local=0
[ "$local$touch" != 01 ] || stop "the ansible-playbook on PATH does not start"

docker build -q --build-arg ANSIBLE_CORE="$version" --build-arg DEBIAN="${DEBIAN:-trixie}" -t "$image" scripts/ansible >/dev/null
ssh-keygen -q -t ed25519 -N '' -C opsforge-check -f "$tmp/key"
docker network create "$name" >/dev/null
# Each run changes a machine of its own: box from the other container, the second from here.
: >"$tmp/known_hosts"
machine() { # container, its name in known_hosts
	docker exec -i "$1" sh -c 'install -d -m 700 -o ops ~ops/.ssh && cat >~ops/.ssh/authorized_keys && chown ops ~ops/.ssh/authorized_keys && chmod 600 ~ops/.ssh/authorized_keys
		install -d -m 700 /root/.ssh && install -m 600 ~ops/.ssh/authorized_keys /root/.ssh/' <"$tmp/key.pub"
	# The key comes from the machine itself, not from whoever answers on the port.
	echo "$2 $(docker exec "$1" cat /etc/ssh/ssh_host_ed25519_key.pub | cut -d' ' -f1,2)" >>"$tmp/known_hosts"
}
docker run -d --name "$name" --network "$name" --network-alias box "$image" >/dev/null
docker run -d --name "$name-2" -p 127.0.0.1::22 "$image" >/dev/null
port=$(docker port "$name-2" 22/tcp | sed 's/.*://')
machine "$name" box
machine "$name-2" "[127.0.0.1]:$port"
vars() { # address, extra, folder of the key
	printf 'ansible_host=%s %s ansible_user=ops ansible_python_interpreter=/usr/bin/python3 ansible_ssh_private_key_file=%s/key ansible_ssh_common_args="-o UserKnownHostsFile=%s/known_hosts -o IdentitiesOnly=yes"' "$1" "$2" "$3" "$3"
}

# far can only be reached through the machine before it.
docker network create --internal "$name-inner" >/dev/null
docker network connect "$name-inner" "$name"
docker network connect "$name-inner" "$name-2"
docker run -d --name "$name-far" --network "$name-inner" --network-alias far "$image" >/dev/null
docker run -d --name "$name-far2" --network "$name-inner" --network-alias far2 "$image" >/dev/null
machine "$name-far" far
machine "$name-far2" far2
# An inventory without a key: only the ssh agent has it.
reach() { # address, port, far machine, how to get there
	printf 'web:\n  vars: {ansible_user: ops, ansible_python_interpreter: /usr/bin/python3}\n  hosts:\n'
	printf '    box: {ansible_host: %s, ansible_port: %s, ansible_ssh_common_args: "%s"}\n' "$1" "$2" "$options"
	printf "    far: {ansible_host: %s, ansible_ssh_common_args: '%s %s'}\n" "$3" "$options" "$4"
}
reach_here() { # the same from this machine, with an agent of its own, so that yours is not asked
	eval "$(ssh-agent -s)" >/dev/null
	agent=$SSH_AGENT_PID
	ssh-add -q "$tmp/key"
	options="-o IdentityFile=/dev/null -o UserKnownHostsFile=$tmp/known_hosts"
	inventory=$(reach 127.0.0.1 "$port" far2 "-o ProxyCommand=\"ssh -F /dev/null $options -p $port -W %h:%p ops@127.0.0.1\"")
}

if [ "$touch" = 1 ]; then
	command -v expect >/dev/null || stop "expect is not installed"
	ofg=${OPSFORGE:-/usr/local/bin/opsforge}
	want=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' internal/buildinfo/buildinfo.go)
	[ -x "$ofg" ] && [ "$("$ofg" version)" = "opsforge $want" ] || stop "$ofg is not $want. Install this build: sh scripts/release.sh && sh scripts/install.sh --from dist"
	mkdir -p "$tmp/home" "$tmp/check"
	o() { env -u CLAUDE_CONFIG_DIR -u COPILOT_HOME -u XDG_STATE_HOME HOME="$tmp/home" "$ofg" "$@"; }
	o doctor >"$tmp/doctor" || true
	grep -E "install:|ansible" "$tmp/doctor"
	! grep -q "^WARN ansible-playbook" "$tmp/doctor" || stop "the install would refuse this Ansible, see above"
	echo "== make and trust a key for this check"
	before=$(o approver list)
	if [ "$(uname -s)" = Darwin ]; then
		o approver create
		key=$(basename "$(ls "$tmp/home/Library/Application Support/opsforge/keys/"*.pub)" .pub)
		o approver enroll "$key"
	elif [ "$before" = "no approver is enrolled" ]; then
		o approver create
		o approver enroll
		key=$(o approver list)
	fi
	reach_here
	printf '%s\n' "$inventory" >"$tmp/check/hosts.yml"
	(cd "$tmp/check" && env -u CLAUDE_CONFIG_DIR -u COPILOT_HOME -u XDG_STATE_HOME HOME="$tmp/home" expect -f "$here/scripts/e2e/ansible.exp" "$ofg" "ops@127.0.0.1:$port,ops@far2" "$name-2 $name-far2" "$daemon")
	o audit verify
	echo "ANSIBLE: passed with your approval ($("$ofg" version), $(head -1 "$tmp/version"), $(uname -s) $(uname -m))"
	exit 0
fi

command -v go >/dev/null || stop "go is not installed"
arch=$(docker version -f '{{.Server.Arch}}')
mkdir "$tmp/in"
CGO_ENABLED=0 GOOS=linux GOARCH=$arch go test -c -o "$tmp/in/flow.test" ./internal/approver
cp "$tmp/key" "$tmp/known_hosts" "$tmp/in/"
passed() { # file, what
	for t in $tests; do
		grep -q -e "--- PASS: $t" "$1" || { cat "$1"; stop "$2: $t failed"; }
	done
	[ "$tests" != TestAnsibleTooOld ] || { echo "ok   $2: refused, as it has to be"; return; }
	echo "ok   $2"
}
# Copied in, not mounted: Colima shares the home folder only, and not the temporary one.
docker create --name "$name-3" --network "$name" \
	-e OPSFORGE_TEST_ANSIBLE_ROOT=1 -e OPSFORGE_TEST_ANSIBLE_ADDR=ops@box -e OPSFORGE_TEST_ANSIBLE_HOST="$(vars box '' /home/ops/k)" \
	-e OPSFORGE_TEST_ANSIBLE_REACH="$(options='-o IdentityFile=/dev/null'; reach box 22 far '-J ops@box')" -e OPSFORGE_TEST_ANSIBLE_REACHED=ops@box:22,ops@far \
	-e OPSFORGE_TEST_ANSIBLE_POSIX=1 -e OPSFORGE_TEST_ANSIBLE_OLD="${tooold:-}" -e TESTS="$(echo "$tests" | tr ' ' '|')" "$image" sh -ec '
	install -d -o ops /home/ops/k && install -o ops -m 600 /check/key /home/ops/k/key && install -o ops /check/known_hosts /home/ops/k/
	install -d -o ops -m 700 /home/ops/.ssh && install -o ops /check/known_hosts /home/ops/.ssh/
	exec setpriv --reuid ops --regid ops --clear-groups env HOME=/home/ops ssh-agent sh -ec "
		ssh-add -q /home/ops/k/key; exec /check/flow.test -test.v -test.run \"$TESTS\""' >/dev/null
docker cp "$tmp/in" "$name-3:/check" >/dev/null
docker start -a "$name-3" >"$tmp/linux.log" 2>&1 &
linux=$!
if [ "$local" = 1 ]; then
	reach_here
	OPSFORGE_TEST_ANSIBLE_REACH="$inventory" \
		OPSFORGE_TEST_ANSIBLE_REACHED="ops@127.0.0.1:$port,ops@far2" \
		OPSFORGE_TEST_ANSIBLE_ADDR="ops@127.0.0.1:$port" OPSFORGE_TEST_ANSIBLE_HOST="$(vars 127.0.0.1 "ansible_port=$port" "$tmp")" \
		go test -count=1 -v -run 'TestAnsible(Flow|Reach)' ./internal/approver >"$tmp/host.log" 2>&1 || true
fi
wait "$linux" || true
passed "$tmp/linux.log" "protected mode, linux/$arch, ansible-core $version that root owns"
if [ "$local" = 1 ]; then
	passed "$tmp/host.log" "unprotected mode, $(uname -s) $(uname -m), $(head -1 "$tmp/version")"
else
	[ -n "${ONLY_LINUX:-}" ] || echo "NOT RUN: unprotected mode here, because no ansible-playbook on PATH starts"
fi
echo "ANSIBLE: passed with a test key"
echo "NOT RUN: a person's approval. Use --touch"
