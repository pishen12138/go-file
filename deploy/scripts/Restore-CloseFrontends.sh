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
[[ ! -L /var/run/docker.sock && -S /var/run/docker.sock && $(stat -c '%u:%F' -- /var/run/docker.sock) == '0:socket' ]] ||
    fail '/var/run/docker.sock must be a root-owned Unix socket, not a link'
docker() { "$docker_binary" --host unix:///var/run/docker.sock "$@"; }
[[ $(docker info --format '{{.OSType}}') == linux ]] || fail 'the local Docker daemon must run Linux containers'

trap '' HUP INT TERM
status=0
for pass in 1 2 3; do
    status=0
    containers=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform \
        --filter label=com.docker.compose.service=app) || { status=1; continue; }
    while IFS= read -r container; do
        [[ -z $container ]] && continue
        [[ $container =~ ^[0-9a-f]{64}$ ]] || { status=1; continue; }
        timeout -k 10 90 "$docker_binary" --host unix:///var/run/docker.sock stop "$container" >/dev/null 2>&1 || true
        "$docker_binary" --host unix:///var/run/docker.sock rm -f "$container" >/dev/null 2>&1 || status=1
    done <<< "$containers"
    remaining_apps=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform \
        --filter label=com.docker.compose.service=app) || status=1
    [[ -z $remaining_apps ]] || status=1

    project_containers=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform) || status=1
    while IFS= read -r container; do
        [[ -z $container ]] && continue
        settings=$(docker inspect --format '{{.HostConfig.NetworkMode}}|{{json .HostConfig.PortBindings}}' "$container" 2>/dev/null) || { status=1; continue; }
        network_mode=${settings%%|*}
        ports=${settings#*|}
        [[ $network_mode != host && $network_mode != container:* ]] || status=1
        [[ $ports == '{}' || $ports == null ]] || status=1
        if ! published=$(docker port "$container" 2>/dev/null); then
            status=1
        elif [[ -n $published ]]; then
            status=1
        fi
    done <<< "$project_containers"

    if frontend_members=$(docker network inspect --format '{{range $id, $_ := .Containers}}{{println $id}}{{end}}' go-file-platform_frontend 2>/dev/null); then
        [[ -z $frontend_members ]] || status=1
    else
        frontend_names=$(docker network ls --filter 'name=^go-file-platform_frontend$' --format '{{.Name}}') || status=1
        [[ -z $frontend_names ]] || status=1
    fi
    [[ $status -eq 0 ]] && break
done

[[ $status -eq 0 ]] || fail 'CRITICAL: stopped app, zero project port bindings, and empty frontend network could not all be proven'
printf '%s\n' 'restore_frontend_closed=PASS' 'app=stopped-and-removed' 'published_ports=none' 'frontend_network_members=none'
