#!/bin/sh
# ansible.check, then ansible.run, over ssh on a disposable machine: a container that is
# removed at the end. Needs Go, a Docker daemon and, for the image, the network.
#   sh scripts/check-ansible.sh            # with a test key in place of a person
#   sh scripts/check-ansible.sh --touch    # the installed OpsForge, and your approval
# It uses the Ansible on PATH, in unprotected mode, and without --touch also one that
# root owns, in protected mode, in a second container.
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
cd "$here"
stop() { echo "ANSIBLE: $1"; exit 1; }
touch=0
case ${1:-} in '') ;; --touch) touch=1 ;; *) stop "unknown option $1" ;; esac
version=${ANSIBLE_CORE:-2.22.1}
name=opsforge-check-ansible-$$
tmp=$(mktemp -d "${TMPDIR:-/tmp}/opsforge-ansible.XXXXXX")
cleanup() {
	status=$?
	docker rm -f "$name" "$name-2" "$name-3" >/dev/null 2>&1 || true
	docker network rm "$name" >/dev/null 2>&1 || true
	rm -rf "${tmp:?}"
	[ "$status" = 0 ] || echo "ANSIBLE: FAILED"
	exit "$status"
}
trap cleanup EXIT
trap 'exit 1' INT TERM
docker version >/dev/null 2>&1 || stop "Docker does not answer. With Colima: colima start"
command -v ssh-keygen >/dev/null || stop "ssh-keygen is missing"
local=1
ansible-playbook --version >"$tmp/version" 2>/dev/null || local=0
[ "$local$touch" != 01 ] || stop "the ansible-playbook on PATH does not start"

docker build -q --build-arg ANSIBLE_CORE="$version" -t opsforge-check-ansible scripts/ansible >/dev/null
ssh-keygen -q -t ed25519 -N '' -C opsforge-check -f "$tmp/key"
docker network create "$name" >/dev/null
# Each run changes a machine of its own: box from the other container, the second from here.
: >"$tmp/known_hosts"
machine() { # container, its name in known_hosts
	docker exec -i "$1" sh -c 'install -d -m 700 -o ops ~ops/.ssh && cat >~ops/.ssh/authorized_keys && chown ops ~ops/.ssh/authorized_keys && chmod 600 ~ops/.ssh/authorized_keys' <"$tmp/key.pub"
	# The key comes from the machine itself, not from whoever answers on the port.
	echo "$2 $(docker exec "$1" cat /etc/ssh/ssh_host_ed25519_key.pub | cut -d' ' -f1,2)" >>"$tmp/known_hosts"
}
docker run -d --name "$name" --network "$name" --network-alias box opsforge-check-ansible >/dev/null
docker run -d --name "$name-2" -p 127.0.0.1::22 opsforge-check-ansible >/dev/null
port=$(docker port "$name-2" 22/tcp | sed 's/.*://')
machine "$name" box
machine "$name-2" "[127.0.0.1]:$port"
vars() { # address, extra, folder of the key
	printf 'ansible_host=%s %s ansible_user=ops ansible_python_interpreter=/usr/bin/python3 ansible_ssh_private_key_file=%s/key ansible_ssh_common_args="-o UserKnownHostsFile=%s/known_hosts -o IdentitiesOnly=yes"' "$1" "$2" "$3" "$3"
}

if [ "$touch" = 1 ]; then
	[ -t 0 ] && [ -t 1 ] || stop "--touch needs a person at a terminal"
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
	o approver create
	if [ "$(uname -s)" = Darwin ]; then
		o approver enroll "$(basename "$(ls "$tmp/home/Library/Application Support/opsforge/keys/"*.pub)" .pub)"
	else
		o approver enroll
	fi
	printf '[web]\nbox %s\n' "$(vars 127.0.0.1 "ansible_port=$port" "$tmp")" >"$tmp/check/hosts.ini"
	(cd "$tmp/check" && env -u CLAUDE_CONFIG_DIR -u COPILOT_HOME -u XDG_STATE_HOME HOME="$tmp/home" expect -f "$here/scripts/e2e/ansible.exp" "$ofg" "ops@127.0.0.1:$port" "$name-2")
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
	grep -q -e '--- PASS: TestAnsibleFlow' "$1" || { cat "$1"; stop "$2 failed"; }
	echo "ok   $2"
}
# Copied in, not mounted: Colima shares the home folder only, and not the temporary one.
docker create --name "$name-3" --network "$name" \
	-e OPSFORGE_TEST_ANSIBLE_ROOT=1 -e OPSFORGE_TEST_ANSIBLE_ADDR=ops@box -e OPSFORGE_TEST_ANSIBLE_HOST="$(vars box '' /home/ops/k)" \
	-e PATH=/usr/local/opsforge-tools/ansible/bin:/usr/bin:/bin opsforge-check-ansible sh -ec '
	install -d -o ops /home/ops/k && install -o ops -m 600 /check/key /home/ops/k/key && install -o ops /check/known_hosts /home/ops/k/
	exec setpriv --reuid ops --regid ops --clear-groups env HOME=/home/ops /check/flow.test -test.v -test.run TestAnsibleFlow' >/dev/null
docker cp "$tmp/in" "$name-3:/check" >/dev/null
docker start -a "$name-3" >"$tmp/linux.log" 2>&1 &
linux=$!
if [ "$local" = 1 ]; then
	OPSFORGE_TEST_ANSIBLE_ADDR="ops@127.0.0.1:$port" OPSFORGE_TEST_ANSIBLE_HOST="$(vars 127.0.0.1 "ansible_port=$port" "$tmp")" \
		go test -count=1 -v -run TestAnsibleFlow ./internal/approver >"$tmp/host.log" 2>&1 || true
fi
wait "$linux" || true
passed "$tmp/linux.log" "protected mode, linux/$arch, ansible-core $version that root owns"
if [ "$local" = 1 ]; then
	passed "$tmp/host.log" "unprotected mode, $(uname -s) $(uname -m), $(head -1 "$tmp/version")"
else
	echo "NOT RUN: unprotected mode here, because no ansible-playbook on PATH starts"
fi
echo "ANSIBLE: passed with a test key"
echo "NOT RUN: a person's approval. Use --touch"
