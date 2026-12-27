#!/bin/sh
# Build release archives and checksums into dist/, or into DIST. Builds only;
# publishes nothing. It replaces its own files there and removes nothing else.
set -eu
cd "$(dirname "$0")/.."
version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' internal/buildinfo/buildinfo.go)
[ -n "$version" ] || { echo "no version"; exit 1; }
dist=${DIST:-dist}
mkdir -p "$dist"
rm -f "$dist"/opsforge_*.tar.gz "$dist"/SHA256SUMS "$dist"/opsforge.rb
platforms=${PLATFORMS:-"darwin/arm64 linux/arm64 linux/amd64"}
for p in $platforms; do
	os=${p%/*}
	arch=${p#*/}
	stage=$dist/stage-$os-$arch
	rm -rf "${stage:?}"
	mkdir -p "$stage"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "$stage/opsforge" ./cmd/opsforge
	if [ "$os" = linux ]; then
		CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "$stage/opsforge-signer" ./cmd/opsforge-signer
	else
		[ "$(uname -s)" = Darwin ] || { echo "the macOS helper needs a Mac"; exit 1; }
		swiftc -O -target arm64-apple-macosx14.0 -o "$stage/opsforge-helper" helper/macos/main.swift
	fi
	cp LICENSE THIRD_PARTY_NOTICES "$stage/"
	COPYFILE_DISABLE=1 tar --no-xattrs -C "$stage" -czf "$dist/opsforge_${version}_${os}_${arch}.tar.gz" .
	rm -rf "${stage:?}"
done
(cd "$dist" && if command -v sha256sum >/dev/null; then sha256sum ./*.tar.gz; else shasum -a 256 ./*.tar.gz; fi | sed 's| \./| |' >SHA256SUMS)
sum=$(awk '/darwin_arm64/{print $1}' "$dist/SHA256SUMS")
if [ -n "$sum" ]; then
	sed -e "s/@VERSION@/$version/g" -e "s/@SHA256_DARWIN_ARM64@/$sum/" scripts/homebrew/opsforge.rb.in >"$dist/opsforge.rb"
fi
cat "$dist/SHA256SUMS"
