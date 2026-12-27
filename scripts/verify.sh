#!/bin/sh
# Verify OpsForge on macOS (native) and on Linux arm64 and amd64 (containers).
# Needs Go; the Linux part needs a running Docker daemon. No network is used by
# the tests. SKIP_LINUX=1 runs the host checks only and says so.
#
# amd64 runs under Rosetta: see docker-arch.sh.
set -eu
cd "$(dirname "$0")/.."
. scripts/docker-arch.sh

echo "== every source file is in git"
# A file that exists here but is ignored is missing from every clone.
ignored=$(git ls-files --others --ignored --exclude-standard -- cmd internal sdk helper scripts docs)
[ -z "$ignored" ] || { echo "ignored source files:"; echo "$ignored"; exit 1; }

echo "== format"
out=$(gofmt -l cmd internal sdk 2>/dev/null || true)
[ -z "$out" ] || { echo "not gofmt clean: $out"; exit 1; }
echo "== vet (host, linux)"
go vet ./...
GOOS=linux GOARCH=arm64 go vet ./...
GOOS=linux GOARCH=amd64 go vet ./...
echo "== test host (race)"
go test -race -count=1 ./...
echo "== scripts"
sh scripts/test-docker-arch.sh
sh scripts/test-install-dev.sh
echo "== secret and licence scan"
sh scripts/scan.sh

if [ "${SKIP_LINUX:-0}" = 1 ]; then
	echo "VERIFY: host passed; LINUX NOT RUN"
	exit 0
fi

image=${LINUX_IMAGE:-alpine:3.24}
for arch in arm64 amd64; do
	echo "== test linux/$arch"
	docker_for "$arch"
	out="bin/test-$arch"
	rm -rf "$out"
	mkdir -p "$out"
	for dir in $(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.Dir}}{{end}}' ./...); do
		rel=${dir#"$PWD"/}
		CGO_ENABLED=0 GOOS=linux GOARCH=$arch go test -c -o "$out/$(echo "$rel" | tr / _).test" "./$rel"
	done
	docker ${context:+--context "$context"} run --rm --platform "linux/$arch" --network none \
		--user 1000:1000 -e HOME=/tmp -e EMULATED="$emulated" -v "$PWD:/src:ro" "$image" sh -ec "$rosetta_check"'
		for t in /src/bin/test-'"$arch"'/*.test; do
			name=$(basename "$t" .test)
			cd "/src/$(echo "$name" | tr _ /)"
			"$t" -test.v >/tmp/log 2>&1 || { cat /tmp/log; echo "FAIL $name"; exit 1; }
			grep -e "--- SKIP" /tmp/log || true
			echo "ok   $name"
		done'
done
echo "VERIFY: passed on host, linux/arm64 and linux/amd64"
