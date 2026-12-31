#!/bin/sh
# Install this build with Homebrew from a throwaway local tap, then add the agent
# and approve with Touch ID. macOS only; run it yourself in a terminal.
#   sh scripts/test-homebrew.sh           no person needed: install, test, agent
#   sh scripts/test-homebrew.sh --touch   also enrols a key, approves, removes it
#
# OpsForge and the assistants get a temporary home folder, so your own state,
# agent files and MCP entries are not used. --touch writes /etc/opsforge/approvers
# with sudo: it adds one key and removes that key again.
set -eu
cd "$(dirname "$0")/.."
touch=0
case ${1:-} in
--touch) touch=1 ;;
"") ;;
*) echo "unknown option: $1"; exit 2 ;;
esac
[ "$(uname -s)/$(uname -m)" = Darwin/arm64 ] || { echo "this needs an Apple silicon Mac"; exit 1; }
command -v brew >/dev/null || { echo "Homebrew is not installed"; exit 1; }
[ "$touch" = 0 ] || [ -t 0 ] || { echo "--touch needs a person at a terminal"; exit 1; }
if brew list --formula 2>/dev/null | grep -qx opsforge; then
	echo "opsforge is already installed with Homebrew. This checks a clean install: brew uninstall opsforge first"
	exit 1
fi
tap=opsforge-check/local
if brew tap | grep -qx "$tap"; then
	echo "the tap $tap is left from an earlier run: brew untap $tap"
	exit 1
fi

tmp=$(cd "$(mktemp -d)" && pwd -P)
ofg= key= installed=0 tapped=0
o() { env -u CLAUDE_CONFIG_DIR -u COPILOT_HOME HOME="$tmp/home" "$ofg" "$@"; }
cleanup() {
	status=$?
	trap - EXIT
	if [ -n "$key" ] && o approver list | grep -qx "$key"; then
		echo "== remove the key of this check"
		o approver remove "$key" || { status=1; echo "NOT REMOVED: opsforge approver remove $key"; }
	fi
	[ "$installed" = 0 ] || brew uninstall --formula "$tap/opsforge" || status=1
	[ "$tapped" = 0 ] || brew untap "$tap" || status=1
	rm -rf "${tmp:?}"
	[ "$status" = 0 ] || echo "HOMEBREW CHECK: FAILED"
	exit "$status"
}
trap cleanup EXIT
trap 'exit 1' INT TERM
say() { printf 'ok   %s\n' "$1"; }
die() { echo "FAIL $1"; exit 1; }

out=$PWD/bin/homebrew-check
DIST=$out PLATFORMS=darwin/arm64 sh scripts/release.sh >/dev/null
version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' internal/buildinfo/buildinfo.go)
tapped=1
brew tap-new --no-git "$tap" >/dev/null
# The formula of the release, with the archive of this build.
sed "s|^  url .*|  url \"file://$out/opsforge_${version}_darwin_arm64.tar.gz\"\\
  version \"$version\"|" "$out/opsforge.rb" >"$(brew --repository "$tap")/Formula/opsforge.rb"
installed=1
brew install --formula "$tap/opsforge"
brew test "$tap/opsforge"
say "brew install and brew test"

ofg=$(brew --prefix)/opt/opsforge/bin/opsforge
mkdir -p "$tmp/home" "$tmp/brew-check"
[ "$(o version)" = "opsforge $version" ] || die "another version runs: $(o version)"
o doctor >"$tmp/doctor" || die "doctor"
grep -q UNPROTECTED "$tmp/doctor" || die "doctor does not say unprotected"
grep -q "ok   Touch ID helper" "$tmp/doctor" || { cat "$tmp/doctor"; die "the helper is not found"; }
say "unprotected mode is reported, and the helper is found"

seen=0
for cli in claude copilot; do
	command -v "$cli" >/dev/null || { echo "SKIP $cli is not installed"; continue; }
	seen=1
done
if [ "$seen" = 1 ]; then
	o agent install
	o agent install >/dev/null || die "a second agent install"
	o doctor >"$tmp/doctor"
	for cli in claude copilot; do
		command -v "$cli" >/dev/null || continue
		grep -q "ok   $cli agent file: installed" "$tmp/doctor" && grep -q "ok   $cli MCP entry" "$tmp/doctor" ||
			{ cat "$tmp/doctor"; die "$cli does not have the agent and the MCP entry"; }
		say "$cli has the agent file and an MCP entry for the Homebrew binary"
	done
	o agent remove
	say "agent remove"
fi

if [ "$touch" = 0 ]; then
	echo "HOMEBREW CHECK: passed without Touch ID. TOUCH ID NOT RUN: use --touch"
	exit 0
fi
echo "== make and trust a key: sudo, then Touch ID for each approval"
o approver create # needs the terminal, so its output is not captured
key=$(basename "$(ls "$tmp/home/Library/Application Support/opsforge/keys/"*.pub)" .pub)
[ -n "$key" ] || die "no key was created"
o approver enroll "$key"
cd "$tmp/brew-check"
echo "== press enter at every question; approve the project with a"
o init
id=$(printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"change_propose","arguments":{"project":"brew-check","files":[{"path":"hello.txt","content":"hello\n"}]}}}' |
	o mcp serve | sed -n 's/.*"structuredContent":{"request_id":"\([0-9a-f]*\)".*/\1/p')
[ -n "$id" ] || die "nothing was proposed"
[ ! -e hello.txt ] || die "written before approval"
echo "== approve the file change with a"
o approve "$id"
[ "$(cat hello.txt)" = hello ] || die "not applied"
o audit verify
say "file change approved with Touch ID"
echo "HOMEBREW CHECK: passed, with Touch ID"
