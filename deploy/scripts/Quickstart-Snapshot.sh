#!/usr/bin/env bash
set -Eeuo pipefail
export LC_ALL=C
umask 077
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH COMPOSE_FILE COMPOSE_PROJECT_NAME

fail() { printf '%s\n' "$1" >&2; exit 1; }
[[ ${EUID} -eq 0 && ${GFP_ALLOW_QUICKSTART_RESTORE_TEST_ONLY:-} == 1 ]] || fail 'NO-GO: isolated root-only test workflow'
[[ $# -ge 4 && -e /proc/$PPID/fd/9 ]] || fail 'snapshot requires the gfpctl lifecycle lock'
[[ /run/go-file-platform-quickstart/lifecycle.lock -ef /proc/$PPID/fd/9 ]] || fail 'snapshot lifecycle lock is not held'
for utility in age docker python3 mktemp rm stat realpath sha256sum cp mv chown grep sed mkdir; do command -v "$utility" >/dev/null || fail "required utility unavailable: $utility"; done
[[ ! -L /var/run/docker.sock && -S /var/run/docker.sock && $(stat -c '%u:%F' /var/run/docker.sock) == '0:socket' ]] || fail 'unsafe Docker socket'
docker_binary=$(command -v docker)
docker() { "$docker_binary" --host unix:///var/run/docker.sock "$@"; }
mode=$1 env_file=$2
shift 2
deploy=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
helper='debian:bookworm-slim@sha256:a3bba7dc7dbcc1f37c2856c51fc9a7fac96608f50cb87b1b4e4d8b8c85ae988e'
data_volume=go-file-platform-quickstart_app_data
secrets_volume=go-file-platform-quickstart_app_secrets
compose=(docker compose --project-name go-file-platform-quickstart --env-file "$env_file" -f "$deploy/compose.quickstart.yml" -f "$deploy/compose.direct-http.yml" -f "$deploy/compose.frontend-quickstart.yml")
[[ $(grep -c '^GFP_HOST_POLICY=any$' "$env_file" || true) == 1 ]] || compose+=(-f "$deploy/compose.host-allowlist.yml")
if [[ ${GFP_QUICKSTART_TEST_OFFLINE_IMAGES:-} == 1 ]]; then compose+=(-f "$deploy/compose.quickstart-offline-test.yml"); fi
restore_compose=("${compose[@]}" -f "$deploy/compose.quickstart-restore.yml")

assert_private() {
    local path=$1 label=$2 info owner mode links type
    [[ -f $path && ! -L $path && $(realpath -e -- "$path") == "$(realpath -m -s -- "$path")" ]] || fail "$label must be a canonical non-link file"
    info=$(stat -Lc '%u:%a:%h:%F' -- "$path")
    IFS=: read -r owner mode links type <<< "$info"
    [[ $owner == 0 && $links == 1 && $type == 'regular file' && $((8#$mode & 0077)) == 0 ]] || fail "$label must be root-only and single-link"
}
assert_parent() {
    local current=$1 info owner mode type
    [[ -d $current && ! -L $current && $(realpath -e -- "$current") == "$(realpath -m -s -- "$current")" ]] || fail 'snapshot parent must be canonical'
    while :; do
        info=$(stat -Lc '%u:%a:%F' -- "$current")
        IFS=: read -r owner mode type <<< "$info"
        [[ $owner == 0 && $type == directory && $((8#$mode & 0022)) == 0 ]] || fail 'snapshot ancestors must be root-owned and not writable by others'
        [[ $current == / ]] && break
        current=$(dirname -- "$current")
    done
}
copy_tree() {
    # ACL pathname operations must never run with root's access to service-owned trees.
    docker run --rm --network none --read-only --user 65532:65532 --cap-drop ALL --security-opt no-new-privileges \
        -v "$1:/source:ro" -v "$2:/target" "$helper" cp -a /source/. /target/ >/dev/null
}
containers=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform-quickstart) || fail 'cannot enumerate quickstart containers'
while IFS= read -r id; do
    [[ -z $id ]] && continue
    [[ $id =~ ^[0-9a-f]{64}$ ]] || fail 'ambiguous project container'
    service=$(docker inspect --format '{{index .Config.Labels "com.docker.compose.service"}}' "$id")
    [[ $service == app || $service == quickstart-init ]] || fail 'unexpected project container'
done <<< "$containers"

image=$(sed -n 's/^APP_IMAGE=//p' "$env_file")
[[ $(grep -c '^APP_IMAGE=' "$env_file" || true) == 1 && $image =~ ^[^[:space:]]+@sha256:[0-9a-f]{64}$ ]] || fail 'immutable application image is required'
[[ $(docker image inspect --format '{{.Id}}' "$image") =~ ^sha256:[0-9a-f]{64}$ ]] || fail 'application image unavailable'
[[ $(docker image inspect --format '{{.Id}}' "$helper") =~ ^sha256:[0-9a-f]{64}$ ]] || fail 'fixed helper image unavailable'
if [[ $mode == backup ]]; then
    [[ $# -eq 2 ]] || fail 'backup requires recipient and output path'
    recipient=$1 output=$2
    [[ $recipient =~ ^age1[0-9a-z]{58}$ ]] || fail 'invalid age recipient'
    parent=$(dirname -- "$output")
    assert_parent "$parent"
    [[ $output == "$parent/$(basename -- "$output")" && ! -e $output && ! -L $output ]] || fail 'backup output already exists or is not canonical'
    for volume in "$data_volume" "$secrets_volume"; do
        [[ $(docker volume inspect --format '{{.Name}}' "$volume") == "$volume" ]] || fail 'expected quickstart volume unavailable'
    done
    "${compose[@]}" stop app >/dev/null
    [[ -z $(docker ps --no-trunc -q --filter label=com.docker.compose.project=go-file-platform-quickstart) ]] || fail 'quickstart container remains running'
    for volume in "$data_volume" "$secrets_volume"; do
        [[ -z $(docker ps --no-trunc -q --filter volume="$volume") ]] || fail 'quickstart volume is consumed by another running container'
    done
else
    [[ $mode == restore && $# -eq 3 ]] || fail 'restore requires identity, backup and recovery administrator'
    identity=$1 bundle=$2 admin=$3
    [[ $admin =~ ^[a-zA-Z][a-zA-Z0-9_.-]{2,63}$ ]] || fail 'invalid recovery administrator'
    assert_private "$identity" identity
    assert_private "$bundle" backup
    [[ -z $containers ]] || fail 'restore requires no quickstart containers (do not modify an existing installation)'
    for volume in "$data_volume" "$secrets_volume"; do
        if docker volume inspect "$volume" >/dev/null 2>&1; then fail 'restore requires absent quickstart volumes'; fi
    done
    parent=$(dirname -- "$bundle")
    assert_parent "$parent"
fi

stage=$(mktemp -d -- "$parent/.gfp-snapshot.XXXXXXXX")
partial=''
restore_marker_created=0
cleanup() {
    local status=$?
    trap - EXIT HUP INT TERM
    trap '' HUP INT TERM
    if [[ $restore_marker_created == 1 && -n ${GFP_QUICKSTART_TEST_PASSWORD_FILE:-} ]]; then
        docker run --rm --network none --read-only --user 0:0 -v "$secrets_volume:/target" "$helper" sh -ec 'rm -f -- /target/.restore-password' >/dev/null 2>&1 || :
    fi
    [[ -z $partial ]] || rm -f -- "$partial"
    rm -rf -- "$stage" || status=1
    exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

if [[ $mode == backup ]]; then
    for name in data secrets; do
        volume=$data_volume
        [[ $name == secrets ]] && volume=$secrets_volume
        mkdir -m 0700 -- "$stage/$name"
        chown 65532:65532 -- "$stage/$name"
        copy_tree "$volume" "$stage/$name"
    done
    python3 -I - "$stage/data/sqlite/gfp.sqlite3" <<'PY'
import sqlite3, sys
with sqlite3.connect(sys.argv[1]) as db:
    assert db.execute('PRAGMA wal_checkpoint(TRUNCATE)').fetchone()[0] == 0
    assert db.execute('PRAGMA integrity_check').fetchone() == ('ok',)
PY
    rm -f -- "$stage/data/sqlite/gfp.sqlite3-wal" "$stage/data/sqlite/gfp.sqlite3-shm"
    cp -- "$env_file" "$stage/environment.env"
    python3 -I "$deploy/scripts/Quickstart-Snapshot.py" seal "$stage" "$env_file" "$image"
    partial="$output.partial.$$"
    [[ ! -e $partial && ! -L $partial ]] || fail 'backup partial path already exists'
    python3 -I "$deploy/scripts/Quickstart-Snapshot.py" archive "$stage" | age -r "$recipient" > "$partial"
    [[ -s $partial ]] || fail 'encrypted backup is empty'
    chmod 0600 -- "$partial"
    [[ ! -e $output && ! -L $output ]] || fail 'backup target appeared during capture'
    mv -n -- "$partial" "$output"
    partial=''
    printf '%s\n' 'quickstart_backup=PASS' 'app=stopped' 'encrypted=age' 'production_gate=NO_GO'
else
    printf '%s\n' 'restore_stage=decrypt' >&2
    age -d -i "$identity" "$bundle" | python3 -I "$deploy/scripts/Quickstart-Snapshot.py" extract "$stage"
    printf '%s\n' 'restore_stage=verify' >&2
    python3 -I "$deploy/scripts/Quickstart-Snapshot.py" verify "$stage" "$env_file" "$image"
    # The marker is the first persisted restore write; interrupted restores
    # cannot pass quickstart-init's closed secrets inventory.
    [[ $(docker volume create --name "$secrets_volume") == "$secrets_volume" ]] || fail 'could not allocate clean secrets volume'
    printf '%s\n' 'restore_stage=allocate' >&2
    docker run --rm --network none --read-only --user 0:0 -v "$secrets_volume:/target" "$helper" sh -ec 'umask 077; : > /target/.restore-pending; chmod 400 /target/.restore-pending; chown 65532:65532 /target/.restore-pending' >/dev/null
    restore_marker_created=1
    # Test-only process interruption after creating the pending marker.
    [[ ${GFP_QUICKSTART_TEST_INTERRUPT_AFTER_PENDING:-} != 1 ]] || kill -TERM "$$"
    for name in data secrets; do
        volume=$data_volume
        [[ $name == secrets ]] && volume=$secrets_volume
        if [[ $name == data ]]; then
            [[ $(docker volume create --name "$volume") == "$volume" ]] || fail 'could not allocate clean data volume'
        fi
        docker run --rm --network none --read-only --user 0:0 --cap-drop ALL --cap-add CHOWN --cap-add FOWNER --cap-add DAC_OVERRIDE --security-opt no-new-privileges \
            -v "$volume:/target" "$helper" sh -ec 'chown 65532:65532 /target; chmod 700 /target' >/dev/null
        copy_tree "$stage/$name" "$volume"
    done
    printf '%s\n' 'restore_stage=copied' >&2
    [[ ${GFP_QUICKSTART_TEST_INTERRUPT_AFTER_COPY:-} != 1 ]] || kill -TERM "$$"
    "${restore_compose[@]}" config --quiet
    printf '%s\n' 'restore_stage=offline_operator' >&2
    "${restore_compose[@]}" config --format json | python3 -I -c 'import json,sys; m=json.load(sys.stdin); a=m["services"]["app"]; assert a["network_mode"]=="none" and not a.get("ports") and a["restart"]=="no"'
    if [[ -n ${GFP_QUICKSTART_TEST_PASSWORD_FILE:-} ]]; then
        assert_private "$GFP_QUICKSTART_TEST_PASSWORD_FILE" 'test-only recovery password'
        docker run --rm --network none --read-only --user 0:0 -v "$secrets_volume:/target" -v "$GFP_QUICKSTART_TEST_PASSWORD_FILE:/source:ro" "$helper" sh -ec 'install -o 65532 -g 65532 -m 400 /source /target/.restore-password' >/dev/null
        "${restore_compose[@]}" run --rm --no-deps app operator restore-rebind "$admin" --password-file /run/secrets/gfp/.restore-password
        docker run --rm --network none --read-only --user 0:0 -v "$secrets_volume:/target" "$helper" sh -ec 'rm -- /target/.restore-password' >/dev/null
    else
        [[ -t 0 && -t 1 ]] || fail 'restore password requires a terminal'
        "${restore_compose[@]}" run --rm --no-deps app operator restore-rebind "$admin"
    fi
    printf '%s\n' 'restore_stage=finalized' >&2
    [[ ${GFP_QUICKSTART_TEST_INTERRUPT_AFTER_FINALIZE:-} != 1 ]] || kill -TERM "$$"
    [[ -z $(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform-quickstart --filter label=com.docker.compose.service=app) ]] || fail 'restore left an app container'
    docker run --rm --network none --read-only --user 0:0 -v "$secrets_volume:/target" "$helper" sh -ec 'test -f /target/.restore-pending; rm -- /target/.restore-pending' >/dev/null
    printf '%s\n' 'quickstart_restore=PASS' 'app=stopped' 'published_ports=none' 'production_gate=NO_GO'
fi
