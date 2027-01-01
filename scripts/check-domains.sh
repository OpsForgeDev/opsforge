#!/bin/sh
# Kubernetes, Helm and Docker against a real cluster and daemon, such as Colima's.
#   sh scripts/check-domains.sh           nobody needed: the tests, with a test key
#   sh scripts/check-domains.sh --touch   the installed, protected OpsForge: you approve
#                                         10 steps with Touch ID or your password
#
# CLUSTER is the kubeconfig context (colima); a Docker context of that name is used too.
# Everything happens in a namespace, images and a registry container of its own, which are
# removed again. --touch gives OpsForge a temporary home folder, and adds one key to
# /etc/opsforge/approvers with sudo and removes it.
# Protected mode runs only tools that root owns: if kubectl, helm or docker are not, it
# offers to copy them to /usr/local/opsforge-tools/bin, where they stay.
set -eu
cd "$(dirname "$0")/.."
here=$PWD
. scripts/docker-arch.sh
touch=0
case ${1:-} in
--touch) touch=1 ;;
"") ;;
*) sed -n '2,12s/^# \{0,1\}//p' "$0"; exit 2 ;;
esac
cluster=${CLUSTER:-colima}
config=${KUBECONFIG:-$HOME/.kube/config}
image=${IMAGE:-alpine:3.24}
registry_image=${REGISTRY_IMAGE:-registry:3}
stop() { echo "STOP: $1"; exit 1; }
for t in docker kubectl helm; do command -v "$t" >/dev/null || stop "$t is not installed"; done
case $config in *:*) stop "KUBECONFIG names several files; set it to one" ;; esac
# Colima gives a profile's cluster and daemon the same name. They must belong together,
# whichever Docker context is selected: the pods use images of that daemon.
if [ -z "${DOCKER_HOST:-}${DOCKER_CONTEXT:-}" ] && docker context inspect "$cluster" >/dev/null 2>&1; then
	export DOCKER_CONTEXT="$cluster"
fi
docker version >/dev/null 2>&1 ||
	stop "Docker does not answer at ${DOCKER_HOST:-the context $(docker context show)}. With Colima: colima start --kubernetes"
k() { kubectl --kubeconfig="$config" --context="$cluster" "$@"; }
k get --raw /readyz >/dev/null 2>&1 || stop "the cluster $cluster does not answer. With Colima: colima start --kubernetes"
server=$(k config view --minify -o 'jsonpath={.clusters[0].cluster.server}')
daemon=${DOCKER_HOST:-$(docker context inspect --format '{{.Endpoints.docker.Host}}')}
echo "== cluster $cluster at $server, Docker at $daemon"
# The one thing this script must not get wrong.
case $server in
https://127.0.0.1:* | https://localhost:* | https://0.0.0.0:* | https://192.168.*) ;;
*) [ "${ANY_CLUSTER:-}" = yes ] || stop "$server is not a cluster on this machine. If it is disposable: ANY_CLUSTER=yes" ;;
esac
docker image inspect "$image" >/dev/null 2>&1 || docker pull -q "$image"

