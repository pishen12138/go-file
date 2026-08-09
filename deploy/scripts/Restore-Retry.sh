#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Restore-Retry.sh as root'
for utility in docker stat timeout; do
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

close_restore_frontends() {
    local pass container running output status=1
    for pass in 1 2 3; do
        collect_frontend_ids || continue
        status=0
        for container in "${frontend_ids[@]}"; do
            running=$(docker inspect --format '{{.State.Running}}' "$container" 2>/dev/null) || {
                status=1
                continue
            }
            [[ $running == false ]] ||
                timeout -k 10 90 "$docker_binary" --host unix:///var/run/docker.sock stop "$container" >/dev/null 2>&1 || true
            [[ $(docker inspect --format '{{.State.Running}}' "$container" 2>/dev/null) == false ]] || status=1
        done
        output=$(docker ps --no-trunc -q --filter label=com.docker.compose.project=go-file-platform \
            --filter label=com.docker.compose.service=app) || status=1
        [[ -z $output ]] || status=1
        output=$(docker ps --no-trunc -q --filter label=com.docker.compose.project=go-file-platform \
            --filter label=com.docker.compose.service=caddy) || status=1
        [[ -z $output ]] || status=1
        [[ $status -eq 0 ]] && return 0
    done
    return 1
}

retry_complete=0
cleanup() {
    local status=$? closure_failed=0
    trap - EXIT HUP INT TERM
    trap '' HUP INT TERM
    set +e
    if [[ $retry_complete -ne 1 ]]; then
        close_restore_frontends || closure_failed=1
        if [[ $closure_failed -eq 0 ]]; then
            printf '%s\n' 'restore retry failed; every project app and Caddy container is proven stopped' >&2
        else
            printf '%s\n' 'CRITICAL: restore retry failed and frontend closure could not be proven' >&2
        fi
    fi
    if [[ $status -eq 0 && $closure_failed -ne 0 ]]; then status=1; fi
    exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

[[ $docker_selector_inherited -eq 0 ]] ||
    fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset; restore retry pins the local Docker socket'
[[ $# -eq 2 ]] || fail 'usage: Restore-Retry.sh DEPLOY_TARGET BACKUP_SET'
for utility in realpath find grep sed awk sha256sum flock sort dirname python3 install chown chmod wc tar openssl cmp; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done

canonical_directory() {
    local input=$1 label=$2 lexical canonical
    lexical=$(realpath -m -s -- "$input") || fail "could not normalize $label"
    canonical=$(realpath -e -- "$input") || fail "$label does not exist"
    [[ $input == "$canonical" && $lexical == "$canonical" && -d $canonical ]] ||
        fail "$label must be an exact canonical non-link directory"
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

assert_secure_file() {
    local path=$1 label=$2 state uid mode links type
    [[ ! -L $path ]] || fail "$label must not be a link"
    state=$(stat -Lc '%u:%a:%h:%F' -- "$path") || fail "could not inspect $label"
    IFS=: read -r uid mode links type <<< "$state"
    [[ $uid == 0 && ( $type == 'regular file' || $type == 'regular empty file' ) ]] ||
        fail "$label must be a root-owned regular file"
    [[ $links == 1 ]] || fail "$label must not have additional hard links"
    (( (8#$mode & 0022) == 0 )) || fail "$label must not be group- or other-writable"
}

assert_single_certificate() {
    local path=$1 label=$2
    awk '
        /^[[:space:]]*$/ { next }
        /^-----BEGIN CERTIFICATE-----$/ { begins++; inside=1; next }
        /^-----END CERTIFICATE-----$/ { ends++; inside=0; next }
        !inside || !/^[A-Za-z0-9+\/=]+$/ { exit 1 }
        END { exit !(begins == 1 && ends == 1 && inside == 0) }
    ' "$path" || fail "$label must contain exactly one PEM certificate and no additional trust anchor"
    openssl x509 -in "$path" -noout >/dev/null || fail "$label is not a valid X.509 certificate"
}

manifest_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" "$SET/images.txt" || true)
    [[ $count -eq 1 ]] || fail "$name is missing or ambiguous in images.txt"
    value=$(sed -n "s/^${name}=//p" "$SET/images.txt")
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
        relative = os.path.relpath(path, root).replace(os.sep, "/")
        actual[relative] = "directory"
    for name in files:
        path = os.path.join(directory, name)
        state = os.lstat(path)
        if not stat.S_ISREG(state.st_mode) or state.st_nlink != 1:
            raise SystemExit(1)
        relative = os.path.relpath(path, root).replace(os.sep, "/")
        actual[relative] = "file"

for name in allowed:
    if actual.pop(name, None) != "file" or name in expected:
        raise SystemExit(1)
raise SystemExit(0 if actual == expected else 1)
PY
}

env_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" "$ENV_FILE" || true)
    [[ $count -eq 1 ]] || fail "$name is missing or ambiguous in the restored environment file"
    value=$(sed -n "s/^${name}=//p" "$ENV_FILE")
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in the restored environment file"
    printf '%s' "$value"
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

DEPLOY_TARGET=$(canonical_directory "$1" 'DEPLOY_TARGET')
SET=$(canonical_directory "$2" 'backup set')
assert_secure_directory_path "$DEPLOY_TARGET" DEPLOY_TARGET
assert_secure_directory_path "$SET" 'backup set'
[[ $(stat -Lc '%u:%a:%F' -- "$SET") == '0:700:directory' ]] || fail 'backup set must be root-owned mode 0700'
ENV_FILE=$DEPLOY_TARGET/environment.env
assert_secure_file "$ENV_FILE" 'restored environment file'
if ! unsafe=$(find "$DEPLOY_TARGET" \( \( ! -type f ! -type d \) -o \( -type f -links +1 \) -o ! -uid 0 -o -perm /0022 \) -print -quit); then
    fail 'could not validate the installed deployment tree'
fi
[[ -z $unsafe ]] || fail "installed deployment tree is unsafe: $unsafe"

expected_members='mysql.sql
app-data.tar
caddy-data.tar
caddy-config.tar
secrets.tar
mysql-tls.tar
deploy-config.tar
images.txt
bind-files.txt'
assert_secure_file "$SET/SHA256SUMS" 'backup checksum manifest'
[[ $(stat -c '%a' -- "$SET/SHA256SUMS") == 600 ]] || fail 'backup checksum manifest must be mode 0600'
actual_members=$(awk '{name=$2; sub(/^\*/, "", name); print name}' "$SET/SHA256SUMS")
[[ $actual_members == "$expected_members" ]] || fail 'backup checksum member list is not exact'
expected_set_files=$(printf '%s\nSHA256SUMS\n' "$expected_members" | sort)
actual_set_files=$(find "$SET" -mindepth 1 -maxdepth 1 -printf '%f\n' | sort)
[[ $actual_set_files == "$expected_set_files" ]] || fail 'backup set member list is not exact'
for member in $expected_set_files; do
    assert_secure_file "$SET/$member" "backup member $member"
    [[ $(stat -c '%a' -- "$SET/$member") == 600 ]] || fail "backup member is not mode 0600: $member"
done
(cd -- "$SET" && sha256sum --strict -c SHA256SUMS >/dev/null) || fail 'backup-set checksum verification failed'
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
[[ $(wc -l < "$SET/bind-files.txt") -eq 17 ]] || fail 'backup bind-file manifest has the wrong length'
awk 'NF != 2 || $2 !~ /^sha256:[0-9a-f]{64}$/ { exit 1 }' "$SET/bind-files.txt" ||
    fail 'backup bind-file manifest is malformed'
actual_bind_keys=$(awk '{ print $1 }' "$SET/bind-files.txt" | sort)
[[ $actual_bind_keys == "$expected_bind_keys" ]] || fail 'backup bind-file manifest key set is not exact'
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
actual_manifest_keys=$(sed 's/=.*//' "$SET/images.txt" | sort)
[[ $actual_manifest_keys == "$expected_manifest_keys" ]] || fail 'backup image manifest key set is not exact'
[[ $(manifest_value manifest_version) == 3 ]] || fail 'backup manifest version 3 is required'
[[ $(wc -l < "$SET/images.txt") -eq 22 ]] || fail 'backup image manifest has the wrong length'
deployment_digest=$(manifest_value deployment_tree_digest)
[[ $deployment_digest =~ ^[0-9a-f]{64}$ ]] || fail 'recorded deployment-tree digest is invalid'
[[ $(deployment_tree_digest "$DEPLOY_TARGET" environment.env) == "$deployment_digest" ]] ||
    fail 'installed deployment tree does not equal the complete backed-up tree'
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

export APP_IMAGE CADDY_IMAGE GFP_ORIGIN SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR
APP_IMAGE=$(env_value APP_IMAGE)
CADDY_IMAGE=$(env_value CADDY_IMAGE)
GFP_ORIGIN=$(env_value GFP_ORIGIN)
SECRETS_DIR=$(env_value SECRETS_DIR)
MYSQL_TLS_DIR=$(env_value MYSQL_TLS_DIR)
BACKUP_DIR=$(env_value BACKUP_DIR)
[[ $SECRETS_DIR = /* && $MYSQL_TLS_DIR = /* && $BACKUP_DIR = /* ]] || fail 'restored operator paths must be absolute'
SECRETS_DIR=$(canonical_directory "$SECRETS_DIR" SECRETS_DIR)
MYSQL_TLS_DIR=$(canonical_directory "$MYSQL_TLS_DIR" MYSQL_TLS_DIR)
BACKUP_DIR=$(canonical_directory "$BACKUP_DIR" BACKUP_DIR)
export SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR
for directory in "$SECRETS_DIR" "$MYSQL_TLS_DIR" "$BACKUP_DIR"; do
    assert_secure_directory_path "$directory" "$directory"
done

[[ ! -L /run/go-file-platform ]] || fail 'restore lock directory must not be a link'
install -d -o root -g root -m 0700 -- /run/go-file-platform
[[ $(realpath -m -s -- /run/go-file-platform) == "$(realpath -e -- /run/go-file-platform)" ]] ||
    fail 'restore lock directory contains a link'
[[ $(stat -Lc '%u:%a:%F' -- /run/go-file-platform) == '0:700:directory' ]] ||
    fail 'restore lock directory must be root-owned mode 0700'
backup_lock=/run/go-file-platform/backup.lock
[[ ! -L $backup_lock ]] || fail 'backup lock must not be a link'
exec 9>>"$backup_lock"
chown root:root -- "$backup_lock"
chmod 0600 -- "$backup_lock"
assert_secure_file "$backup_lock" 'backup lock'
flock -x 9 || fail 'could not acquire the backup lock'
renewal_lock=$MYSQL_TLS_DIR/private/renewal.lock
[[ -f $renewal_lock && ! -L $renewal_lock ]] || fail 'installed renewal lock is unavailable'
exec 8>>"$renewal_lock"
chown root:root -- "$renewal_lock"
chmod 0600 -- "$renewal_lock"
assert_secure_file "$renewal_lock" 'renewal lock'
flock -x 8 || fail 'could not acquire the renewal lock'
assert_exact_archive_tree "$DEPLOY_TARGET" "$SET/deploy-config.tar"
assert_exact_archive_tree "$SECRETS_DIR" "$SET/secrets.tar"
assert_exact_archive_tree "$MYSQL_TLS_DIR" "$SET/mysql-tls.tar" private/renewal.lock
tar --numeric-owner -C "$DEPLOY_TARGET" --compare -f "$SET/deploy-config.tar" ||
    fail 'installed deployment files differ from the selected backup archive'
tar --numeric-owner -C "$SECRETS_DIR" --compare -f "$SET/secrets.tar" ||
    fail 'installed secrets differ from the selected backup archive'
tar --numeric-owner -C "$MYSQL_TLS_DIR" --compare -f "$SET/mysql-tls.tar" ||
    fail 'installed MySQL TLS files differ from the selected backup archive'
assert_single_certificate "$MYSQL_TLS_DIR/ca.pem" 'installed MySQL CA certificate'
assert_single_certificate "$MYSQL_TLS_DIR/server-cert.pem" 'installed MySQL server certificate'
openssl verify -trusted "$MYSQL_TLS_DIR/ca.pem" -no-CAfile -no-CApath -purpose sslserver \
    -verify_hostname mysql "$MYSQL_TLS_DIR/server-cert.pem" >/dev/null || fail 'installed MySQL certificate fails DNS verification'
openssl verify -trusted "$MYSQL_TLS_DIR/ca.pem" -no-CAfile -no-CApath -purpose sslserver \
    -verify_ip 172.30.20.3 "$MYSQL_TLS_DIR/server-cert.pem" >/dev/null || fail 'installed MySQL certificate fails IP verification'
cmp -s \
    <(openssl pkey -in "$MYSQL_TLS_DIR/server-key.pem" -pubout) \
    <(openssl x509 -in "$MYSQL_TLS_DIR/server-cert.pem" -pubkey -noout) || fail 'installed MySQL key and certificate do not match'
cmp -s \
    <(openssl pkey -in "$MYSQL_TLS_DIR/private/ca-key.pem" \
        -passin "file:$SECRETS_DIR/mysql_ca_key_password" -pubout) \
    <(openssl x509 -in "$MYSQL_TLS_DIR/ca.pem" -pubkey -noout) || fail 'installed MySQL CA key and certificate do not match'

compose_base=(docker compose --project-name go-file-platform --env-file "$ENV_FILE" -f "$DEPLOY_TARGET/compose.yml")
compose_restore=("${compose_base[@]}" -f "$DEPLOY_TARGET/compose.restore.yml")
compose_version=$(docker compose version --short)
[[ $compose_version =~ ^v?([0-9]+)\. ]] || fail 'Docker Compose returned an invalid version'
(( BASH_REMATCH[1] >= 5 )) || fail 'Docker Compose 5 or newer is required'
"${compose_restore[@]}" config --quiet
"${compose_restore[@]}" config --format json | python3 -c \
    'import json,sys; services=json.load(sys.stdin)["services"]; raise SystemExit(0 if all(service.get("ports") in (None, []) for service in services.values()) else 1)' ||
    fail 'restore Compose model publishes a service port'
compose_hashes=$("${compose_base[@]}" config --hash '*') || fail 'could not calculate installed Compose service hashes'
[[ $(awk '{ print $1 }' <<< "$compose_hashes" | sort) == $'app\napp-data-init\ncaddy\nmysql' ]] ||
    fail 'installed Compose service hash set is incomplete'
awk 'NF != 2 || $2 !~ /^[0-9a-f]{64}$/ { exit 1 }' <<< "$compose_hashes" ||
    fail 'installed Compose service hash output is malformed'
compose_hash_for() {
    local service=$1 count value
    count=$(awk -v service="$service" '$1 == service { count++ } END { print count + 0 }' <<< "$compose_hashes")
    [[ $count -eq 1 ]] || fail "installed Compose hash for $service is missing or ambiguous"
    value=$(awk -v service="$service" '$1 == service { print $2 }' <<< "$compose_hashes")
    [[ $value =~ ^[0-9a-f]{64}$ ]] || fail "installed Compose hash for $service is invalid"
    printf '%s' "$value"
}
for service in app caddy mysql; do
    [[ $(compose_hash_for "$service") == "$(manifest_value "${service}_config_hash")" ]] ||
        fail "installed $service Compose configuration differs from the backup"
done
restore_hashes=$("${compose_restore[@]}" config --hash '*') || fail 'could not calculate merged restore Compose service hashes'
[[ $(awk '{ print $1 }' <<< "$restore_hashes" | sort) == $'app\napp-data-init\ncaddy\nmysql' ]] ||
    fail 'merged restore Compose service hash set is incomplete'
awk 'NF != 2 || $2 !~ /^[0-9a-f]{64}$/ { exit 1 }' <<< "$restore_hashes" ||
    fail 'merged restore Compose service hash output is malformed'
restore_hash_for() {
    local service=$1 count value
    count=$(awk -v service="$service" '$1 == service { count++ } END { print count + 0 }' <<< "$restore_hashes")
    [[ $count -eq 1 ]] || fail "merged restore Compose hash for $service is missing or ambiguous"
    value=$(awk -v service="$service" '$1 == service { print $2 }' <<< "$restore_hashes")
    [[ $value =~ ^[0-9a-f]{64}$ ]] || fail "merged restore Compose hash for $service is invalid"
    printf '%s' "$value"
}

bind_digest_for() {
    local key=$1 count value
    count=$(awk -v key="$key" '$1 == key { count++ } END { print count + 0 }' "$SET/bind-files.txt")
    [[ $count -eq 1 ]] || fail "backup bind digest is missing or ambiguous: $key"
    value=$(awk -v key="$key" '$1 == key { print $2 }' "$SET/bind-files.txt")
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

    assert_bind_file mysql "$mysql_container" "$DEPLOY_TARGET/mysql/mysql.cnf" /etc/mysql/conf.d/gfp.cnf mysql:/etc/mysql/conf.d/gfp.cnf
    assert_bind_file mysql "$mysql_container" "$DEPLOY_TARGET/mysql/init/10-gfp-app.sql" /docker-entrypoint-initdb.d/10-gfp-app.sql mysql:/docker-entrypoint-initdb.d/10-gfp-app.sql
    assert_bind_file mysql "$mysql_container" "$DEPLOY_TARGET/mysql/startup/10-gfp-guard.sql" /etc/mysql/gfp-startup.sql mysql:/etc/mysql/gfp-startup.sql
    assert_bind_file mysql "$mysql_container" "$SECRETS_DIR/mysql_root_password" /run/secrets/mysql_root_password mysql:/run/secrets/mysql_root_password
    assert_bind_file mysql "$mysql_container" "$SECRETS_DIR/mysql_app_password" /run/secrets/mysql_app_password mysql:/run/secrets/mysql_app_password
    assert_bind_file mysql "$mysql_container" "$SECRETS_DIR/mysql_health.cnf" /run/secrets/mysql_health.cnf mysql:/run/secrets/mysql_health.cnf
    assert_bind_file mysql "$mysql_container" "$MYSQL_TLS_DIR/ca.pem" /etc/mysql/gfp-ca.pem mysql:/etc/mysql/gfp-ca.pem
    assert_bind_file mysql "$mysql_container" "$MYSQL_TLS_DIR/server-cert.pem" /etc/mysql/gfp-server-cert.pem mysql:/etc/mysql/gfp-server-cert.pem
    assert_bind_file mysql "$mysql_container" "$MYSQL_TLS_DIR/server-key.pem" /etc/mysql/gfp-server-key.pem mysql:/etc/mysql/gfp-server-key.pem

    assert_bind_file caddy "$caddy_container" "$DEPLOY_TARGET/Caddyfile" /etc/caddy/Caddyfile caddy:/etc/caddy/Caddyfile
}

APP_REF=$(manifest_value app_image_ref)
CADDY_REF=$(manifest_value caddy_image_ref)
MYSQL_REF=$(manifest_value mysql_image_ref)
HELPER_REF=$(manifest_value data_helper_image_ref)
APP_ID=$(manifest_value app_image_id)
CADDY_ID=$(manifest_value caddy_image_id)
MYSQL_ID=$(manifest_value mysql_image_id)
HELPER_ID=$(manifest_value data_helper_image_id)
[[ $APP_REF == "$APP_IMAGE" && $CADDY_REF == "$CADDY_IMAGE" ]] || fail 'restored environment image pins differ from the backup'
image_pattern='^[^[:space:]]+@sha256:[0-9a-f]{64}$'
[[ $APP_REF =~ $image_pattern && $CADDY_REF =~ $image_pattern ]] || fail 'restored application or Caddy image reference is not immutable'
[[ $MYSQL_REF == 'mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6' ]] ||
    fail 'backup MySQL image reference is not the deployment pin'
[[ $HELPER_REF == 'debian:bookworm-slim@sha256:63a496b5d3b99214b39f5ed70eb71a61e590a77979c79cbee4faf991f8c0783e' ]] ||
    fail 'backup helper image reference is not the deployment pin'
configured_images=$("${compose_base[@]}" config --images | sort)
expected_images=$(printf '%s\n' "$APP_REF" "$CADDY_REF" "$MYSQL_REF" "$HELPER_REF" | sort)
[[ $configured_images == "$expected_images" ]] || fail 'restored Compose model does not use the complete backed-up image set'
for spec in "$APP_REF|$APP_ID" "$CADDY_REF|$CADDY_ID" "$MYSQL_REF|$MYSQL_ID" "$HELPER_REF|$HELPER_ID"; do
    ref=${spec%|*}
    id=${spec#*|}
    [[ $id =~ ^sha256:[0-9a-f]{64}$ ]] || fail 'backup image ID is invalid'
    [[ $(docker image inspect --format '{{.Id}}' "$ref") == "$id" ]] || fail "local image ID differs from the backup: $ref"
done

validate_networks() {
    local output all_names prefix_output name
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
config = n["IPAM"].get("Config")
assert isinstance(config, list) and config == [{"Subnet": subnet, "Gateway": gateway}]
' "$name" "$(case $name in edge) printf 172.30.30.0/28 ;; proxy) printf 172.30.10.0/28 ;; database) printf 172.30.20.0/28 ;; esac)" \
            "$(case $name in edge) printf 172.30.30.1 ;; proxy) printf 172.30.10.1 ;; database) printf 172.30.20.1 ;; esac)" \
            "$(case $name in edge) printf false ;; *) printf true ;; esac)" || return 1
    done
}
validate_networks || fail 'existing project networks do not exactly match the restore topology'

validate_volumes() {
    local output all_names prefix_output name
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
validate_volumes || fail 'existing project volumes do not exactly match the restore topology'

validate_project_consumers() {
    local containers container service networks mounts volume consumers consumer consumer_project consumer_service network members member member_project member_service allowed
    local app_count=0 caddy_count=0 init_count=0 mysql_count=0
    containers=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform) || return 1
    while IFS= read -r container; do
        [[ -z $container ]] && continue
        [[ $container =~ ^[0-9a-f]{64}$ ]] || return 1
        service=$(docker inspect --format '{{index .Config.Labels "com.docker.compose.service"}}' "$container") || return 1
        networks=$(docker inspect --format '{{range $name, $_ := .NetworkSettings.Networks}}{{println $name}}{{end}}' "$container" | sort) || return 1
        mounts=$(docker inspect --format '{{range .Mounts}}{{if eq .Type "volume"}}{{println .Name "|" .Destination}}{{end}}{{end}}' "$container" | sort) || return 1
        case $service in
        app-data-init)
            ((init_count += 1))
            [[ -z $networks && $mounts == 'go-file-platform_app_data | /data' ]] || return 1
            ;;
        mysql)
            ((mysql_count += 1))
            [[ $networks == 'go-file-platform_database' && $mounts == 'go-file-platform_mysql_data | /var/lib/mysql' ]] || return 1
            ;;
        app)
            ((app_count += 1))
            [[ $networks == $'go-file-platform_database\ngo-file-platform_proxy' && $mounts == 'go-file-platform_app_data | /data' ]] || return 1
            ;;
        caddy)
            ((caddy_count += 1))
            [[ $networks == $'go-file-platform_edge\ngo-file-platform_proxy' && $mounts == $'go-file-platform_caddy_config | /config\ngo-file-platform_caddy_data | /data' ]] || return 1
            ;;
        *) return 1 ;;
        esac
    done <<< "$containers"
    (( app_count <= 1 && caddy_count <= 1 && init_count <= 1 && mysql_count <= 1 )) || return 1
    for network in database edge proxy; do
        members=$(docker network inspect --format '{{range $id, $_ := .Containers}}{{println $id}}{{end}}' "go-file-platform_$network") || return 1
        while IFS= read -r member; do
            [[ -z $member ]] && continue
            [[ $member =~ ^[0-9a-f]{64}$ ]] || return 1
            member_project=$(docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}' "$member") || return 1
            member_service=$(docker inspect --format '{{index .Config.Labels "com.docker.compose.service"}}' "$member") || return 1
            [[ $member_project == go-file-platform ]] || return 1
            allowed=false
            case "$network:$member_service" in
            database:mysql|database:app|edge:caddy|proxy:app|proxy:caddy) allowed=true ;;
            esac
            [[ $allowed == true ]] || return 1
        done <<< "$members"
    done
    for volume in app_data mysql_data caddy_data caddy_config; do
        consumers=$(docker ps --no-trunc -aq --filter "volume=go-file-platform_$volume") || return 1
        while IFS= read -r consumer; do
            [[ -z $consumer ]] && continue
            consumer_project=$(docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}' "$consumer") || return 1
            consumer_service=$(docker inspect --format '{{index .Config.Labels "com.docker.compose.service"}}' "$consumer") || return 1
            [[ $consumer_project == go-file-platform ]] || return 1
            allowed=false
            case "$volume:$consumer_service" in
            app_data:app-data-init|app_data:app|mysql_data:mysql|caddy_data:caddy|caddy_config:caddy) allowed=true ;;
            esac
            [[ $allowed == true ]] || return 1
        done <<< "$consumers"
    done
}

validate_exact_runtime_topology() {
    local init_container actual expected network volume init_ports
    init_container=$("${compose_restore[@]}" ps -aq app-data-init) || return 1
    [[ $init_container =~ ^[0-9a-f]{64}$ ]] || return 1
    actual=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform | sort) || return 1
    expected=$(printf '%s\n' "$init_container" "$app_container" "$caddy_container" "$mysql_container" | sort)
    [[ $actual == "$expected" ]] || return 1
    for network in database edge proxy; do
        actual=$(docker network inspect --format '{{range $id, $_ := .Containers}}{{println $id}}{{end}}' "go-file-platform_$network" | sort) || return 1
        case $network in
        database) expected=$(printf '%s\n' "$app_container" "$mysql_container" | sort) ;;
        edge) expected=$caddy_container ;;
        proxy) expected=$(printf '%s\n' "$app_container" "$caddy_container" | sort) ;;
        esac
        [[ $actual == "$expected" ]] || return 1
    done
    for volume in app_data mysql_data caddy_data caddy_config; do
        actual=$(docker ps --no-trunc -aq --filter "volume=go-file-platform_$volume" | sort) || return 1
        case $volume in
        app_data) expected=$(printf '%s\n' "$init_container" "$app_container" | sort) ;;
        mysql_data) expected=$mysql_container ;;
        caddy_data|caddy_config) expected=$caddy_container ;;
        esac
        [[ $actual == "$expected" ]] || return 1
    done
    [[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.config-hash"}}' "$init_container") == "$(restore_hash_for app-data-init)" ]] || return 1
    [[ $(docker inspect --format '{{.Config.Image}}:{{.Image}}:{{.State.Running}}:{{.State.ExitCode}}' "$init_container") == "$HELPER_REF:$HELPER_ID:false:0" ]] || return 1
    [[ -z $(docker inspect --format '{{range $name, $_ := .NetworkSettings.Networks}}{{println $name}}{{end}}' "$init_container") ]] || return 1
    [[ $(docker inspect --format '{{range .Mounts}}{{if eq .Type "volume"}}{{println .Name "|" .Destination}}{{end}}{{end}}' "$init_container") == 'go-file-platform_app_data | /data' ]] || return 1
    init_ports=$(docker inspect --format '{{json .HostConfig.PortBindings}}' "$init_container") || return 1
    [[ $init_ports == '{}' || $init_ports == null ]] || return 1
    [[ -z $(docker port "$init_container") ]] || return 1
    [[ $(docker inspect --format '{{(index .NetworkSettings.Networks "go-file-platform_database").IPAddress}}|{{(index .NetworkSettings.Networks "go-file-platform_proxy").IPAddress}}' "$app_container") == '172.30.20.2|172.30.10.3' ]] || return 1
    [[ $(docker inspect --format '{{(index .NetworkSettings.Networks "go-file-platform_edge").IPAddress}}|{{(index .NetworkSettings.Networks "go-file-platform_proxy").IPAddress}}' "$caddy_container") == '172.30.30.2|172.30.10.2' ]] || return 1
    [[ $(docker inspect --format '{{(index .NetworkSettings.Networks "go-file-platform_database").IPAddress}}' "$mysql_container") == '172.30.20.3' ]] || return 1
}
validate_project_consumers || fail 'project network attachments or volume consumers are not exact'

close_restore_frontends || fail 'could not prove app and Caddy closed before retry'
"${compose_restore[@]}" up -d --wait mysql
mysql_container=$("${compose_restore[@]}" ps -q mysql)
[[ $mysql_container =~ ^[0-9a-f]{64}$ ]] || fail 'could not identify the retry MySQL container'
[[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}' "$mysql_container") == go-file-platform ]] ||
    fail 'retry MySQL has the wrong Compose project label'
[[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.service"}}' "$mysql_container") == mysql ]] ||
    fail 'retry MySQL has the wrong Compose service label'
[[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.config-hash"}}' "$mysql_container") == "$(restore_hash_for mysql)" ]] ||
    fail 'retry MySQL does not match the merged restore Compose configuration'
[[ $(docker inspect --format '{{.Config.Image}}' "$mysql_container") == "$MYSQL_REF" ]] ||
    fail 'retry MySQL does not use the backed-up image reference'
[[ $(docker inspect --format '{{.Image}}' "$mysql_container") == "$MYSQL_ID" ]] ||
    fail 'retry MySQL does not use the backed-up image ID'
[[ $(docker inspect --format '{{.State.Running}}' "$mysql_container") == true ]] || fail 'retry MySQL is not running'
[[ $(docker inspect --format '{{.State.Health.Status}}' "$mysql_container") == healthy ]] || fail 'retry MySQL is not healthy'
mysql_ports=$(docker inspect --format '{{json .HostConfig.PortBindings}}' "$mysql_container")
[[ $mysql_ports == '{}' || $mysql_ports == null ]] || fail 'retry MySQL has host port bindings'
[[ -z $(docker port "$mysql_container") ]] || fail 'retry MySQL publishes a host port'
"${compose_base[@]}" run --rm --no-deps app operator restore-rebind
"${compose_restore[@]}" up -d --wait
app_container=$("${compose_restore[@]}" ps -q app)
caddy_container=$("${compose_restore[@]}" ps -q caddy)
mysql_container=$("${compose_restore[@]}" ps -q mysql)
for spec in \
    "$app_container|app|$APP_REF|$APP_ID" \
    "$caddy_container|caddy|$CADDY_REF|$CADDY_ID" \
    "$mysql_container|mysql|$MYSQL_REF|$MYSQL_ID"; do
    IFS='|' read -r container service image_ref image_id <<< "$spec"
    [[ $container =~ ^[0-9a-f]{64}$ ]] || fail "could not identify the retry $service container"
    [[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}' "$container") == go-file-platform ]] ||
        fail "$service has the wrong Compose project label after retry"
    [[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.service"}}' "$container") == "$service" ]] ||
        fail "$service has the wrong Compose service label after retry"
    [[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.config-hash"}}' "$container") == "$(restore_hash_for "$service")" ]] ||
        fail "$service does not match the merged restore Compose configuration after retry"
    [[ $(docker inspect --format '{{.Config.Image}}' "$container") == "$image_ref" ]] ||
        fail "$service does not use the backed-up image reference after retry"
    [[ $(docker inspect --format '{{.Image}}' "$container") == "$image_id" ]] ||
        fail "$service does not use the backed-up image ID after retry"
    [[ $(docker inspect --format '{{.State.Running}}' "$container") == true ]] || fail "$service is not running after retry"
    port_bindings=$(docker inspect --format '{{json .HostConfig.PortBindings}}' "$container")
    [[ $port_bindings == '{}' || $port_bindings == null ]] || fail "$service has host port bindings after retry"
    [[ -z $(docker port "$container") ]] || fail "$service publishes a host port after retry"
done
[[ $(docker inspect --format '{{.State.Health.Status}}' "$caddy_container") == healthy ]] || fail 'Caddy is not healthy after retry'
[[ $(docker inspect --format '{{.State.Health.Status}}' "$mysql_container") == healthy ]] || fail 'MySQL is not healthy after retry'
validate_networks || fail 'project networks changed during retry'
validate_volumes || fail 'project volumes changed during retry'
validate_project_consumers || fail 'project attachments or volume consumers changed during retry'
validate_exact_runtime_topology || fail 'the final project container, network, or volume topology is not exact'
assert_all_bind_files

printf 'restore_retry=PASS\napp_container_id=%s\ncaddy_container_id=%s\nmysql_container_id=%s\n' \
    "$app_container" "$caddy_container" "$mysql_container"
retry_complete=1
