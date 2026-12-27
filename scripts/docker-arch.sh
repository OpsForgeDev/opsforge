# Which Docker daemon tests an architecture. Sourced by verify.sh and
# e2e-linux.sh.
#
# On an arm64 daemon, amd64 runs under Rosetta, never QEMU: under QEMU, Go
# programs crash at random. It uses the Docker context AMD64_DOCKER_CONTEXT:
#   colima start opsforge-rosetta --vm-type vz --vz-rosetta --activate=false

# docker_for ARCH sets context (empty: the current daemon) and emulated (1: the
# container must be under Rosetta). It exits when the daemon is missing.
docker_for() {
    context= emulated=0
    [ "$1" = amd64 ] || return 0
    daemon=$(docker version -f '{{.Server.Arch}}') || { echo "no Docker daemon"; exit 1; }
    [ "$daemon" != amd64 ] || return 0
    context=${AMD64_DOCKER_CONTEXT:-colima-opsforge-rosetta} emulated=1
    docker --context "$context" version >/dev/null 2>&1 || {
        echo "no Docker daemon at context $context for amd64 under Rosetta:" >&2
        echo "  colima start opsforge-rosetta --vm-type vz --vz-rosetta --activate=false" >&2
        exit 1
    }
}

# Run inside the container before anything else, with EMULATED set.
rosetta_check='if [ "$EMULATED" = 1 ] && ! grep -qi rosetta /proc/self/maps; then
    echo "amd64 is not running under Rosetta in this daemon"; exit 1
fi'

# Where buildx is looked for when docker does not already have it.
: "${BUILDX_DIRS:=/opt/homebrew/lib/docker/cli-plugins /usr/local/lib/docker/cli-plugins /Applications/Docker.app/Contents/Resources/cli-plugins}"

# use_buildx makes `docker buildx` work. If it does not already, DOCKER_CONFIG
# is pointed at a temporary folder that names the plugin's folder; the user's
# config is only read. The caller removes $buildx_tmp. It returns 1 if no plugin
# is found.
use_buildx() {
    buildx_tmp=
    docker buildx version >/dev/null 2>&1 && return 0
    for dir in $BUILDX_DIRS; do
        [ -x "$dir/docker-buildx" ] || continue
        user_config=${DOCKER_CONFIG:-$HOME/.docker}
        # The temporary config names no context: keep the current one.
        if [ -z "${DOCKER_HOST:-}" ]; then
            DOCKER_CONTEXT=$(docker context show)
            export DOCKER_CONTEXT
        fi
        buildx_tmp=$(mktemp -d)
        printf '{"cliPluginsExtraDirs":["%s"]}\n' "$dir" >"$buildx_tmp/config.json"
        [ ! -d "$user_config/contexts" ] || ln -s "$user_config/contexts" "$buildx_tmp/contexts"
        export DOCKER_CONFIG="$buildx_tmp"
        docker buildx version >/dev/null 2>&1
        return
    done
    return 1
}
