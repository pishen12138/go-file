#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
if [[ ${GFP_DEV_ALLOW_UNSUPPORTED_HOST:-} == 1 ]]; then
    bash "$script_dir/Check-Deployment-Host.sh" --dev-bypass
else
    bash "$script_dir/Check-Deployment-Host.sh" --require-supported
fi
umask 077

[[ ${EUID} -eq 0 ]] || fail 'run With-Deployment-Locks.sh as root'
[[ $# -ge 2 ]] || fail 'usage: With-Deployment-Locks.sh ENVIRONMENT_FILE COMMAND [ARGUMENT...]'
for utility in realpath stat grep sed dirname install chown chmod flock; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] ||
    fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset'
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH

environment_input=$1
shift
environment_lexical=$(realpath -m -s -- "$environment_input") || fail 'could not normalize the environment-file path'
environment_file=$(realpath -e -- "$environment_input") || fail 'environment file does not exist'
[[ $environment_lexical == "$environment_file" && -f $environment_file && ! -L $environment_file ]] ||
    fail 'environment file must be a canonical regular non-link file'
state=$(stat -Lc '%u:%a:%h:%F' -- "$environment_file") || fail 'could not inspect the environment file'
IFS=: read -r uid mode links type <<< "$state"
[[ $uid == 0 && $links == 1 && $type == 'regular file' ]] ||
    fail 'environment file must be root-owned and have no additional hard links'
(( (8#$mode & 0022) == 0 )) || fail 'environment file must not be group- or other-writable'

count=$(grep -c '^MYSQL_TLS_DIR=' "$environment_file" || true)
[[ $count -eq 1 ]] || fail 'MYSQL_TLS_DIR must occur exactly once in the environment file'
mysql_tls_dir=$(sed -n 's/^MYSQL_TLS_DIR=//p' "$environment_file")
[[ $mysql_tls_dir = /* && $mysql_tls_dir != *$'\r'* ]] || fail 'MYSQL_TLS_DIR must be an absolute path'
[[ $(realpath -m -s -- "$mysql_tls_dir") == "$(realpath -e -- "$mysql_tls_dir")" && -d $mysql_tls_dir ]] ||
    fail 'MYSQL_TLS_DIR must be a canonical existing directory'
private_tls=$mysql_tls_dir/private
[[ -d $private_tls && ! -L $private_tls && $(stat -Lc '%u:%a:%F' -- "$private_tls") == '0:700:directory' ]] ||
    fail 'MySQL private TLS directory must be root-owned mode 0700'

lock_dir=/run/go-file-platform
[[ ! -L $lock_dir ]] || fail 'deployment lock directory must not be a link'
install -d -o root -g root -m 0700 -- "$lock_dir"
[[ $(realpath -m -s -- "$lock_dir") == "$(realpath -e -- "$lock_dir")" &&
    $(stat -Lc '%u:%a:%F' -- "$lock_dir") == '0:700:directory' ]] ||
    fail 'deployment lock directory must be canonical, root-owned, and mode 0700'

assert_lock_file() {
    local path=$1 label=$2 value file_uid file_mode file_links file_type
    [[ ! -L $path ]] || fail "$label must not be a link"
    chown root:root -- "$path"
    chmod 0600 -- "$path"
    value=$(stat -Lc '%u:%a:%h:%F' -- "$path") || fail "could not inspect $label"
    IFS=: read -r file_uid file_mode file_links file_type <<< "$value"
    [[ $file_uid == 0 && $file_mode == 600 && $file_links == 1 &&
        ( $file_type == 'regular file' || $file_type == 'regular empty file' ) ]] ||
        fail "$label must be a root-owned mode 0600 regular file without additional hard links"
}

backup_lock=$lock_dir/backup.lock
renewal_lock=$private_tls/renewal.lock
[[ ! -L $backup_lock && ! -L $renewal_lock ]] || fail 'deployment lock files must not be links'
exec 9>>"$backup_lock"
assert_lock_file "$backup_lock" 'backup lock'
flock -x 9 || fail 'could not acquire the backup lock'
exec 8>>"$renewal_lock"
assert_lock_file "$renewal_lock" 'renewal lock'
flock -x 8 || fail 'could not acquire the renewal lock'

# Restore and acceptance scripts reserve descriptors 9 and 8 for this order.
export GFP_DEPLOYMENT_LOCKS_HELD=1
exec "$@"
