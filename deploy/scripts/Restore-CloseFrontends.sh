#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Restore-CloseFrontends.sh as root'
[[ $# -eq 0 ]] || fail 'usage: Restore-CloseFrontends.sh'
for utility in docker stat timeout; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] ||
    fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset; frontend closure pins the local Docker socket'
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
docker_binary=$(command -v docker)
[[ ! -L /var/run/docker.sock && -S /var/run/docker.sock ]] ||
    fail '/var/run/docker.sock must be a Unix socket, not a link'
[[ $(stat -c '%u:%F' -- /var/run/docker.sock) == '0:socket' ]] ||
    fail '/var/run/docker.sock must be a root-owned Unix socket'
docker() {
    "$docker_binary" --host unix:///var/run/docker.sock "$@"
}
[[ $(docker info --format '{{.OSType}}') == linux ]] || fail 'the local Docker daemon must run Linux containers'

# Once closure starts, repeated ordinary signals must not interrupt proof.
trap '' HUP INT TERM

frontend_ids=()

add_frontend_id() {
    local candidate=$1 existing
    [[ $candidate =~ ^[0-9a-f]{64}$ ]] || return 1
    for existing in "${frontend_ids[@]}"; do
        [[ $existing == "$candidate" ]] && return 0
    done
    frontend_ids+=("$candidate")
}

collect_frontend_ids() {
    local service output container
    for service in caddy app; do
        output=$(docker ps --no-trunc -aq \
            --filter label=com.docker.compose.project=go-file-platform \
            --filter "label=com.docker.compose.service=$service") || return 1
        while IFS= read -r container; do
            [[ -z $container ]] || add_frontend_id "$container" || return 1
        done <<< "$output"
    done
}

close_frontends() {
    local pass container running output status=1
    for pass in 1 2 3; do
        collect_frontend_ids || continue
        status=0
        for container in "${frontend_ids[@]}"; do
            running=$(docker inspect --format '{{.State.Running}}' "$container" 2>/dev/null) || {
                printf '%s\n' "could not inspect captured frontend container $container" >&2
                status=1
                continue
            }
            if [[ $running == true ]]; then
                timeout -k 10 90 "$docker_binary" --host unix:///var/run/docker.sock stop "$container" >/dev/null 2>&1 || true
            elif [[ $running != false ]]; then
                status=1
            fi
            running=$(docker inspect --format '{{.State.Running}}' "$container" 2>/dev/null) || {
                status=1
                continue
            }
            [[ $running == false ]] || status=1
        done
        output=$(docker ps --no-trunc -q \
            --filter label=com.docker.compose.project=go-file-platform \
            --filter label=com.docker.compose.service=app) || status=1
        [[ -z $output ]] || status=1
        output=$(docker ps --no-trunc -q \
            --filter label=com.docker.compose.project=go-file-platform \
            --filter label=com.docker.compose.service=caddy) || status=1
        [[ -z $output ]] || status=1
        [[ $status -eq 0 ]] && return 0
    done
    return 1
}

if ! close_frontends; then
    fail 'CRITICAL: project app/Caddy closure could not be proven'
fi
printf '%s\n' 'restore_frontends_closed=PASS'
