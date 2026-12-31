#!/bin/sh
# Install this build over the last release, on a throwaway Linux container.
# Downloads the release archive and builds a test image (needs network).
#   sh scripts/e2e-upgrade.sh [arm64|amd64]
#   LONG_REVIEW=1 also reads a review for five and a half minutes
set -eu
cd "$(dirname "$0")/.."
. scripts/docker-arch.sh
arch=${1:-arm64}
case $arch in arm64 | amd64) ;; *) echo "arm64 or amd64"; exit 2 ;; esac
sh scripts/e2e/old-release.sh "$arch"
docker_for "$arch"
d() { docker ${context:+--context "$context"} "$@"; }
if [ "$arch" != "$(d version -f '{{.Server.Arch}}')" ]; then
	trap '[ -z "${buildx_tmp:-}" ] || rm -rf "$buildx_tmp"' EXIT
	trap 'exit 1' INT TERM
	use_buildx || { echo "$arch needs the docker buildx plugin; none found in: $BUILDX_DIRS" >&2; exit 1; }
fi
out=bin/e2e-$arch
DIST=$out PLATFORMS=linux/$arch sh scripts/release.sh >/dev/null
d build -q --pull --platform "linux/$arch" -t "opsforge-e2e:$arch" scripts/e2e >/dev/null
d run --rm --platform "linux/$arch" --network none -h e2e --add-host e2e:127.0.0.1 -e EMULATED="$emulated" -e LONG_REVIEW="${LONG_REVIEW:-}" \
	-v "$PWD:/repo:ro" -v "$PWD/$out:/dist:ro" -v "$PWD/bin/old-$arch:/old:ro" "opsforge-e2e:$arch" sh -ec "$rosetta_check"'
	exec su - dev -c "export LANG=C.UTF-8 TERM=xterm ${LONG_REVIEW:+LONG_REVIEW=1}; stty cols 200 rows 100 2>/dev/null; expect /repo/scripts/e2e/upgrade.exp"'
