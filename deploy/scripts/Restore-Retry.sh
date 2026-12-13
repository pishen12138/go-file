#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Restore-Retry.sh as root'
[[ $# -eq 3 ]] || fail 'usage: Restore-Retry.sh DEPLOY_TARGET BACKUP_SET RECOVERY_ADMIN_USER'
[[ -t 0 && -t 1 ]] || fail 'recovery administrator password requires an interactive terminal'
for utility in bash docker stat realpath grep sed awk flock install chown chmod sort python3 dirname; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] || fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset'
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
docker_binary=$(command -v docker)
[[ ! -L /var/run/docker.sock && -S /var/run/docker.sock && $(stat -c '%u:%F' -- /var/run/docker.sock) == '0:socket' ]] ||
    fail '/var/run/docker.sock must be a root-owned Unix socket, not a link'
docker() { "$docker_binary" --host unix:///var/run/docker.sock "$@"; }
[[ $(docker info --format '{{.OSType}}') == linux ]] || fail 'the local Docker daemon must run Linux containers'
control_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)

canonical_directory() {
    local input=$1 label=$2 lexical canonical
    lexical=$(realpath -m -s -- "$input") || fail "could not normalize $label"
    canonical=$(realpath -e -- "$input") || fail "$label does not exist"
    [[ $input == "$canonical" && $lexical == "$canonical" && -d $canonical && ! -L $canonical ]] || fail "$label must be an exact canonical non-link directory"
    printf '%s' "$canonical"
}
assert_secure_directory_path() {
    local current=$1 label=$2 state uid mode type
    while :; do
        state=$(stat -Lc '%u:%a:%F' -- "$current") || fail "could not inspect $label"
        IFS=: read -r uid mode type <<< "$state"
        [[ $uid == 0 && $type == directory ]] || fail "$label and its ancestors must be root-owned directories"
        (( (8#$mode & 0022) == 0 )) || fail "$label and its ancestors must not be group- or other-writable"
        [[ $current == / ]] && break
        current=$(dirname -- "$current")
    done
}
assert_lock_file() {
    local path=$1 label=$2 state uid mode links type
    [[ ! -L $path ]] || fail "$label must not be a link"
    state=$(stat -Lc '%u:%a:%h:%F' -- "$path") || fail "could not inspect $label"
    IFS=: read -r uid mode links type <<< "$state"
    [[ $links == 1 && ( $type == 'regular file' || $type == 'regular empty file' ) ]] ||
        fail "$label must be a regular file without additional hard links"
    chown root:root -- "$path"
    chmod 0600 -- "$path"
    state=$(stat -Lc '%u:%a:%h:%F' -- "$path") || fail "could not inspect $label"
    IFS=: read -r uid mode links type <<< "$state"
    [[ $uid == 0 && $mode == 600 && $links == 1 &&
        ( $type == 'regular file' || $type == 'regular empty file' ) ]] ||
        fail "$label must be a root-owned mode 0600 regular file without additional hard links"
}
environment_value() {
    [[ $(grep -c "^$1=" "$ENV_FILE" || true) -eq 1 ]] || fail "$1 is missing or ambiguous in the environment file"
    sed -n "s/^$1=//p" "$ENV_FILE"
}
manifest_value() {
    [[ $(grep -c "^$1=" "$SET/images.txt" || true) -eq 1 ]] || fail "$1 is missing or ambiguous in images.txt"
    sed -n "s/^$1=//p" "$SET/images.txt"
}

DEPLOY_TARGET=$(canonical_directory "$1" DEPLOY_TARGET)
SET=$(canonical_directory "$2" 'backup set')
[[ $control_dir != "$DEPLOY_TARGET" && $control_dir != "$DEPLOY_TARGET"/* && $DEPLOY_TARGET != "$control_dir"/* ]] ||
    fail 'run Restore-Retry.sh from a separate trusted control deployment'
ENV_FILE=$DEPLOY_TARGET/environment.env
[[ -f $ENV_FILE && ! -L $ENV_FILE ]] || fail 'restored environment file is unavailable'
# Verify once before trusting environment-derived paths, then again under the
# deployment locks to close the verification-to-restore race.
bash "$control_dir/scripts/Verify-BackupSet.sh" "$DEPLOY_TARGET" "$SET" >/dev/null
MYSQL_TLS_DIR=$(environment_value MYSQL_TLS_DIR)
[[ $MYSQL_TLS_DIR = /* && $(realpath -m -s -- "$MYSQL_TLS_DIR") == "$(realpath -e -- "$MYSQL_TLS_DIR")" && -d $MYSQL_TLS_DIR ]] ||
    fail 'MYSQL_TLS_DIR must be a canonical existing directory'
assert_secure_directory_path "$MYSQL_TLS_DIR" MYSQL_TLS_DIR
private_tls=$MYSQL_TLS_DIR/private
[[ -d $private_tls && ! -L $private_tls && $(stat -Lc '%u:%a:%F' -- "$private_tls") == '0:700:directory' ]] ||
    fail 'MySQL private TLS directory must be root-owned mode 0700'
GFP_TRANSPORT_MODE=$(environment_value GFP_TRANSPORT_MODE)
case $GFP_TRANSPORT_MODE in
direct-http|direct-https|direct-dual|trusted-proxy) ;;
*) fail 'restored transport mode is invalid' ;;
esac
export APP_IMAGE GFP_TRANSPORT_MODE SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR
for name in APP_IMAGE SECRETS_DIR BACKUP_DIR; do
    printf -v "$name" '%s' "$(environment_value "$name")"
    export "$name"
done

lock_dir=/run/go-file-platform
[[ ! -L $lock_dir ]] || fail 'restore lock directory must not be a link'
install -d -o root -g root -m 0700 -- "$lock_dir"
[[ $(realpath -m -s -- "$lock_dir") == "$(realpath -e -- "$lock_dir")" &&
    $(stat -Lc '%u:%a:%F' -- "$lock_dir") == '0:700:directory' ]] ||
    fail 'restore lock directory must be canonical, root-owned, and mode 0700'
backup_lock=$lock_dir/backup.lock
renewal_lock=$private_tls/renewal.lock
if [[ ${GFP_DEPLOYMENT_LOCKS_HELD:-} == 1 ]]; then
    [[ -e /proc/$$/fd/9 && -e /proc/$$/fd/8 && $backup_lock -ef /proc/$$/fd/9 && $renewal_lock -ef /proc/$$/fd/8 ]] || fail 'inherited deployment locks are invalid'
    flock -n -x 9; flock -n -x 8
else
    [[ ! -L $backup_lock && -f $renewal_lock && ! -L $renewal_lock ]] || fail 'deployment locks are unavailable'
    exec 9>>"$backup_lock"; assert_lock_file "$backup_lock" 'backup lock'; flock -x 9
    exec 8>>"$renewal_lock"; assert_lock_file "$renewal_lock" 'renewal lock'; flock -x 8
fi
export GFP_DEPLOYMENT_LOCKS_HELD=1

complete=0
cleanup() {
    local status=$? closure_failed=0
    trap - EXIT HUP INT TERM
    trap '' HUP INT TERM
    if [[ $complete -ne 1 ]]; then
        bash "$control_dir/scripts/Restore-CloseFrontends.sh" >/dev/null 2>&1 || closure_failed=1
        [[ $closure_failed -eq 0 ]] || { printf '%s\n' 'CRITICAL: restore failed and unpublished state could not be proven' >&2; status=1; }
    fi
    exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

bash "$control_dir/scripts/Restore-CloseFrontends.sh" >/dev/null
bash "$control_dir/scripts/Verify-BackupSet.sh" "$DEPLOY_TARGET" "$SET" >/dev/null
if [[ $(docker network ls --filter 'name=^go-file-platform_frontend$' --format '{{.Name}}') == go-file-platform_frontend ]]; then
    bash "$control_dir/scripts/Assert-Frontend-Network.sh" go-file-platform_frontend 172.30.10.0/28 172.30.10.1 >/dev/null
fi

compose=(docker compose --project-name go-file-platform --env-file "$ENV_FILE" -f "$DEPLOY_TARGET/compose.yml" -f "$DEPLOY_TARGET/compose.restore.yml" --profile operator-restore)
"${compose[@]}" config --quiet
"${compose[@]}" config --format json | python3 -I -c '
import json, sys
m = json.load(sys.stdin)
assert set(m["services"]) == {"app-data-init", "app", "mysql"}
assert all(service.get("ports") in (None, []) for service in m["services"].values())
app = m["services"]["app"]
assert set(app["networks"]) == {"database"}
' || fail 'restore Compose model is not unpublished and frontend-disconnected'

validate_resource_consumers() {
    local current_init current_mysql member consumers frontend_members service identity oneoff
    current_init=$("${compose[@]}" ps -aq app-data-init) || return 1
    current_mysql=$("${compose[@]}" ps -aq mysql) || return 1
    consumers=$(network_members_if_exists go-file-platform_database) || return 1
    while IFS= read -r member; do
        [[ -z $member ]] && continue
        [[ $member =~ ^[0-9a-f]{64}$ && $member == "$current_mysql" ]] || return 1
    done <<< "$consumers"
    frontend_members=$(network_members_if_exists go-file-platform_frontend) || return 1
    [[ -z $frontend_members ]] || return 1
    for spec in "$current_init|app-data-init" "$current_mysql|mysql"; do
        member=${spec%|*}; service=${spec#*|}
        [[ -z $member ]] && continue
        identity=$(docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}|{{index .Config.Labels "com.docker.compose.service"}}|{{index .Config.Labels "com.docker.compose.container-number"}}' "$member") || return 1
        oneoff=$(docker inspect --format '{{index .Config.Labels "com.docker.compose.oneoff"}}' "$member") || return 1
        [[ $identity == "go-file-platform|$service|1" && ${oneoff,,} == false ]] || return 1
    done
    consumers=$(docker ps --no-trunc -aq --filter volume=go-file-platform_app_data) || return 1
    while IFS= read -r member; do [[ -z $member || $member == "$current_init" ]] || return 1; done <<< "$consumers"
    consumers=$(docker ps --no-trunc -aq --filter volume=go-file-platform_mysql_data) || return 1
    while IFS= read -r member; do [[ -z $member || $member == "$current_mysql" ]] || return 1; done <<< "$consumers"
}

network_members_if_exists() {
    local name=$1 members names
    if members=$(docker network inspect --format '{{range $id, $_ := .Containers}}{{println $id}}{{end}}' "$name" 2>/dev/null); then
        printf '%s' "$members"
        return
    fi
    names=$(docker network ls --filter "name=^${name}$" --format '{{.Name}}') || return 1
    [[ -z $names ]] || return 1
}

validate_resource_consumers || fail 'unknown container consumes a restore network or restored data volume before MySQL startup'
bash "$control_dir/scripts/Assert-Managed-Networks.sh" optional optional >/dev/null
"${compose[@]}" up -d --force-recreate --wait mysql
mysql_container=$("${compose[@]}" ps -q mysql)
[[ $mysql_container =~ ^[0-9a-f]{64}$ && $(docker inspect --format '{{.State.Health.Status}}' "$mysql_container") == healthy ]] || fail 'restore MySQL is not healthy'
bash "$control_dir/scripts/Assert-Managed-Networks.sh" optional required >/dev/null
validate_resource_consumers || fail 'unknown container consumes a restore network or restored data volume before operator startup'
"${compose[@]}" run --rm --no-deps app operator restore-rebind "$3"
bash "$control_dir/scripts/Restore-CloseFrontends.sh" >/dev/null
validate_resource_consumers || fail 'restore isolation changed after operator completion'
[[ $(manifest_value transport_mode) == "$GFP_TRANSPORT_MODE" ]] || fail 'restore transport mode differs from backup evidence'

printf 'restore_retry=PASS\nmysql_container_id=%s\napp=stopped\npublished_ports=none\nfrontend_network_members=none\ntransport_mode=%s\n' \
    "$mysql_container" "$GFP_TRANSPORT_MODE"
complete=1
