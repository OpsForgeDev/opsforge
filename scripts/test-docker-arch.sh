#!/bin/sh
# Tests use_buildx with a stand-in docker: no daemon is used.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/plugins" "$work/home/.docker/contexts"
printf '{"auths":{},"currentContext":"mine"}\n' >"$work/home/.docker/config.json"
cp "$work/home/.docker/config.json" "$work/before"
# Has buildx only if its config names a folder that holds the plugin.
cat >"$work/bin/docker" <<'FAKE'
#!/bin/sh
config=${DOCKER_CONFIG:-$HOME/.docker}/config.json
case "$*" in
"buildx version")
    dir=$(sed -n 's/.*"cliPluginsExtraDirs":\["\([^"]*\)"\].*/\1/p' "$config")
    [ -n "$dir" ] && [ -x "$dir/docker-buildx" ] ;;
"context show") echo mine ;;
*) exit 2 ;;
esac
FAKE
chmod 755 "$work/bin/docker"
fail() { echo "FAIL: $1"; exit 1; }
# Runs use_buildx in a clean environment and prints what it left behind.
run() {
    env -i HOME="$work/home" PATH="$work/bin:/usr/bin:/bin" BUILDX_DIRS="$work/none $work/plugins" sh -euc '
        . scripts/docker-arch.sh
        rc=0; use_buildx || rc=$?
        echo "rc=$rc config=${DOCKER_CONFIG:-} context=${DOCKER_CONTEXT:-} tmp=$buildx_tmp"
        [ -z "$buildx_tmp" ] || { [ -h "$buildx_tmp/contexts" ] && echo linked; rm -rf "$buildx_tmp"; }'
}
out=$(run)
case $out in "rc=1 config= context= tmp=") ;; *) fail "no plugin anywhere: $out" ;; esac
printf '#!/bin/sh\n' >"$work/plugins/docker-buildx"
chmod 755 "$work/plugins/docker-buildx"
out=$(run)
case $out in "rc=0 config=/"*" context=mine tmp=/"*linked) ;; *) fail "plugin found: $out" ;; esac
case $out in *"config=$work/home"*) fail "used the user's config: $out" ;; esac
cmp -s "$work/before" "$work/home/.docker/config.json" || fail "the user's config changed"
[ -d "$work/home/.docker/contexts" ] || fail "the user's contexts were removed"
printf '{"cliPluginsExtraDirs":["%s"]}\n' "$work/plugins" >"$work/home/.docker/config.json"
out=$(run)
case $out in "rc=0 config= context= tmp=") ;; *) fail "buildx already there: $out" ;; esac
echo "ok   docker-arch.sh"
