#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Compose-Local.sh as root'
[[ $# -ge 2 ]] || fail 'usage: Compose-Local.sh ENVIRONMENT_FILE COMPOSE_ARGUMENT...'
for utility in docker realpath stat grep sed dirname install chown chmod flock; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] ||
    fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset; Compose-Local.sh pins the local Docker socket'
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

environment_input=$1
shift
environment_lexical=$(realpath -m -s -- "$environment_input") || fail 'could not normalize the environment-file path'
environment_file=$(realpath -e -- "$environment_input") || fail 'environment file does not exist'
[[ $environment_lexical == "$environment_file" && -f $environment_file && ! -L $environment_file ]] ||
    fail 'environment file must be a canonical regular non-link file'
state=$(stat -Lc '%u:%a:%h:%F' -- "$environment_file") || fail 'could not inspect the environment file'
IFS=: read -r uid mode links type <<< "$state"
[[ $uid == 0 && $links == 1 && $type == 'regular file' ]] || fail 'environment file must be a root-owned regular file without hard links'
(( (8#$mode & 0022) == 0 )) || fail 'environment file must not be group- or other-writable'

deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
compose_file=$deploy_dir/compose.yml
[[ -f $compose_file && ! -L $compose_file ]] || fail 'compose file must be a regular non-link file'

environment_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" "$environment_file" || true)
    [[ $count -eq 1 ]] || fail "$name must occur exactly once in $environment_file"
    value=$(sed -n "s/^${name}=//p" "$environment_file")
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in $environment_file"
    printf '%s' "$value"
}

export APP_IMAGE CADDY_IMAGE GFP_ORIGIN SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR
APP_IMAGE=$(environment_value APP_IMAGE)
CADDY_IMAGE=$(environment_value CADDY_IMAGE)
GFP_ORIGIN=$(environment_value GFP_ORIGIN)
SECRETS_DIR=$(environment_value SECRETS_DIR)
MYSQL_TLS_DIR=$(environment_value MYSQL_TLS_DIR)
BACKUP_DIR=$(environment_value BACKUP_DIR)
image_pattern='^[^[:space:]]+@sha256:[0-9a-f]{64}$'
[[ $APP_IMAGE =~ $image_pattern && $CADDY_IMAGE =~ $image_pattern ]] || fail 'APP_IMAGE and CADDY_IMAGE must be immutable references'
[[ $GFP_ORIGIN =~ ^https://[a-z0-9.-]+$ ]] || fail 'GFP_ORIGIN must be a canonical HTTPS hostname origin'
[[ $SECRETS_DIR = /* && $MYSQL_TLS_DIR = /* && $BACKUP_DIR = /* ]] || fail 'operator paths must be absolute'

compose_command=$1
[[ $compose_command != -* ]] || fail 'the Compose command must be the first argument; command-leading global options are not allowed'
case $compose_command in
config|ps|logs) read_only_command=1 ;;
*) read_only_command=0 ;;
esac
if [[ $read_only_command -eq 0 ]]; then
    [[ $(realpath -m -s -- "$MYSQL_TLS_DIR") == "$(realpath -e -- "$MYSQL_TLS_DIR")" && -d $MYSQL_TLS_DIR ]] ||
        fail 'MYSQL_TLS_DIR must be a canonical existing directory for a state-changing command'
    private_tls=$MYSQL_TLS_DIR/private
    [[ -d $private_tls && ! -L $private_tls && $(stat -Lc '%u:%a:%F' -- "$private_tls") == '0:700:directory' ]] ||
        fail 'MySQL private TLS directory must be root-owned mode 0700'
    lock_dir=/run/go-file-platform
    [[ ! -L $lock_dir ]] || fail 'deployment lock directory must not be a link'
    install -d -o root -g root -m 0700 -- "$lock_dir"
    [[ $(stat -Lc '%u:%a:%F' -- "$lock_dir") == '0:700:directory' ]] ||
        fail 'deployment lock directory must be root-owned mode 0700'
    backup_lock=$lock_dir/backup.lock
    renewal_lock=$private_tls/renewal.lock
    if [[ ${GFP_DEPLOYMENT_LOCKS_HELD:-} == 1 ]]; then
        [[ -e /proc/$$/fd/9 && -e /proc/$$/fd/8 && $backup_lock -ef /proc/$$/fd/9 && $renewal_lock -ef /proc/$$/fd/8 ]] ||
            fail 'inherited deployment lock descriptors do not identify the required lock files'
        flock -n -x 9 || fail 'the inherited backup lock descriptor is not usable'
        flock -n -x 8 || fail 'the inherited renewal lock descriptor is not usable'
    else
        [[ ! -L $backup_lock && ! -L $renewal_lock ]] || fail 'deployment lock files must not be links'
        exec 9>>"$backup_lock"
        chown root:root -- "$backup_lock"
        chmod 0600 -- "$backup_lock"
        [[ $(stat -Lc '%u:%a:%h:%F' -- "$backup_lock") =~ ^0:600:1:regular(\ empty)?\ file$ ]] ||
            fail 'backup lock must be a root-owned mode 0600 regular file without additional hard links'
        flock -x 9 || fail 'could not acquire the backup lock'
        exec 8>>"$renewal_lock"
        chown root:root -- "$renewal_lock"
        chmod 0600 -- "$renewal_lock"
        [[ $(stat -Lc '%u:%a:%h:%F' -- "$renewal_lock") =~ ^0:600:1:regular(\ empty)?\ file$ ]] ||
            fail 'renewal lock must be a root-owned mode 0600 regular file without additional hard links'
        flock -x 8 || fail 'could not acquire the renewal lock'
    fi
fi
unset GFP_DEPLOYMENT_LOCKS_HELD GFP_BACKUP_LOCK_HELD

compose_version=$(docker compose version --short) || fail 'could not determine the Docker Compose version'
[[ $compose_version =~ ^v?([0-9]+)\. ]] || fail 'Docker Compose returned an invalid version'
(( BASH_REMATCH[1] >= 5 )) || fail 'Docker Compose 5 or newer is required'

exec "$docker_binary" --host unix:///var/run/docker.sock compose --project-name go-file-platform \
    --env-file "$environment_file" -f "$compose_file" "$@"
