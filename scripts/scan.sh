#!/bin/sh
# Scan tracked and new files for credentials, and check dependency licences.
set -eu
cd "$(dirname "$0")/.."
pattern='AKIA[0-9A-Z]{16}|ASIA[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{22,}|sk-ant-[A-Za-z0-9_-]{20,}|xox[baprs]-[A-Za-z0-9-]{10,}|-----BEGIN ([A-Z]+ )?PRIVATE KEY-----'
if git ls-files -z --cached --others --exclude-standard | xargs -0 grep -InE -e "$pattern" -- ; then
	echo "scan: possible secret"
	exit 1
fi
# Every module in the build must be on this list with a reason in docs/.
allowed='github.com/OpsForgeDev/opsforge golang.org/x/sys golang.org/x/term'
for m in $(go list -deps -f '{{with .Module}}{{.Path}}{{end}}' ./... | sort -u); do
	case " $allowed " in
	*" $m "*) ;;
	*) echo "scan: unapproved dependency $m"; exit 1 ;;
	esac
	dir=$(go list -m -f '{{.Dir}}' "$m")
	case $m in
	golang.org/x/*) grep -q 'Redistribution and use in source and binary forms' "$dir/LICENSE" || { echo "scan: licence of $m changed"; exit 1; } ;;
	esac
done
echo "scan: ok"
