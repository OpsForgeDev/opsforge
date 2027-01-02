#!/bin/sh
# End to end on a throwaway Linux container: install, enroll, init, MCP, approve
# through sudo, real terraform, console. Builds a test image (needs network). The other
# architecture needs docker buildx.
#   sh scripts/e2e-linux.sh [arm64|amd64]
set -eu
cd "$(dirname "$0")/.."
. scripts/docker-arch.sh
arch=${1:-arm64}
case $arch in arm64 | amd64) ;; *) echo "arm64 or amd64"; exit 2 ;; esac
docker_for "$arch"
d() { docker ${context:+--context "$context"} "$@"; }
# Without buildx the classic builder cannot assemble an image for another
# architecture from two stages. Say so before spending minutes.
native=$(d version -f '{{.Server.Arch}}')
if [ "$arch" != "$native" ]; then
	trap '[ -z "${buildx_tmp:-}" ] || rm -rf "$buildx_tmp"' EXIT
	trap 'exit 1' INT TERM
	use_buildx || {
		echo "$arch on a $native daemon needs the docker buildx plugin; none found in: $BUILDX_DIRS" >&2
		exit 1
	}
fi
# Its own folder: the release archives in dist/ are left alone.
out=bin/e2e-$arch
DIST=$out PLATFORMS=linux/$arch sh scripts/release.sh >/dev/null
d build -q --pull --platform "linux/$arch" -t "opsforge-e2e:$arch" scripts/e2e >/dev/null
d run --rm --platform "linux/$arch" --network none -h e2e --add-host e2e:127.0.0.1 -e EMULATED="$emulated" \
	-v "$PWD:/repo:ro" -v "$PWD/$out:/dist:ro" "opsforge-e2e:$arch" sh -ec "$rosetta_check"'
	/usr/sbin/sshd
	exec su - dev -c "export LANG=C.UTF-8 TERM=xterm; stty cols 200 rows 100 2>/dev/null; expect /repo/scripts/e2e/run.exp"'
