#!/bin/sh
# The checks that need a person at a real terminal, with the installed OpsForge:
# places from ~/.aws/config, a review that takes longer than an approval lasts, and
# how PRODUCTION looks. Prompts are answered for you; you only prove your presence.
#   sh scripts/check-mac.sh        about 7 minutes, 6 approvals
#   WAIT=10 sh scripts/check-mac.sh    a shorter review, which proves less
#
# OpsForge gets a temporary home folder with a sample AWS config: no AWS account is
# used, and your state is not touched. It adds one key to /etc/opsforge/approvers with
# sudo, and removes that key again.
set -eu
cd "$(dirname "$0")/.."
here=$PWD
ofg=${OPSFORGE:-/usr/local/bin/opsforge}
wait=${WAIT:-310}
[ -t 0 ] && [ -t 1 ] || { echo "this needs a person at a terminal"; exit 1; }
[ -x "$ofg" ] || { echo "$ofg is not installed"; exit 1; }
command -v expect >/dev/null || { echo "expect is not installed"; exit 1; }
tmp=$(cd "$(mktemp -d)" && pwd -P)
mkdir -p "$tmp/home/.aws" "$tmp/check"
o() { env -u CLAUDE_CONFIG_DIR -u COPILOT_HOME -u XDG_STATE_HOME HOME="$tmp/home" PATH="/usr/local/bin:$PATH" "$ofg" "$@"; }
before=$(o approver list)
key=
cleanup() {
	status=$?
	trap - EXIT
	if [ -n "$key" ] && o approver list | grep -qx "$key"; then
		echo "== remove the key of this check"
		o approver remove "$key" || { status=1; echo "NOT REMOVED: opsforge approver remove $key"; }
	fi
	rm -rf "${tmp:?}"
	[ "$status" = 0 ] || echo "CHECK: FAILED"
	exit "$status"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

cat >"$tmp/home/.aws/config" <<'AWS'
[default]
region = eu-west-1
sso_account_id = 111111111111
[profile shop-dev]
region = eu-central-1
sso_account_id = 222222222222
AWS
# Only a comment names AWS, so Terraform downloads nothing.
printf '# resource "aws_instance" "a" {}\n' >"$tmp/check/main.tf"

echo "== $(o version). Make and trust a key for this check"
if [ "$(uname -s)" = Darwin ]; then
	o approver create
	key=$(basename "$(ls "$tmp/home/Library/Application Support/opsforge/keys/"*.pub)" .pub)
	o approver enroll "$key"
elif [ "$before" = "no approver is enrolled" ]; then
	o approver create
	o approver enroll
	key=$(o approver list)
fi
cd "$tmp/check"
export HOME="$tmp/home" PATH="/usr/local/bin:$PATH"
unset XDG_STATE_HOME CLAUDE_CONFIG_DIR COPILOT_HOME || true
expect -f "$here/scripts/e2e/check.exp" "$ofg" "$wait"
echo
echo "== The console opens now. Press t to go through the themes and look at PRODUCTION,"
echo "   on the selected row too (arrows). Press q when you are done."
printf 'Press enter to open it: '
read -r _
"$ofg"
printf 'Was PRODUCTION readable in every theme? Type yes or no: '
read -r answer
[ "$answer" = yes ] || { echo "FAIL PRODUCTION is not readable"; exit 1; }
"$ofg" audit verify
echo "CHECK: passed ($("$ofg" version), $(uname -s), review of $wait seconds)"
