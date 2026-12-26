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
