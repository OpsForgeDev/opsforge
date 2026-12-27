#!/bin/sh
# A development build must not be confused with a release: without --from the
# installer stops before it downloads or installs anything.
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sed 's/^version=.*/version=9.9.9-dev/' install.sh >"$tmp/install.sh"
if out=$(HOME="$tmp" sh "$tmp/install.sh" --user 2>&1); then
	echo "a development version was installed without --from"; exit 1
fi
case $out in
*"development version"*) echo "ok   install.sh refuses to download a development version" ;;
*) echo "unexpected: $out"; exit 1 ;;
esac
[ -z "$(ls -A "$tmp" | grep -v '^install.sh$')" ] || { echo "files were left in the home folder"; exit 1; }
