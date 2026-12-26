#!/bin/sh
# End to end on a throwaway Linux container: install, enroll, init, MCP, approve
# through sudo, real terraform, console. Builds a test image (needs network once).
#   sh scripts/e2e-linux.sh [arm64|amd64]
set -eu
cd "$(dirname "$0")/.."
arch=${1:-arm64}
case $arch in arm64 | amd64) ;; *) echo "arm64 or amd64"; exit 2 ;; esac
PLATFORMS=linux/$arch sh scripts/release.sh >/dev/null
docker build -q --pull --platform "linux/$arch" -t "opsforge-e2e:$arch" scripts/e2e >/dev/null
docker run --rm --platform "linux/$arch" --network none -h e2e --add-host e2e:127.0.0.1 -v "$PWD:/repo:ro" "opsforge-e2e:$arch" \
	su - dev -c 'export LANG=C.UTF-8 TERM=xterm; stty cols 200 rows 100 2>/dev/null; expect /repo/scripts/e2e/run.exp'
