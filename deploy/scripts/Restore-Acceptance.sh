#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Restore-Acceptance.sh as root'
for utility in bash docker stat timeout dirname; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
docker_selector_inherited=0
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] || docker_selector_inherited=1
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

deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
early_cleanup() {
    local status=$? closure_failed=0
    trap - EXIT HUP INT TERM
    trap '' HUP INT TERM
    set +e
    bash "$deploy_dir/scripts/Restore-CloseFrontends.sh" || closure_failed=1
    if [[ $closure_failed -eq 0 ]]; then
        printf '%s\n' 'restore acceptance input validation failed; every project app and Caddy container is proven stopped' >&2
    else
        printf '%s\n' 'CRITICAL: restore acceptance input validation failed and frontend closure could not be proven' >&2
        status=1
    fi
    exit "$status"
}
trap early_cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

[[ $docker_selector_inherited -eq 0 ]] ||
    fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset; restore acceptance pins the local Docker socket'
if [[ $# -lt 9 || $# -gt 10 ]]; then
    fail 'usage: Restore-Acceptance.sh ENVIRONMENT_FILE PASSWORD_FILE HISTORICAL_RESOURCE_ID HISTORICAL_SHA256 OLD_SESSION_FILE OLD_CSRF_FILE OLD_TOKEN_FILE OLD_SHARE_URL_FILE BACKUP_SET [USERNAME]'
fi
for utility in realpath grep sed awk sha256sum python3 mktemp rm chmod sort find wc flock install chown tar cmp; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
for protected_input in "$1" "$2" "$5" "$6" "$7" "$8" "$9"; do
    [[ $(realpath -m -s -- "$protected_input") == "$(realpath -e -- "$protected_input")" ]] ||
        fail 'protected input paths must be canonical and contain no links'
done

environment_file=$(realpath -e -- "$1")
password_file=$(realpath -e -- "$2")
historical_resource_id=$3
historical_sha256=$4
old_session_file=$(realpath -e -- "$5")
old_csrf_file=$(realpath -e -- "$6")
old_token_file=$(realpath -e -- "$7")
old_share_url_file=$(realpath -e -- "$8")
backup_set=$(realpath -e -- "$9")
username=${10:-admin}
compose_file=$deploy_dir/compose.yml
restore_file=$deploy_dir/compose.restore.yml

[[ $(realpath -m -s -- "$1") == "$environment_file" ]] || fail 'environment-file paths must not contain links'
[[ $historical_resource_id =~ ^[1-9][0-9]*$ ]] || fail 'historical resource ID must be a positive integer'
[[ $historical_sha256 =~ ^[0-9a-f]{64}$ ]] || fail 'historical SHA-256 is invalid'
python3 - "$username" <<'PY' || fail 'username is invalid'
import sys
import unicodedata

value = sys.argv[1]
valid = bool(value) and len(value.encode("utf-8")) <= 191 and value.strip() == value
valid = valid and not any(unicodedata.category(character) == "Cc" for character in value)
raise SystemExit(0 if valid else 1)
PY
[[ -f $compose_file && ! -L $compose_file && -f $restore_file && ! -L $restore_file ]] ||
    fail 'restore Compose files must be regular non-link files'
[[ -d $backup_set && ! -L $backup_set && $(stat -Lc '%u:%a:%F' -- "$backup_set") == '0:700:directory' ]] ||
    fail 'backup set must be a canonical root-owned mode 0700 directory'

assert_secret_file() {
    local path=$1 label=$2 state uid mode links type
    [[ ! -L $path ]] || fail "$label must not be a link"
    state=$(stat -Lc '%u:%a:%h:%F' -- "$path")
    IFS=: read -r uid mode links type <<< "$state"
    [[ $uid == 0 && ( $type == 'regular file' || $type == 'regular empty file' ) ]] ||
        fail "$label must be a root-owned regular file"
    [[ $links == 1 ]] || fail "$label must not have additional hard links"
    (( (8#$mode & 0077) == 0 )) || fail "$label must not be accessible by group or other"
}
for spec in \
    "$environment_file:environment file" \
    "$password_file:password file" \
    "$old_session_file:old session file" \
    "$old_csrf_file:old CSRF file" \
    "$old_token_file:old API token file" \
    "$old_share_url_file:old share URL file"; do
    assert_secret_file "${spec%%:*}" "${spec#*:}"
done

expected_members='mysql.sql
app-data.tar
caddy-data.tar
caddy-config.tar
secrets.tar
mysql-tls.tar
deploy-config.tar
images.txt
bind-files.txt'
assert_secret_file "$backup_set/SHA256SUMS" 'backup checksum manifest'
actual_members=$(awk '{name=$2; sub(/^\*/, "", name); print name}' "$backup_set/SHA256SUMS")
[[ $actual_members == "$expected_members" ]] || fail 'backup checksum member list is not exact'
expected_set_files=$(printf '%s\nSHA256SUMS\n' "$expected_members" | sort)
actual_set_files=$(find "$backup_set" -mindepth 1 -maxdepth 1 -printf '%f\n' | sort)
[[ $actual_set_files == "$expected_set_files" ]] || fail 'backup set member list is not exact'
for member in $expected_set_files; do
    assert_secret_file "$backup_set/$member" "backup member $member"
done
(cd -- "$backup_set" && sha256sum --strict -c SHA256SUMS >/dev/null) || fail 'backup-set checksum verification failed'

manifest_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" "$backup_set/images.txt" || true)
    [[ $count -eq 1 ]] || fail "$name is missing or ambiguous in images.txt"
    value=$(sed -n "s/^${name}=//p" "$backup_set/images.txt")
    [[ -n $value ]] || fail "$name is empty in images.txt"
    printf '%s' "$value"
}

assert_exact_archive_tree() {
    local root=$1 archive=$2
    shift 2
    python3 - "$root" "$archive" "$@" <<'PY' || fail "installed tree has extra, missing, or invalid entries: $root"
import os
import pathlib
import stat
import sys
import tarfile

root, archive, *allowed = sys.argv[1:]
expected = {}
with tarfile.open(archive, "r:") as value:
    for member in value.getmembers():
        name = member.name
        while name.startswith("./"):
            name = name[2:]
        name = name.rstrip("/")
        if name in ("", "."):
            continue
        path = pathlib.PurePosixPath(name)
        if path.is_absolute() or ".." in path.parts or name in expected:
            raise SystemExit(1)
        if member.isfile():
            expected[name] = "file"
        elif member.isdir():
            expected[name] = "directory"
        else:
            raise SystemExit(1)

actual = {}
for directory, directories, files in os.walk(root, topdown=True, followlinks=False):
    for name in directories:
        path = os.path.join(directory, name)
        if not stat.S_ISDIR(os.lstat(path).st_mode):
            raise SystemExit(1)
        actual[os.path.relpath(path, root).replace(os.sep, "/")] = "directory"
    for name in files:
        path = os.path.join(directory, name)
        state = os.lstat(path)
        if not stat.S_ISREG(state.st_mode) or state.st_nlink != 1:
            raise SystemExit(1)
        actual[os.path.relpath(path, root).replace(os.sep, "/")] = "file"

for name in allowed:
    if actual.pop(name, None) != "file" or name in expected:
        raise SystemExit(1)
raise SystemExit(0 if actual == expected else 1)
PY
}

deployment_tree_digest() {
    local root=$1 excluded=${2:-} output digest path path_digest
    output=$(
        cd -- "$root"
        find . -mindepth 1 -printf '%p\0' | sort -z | while IFS= read -r -d '' path; do
            if [[ -n $excluded && $path == "./$excluded" ]]; then
                continue
            fi
            if [[ -f $path && ! -L $path ]]; then
                printf 'file\0%s\0%s\0' "$path" "$(stat -Lc '%u:%g:%a:%s' -- "$path")"
                path_digest=$(sha256sum -- "$path") || exit 1
                path_digest=${path_digest%% *}
                [[ $path_digest =~ ^[0-9a-f]{64}$ ]] || exit 1
                printf '%s\0' "$path_digest"
            elif [[ -d $path && ! -L $path ]]; then
                printf 'directory\0%s\0%s\0' "$path" "$(stat -Lc '%u:%g:%a' -- "$path")"
            else
                exit 1
            fi
        done | sha256sum
    ) || fail 'could not calculate the installed deployment-tree digest'
    digest=${output%% *}
    [[ $digest =~ ^[0-9a-f]{64}$ ]] || fail 'installed deployment-tree digest is invalid'
    printf '%s' "$digest"
}
[[ $(manifest_value manifest_version) == 3 && $(wc -l < "$backup_set/images.txt") -eq 22 ]] ||
    fail 'backup manifest version 3 with the exact key set is required'
expected_manifest_keys='app_config_hash
app_container_id
app_data_volume
app_image_id
app_image_ref
app_was_running
caddy_config_hash
caddy_config_volume
caddy_container_id
caddy_data_volume
caddy_image_id
caddy_image_ref
caddy_was_running
data_helper_image_id
data_helper_image_ref
deployment_tree_digest
manifest_version
mysql_config_hash
mysql_container_id
mysql_image_id
mysql_image_ref
mysql_was_running'
[[ $(sed 's/=.*//' "$backup_set/images.txt" | sort) == "$expected_manifest_keys" ]] || fail 'backup image manifest key set is not exact'
for service in app caddy mysql; do
    [[ $(manifest_value "${service}_container_id") =~ ^[0-9a-f]{64}$ ]] || fail "recorded $service container ID is invalid"
    [[ $(manifest_value "${service}_config_hash") =~ ^[0-9a-f]{64}$ ]] || fail "recorded $service config hash is invalid"
done
for service in app caddy; do
    [[ $(manifest_value "${service}_was_running") =~ ^(true|false)$ ]] || fail "recorded $service running state is invalid"
done
[[ $(manifest_value mysql_was_running) == true ]] || fail 'recorded MySQL running state must be true'
[[ $(manifest_value app_data_volume) == go-file-platform_app_data ]] || fail 'recorded app volume is invalid'
[[ $(manifest_value caddy_data_volume) == go-file-platform_caddy_data ]] || fail 'recorded Caddy data volume is invalid'
[[ $(manifest_value caddy_config_volume) == go-file-platform_caddy_config ]] || fail 'recorded Caddy config volume is invalid'
deployment_digest=$(manifest_value deployment_tree_digest)
[[ $deployment_digest =~ ^[0-9a-f]{64}$ ]] || fail 'recorded deployment-tree digest is invalid'

expected_bind_keys='app:/run/mysql-ca/ca.pem
app:/run/secrets/gfp/audit_hmac_key
app:/run/secrets/gfp/csrf_hmac_key
app:/run/secrets/gfp/mysql_dsn
app:/run/secrets/gfp/session_hmac_key
app:/run/secrets/gfp/share_hmac_key
app:/run/secrets/gfp/token_hmac_key
caddy:/etc/caddy/Caddyfile
mysql:/docker-entrypoint-initdb.d/10-gfp-app.sql
mysql:/etc/mysql/conf.d/gfp.cnf
mysql:/etc/mysql/gfp-ca.pem
mysql:/etc/mysql/gfp-server-cert.pem
mysql:/etc/mysql/gfp-server-key.pem
mysql:/etc/mysql/gfp-startup.sql
mysql:/run/secrets/mysql_app_password
mysql:/run/secrets/mysql_health.cnf
mysql:/run/secrets/mysql_root_password'
[[ $(wc -l < "$backup_set/bind-files.txt") -eq 17 ]] || fail 'backup bind-file manifest has the wrong length'
awk 'NF != 2 || $2 !~ /^sha256:[0-9a-f]{64}$/ { exit 1 }' "$backup_set/bind-files.txt" ||
    fail 'backup bind-file manifest is malformed'
[[ $(awk '{ print $1 }' "$backup_set/bind-files.txt" | sort) == "$expected_bind_keys" ]] ||
    fail 'backup bind-file manifest key set is not exact'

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
origin_host=${GFP_ORIGIN#https://}
[[ $GFP_ORIGIN == "https://$origin_host" && $origin_host =~ ^[a-z0-9.-]+$ ]] ||
    fail 'GFP_ORIGIN must be a canonical HTTPS hostname origin'
for directory in "$SECRETS_DIR" "$MYSQL_TLS_DIR" "$BACKUP_DIR"; do
    [[ $directory = /* && $(realpath -m -s -- "$directory") == "$(realpath -e -- "$directory")" && -d $directory ]] ||
        fail 'operator paths must be canonical existing directories'
done

[[ ! -L /run/go-file-platform ]] || fail 'restore lock directory must not be a link'
install -d -o root -g root -m 0700 -- /run/go-file-platform
[[ $(stat -Lc '%u:%a:%F' -- /run/go-file-platform) == '0:700:directory' ]] || fail 'restore lock directory must be root-owned mode 0700'
backup_lock=/run/go-file-platform/backup.lock
[[ ! -L $backup_lock ]] || fail 'backup lock must not be a link'
renewal_lock=$MYSQL_TLS_DIR/private/renewal.lock
[[ -f $renewal_lock && ! -L $renewal_lock ]] || fail 'installed renewal lock is unavailable'
if [[ ${GFP_DEPLOYMENT_LOCKS_HELD:-} == 1 ]]; then
    [[ -e /proc/$$/fd/9 && -e /proc/$$/fd/8 && $backup_lock -ef /proc/$$/fd/9 && $renewal_lock -ef /proc/$$/fd/8 ]] ||
        fail 'inherited deployment lock descriptors do not identify the required lock files'
    flock -n -x 9 || fail 'the inherited backup lock descriptor is not usable'
    flock -n -x 8 || fail 'the inherited renewal lock descriptor is not usable'
else
    exec 9>>"$backup_lock"
    chown root:root -- "$backup_lock"
    chmod 0600 -- "$backup_lock"
    assert_secret_file "$backup_lock" 'backup lock'
    flock -x 9 || fail 'could not acquire the backup lock'
    exec 8>>"$renewal_lock"
    chown root:root -- "$renewal_lock"
    chmod 0600 -- "$renewal_lock"
    assert_secret_file "$renewal_lock" 'renewal lock'
    flock -x 8 || fail 'could not acquire the renewal lock'
fi
unset GFP_DEPLOYMENT_LOCKS_HELD
[[ $environment_file == "$deploy_dir/environment.env" ]] || fail 'acceptance must use the restored same-set environment file'
assert_exact_archive_tree "$deploy_dir" "$backup_set/deploy-config.tar"
assert_exact_archive_tree "$SECRETS_DIR" "$backup_set/secrets.tar"
assert_exact_archive_tree "$MYSQL_TLS_DIR" "$backup_set/mysql-tls.tar" private/renewal.lock
tar --numeric-owner -C "$deploy_dir" --compare -f "$backup_set/deploy-config.tar" || fail 'installed deployment files differ from the backup'
tar --numeric-owner -C "$SECRETS_DIR" --compare -f "$backup_set/secrets.tar" || fail 'installed secrets differ from the backup'
tar --numeric-owner -C "$MYSQL_TLS_DIR" --compare -f "$backup_set/mysql-tls.tar" || fail 'installed MySQL TLS files differ from the backup'
[[ $(deployment_tree_digest "$deploy_dir" environment.env) == "$deployment_digest" ]] ||
    fail 'installed deployment tree differs from the backup manifest'

if ! credential_output=$(python3 - "$old_session_file" "$old_csrf_file" "$old_token_file" "$old_share_url_file" "$GFP_ORIGIN" <<'PY'
import base64
import pathlib
import sys

def text(path):
    raw = pathlib.Path(path).read_bytes()
    try:
        return raw.decode("ascii")
    except UnicodeDecodeError:
        raise SystemExit(1)

def canonical(value, decoded_length):
    try:
        decoded = base64.b64decode(value + "=" * (-len(value) % 4), altchars=b"-_", validate=True)
    except Exception:
        return False
    return len(decoded) == decoded_length and base64.urlsafe_b64encode(decoded).rstrip(b"=").decode("ascii") == value

def paired(value, prefix):
    if not value.startswith(prefix) or len(value) != len(prefix) + 22 + 1 + 43:
        return False
    encoded = value[len(prefix):]
    return encoded[22:23] == "_" and canonical(encoded[:22], 16) and canonical(encoded[23:], 32)

session, csrf, token, share_url, origin = [text(path) for path in sys.argv[1:5]] + [sys.argv[5]]
share_prefix = origin + "/s/gfs_v1_"
if not paired(session, "gfs_v1_") or not canonical(csrf, 32) or not paired(token, "gfp_v1_"):
    raise SystemExit(1)
if not share_url.startswith(share_prefix) or len(share_url) != len(share_prefix) + 43 or not canonical(share_url[len(share_prefix):], 32):
    raise SystemExit(1)
print(session)
print(csrf)
print(token)
print(share_url)
PY
); then
    fail 'old Session, CSRF, API Token, or Share URL is not in the exact canonical application format'
fi
mapfile -t old_credentials <<< "$credential_output"
[[ ${#old_credentials[@]} -eq 4 ]] || fail 'old credential validation returned an invalid result'
old_session=${old_credentials[0]}
old_csrf=${old_credentials[1]}
old_token=${old_credentials[2]}
old_share_url=${old_credentials[3]}

compose_base=(docker compose --project-name go-file-platform --env-file "$environment_file" -f "$compose_file")
compose=("${compose_base[@]}" -f "$restore_file")
accepted=0
work=
remote=
app_container=
caddy_container=
mysql_container=
share_id=
share_url=
share_active=0
upload_id=
upload_active=0
session_active=0
mutation_untracked=0
frontend_ids=()

curl_common=(curl --disable --noproxy '*' --silent --show-error --max-redirs 0 --max-time 120 \
    --resolve "$origin_host:443:127.0.0.1")

cleanup_code() {
    local code
    code=$(timeout -k 5 135 "$docker_binary" --host unix:///var/run/docker.sock \
        exec "$caddy_container" "${curl_common[@]}" --output /dev/null --write-out '%{http_code}' "$@") || return 1
    printf '%s' "$code"
}

cleanup_acceptance_objects() {
    local status=0 code
    [[ $mutation_untracked -eq 0 ]] || {
        printf '%s\n' 'an acceptance mutation may have succeeded without a tracked ID' >&2
        status=1
    }
    if [[ $session_active -eq 1 && $share_active -eq 1 && $share_id =~ ^[1-9][0-9]*$ ]]; then
        code=$(cleanup_code -X DELETE -b "$remote/cookies" --config "$remote/csrf.cfg" \
            -H "Origin: $GFP_ORIGIN" -H 'Sec-Fetch-Site: same-origin' "$GFP_ORIGIN/shares/$share_id") || code=
        if [[ $code == 204 || $code == 404 ]]; then
            share_active=0
        else
            printf '%s\n' "could not prove acceptance Share $share_id revoked" >&2
            status=1
        fi
    fi
    if [[ $session_active -eq 1 && $upload_active -eq 1 && $upload_id =~ ^[1-9][0-9]*$ ]]; then
        code=$(cleanup_code -X DELETE -b "$remote/cookies" --config "$remote/csrf.cfg" \
            -H "Origin: $GFP_ORIGIN" -H 'Sec-Fetch-Site: same-origin' "$GFP_ORIGIN/resources/$upload_id") || code=
        if [[ $code == 204 || $code == 404 ]]; then
            upload_active=0
        else
            printf '%s\n' "could not prove acceptance Resource $upload_id deleted" >&2
            status=1
        fi
    fi
    if [[ $session_active -eq 1 ]]; then
        code=$(cleanup_code -X POST -b "$remote/cookies" --config "$remote/csrf.cfg" \
            -H "Origin: $GFP_ORIGIN" -H 'Sec-Fetch-Site: same-origin' "$GFP_ORIGIN/auth/logout") || code=
        if [[ $code == 204 || $code == 401 ]]; then
            session_active=0
        else
            printf '%s\n' 'could not prove the acceptance Session logged out' >&2
            status=1
        fi
    fi
    [[ $share_active -eq 0 && $upload_active -eq 0 && $session_active -eq 0 ]] || status=1
    return "$status"
}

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
    [[ -z $app_container ]] || add_frontend_id "$app_container" || return 1
    [[ -z $caddy_container ]] || add_frontend_id "$caddy_container" || return 1
    for service in caddy app; do
        output=$(docker ps --no-trunc -aq \
            --filter label=com.docker.compose.project=go-file-platform \
            --filter "label=com.docker.compose.service=$service") || return 1
        while IFS= read -r container; do
            [[ -z $container ]] || add_frontend_id "$container" || return 1
        done <<< "$output"
    done
}

close_restore_frontends() {
    local pass container running output status=1
    for pass in 1 2 3; do
        collect_frontend_ids || continue
        status=0
        for container in "${frontend_ids[@]}"; do
            running=$(docker inspect --format '{{.State.Running}}' "$container" 2>/dev/null) || {
                printf '%s\n' "could not re-inspect captured frontend container $container" >&2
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

cleanup() {
    local status=$? cleanup_failed=0
    trap - EXIT HUP INT TERM
    trap '' HUP INT TERM
    set +e
    if [[ $accepted -ne 1 ]]; then
        cleanup_acceptance_objects || cleanup_failed=1
    fi
    if [[ -n $caddy_container && -n $remote ]]; then
        timeout -k 5 15 "$docker_binary" --host unix:///var/run/docker.sock \
            exec "$caddy_container" rm -rf -- "$remote" >/dev/null 2>&1 || cleanup_failed=1
    fi
    if [[ $work == /root/gfp-restore-acceptance.* ]]; then
        rm -rf -- "$work" || cleanup_failed=1
    fi
    if [[ $cleanup_failed -ne 0 ]]; then
        accepted=0
    fi
    if [[ $accepted -ne 1 ]]; then
        if close_restore_frontends; then
            printf '%s\n' 'restore acceptance failed; every captured/current project app and Caddy container is proven stopped' >&2
        else
            printf '%s\n' 'CRITICAL: restore acceptance failed and frontend closure could not be proven' >&2
            cleanup_failed=1
        fi
    fi
    if [[ $status -eq 0 && $cleanup_failed -ne 0 ]]; then
        status=1
    fi
    exit "$status"
}
trap - EXIT HUP INT TERM
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

"${compose[@]}" config --quiet
if ! compose_version=$(docker compose version --short); then
    fail 'could not determine the Docker Compose version'
fi
[[ $compose_version =~ ^v?([0-9]+)\. ]] || fail 'Docker Compose returned an invalid version'
(( BASH_REMATCH[1] >= 5 )) || fail 'Docker Compose 5 or newer is required for the restore override'
"${compose[@]}" config --format json | python3 -c \
    'import json,sys; services=json.load(sys.stdin)["services"]; raise SystemExit(0 if all(service.get("ports") in (None, []) for service in services.values()) else 1)' ||
    fail 'restore Compose model publishes a service port'
base_hashes=$("${compose_base[@]}" config --hash '*') || fail 'could not calculate the base Compose service hashes'
base_hash_for() {
    local service=$1 count value
    count=$(awk -v service="$service" '$1 == service { count++ } END { print count + 0 }' <<< "$base_hashes")
    [[ $count -eq 1 ]] || fail "base Compose hash for $service is missing or ambiguous"
    value=$(awk -v service="$service" '$1 == service { print $2 }' <<< "$base_hashes")
    [[ $value =~ ^[0-9a-f]{64}$ ]] || fail "base Compose hash for $service is invalid"
    printf '%s' "$value"
}
for service in app caddy mysql; do
    [[ $(base_hash_for "$service") == "$(manifest_value "${service}_config_hash")" ]] || fail "$service base Compose configuration differs from the backup"
done
APP_REF=$(manifest_value app_image_ref)
CADDY_REF=$(manifest_value caddy_image_ref)
MYSQL_REF=$(manifest_value mysql_image_ref)
HELPER_REF=$(manifest_value data_helper_image_ref)
APP_ID=$(manifest_value app_image_id)
CADDY_ID=$(manifest_value caddy_image_id)
MYSQL_ID=$(manifest_value mysql_image_id)
HELPER_ID=$(manifest_value data_helper_image_id)
[[ $APP_REF == "$APP_IMAGE" && $CADDY_REF == "$CADDY_IMAGE" ]] || fail 'current environment image pins differ from the backup'
configured_images=$("${compose_base[@]}" config --images | sort) || fail 'could not inspect configured images'
expected_images=$(printf '%s\n' "$APP_REF" "$CADDY_REF" "$MYSQL_REF" "$HELPER_REF" | sort)
[[ $configured_images == "$expected_images" ]] || fail 'current Compose model does not use the complete backed-up image set'
for spec in "$APP_REF|$APP_ID" "$CADDY_REF|$CADDY_ID" "$MYSQL_REF|$MYSQL_ID" "$HELPER_REF|$HELPER_ID"; do
    ref=${spec%|*}
    id=${spec#*|}
    [[ $ref =~ ^[^[:space:]]+@sha256:[0-9a-f]{64}$ && $id =~ ^sha256:[0-9a-f]{64}$ ]] || fail 'backup image identity is invalid'
    [[ $(docker image inspect --format '{{.Id}}' "$ref") == "$id" ]] || fail "local image ID differs from the backup: $ref"
done
if ! compose_hashes=$("${compose[@]}" config --hash '*'); then
    fail 'could not calculate the restore Compose service hashes'
fi
awk 'NF != 2 || $2 !~ /^[0-9a-f]{64}$/ { exit 1 }' <<< "$compose_hashes" ||
    fail 'restore Compose service hash output is malformed'
[[ $(awk '{ print $1 }' <<< "$compose_hashes" | sort) == $'app\napp-data-init\ncaddy\nmysql' ]] ||
    fail 'restore Compose service hash output is malformed or incomplete'

compose_hash_for() {
    local service=$1 count value
    count=$(awk -v service="$service" '$1 == service { count++ } END { print count + 0 }' <<< "$compose_hashes")
    [[ $count -eq 1 ]] || fail "restore Compose hash for $service is missing or ambiguous"
    value=$(awk -v service="$service" '$1 == service { print $2 }' <<< "$compose_hashes")
    [[ $value =~ ^[0-9a-f]{64}$ ]] || fail "restore Compose hash for $service is invalid"
    printf '%s' "$value"
}

bind_digest_for() {
    local key=$1 count value
    count=$(awk -v key="$key" '$1 == key { count++ } END { print count + 0 }' "$backup_set/bind-files.txt")
    [[ $count -eq 1 ]] || fail "backup bind digest is missing or ambiguous: $key"
    value=$(awk -v key="$key" '$1 == key { print $2 }' "$backup_set/bind-files.txt")
    value=${value#sha256:}
    [[ $value =~ ^[0-9a-f]{64}$ ]] || fail "backup bind digest is invalid: $key"
    printf '%s' "$value"
}

assert_bind_destinations() {
    local container=$1 service=$2 expected=$3 actual
    actual=$(docker inspect --format '{{range .Mounts}}{{if eq .Type "bind"}}{{println .Destination}}{{end}}{{end}}' "$container" | sed '/^$/d' | sort) ||
        fail "could not inspect $service bind destinations"
    [[ $actual == "$expected" ]] || fail "$service bind destinations are not exact"
}

assert_bind_file() {
    local service=$1 container=$2 source=$3 destination=$4 key source_value read_write output digest
    [[ -f $source && ! -L $source ]] || fail "$service bind source is not a regular non-link file: $source"
    source_value=$(docker inspect --format "{{range .Mounts}}{{if and (eq .Type \"bind\") (eq .Destination \"${destination}\")}}{{println .Source}}{{end}}{{end}}" "$container") ||
        fail "could not inspect $service bind source at $destination"
    [[ $source_value == "$source" ]] || fail "$service bind source differs at $destination"
    read_write=$(docker inspect --format "{{range .Mounts}}{{if and (eq .Type \"bind\") (eq .Destination \"${destination}\")}}{{println .RW}}{{end}}{{end}}" "$container") ||
        fail "could not inspect $service bind access at $destination"
    [[ $read_write == false ]] || fail "$service bind is not read-only at $destination"
    output=$(sha256sum -- "$source") || fail "could not hash $service bind source at $destination"
    digest=${output%% *}
    [[ $digest == "$(bind_digest_for "$key")" ]] || fail "$service host bind differs from the backup at $destination"
    output=$(docker cp "$container:$destination" - | tar -xOf - | sha256sum) ||
        fail "could not hash $service mounted bind at $destination"
    [[ ${output%% *} == "$digest" ]] || fail "$service mounted bind is stale or altered at $destination"
}

assert_all_bind_files() {
    assert_bind_destinations "$app_container" app $'/run/mysql-ca/ca.pem\n/run/secrets/gfp/audit_hmac_key\n/run/secrets/gfp/csrf_hmac_key\n/run/secrets/gfp/mysql_dsn\n/run/secrets/gfp/session_hmac_key\n/run/secrets/gfp/share_hmac_key\n/run/secrets/gfp/token_hmac_key'
    assert_bind_destinations "$mysql_container" mysql $'/docker-entrypoint-initdb.d/10-gfp-app.sql\n/etc/mysql/conf.d/gfp.cnf\n/etc/mysql/gfp-ca.pem\n/etc/mysql/gfp-server-cert.pem\n/etc/mysql/gfp-server-key.pem\n/etc/mysql/gfp-startup.sql\n/run/secrets/mysql_app_password\n/run/secrets/mysql_health.cnf\n/run/secrets/mysql_root_password'
    assert_bind_destinations "$caddy_container" caddy '/etc/caddy/Caddyfile'

    assert_bind_file app "$app_container" "$SECRETS_DIR/mysql_dsn" /run/secrets/gfp/mysql_dsn app:/run/secrets/gfp/mysql_dsn
    assert_bind_file app "$app_container" "$SECRETS_DIR/session_hmac_key" /run/secrets/gfp/session_hmac_key app:/run/secrets/gfp/session_hmac_key
    assert_bind_file app "$app_container" "$SECRETS_DIR/token_hmac_key" /run/secrets/gfp/token_hmac_key app:/run/secrets/gfp/token_hmac_key
    assert_bind_file app "$app_container" "$SECRETS_DIR/audit_hmac_key" /run/secrets/gfp/audit_hmac_key app:/run/secrets/gfp/audit_hmac_key
    assert_bind_file app "$app_container" "$SECRETS_DIR/csrf_hmac_key" /run/secrets/gfp/csrf_hmac_key app:/run/secrets/gfp/csrf_hmac_key
    assert_bind_file app "$app_container" "$SECRETS_DIR/share_hmac_key" /run/secrets/gfp/share_hmac_key app:/run/secrets/gfp/share_hmac_key
    assert_bind_file app "$app_container" "$MYSQL_TLS_DIR/ca.pem" /run/mysql-ca/ca.pem app:/run/mysql-ca/ca.pem

    assert_bind_file mysql "$mysql_container" "$deploy_dir/mysql/mysql.cnf" /etc/mysql/conf.d/gfp.cnf mysql:/etc/mysql/conf.d/gfp.cnf
    assert_bind_file mysql "$mysql_container" "$deploy_dir/mysql/init/10-gfp-app.sql" /docker-entrypoint-initdb.d/10-gfp-app.sql mysql:/docker-entrypoint-initdb.d/10-gfp-app.sql
    assert_bind_file mysql "$mysql_container" "$deploy_dir/mysql/startup/10-gfp-guard.sql" /etc/mysql/gfp-startup.sql mysql:/etc/mysql/gfp-startup.sql
    assert_bind_file mysql "$mysql_container" "$SECRETS_DIR/mysql_root_password" /run/secrets/mysql_root_password mysql:/run/secrets/mysql_root_password
    assert_bind_file mysql "$mysql_container" "$SECRETS_DIR/mysql_app_password" /run/secrets/mysql_app_password mysql:/run/secrets/mysql_app_password
    assert_bind_file mysql "$mysql_container" "$SECRETS_DIR/mysql_health.cnf" /run/secrets/mysql_health.cnf mysql:/run/secrets/mysql_health.cnf
    assert_bind_file mysql "$mysql_container" "$MYSQL_TLS_DIR/ca.pem" /etc/mysql/gfp-ca.pem mysql:/etc/mysql/gfp-ca.pem
    assert_bind_file mysql "$mysql_container" "$MYSQL_TLS_DIR/server-cert.pem" /etc/mysql/gfp-server-cert.pem mysql:/etc/mysql/gfp-server-cert.pem
    assert_bind_file mysql "$mysql_container" "$MYSQL_TLS_DIR/server-key.pem" /etc/mysql/gfp-server-key.pem mysql:/etc/mysql/gfp-server-key.pem

    assert_bind_file caddy "$caddy_container" "$deploy_dir/Caddyfile" /etc/caddy/Caddyfile caddy:/etc/caddy/Caddyfile
}

assert_exact_runtime_topology() {
    local actual expected network volume
    actual=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform | sort) ||
        fail 'could not enumerate project containers'
    expected=$(printf '%s\n' "$init_container" "$app_container" "$caddy_container" "$mysql_container" | sort)
    [[ $actual == "$expected" ]] || fail 'project container set is not exact'
    for network in database edge proxy; do
        actual=$(docker network inspect --format '{{range $id, $_ := .Containers}}{{println $id}}{{end}}' "go-file-platform_$network" | sort) ||
            fail "could not inspect $network network members"
        case $network in
        database) expected=$(printf '%s\n' "$app_container" "$mysql_container" | sort) ;;
        edge) expected=$caddy_container ;;
        proxy) expected=$(printf '%s\n' "$app_container" "$caddy_container" | sort) ;;
        esac
        [[ $actual == "$expected" ]] || fail "$network network membership is not exact"
    done
    for volume in app_data mysql_data caddy_data caddy_config; do
        actual=$(docker ps --no-trunc -aq --filter "volume=go-file-platform_$volume" | sort) ||
            fail "could not enumerate $volume consumers"
        case $volume in
        app_data) expected=$(printf '%s\n' "$init_container" "$app_container" | sort) ;;
        mysql_data) expected=$mysql_container ;;
        caddy_data|caddy_config) expected=$caddy_container ;;
        esac
        [[ $actual == "$expected" ]] || fail "$volume volume consumers are not exact"
    done
    [[ $(docker inspect --format '{{(index .NetworkSettings.Networks "go-file-platform_database").IPAddress}}|{{(index .NetworkSettings.Networks "go-file-platform_proxy").IPAddress}}' "$app_container") == '172.30.20.2|172.30.10.3' ]] ||
        fail 'app network addresses differ from the restore topology'
    [[ $(docker inspect --format '{{(index .NetworkSettings.Networks "go-file-platform_edge").IPAddress}}|{{(index .NetworkSettings.Networks "go-file-platform_proxy").IPAddress}}' "$caddy_container") == '172.30.30.2|172.30.10.2' ]] ||
        fail 'Caddy network addresses differ from the restore topology'
    [[ $(docker inspect --format '{{(index .NetworkSettings.Networks "go-file-platform_database").IPAddress}}' "$mysql_container") == '172.30.20.3' ]] ||
        fail 'MySQL network address differs from the restore topology'
}

validate_networks() {
    local all_names prefix_output output name
    all_names=$(docker network ls --format '{{.Name}}') || return 1
    prefix_output=$(grep '^go-file-platform_' <<< "$all_names" | sort || true)
    [[ $prefix_output == $'go-file-platform_database\ngo-file-platform_edge\ngo-file-platform_proxy' ]] || return 1
    output=$(docker network ls --format '{{.Name}}' --filter label=com.docker.compose.project=go-file-platform | sort) || return 1
    [[ $output == $'go-file-platform_database\ngo-file-platform_edge\ngo-file-platform_proxy' ]] || return 1
    for name in database edge proxy; do
        docker network inspect "go-file-platform_$name" | python3 -c '
import json, sys
name, subnet, gateway, internal = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4] == "true"
items = json.load(sys.stdin)
assert len(items) == 1
n = items[0]
assert n["Name"] == "go-file-platform_" + name
assert n["Driver"] == "bridge" and n["Internal"] is internal and n["Attachable"] is False and n["Ingress"] is False
assert n.get("Options") in (None, {})
assert n["Labels"].get("com.docker.compose.project") == "go-file-platform"
assert n["Labels"].get("com.docker.compose.network") == name
assert n["IPAM"].get("Driver") == "default" and n["IPAM"].get("Options") in (None, {})
assert n["IPAM"].get("Config") == [{"Subnet": subnet, "Gateway": gateway}]
' "$name" "$(case $name in edge) printf 172.30.30.0/28 ;; proxy) printf 172.30.10.0/28 ;; database) printf 172.30.20.0/28 ;; esac)" \
            "$(case $name in edge) printf 172.30.30.1 ;; proxy) printf 172.30.10.1 ;; database) printf 172.30.20.1 ;; esac)" \
            "$(case $name in edge) printf false ;; *) printf true ;; esac)" || return 1
    done
}

validate_volumes() {
    local all_names prefix_output output name
    all_names=$(docker volume ls --format '{{.Name}}') || return 1
    prefix_output=$(grep '^go-file-platform_' <<< "$all_names" | sort || true)
    [[ $prefix_output == $'go-file-platform_app_data\ngo-file-platform_caddy_config\ngo-file-platform_caddy_data\ngo-file-platform_mysql_data' ]] || return 1
    output=$(docker volume ls --format '{{.Name}}' --filter label=com.docker.compose.project=go-file-platform | sort) || return 1
    [[ $output == $'go-file-platform_app_data\ngo-file-platform_caddy_config\ngo-file-platform_caddy_data\ngo-file-platform_mysql_data' ]] || return 1
    for name in app_data caddy_config caddy_data mysql_data; do
        docker volume inspect "go-file-platform_$name" | python3 -c '
import json, sys
name = sys.argv[1]
items = json.load(sys.stdin)
assert len(items) == 1
v = items[0]
assert v["Name"] == "go-file-platform_" + name and v["Driver"] == "local"
assert v.get("Options") in (None, {})
assert v["Labels"].get("com.docker.compose.project") == "go-file-platform"
assert v["Labels"].get("com.docker.compose.volume") == name
' "$name" || return 1
    done
}

assert_restore_containers() {
    local spec container service image_ref image_id current port_bindings networks mounts
    for spec in "$app_container:app" "$caddy_container:caddy" "$mysql_container:mysql"; do
        container=${spec%%:*}
        service=${spec#*:}
        [[ $container =~ ^[0-9a-f]{64}$ ]] || fail "could not identify the $service container"
        current=$("${compose[@]}" ps -q "$service")
        [[ $current == "$container" ]] || fail "the exact accepted $service container changed"
        [[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}' "$container") == go-file-platform ]] ||
            fail "$service has the wrong Compose project label"
        [[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.service"}}' "$container") == "$service" ]] ||
            fail "$service has the wrong Compose service label"
        [[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.config-hash"}}' "$container") == "$(compose_hash_for "$service")" ]] ||
            fail "$service does not match the rendered restore Compose configuration"
        case $service in
        app) image_ref=$APP_REF; image_id=$APP_ID ;;
        caddy) image_ref=$CADDY_REF; image_id=$CADDY_ID ;;
        mysql) image_ref=$MYSQL_REF; image_id=$MYSQL_ID ;;
        esac
        [[ $(docker inspect --format '{{.Config.Image}}' "$container") == "$image_ref" ]] || fail "$service does not use the backed-up image reference"
        [[ $(docker inspect --format '{{.Image}}' "$container") == "$image_id" ]] || fail "$service does not use the backed-up image ID"
        [[ $(docker inspect --format '{{.State.Running}}' "$container") == true ]] || fail "$service must be running for acceptance"
        port_bindings=$(docker inspect --format '{{json .HostConfig.PortBindings}}' "$container")
        [[ $port_bindings == '{}' || $port_bindings == null ]] || fail "$service has host port bindings"
        [[ -z $(docker port "$container") ]] || fail "$service publishes a host port"
        networks=$(docker inspect --format '{{range $name, $_ := .NetworkSettings.Networks}}{{println $name}}{{end}}' "$container" | sort)
        mounts=$(docker inspect --format '{{range .Mounts}}{{if eq .Type "volume"}}{{println .Name "|" .Destination}}{{end}}{{end}}' "$container" | sort)
        case $service in
        app)
            [[ $networks == $'go-file-platform_database\ngo-file-platform_proxy' && $mounts == 'go-file-platform_app_data | /data' ]] || fail 'app network or volume topology differs'
            ;;
        caddy)
            [[ $networks == $'go-file-platform_edge\ngo-file-platform_proxy' && $mounts == $'go-file-platform_caddy_config | /config\ngo-file-platform_caddy_data | /data' ]] || fail 'Caddy network or volume topology differs'
            ;;
        mysql)
            [[ $networks == 'go-file-platform_database' && $mounts == 'go-file-platform_mysql_data | /var/lib/mysql' ]] || fail 'MySQL network or volume topology differs'
            ;;
        esac
    done
    [[ $(docker inspect --format '{{.State.Health.Status}}' "$caddy_container") == healthy ]] ||
        fail 'caddy must be healthy for acceptance'
    [[ $(docker inspect --format '{{.State.Health.Status}}' "$mysql_container") == healthy ]] ||
        fail 'MySQL must be healthy for acceptance'
    assert_exact_runtime_topology
    validate_networks || fail 'project networks do not exactly match the restore topology'
    validate_volumes || fail 'project volumes do not exactly match the restore topology'
    assert_all_bind_files
}

app_container=$("${compose[@]}" ps -q app)
caddy_container=$("${compose[@]}" ps -q caddy)
mysql_container=$("${compose[@]}" ps -q mysql)
init_container=$("${compose[@]}" ps -aq app-data-init)
[[ $init_container =~ ^[0-9a-f]{64}$ ]] || fail 'could not identify the app-data-init container'
[[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}' "$init_container") == go-file-platform &&
    $(docker inspect --format '{{index .Config.Labels "com.docker.compose.service"}}' "$init_container") == app-data-init ]] ||
    fail 'app-data-init has incorrect Compose identity labels'
[[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.config-hash"}}' "$init_container") == "$(compose_hash_for app-data-init)" ]] ||
    fail 'app-data-init does not match the rendered restore Compose configuration'
[[ $(docker inspect --format '{{.Config.Image}}' "$init_container") == "$HELPER_REF" &&
    $(docker inspect --format '{{.Image}}' "$init_container") == "$HELPER_ID" ]] ||
    fail 'app-data-init does not use the backed-up helper image'
[[ $(docker inspect --format '{{.State.Running}}:{{.State.ExitCode}}' "$init_container") == false:0 ]] ||
    fail 'app-data-init did not complete successfully'
init_ports=$(docker inspect --format '{{json .HostConfig.PortBindings}}' "$init_container")
[[ $init_ports == '{}' || $init_ports == null ]] || fail 'app-data-init has host port bindings'
[[ -z $(docker port "$init_container") ]] || fail 'app-data-init publishes a host port'
[[ -z $(docker inspect --format '{{range $name, $_ := .NetworkSettings.Networks}}{{println $name}}{{end}}' "$init_container") ]] ||
    fail 'app-data-init is attached to a network'
[[ $(docker inspect --format '{{range .Mounts}}{{if eq .Type "volume"}}{{println .Name "|" .Destination}}{{end}}{{end}}' "$init_container") == 'go-file-platform_app_data | /data' ]] ||
    fail 'app-data-init volume topology differs'
assert_restore_containers

work=$(mktemp -d /root/gfp-restore-acceptance.XXXXXXXX)
chmod 0700 "$work"
remote=$(docker exec "$caddy_container" mktemp -d /tmp/gfp-restore-acceptance.XXXXXXXX)
[[ $remote == /tmp/gfp-restore-acceptance.* ]] || fail 'could not create the Caddy acceptance directory'

put_remote() {
    local source=$1 destination=$2
    docker exec -i "$caddy_container" sh -c 'umask 077; cat > "$1"' sh "$destination" < "$source"
}

json_path() {
    python3 - "$1" "$2" <<'PY'
import json
import pathlib
import sys

value = json.loads(pathlib.Path(sys.argv[1]).read_text(encoding="utf-8"))
for component in sys.argv[2].split("."):
    value = value[int(component)] if component.isdigit() else value[component]
print(value)
PY
}

canonical_secret() {
    python3 - "$1" <<'PY'
import base64
import sys

value = sys.argv[1]
try:
    decoded = base64.b64decode(value + "=" * (-len(value) % 4), altchars=b"-_", validate=True)
except Exception:
    raise SystemExit(1)
raise SystemExit(0 if len(decoded) == 32 and base64.urlsafe_b64encode(decoded).rstrip(b"=").decode("ascii") == value else 1)
PY
}

request() {
    local name=$1 expected=$2 code
    shift 2
    code=$(docker exec "$caddy_container" "${curl_common[@]}" \
        --output "$remote/$name.body" --write-out '%{http_code}' "$@")
    docker cp "$caddy_container:$remote/$name.body" "$work/$name.body" >/dev/null
    [[ $code == "$expected" ]] || fail "$name returned HTTP $code, expected $expected"
}

printf 'cookie = "__Host-gfs_session=%s; __Host-gfs_csrf=%s"\n' "$old_session" "$old_csrf" > "$work/old-session.cfg"
printf 'header = "Authorization: Bearer %s"\n' "$old_token" > "$work/old-token.cfg"
printf 'url = "%s"\n' "$old_share_url" > "$work/old-share.cfg"
put_remote "$work/old-session.cfg" "$remote/old-session.cfg"
put_remote "$work/old-token.cfg" "$remote/old-token.cfg"
put_remote "$work/old-share.cfg" "$remote/old-share.cfg"
request old-session-rejected 401 --config "$remote/old-session.cfg" "$GFP_ORIGIN/auth/session"
mutation_untracked=1
request old-token-rejected 401 --config "$remote/old-token.cfg" -X POST \
    -H 'Content-Type: application/octet-stream' -H 'Content-Disposition: attachment; filename="old-token-probe.bin"' \
    -H 'Content-Length: 0' "$GFP_ORIGIN/intakes"
mutation_untracked=0
request old-share-rejected 404 --config "$remote/old-share.cfg"

request login-begin 201 -X POST -c "$remote/cookies" \
    -H "Origin: $GFP_ORIGIN" -H 'Sec-Fetch-Site: same-origin' "$GFP_ORIGIN/auth/login/begin"
pre_csrf=$(json_path "$work/login-begin.body" csrf_token)
canonical_secret "$pre_csrf" || fail 'login-begin returned an invalid CSRF token'
python3 - "$password_file" "$work/login.json" "$username" <<'PY'
import json
import pathlib
import sys

password = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")
pathlib.Path(sys.argv[2]).write_text(
    json.dumps({"username": sys.argv[3], "password": password}, separators=(",", ":")),
    encoding="utf-8",
)
PY
put_remote "$work/login.json" "$remote/login.json"
printf 'header = "X-CSRF-Token: %s"\n' "$pre_csrf" > "$work/pre-csrf.cfg"
put_remote "$work/pre-csrf.cfg" "$remote/pre-csrf.cfg"
mutation_untracked=1
request login 200 -X POST -b "$remote/cookies" -c "$remote/cookies" \
    --config "$remote/pre-csrf.cfg" -H "Origin: $GFP_ORIGIN" -H 'Sec-Fetch-Site: same-origin' \
    -H 'Content-Type: application/json' --data-binary "@$remote/login.json" "$GFP_ORIGIN/auth/login"
session_active=1
mutation_untracked=0
csrf=$(json_path "$work/login.body" csrf_token)
canonical_secret "$csrf" || fail 'login returned an invalid CSRF token'
printf 'header = "X-CSRF-Token: %s"\n' "$csrf" > "$work/csrf.cfg"
put_remote "$work/csrf.cfg" "$remote/csrf.cfg"
rm -f -- "$work/login.json"
docker exec "$caddy_container" rm -f -- "$remote/login.json" >/dev/null

request historical-resource 200 -b "$remote/cookies" "$GFP_ORIGIN/resources/$historical_resource_id"
[[ $(json_path "$work/historical-resource.body" resource.sha256) == "$historical_sha256" ]] ||
    fail 'historical resource metadata has the wrong SHA-256'
request historical-download 200 -b "$remote/cookies" "$GFP_ORIGIN/resources/$historical_resource_id/download"
[[ $(sha256sum "$work/historical-download.body" | awk '{print $1}') == "$historical_sha256" ]] ||
    fail 'historical resource download has the wrong SHA-256'

mutation_untracked=1
request share-create 201 -X POST -b "$remote/cookies" --config "$remote/csrf.cfg" \
    -H "Origin: $GFP_ORIGIN" -H 'Sec-Fetch-Site: same-origin' -H 'Content-Type: application/json' \
    --data-binary '{}' "$GFP_ORIGIN/resources/$historical_resource_id/shares"
share_id=$(json_path "$work/share-create.body" share.id)
[[ $share_id =~ ^[1-9][0-9]*$ ]] || fail 'new share response has an invalid ID'
share_active=1
share_url=$(json_path "$work/share-create.body" share_url)
share_token=${share_url#"$GFP_ORIGIN/s/gfs_v1_"}
[[ $share_url == "$GFP_ORIGIN/s/gfs_v1_$share_token" ]] && canonical_secret "$share_token" ||
    fail 'new share response has an invalid URL'
mutation_untracked=0
printf 'url = "%s"\n' "$share_url" > "$work/new-share.cfg"
put_remote "$work/new-share.cfg" "$remote/new-share.cfg"
request share-download 200 --config "$remote/new-share.cfg"
[[ $(sha256sum "$work/share-download.body" | awk '{print $1}') == "$historical_sha256" ]] ||
    fail 'new share download has the wrong SHA-256'
request share-revoke 204 -X DELETE -b "$remote/cookies" --config "$remote/csrf.cfg" \
    -H "Origin: $GFP_ORIGIN" -H 'Sec-Fetch-Site: same-origin' "$GFP_ORIGIN/shares/$share_id"
share_active=0
request share-revoked 404 --config "$remote/new-share.cfg"

printf 'go-file-platform restore acceptance upload\n' > "$work/upload.bin"
upload_sha=$(sha256sum "$work/upload.bin" | awk '{print $1}')
upload_size=$(stat -c %s -- "$work/upload.bin")
put_remote "$work/upload.bin" "$remote/upload.bin"
mutation_untracked=1
request controlled-upload 201 -X POST -b "$remote/cookies" --config "$remote/csrf.cfg" \
    -H "Origin: $GFP_ORIGIN" -H 'Sec-Fetch-Site: same-origin' \
    -H 'Content-Type: application/octet-stream' \
    -H 'Content-Disposition: attachment; filename="restore-acceptance.bin"' \
    -H "Content-Length: $upload_size" --data-binary "@$remote/upload.bin" "$GFP_ORIGIN/intakes"
upload_id=$(json_path "$work/controlled-upload.body" resource_id)
[[ $upload_id =~ ^[1-9][0-9]*$ ]] || fail 'controlled upload returned an invalid resource ID'
upload_active=1
mutation_untracked=0
[[ $(json_path "$work/controlled-upload.body" sha256) == "$upload_sha" ]] || fail 'controlled upload returned the wrong SHA-256'
request controlled-download 200 -b "$remote/cookies" "$GFP_ORIGIN/resources/$upload_id/download"
[[ $(sha256sum "$work/controlled-download.body" | awk '{print $1}') == "$upload_sha" ]] ||
    fail 'controlled upload download has the wrong SHA-256'
request controlled-delete 204 -X DELETE -b "$remote/cookies" --config "$remote/csrf.cfg" \
    -H "Origin: $GFP_ORIGIN" -H 'Sec-Fetch-Site: same-origin' "$GFP_ORIGIN/resources/$upload_id"
upload_active=0
request controlled-deleted 404 -b "$remote/cookies" "$GFP_ORIGIN/resources/$upload_id"
request logout 204 -X POST -b "$remote/cookies" --config "$remote/csrf.cfg" \
    -H "Origin: $GFP_ORIGIN" -H 'Sec-Fetch-Site: same-origin' "$GFP_ORIGIN/auth/logout"
session_active=0

assert_restore_containers
timeout -k 5 15 "$docker_binary" --host unix:///var/run/docker.sock \
    exec "$caddy_container" rm -rf -- "$remote" >/dev/null
remote=
rm -rf -- "$work"
work=
backup_set_checksum=$(sha256sum "$backup_set/SHA256SUMS" | awk '{print $1}')
printf 'restore_acceptance=PASS\nbackup_set=%s\nbackup_set_sha256=%s\napp_container_id=%s\ncaddy_container_id=%s\nmysql_container_id=%s\nacceptance_share_id=%s\nacceptance_resource_id=%s\nacceptance_artifacts=revoked_share,deleted_resource,logged_out_session\n' \
    "$backup_set" "$backup_set_checksum" "$app_container" "$caddy_container" "$mysql_container" "$share_id" "$upload_id"
accepted=1
