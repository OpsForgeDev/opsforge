#!/bin/sh
# Put the archive of the last release, its installer and its version into
# bin/old-ARCH. The checksum is the one BUILD.md records, not the one that is
# downloaded next to the archive.
#   sh scripts/e2e/old-release.sh arm64|amd64
set -eu
cd "$(dirname "$0")/../.."
arch=$1
version=0.0.2
file=opsforge_${version}_linux_${arch}.tar.gz
out=bin/old-$arch
want=$(awk -v f="$file" '$2 == f {print $1; exit}' BUILD.md)
[ -n "$want" ] || { echo "BUILD.md has no checksum for $file"; exit 1; }
mkdir -p "$out"
digest() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | awk '{print $1}'; }
[ -f "$out/$file" ] && [ "$(digest "$out/$file")" = "$want" ] ||
	curl --proto '=https' --tlsv1.2 -fsSL -o "$out/$file" "https://github.com/OpsForgeDev/opsforge/releases/download/v$version/$file"
[ "$(digest "$out/$file")" = "$want" ] || { echo "checksum mismatch for $file"; exit 1; }
printf '%s  %s\n' "$want" "$file" >"$out/SHA256SUMS"
git show "v$version:scripts/install.sh" >"$out/install.sh"
chmod 755 "$out/install.sh"
echo "$version" >"$out/VERSION"
