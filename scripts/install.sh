#!/bin/sh
# Install OpsForge. Run as your own user; sudo is asked only for root-owned files.
#   install.sh                     protected install into /usr/local
#   install.sh --user              UNPROTECTED install into ~/.local
#   install.sh --from DIR          use archives and SHA256SUMS from DIR
#   install.sh [--user] --uninstall
set -eu
# What runs as root, or checks what root installs, comes from system folders
# only. The caller's PATH is used just to find the assistants, unprivileged.
user_path=${PATH:-}
PATH=/usr/bin:/bin:/usr/sbin:/sbin
export PATH
version=0.0.5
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
docker_home=/usr/local/libexec/opsforge-docker
helper=/usr/local/libexec/opsforge-helper
if [ "$mode" = protected ]; then
	bin=/usr/local/bin
else
	bin=$HOME/.local/bin
fi

# No earlier sudo ticket may be used by anything this script starts.
sudo_forget() { command -v sudo >/dev/null 2>&1 && sudo -k || true; }
sudo_forget

# A directory root installs into must not be replaceable by anyone else.
root_only() {
	[ -d "$1" ] && [ ! -L "$1" ] || return 1
	if [ "$os" = darwin ]; then info=$(stat -f '%u %Lp' "$1"); else info=$(stat -c '%u %a' "$1"); fi
	[ "${info% *}" = 0 ] && [ $((0${info#* } & 022)) -eq 0 ]
}

if [ "$uninstall" = 1 ]; then
	[ ! -x "$bin/opsforge" ] || PATH=$user_path "$bin/opsforge" agent remove || echo "agent removal is not complete, see above; continuing"
	if [ "$mode" = protected ]; then
		sudo rm -f /usr/local/bin/opsforge "$docker_home/config.json"
		[ ! -d "$docker_home" ] || sudo rmdir "$docker_home" || echo "$docker_home holds other files and is left in place"
		if [ "$os" = linux ]; then sudo rm -f /usr/local/libexec/opsforge-signer; else sudo rm -f /usr/local/libexec/opsforge-helper; fi
	else
		rm -f "${HOME:?}/.local/bin/opsforge" "${HOME:?}/.local/libexec/opsforge-helper"
		[ "$os" != linux ] || sudo rm -f /usr/local/libexec/opsforge-signer
	fi
	sudo_forget
	echo "removed. Approvers, keys (/etc/opsforge) and your OpsForge state are left in place."
	exit 0
fi

tmp=$(mktemp -d)
stage=
cleanup() {
	[ -z "$stage" ] || sudo rm -rf "${stage:?}"
	rm -rf "${tmp:?}"
	sudo_forget
}
trap cleanup EXIT
archive=opsforge_${version}_${os}_${arch}.tar.gz
case $version in
*-dev)
	[ -n "$from" ] || {
		echo "$version is a development version and has no release."
		echo "Build it with scripts/release.sh and use --from DIR, or install a release tag."
		exit 1
	}
	;;
esac
for f in "$archive" SHA256SUMS; do
	if [ -n "$from" ]; then
		cp "$from/$f" "$tmp/$f"
	else
		curl --proto '=https' --tlsv1.2 -fsSL "$base/$f" -o "$tmp/$f"
	fi
done
# Read once: the expected digest is not re-read from a file later.
want=$(awk -v f="$archive" '$2 == f {print $1}' "$tmp/SHA256SUMS")
[ -n "$want" ] || { echo "no checksum for $archive"; exit 1; }
digest() {
	if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | awk '{print $1}'
}

# Root installs only bytes it verified in a directory only root can change.
needs_root=0
[ "$mode" != protected ] && [ "$os" != linux ] || needs_root=1
if [ "$needs_root" = 1 ]; then
	for d in /usr/local /usr/local/bin /usr/local/libexec; do
		[ -e "$d" ] || sudo install -d -o 0 -g 0 -m 755 "$d"
		root_only "$d" || { echo "$d is not owned by root only; refusing to install there"; exit 1; }
	done
	stage=$(sudo mktemp -d)
	sudo cp "$tmp/$archive" "$stage/a.tar.gz"
	if command -v sha256sum >/dev/null; then got=$(sudo sha256sum "$stage/a.tar.gz"); else got=$(sudo shasum -a 256 "$stage/a.tar.gz"); fi
	[ "${got%% *}" = "$want" ] || { echo "checksum mismatch for $archive"; exit 1; }
	sudo mkdir "$stage/x"
	sudo tar --no-same-owner -C "$stage/x" -xzf "$stage/a.tar.gz"
fi
[ "$(digest "$tmp/$archive")" = "$want" ] || { echo "checksum mismatch for $archive"; exit 1; }

if [ "$mode" = protected ]; then
	sudo install -o 0 -g 0 -m 755 "$stage/x/opsforge" "$bin/opsforge"
	if [ "$os" = linux ]; then
		sudo install -o 0 -g 0 -m 755 "$stage/x/opsforge-signer" "$signer"
	else
		sudo install -o 0 -g 0 -m 755 "$stage/x/opsforge-helper" "$helper"
	fi
	# The only home and config that docker gets from a protected install. The binary
	# refuses any other content; see internal/execution/docker.go.
	sudo install -d -o 0 -g 0 -m 755 "$docker_home"
	printf '{"auths":{"opsforge.invalid":{}}}\n' | sudo tee "$stage/config.json" >/dev/null
	sudo install -o 0 -g 0 -m 644 "$stage/config.json" "$docker_home/config.json"
else
	echo "UNPROTECTED install: a program running as you can replace OpsForge."
	mkdir -p "$tmp/x" "$bin"
	tar -C "$tmp/x" -xzf "$tmp/$archive"
	install -m 755 "$tmp/x/opsforge" "$bin/opsforge"
	if [ "$os" = linux ]; then
		# The signer and its key are root-owned wherever opsforge is (S10).
		sudo install -o 0 -g 0 -m 755 "$stage/x/opsforge-signer" "$signer"
	else
		mkdir -p "$HOME/.local/libexec"
		install -m 755 "$tmp/x/opsforge-helper" "$HOME/.local/libexec/opsforge-helper"
	fi
fi
# While the sudo ticket is there: later this would ask for the password again.
if [ -n "$stage" ]; then
	sudo rm -rf "${stage:?}"
	stage=
fi
sudo_forget
PATH=$user_path "$bin/opsforge" agent install
cat <<TEXT
installed $bin/opsforge
next:
  $bin/opsforge approver create
  $bin/opsforge approver enroll    (on macOS add the id that create printed)
  $bin/opsforge doctor
  cd your/project && $bin/opsforge init
TEXT
