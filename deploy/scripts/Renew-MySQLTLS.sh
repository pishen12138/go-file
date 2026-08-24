#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Renew-MySQLTLS.sh as root'
[[ $# -eq 1 ]] || fail 'usage: Renew-MySQLTLS.sh ENVIRONMENT_FILE'
for utility in bash pwsh realpath stat grep sed install chown chmod flock timeout; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] || fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset'
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH

deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
environment_input=$1
environment_lexical=$(realpath -m -s -- "$environment_input") || fail 'could not normalize the environment-file path'
environment_file=$(realpath -e -- "$environment_input") || fail 'environment file does not exist'
[[ $environment_lexical == "$environment_file" && -f $environment_file && ! -L $environment_file ]] ||
    fail 'environment file must be a canonical regular non-link file'
state=$(stat -Lc '%u:%a:%h:%F' -- "$environment_file") || fail 'could not inspect environment file'
IFS=: read -r uid mode links type <<< "$state"
[[ $uid == 0 && $links == 1 && $type == 'regular file' ]] || fail 'environment file must be root-owned without additional hard links'
(( (8#$mode & 0022) == 0 )) || fail 'environment file must not be group- or other-writable'

environment_value() {
    [[ $(grep -c "^$1=" "$environment_file" || true) -eq 1 ]] || fail "$1 must occur exactly once in environment file"
    sed -n "s/^$1=//p" "$environment_file"
}
secrets_dir=$(environment_value SECRETS_DIR)
mysql_tls_dir=$(environment_value MYSQL_TLS_DIR)
for directory in "$secrets_dir" "$mysql_tls_dir"; do
    [[ $directory = /* && $(realpath -m -s -- "$directory") == "$(realpath -e -- "$directory")" && -d $directory ]] ||
        fail 'operator paths must be canonical existing directories'
done
private_tls=$mysql_tls_dir/private
[[ -d $private_tls && ! -L $private_tls && $(stat -Lc '%u:%a:%F' -- "$private_tls") == '0:700:directory' ]] ||
    fail 'MySQL private TLS directory must be root-owned mode 0700'

lock_dir=/run/go-file-platform
[[ ! -L $lock_dir ]] || fail 'deployment lock directory must not be a link'
install -d -o root -g root -m 0700 -- "$lock_dir"
backup_lock=$lock_dir/backup.lock
[[ ! -L $backup_lock ]] || fail 'backup lock must not be a link'
exec 9>>"$backup_lock"
chown root:root "$backup_lock"; chmod 0600 "$backup_lock"
[[ $(stat -Lc '%u:%a:%h:%F' -- "$backup_lock") =~ ^0:600:1:regular(\ empty)?\ file$ ]] || fail 'backup lock is unsafe'
flock -x 9 || fail 'could not acquire backup lock'

complete=0
closed=0
cleanup() {
    local status=$? failed=0
    trap - EXIT HUP INT TERM
    trap '' HUP INT TERM
    if [[ $complete -ne 1 ]]; then
        bash "$deploy_dir/scripts/Restore-CloseFrontends.sh" >/dev/null 2>&1 || failed=1
        if [[ $failed -eq 0 ]]; then
            printf '%s\n' 'TLS renewal deployment failed; every project app is stopped and unpublished' >&2
        else
            printf '%s\n' 'CRITICAL: TLS renewal failed and fail-closed state could not be proven' >&2
            status=1
        fi
    fi
    exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

export GFP_BACKUP_LOCK_HELD=1
pwsh -NoProfile -File "$deploy_dir/scripts/Renew-MySQLServerCertificate.ps1" \
    -SecretsDirectory "$secrets_dir" -MySqlTlsDirectory "$mysql_tls_dir"
unset GFP_BACKUP_LOCK_HELD

renewal_lock=$private_tls/renewal.lock
[[ -f $renewal_lock && ! -L $renewal_lock ]] || fail 'renewal lock is unavailable after renewal'
exec 8>>"$renewal_lock"
[[ $(stat -Lc '%u:%a:%h:%F' -- "$renewal_lock") =~ ^0:600:1:regular(\ empty)?\ file$ ]] || fail 'renewal lock is unsafe'
flock -x 8 || fail 'could not reacquire renewal lock'
export GFP_DEPLOYMENT_LOCKS_HELD=1

bash "$deploy_dir/scripts/Restore-CloseFrontends.sh" >/dev/null
closed=1
bash "$deploy_dir/scripts/Compose-Local.sh" "$environment_file" up -d --no-deps --force-recreate --wait mysql
bash "$deploy_dir/scripts/Compose-Local.sh" "$environment_file" up -d --no-deps --force-recreate app
bash "$deploy_dir/scripts/Wait-AppReady.sh" "$environment_file" >/dev/null
closed=0
printf '%s\n' 'mysql_tls_renewal=PASS'
complete=1
