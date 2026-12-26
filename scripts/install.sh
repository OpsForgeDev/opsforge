#!/bin/sh
# Install OpsForge. Run as your own user; sudo is asked only for root-owned files.
#   install.sh                     protected install into /usr/local
#   install.sh --user              UNPROTECTED install into ~/.local
#   install.sh --from DIR          use archives and SHA256SUMS from DIR
#   install.sh [--user] --uninstall
set -eu
version=0.0.1
base=https://github.com/OpsForgeDev/opsforge/releases/download/v$version
mode=protected
from=
uninstall=0
while [ $# -gt 0 ]; do
	case $1 in
	--user) mode=user ;;
	--from) [ $# -ge 2 ] || { echo "--from needs a directory"; exit 2; }; from=$2; shift ;;
	--uninstall) uninstall=1 ;;
	*) echo "unknown option: $1"; exit 2 ;;
	esac
	shift
done
[ "$(id -u)" != 0 ] || { echo "run as your own user, not as root"; exit 1; }
: "${HOME:?HOME is not set}"
case "$(uname -s)/$(uname -m)" in
Darwin/arm64) os=darwin arch=arm64 ;;
Linux/aarch64 | Linux/arm64) os=linux arch=arm64 ;;
Linux/x86_64) os=linux arch=amd64 ;;
*) echo "unsupported platform: $(uname -s)/$(uname -m)"; exit 1 ;;
esac
# Fixed paths for everything root writes or removes.
signer=/usr/local/libexec/opsforge-signer
helper=/usr/local/libexec/opsforge-helper
if [ "$mode" = protected ]; then
	bin=/usr/local/bin
else
	bin=$HOME/.local/bin
fi

if [ "$uninstall" = 1 ]; then
	[ ! -x "$bin/opsforge" ] || "$bin/opsforge" agent remove || echo "agent removal failed; continuing"
	if [ "$mode" = protected ]; then
		sudo rm -f /usr/local/bin/opsforge
		if [ "$os" = linux ]; then sudo rm -f /usr/local/libexec/opsforge-signer; else sudo rm -f /usr/local/libexec/opsforge-helper; fi
	else
		rm -f "${HOME:?}/.local/bin/opsforge" "${HOME:?}/.local/libexec/opsforge-helper"
		[ "$os" != linux ] || sudo rm -f /usr/local/libexec/opsforge-signer
	fi
	echo "removed. Approvers, keys (/etc/opsforge) and your OpsForge state are left in place."
	exit 0
fi

tmp=$(mktemp -d)
trap 'rm -rf "${tmp:?}"' EXIT
archive=opsforge_${version}_${os}_${arch}.tar.gz
for f in "$archive" SHA256SUMS; do
	if [ -n "$from" ]; then
		cp "$from/$f" "$tmp/$f"
	else
		curl --proto '=https' --tlsv1.2 -fsSL "$base/$f" -o "$tmp/$f"
	fi
done
line=$(awk -v f="$archive" '$2 == f' "$tmp/SHA256SUMS")
[ -n "$line" ] || { echo "no checksum for $archive"; exit 1; }
if command -v sha256sum >/dev/null; then
	(cd "$tmp" && printf '%s\n' "$line" | sha256sum -c -)
else
	(cd "$tmp" && printf '%s\n' "$line" | shasum -a 256 -c -)
fi
mkdir "$tmp/x"
tar -C "$tmp/x" -xzf "$tmp/$archive"

if [ "$mode" = protected ]; then
	sudo install -d -m 755 /usr/local/bin /usr/local/libexec
	sudo install -o 0 -g 0 -m 755 "$tmp/x/opsforge" "$bin/opsforge"
	if [ "$os" = linux ]; then
		sudo install -o 0 -g 0 -m 755 "$tmp/x/opsforge-signer" "$signer"
	else
		sudo install -o 0 -g 0 -m 755 "$tmp/x/opsforge-helper" "$helper"
	fi
else
	echo "UNPROTECTED install: a program running as you can replace OpsForge."
	mkdir -p "$bin"
	install -m 755 "$tmp/x/opsforge" "$bin/opsforge"
	if [ "$os" = linux ]; then
		# The signer and its key are root-owned wherever opsforge is (S10).
		sudo install -d -m 755 /usr/local/libexec
		sudo install -o 0 -g 0 -m 755 "$tmp/x/opsforge-signer" "$signer"
	else
		mkdir -p "$HOME/.local/libexec"
		install -m 755 "$tmp/x/opsforge-helper" "$HOME/.local/libexec/opsforge-helper"
	fi
fi
"$bin/opsforge" agent install
cat <<TEXT
installed $bin/opsforge
next:
  $bin/opsforge approver create
  $bin/opsforge approver enroll    (on macOS add the id that create printed)
  $bin/opsforge doctor
  cd your/project && $bin/opsforge init
TEXT
