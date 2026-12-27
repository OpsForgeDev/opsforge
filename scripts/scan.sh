#!/bin/sh
# Scan tracked and new files for credentials, and check dependency licences.
set -eu
cd "$(dirname "$0")/.."
pattern='AKIA[0-9A-Z]{16}|ASIA[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{22,}|sk-ant-[A-Za-z0-9_-]{20,}|xox[baprs]-[A-Za-z0-9-]{10,}|-----BEGIN ([A-Z]+ )?PRIVATE KEY-----'
# git grep: 0 found, 1 not found, anything else means the scan did not happen.
# Only file names are printed, so a found secret does not reach a log.
status=0
found=$(git grep --untracked -IlE -e "$pattern" -- .) || status=$?
case $status in
0) echo "scan: possible secret in:"; echo "$found"; exit 1 ;;
1) ;;
*) echo "scan: failed with status $status"; exit 1 ;;
esac
# Every module in the build must be on this list with a reason in docs/.
allowed='github.com/OpsForgeDev/opsforge golang.org/x/sys golang.org/x/term'
modules=$(go list -deps -f '{{with .Module}}{{.Path}}{{end}}' ./...)
for m in $(printf '%s\n' "$modules" | sort -u); do
	case " $allowed " in
	*" $m "*) ;;
	*) echo "scan: unapproved dependency $m"; exit 1 ;;
	esac
	dir=$(go list -m -f '{{.Dir}}' "$m")
	case $m in
	golang.org/x/*)
		grep -q 'Redistribution and use in source and binary forms' "$dir/LICENSE" || { echo "scan: licence of $m changed"; exit 1; }
		# BSD-3-Clause: a binary release carries the notice.
		grep -qF "$m" THIRD_PARTY_NOTICES && [ "$(grep -cxF -f "$dir/LICENSE" THIRD_PARTY_NOTICES)" -ge "$(grep -c . "$dir/LICENSE")" ] ||
			{ echo "scan: THIRD_PARTY_NOTICES does not carry the licence of $m"; exit 1; }
		;;
	esac
done
grep -q 'cp LICENSE THIRD_PARTY_NOTICES ' scripts/release.sh || { echo "scan: release.sh does not pack the notices"; exit 1; }
echo "scan: ok"