tmp=$(cd "$(mktemp -d)" && pwd -P)
ns= key= registry=
cleanup() {
	status=$?
	trap - EXIT
	if [ -n "$key" ] && o approver list | grep -qx "$key"; then
		echo "== remove the key of this check"
		o approver remove "$key" || { status=1; echo "NOT REMOVED: opsforge approver remove $key"; }
	fi
	[ -z "$ns" ] || k delete namespace "$ns" --wait=false || status=1
	[ -z "$registry" ] || docker rm -f "$registry" >/dev/null || status=1
	docker image rm -f opsforge-check/app:t1 >/dev/null 2>&1 || true
	rm -rf "${tmp:?}"
	[ "$status" = 0 ] || echo "DOMAINS: FAILED"
	exit "$status"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

if [ "$touch" = 0 ]; then
	command -v go >/dev/null || stop "go is not installed"
	plugins=
	for dir in $BUILDX_DIRS /usr/libexec/docker/cli-plugins; do
		if [ -x "$dir/docker-buildx" ] && [ -x "$dir/docker-compose" ]; then plugins=$dir; break; fi
	done
	[ -n "$plugins" ] || echo "NOTE: no folder has both buildx and compose: the classic builder is used and docker.compose_config is not tested"
	port=
	if [ -z "${NO_PUSH:-}" ]; then
		registry=opsforge-check-registry
		docker run -d --name "$registry" -p 127.0.0.1:5055:5000 "$registry_image" >/dev/null || { registry=; stop "cannot start a registry on port 5055. Without push: NO_PUSH=1"; }
		port=localhost:5055
	else
		echo "NOTE: docker.push is not tested"
	fi
	env OPSFORGE_TEST_KUBE_CONTEXT="$cluster" OPSFORGE_TEST_KUBECONFIG="$config" OPSFORGE_TEST_DOCKER_HOST="$daemon" \
		OPSFORGE_TEST_PLUGINS="$plugins" OPSFORGE_TEST_REGISTRY="$port" OPSFORGE_TEST_IMAGE="$image" \
		go test -count=1 -v -run 'TestClusterFlow|TestDockerFlow' ./internal/approver >"$tmp/log" 2>&1 || { cat "$tmp/log"; exit 1; }
	grep -E '^ *--- ' "$tmp/log"
	! grep -q -e '--- SKIP' "$tmp/log" || stop "a test was skipped"
	echo "DOMAINS: passed with a test key ($(uname -s) $(uname -m), $(kubectl version --client 2>/dev/null | head -1), helm $(helm version --short), $(docker --version))"
	echo "NOT RUN: a person's approval. Use --touch"
	exit 0
fi

[ -t 0 ] && [ -t 1 ] || stop "--touch needs a person at a terminal"
command -v expect >/dev/null || stop "expect is not installed"
ofg=${OPSFORGE:-/usr/local/bin/opsforge}
version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' internal/buildinfo/buildinfo.go)
[ -x "$ofg" ] && [ "$("$ofg" version)" = "opsforge $version" ] ||
	stop "$ofg is not $version. Install this build: sh scripts/release.sh && sh scripts/install.sh --from dist"
tools=/usr/local/opsforge-tools/bin
root_owned() { # every folder on the way too
	p=$1
	while :; do
		[ -z "$(find "$p" -prune \( ! -user 0 -o -perm -020 -o -perm -002 \) 2>/dev/null)" ] || return 1
		[ "$p" != / ] || return 0
		p=$(dirname "$p")
	done
}
real() { perl -MCwd=realpath -e 'print realpath($ARGV[0])' "$1"; }
for t in kubectl helm docker; do
	[ ! -x "$tools/$t" ] || continue
	from=$(real "$(command -v "$t")")
	! root_owned "$from" || continue
	printf '%s can be changed without root: %s\nCopy it to %s with sudo? What is in it now will run with your approval. Type yes: ' "$t" "$from" "$tools"
	read -r answer
	[ "$answer" = yes ] || stop "protected mode would refuse $t"
	sudo install -d -o 0 -g 0 -m 755 /usr/local/opsforge-tools "$tools"
	sudo install -o 0 -g 0 -m 755 "$from" "$tools/$t"
done
sudo -k
export PATH="$tools:/usr/local/bin:$PATH"
mkdir -p "$tmp/home" "$tmp/check"
o() { env -u CLAUDE_CONFIG_DIR -u COPILOT_HOME -u XDG_STATE_HOME HOME="$tmp/home" "$ofg" "$@"; }
o doctor >"$tmp/doctor"
grep -q "install: protected" "$tmp/doctor" || stop "$ofg is not the protected install"
# Before the first approval, not at the ninth.
grep -E "^(WARN|ok  ) (kubectl|helm|docker)" "$tmp/doctor"
for t in kubectl helm docker; do
	! grep -qE "^WARN $t|^ok   $t: not found" "$tmp/doctor" || stop "the protected install would refuse $t, see above"
done
before=$(o approver list)
echo "== make and trust a key for this check"
if [ "$(uname -s)" = Darwin ]; then
	o approver create
	key=$(basename "$(ls "$tmp/home/Library/Application Support/opsforge/keys/"*.pub)" .pub)
	o approver enroll "$key"
elif [ "$before" = "no approver is enrolled" ]; then
	o approver create
	o approver enroll
	key=$(o approver list)
fi
ns=opsforge-check-$$
k create namespace "$ns" >/dev/null
cd "$tmp/check"
env -u CLAUDE_CONFIG_DIR -u COPILOT_HOME -u XDG_STATE_HOME HOME="$tmp/home" \
	expect -f "$here/scripts/e2e/domains.exp" "$ofg" "$cluster" "$config" "$server" "$ns" "$daemon" "$image"
if [ -z "${NO_PODS:-}" ]; then
	k -n "$ns" rollout status deployment/web --timeout=180s
else
	echo "NOTE: not checked whether pods start"
fi
o audit verify
echo "DOMAINS: passed with your approval ($("$ofg" version), protected, $(uname -s) $(uname -m))"
