#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Restore-Publish.sh as root'
[[ $# -eq 5 ]] || fail 'usage: Restore-Publish.sh ENVIRONMENT_FILE BACKUP_SET APPROVAL_RECORD APPROVAL_SIGNATURE APPROVAL_KEYRING'
for utility in bash docker realpath stat grep sed awk sha256sum flock install chown chmod timeout sort python3 dirname find wc tar gpgv; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
docker_selector_inherited=0
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] || docker_selector_inherited=1
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
docker_binary=$(command -v docker)
[[ ! -L /var/run/docker.sock && -S /var/run/docker.sock && $(stat -c '%u:%F' -- /var/run/docker.sock) == '0:socket' ]] ||
    fail '/var/run/docker.sock must be a root-owned Unix socket, not a link'
docker() {
    "$docker_binary" --host unix:///var/run/docker.sock "$@"
}
[[ $(docker info --format '{{.OSType}}') == linux ]] || fail 'the local Docker daemon must run Linux containers'

deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
published=0
cleanup() {
    local status=$?
    trap - EXIT HUP INT TERM
    trap '' HUP INT TERM
    if [[ $published -ne 1 ]]; then
        if bash "$deploy_dir/scripts/Restore-CloseFrontends.sh"; then
            printf '%s\n' 'restore publication failed; project app and Caddy are proven stopped' >&2
        else
            printf '%s\n' 'CRITICAL: restore publication failed and frontend closure could not be proven' >&2
            status=1
        fi
    fi
    exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM
[[ $docker_selector_inherited -eq 0 ]] ||
    fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset; restore publication pins the local Docker socket'

for protected_input in "$1" "$2" "$3" "$4" "$5"; do
    [[ $(realpath -m -s -- "$protected_input") == "$(realpath -e -- "$protected_input")" ]] ||
        fail 'protected input paths must be canonical and contain no links'
done
environment_file=$(realpath -e -- "$1")
backup_set=$(realpath -e -- "$2")
approval_record=$(realpath -e -- "$3")
approval_signature=$(realpath -e -- "$4")
approval_keyring=$(realpath -e -- "$5")
[[ $environment_file == "$deploy_dir/environment.env" ]] || fail 'publication must use the restored same-set environment file'
[[ -d $backup_set && ! -L $backup_set && $(stat -Lc '%u:%a:%F' -- "$backup_set") == '0:700:directory' ]] ||
    fail 'backup set must be a root-owned mode 0700 directory'

assert_secure_file() {
    local path=$1 label=$2 state uid mode links type
    [[ ! -L $path ]] || fail "$label must not be a link"
    state=$(stat -Lc '%u:%a:%h:%F' -- "$path") || fail "could not inspect $label"
    IFS=: read -r uid mode links type <<< "$state"
    [[ $uid == 0 && $links == 1 && ( $type == 'regular file' || $type == 'regular empty file' ) ]] ||
        fail "$label must be a root-owned regular file without additional hard links"
    (( (8#$mode & 0077) == 0 )) || fail "$label must not be accessible by group or other"
}
assert_secure_file "$environment_file" 'environment file'
assert_secure_file "$backup_set/SHA256SUMS" 'backup checksum manifest'
assert_secure_file "$backup_set/images.txt" 'backup image manifest'
assert_secure_file "$approval_record" 'external approval record'
assert_secure_file "$approval_signature" 'external approval signature'
assert_secure_file "$approval_keyring" 'external approval keyring'

environment_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" "$environment_file" || true)
    [[ $count -eq 1 ]] || fail "$name must occur exactly once in the environment file"
    value=$(sed -n "s/^${name}=//p" "$environment_file")
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in the environment file"
    printf '%s' "$value"
}
manifest_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" "$backup_set/images.txt" || true)
    [[ $count -eq 1 ]] || fail "$name is missing or ambiguous in images.txt"
    value=$(sed -n "s/^${name}=//p" "$backup_set/images.txt")
    [[ -n $value ]] || fail "$name is empty in images.txt"
    printf '%s' "$value"
}
approval_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" /proc/$$/fd/7 || true)
    [[ $count -eq 1 ]] || fail "$name is missing or ambiguous in the authenticated approval record"
    value=$(sed -n "s/^${name}=//p" /proc/$$/fd/7)
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in the authenticated approval record"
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

export APP_IMAGE CADDY_IMAGE GFP_ORIGIN SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR
APP_IMAGE=$(environment_value APP_IMAGE)
CADDY_IMAGE=$(environment_value CADDY_IMAGE)
GFP_ORIGIN=$(environment_value GFP_ORIGIN)
SECRETS_DIR=$(environment_value SECRETS_DIR)
MYSQL_TLS_DIR=$(environment_value MYSQL_TLS_DIR)
BACKUP_DIR=$(environment_value BACKUP_DIR)
for directory in "$SECRETS_DIR" "$MYSQL_TLS_DIR" "$BACKUP_DIR"; do
    [[ $directory = /* && $(realpath -m -s -- "$directory") == "$(realpath -e -- "$directory")" && -d $directory ]] ||
        fail 'operator paths must be canonical existing directories'
done

lock_dir=/run/go-file-platform
[[ ! -L $lock_dir ]] || fail 'deployment lock directory must not be a link'
install -d -o root -g root -m 0700 -- "$lock_dir"
[[ $(stat -Lc '%u:%a:%F' -- "$lock_dir") == '0:700:directory' ]] ||
    fail 'deployment lock directory must be root-owned mode 0700'
backup_lock=$lock_dir/backup.lock
renewal_lock=$MYSQL_TLS_DIR/private/renewal.lock
if [[ ${GFP_DEPLOYMENT_LOCKS_HELD:-} == 1 ]]; then
    [[ -e /proc/$$/fd/9 && -e /proc/$$/fd/8 && $backup_lock -ef /proc/$$/fd/9 && $renewal_lock -ef /proc/$$/fd/8 ]] ||
        fail 'inherited deployment lock descriptors do not identify the required lock files'
    flock -n -x 9 || fail 'the inherited backup lock descriptor is not usable'
    flock -n -x 8 || fail 'the inherited renewal lock descriptor is not usable'
else
    [[ ! -L $backup_lock && -f $renewal_lock && ! -L $renewal_lock ]] || fail 'deployment lock files are unavailable'
    exec 9>>"$backup_lock"
    chown root:root -- "$backup_lock"
    chmod 0600 -- "$backup_lock"
    assert_secure_file "$backup_lock" 'backup lock'
    flock -x 9 || fail 'could not acquire the backup lock'
    exec 8>>"$renewal_lock"
    chown root:root -- "$renewal_lock"
    chmod 0600 -- "$renewal_lock"
    assert_secure_file "$renewal_lock" 'renewal lock'
    flock -x 8 || fail 'could not acquire the renewal lock'
fi
export GFP_DEPLOYMENT_LOCKS_HELD=1

expected_members='mysql.sql
app-data.tar
caddy-data.tar
caddy-config.tar
secrets.tar
mysql-tls.tar
deploy-config.tar
images.txt
bind-files.txt'
[[ $(awk '{name=$2; sub(/^\*/, "", name); print name}' "$backup_set/SHA256SUMS") == "$expected_members" ]] ||
    fail 'backup checksum member list is not exact'
expected_set_files=$(printf '%s\nSHA256SUMS\n' "$expected_members" | sort)
[[ $(find "$backup_set" -mindepth 1 -maxdepth 1 -printf '%f\n' | sort) == "$expected_set_files" ]] ||
    fail 'backup set member list is not exact'
for member in $expected_set_files; do
    assert_secure_file "$backup_set/$member" "backup member $member"
done
(cd -- "$backup_set" && sha256sum --strict -c SHA256SUMS >/dev/null) || fail 'backup-set checksum verification failed'
[[ $(manifest_value manifest_version) == 3 ]] || fail 'backup manifest version 3 is required'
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
[[ $(wc -l < "$backup_set/images.txt") -eq 22 &&
    $(sed 's/=.*//' "$backup_set/images.txt" | sort) == "$expected_manifest_keys" ]] ||
    fail 'backup image manifest key set is not exact'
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
assert_exact_archive_tree "$deploy_dir" "$backup_set/deploy-config.tar"
assert_exact_archive_tree "$SECRETS_DIR" "$backup_set/secrets.tar"
assert_exact_archive_tree "$MYSQL_TLS_DIR" "$backup_set/mysql-tls.tar" private/renewal.lock
tar --numeric-owner -C "$deploy_dir" --compare -f "$backup_set/deploy-config.tar" ||
    fail 'installed deployment files differ from the backup'
tar --numeric-owner -C "$SECRETS_DIR" --compare -f "$backup_set/secrets.tar" ||
    fail 'installed secrets differ from the backup'
tar --numeric-owner -C "$MYSQL_TLS_DIR" --compare -f "$backup_set/mysql-tls.tar" ||
    fail 'installed MySQL TLS files differ from the backup'
deployment_digest=$(manifest_value deployment_tree_digest)
[[ $deployment_digest =~ ^[0-9a-f]{64}$ &&
    $(deployment_tree_digest "$deploy_dir" environment.env) == "$deployment_digest" ]] ||
    fail 'installed deployment tree differs from the backup manifest'

exec 7<"$approval_record"
exec 6<"$approval_signature"
exec 5<"$approval_keyring"
approval_descriptor=/proc/$$/fd/7
signature_descriptor=/proc/$$/fd/6
keyring_descriptor=/proc/$$/fd/5
[[ $approval_record -ef $approval_descriptor && $approval_signature -ef $signature_descriptor &&
    $approval_keyring -ef $keyring_descriptor ]] || fail 'could not pin the approval inputs'
approval_hash_before=$(sha256sum "$approval_descriptor" | awk '{print $1}')
signature_hash_before=$(sha256sum "$signature_descriptor" | awk '{print $1}')
keyring_hash_before=$(sha256sum "$keyring_descriptor" | awk '{print $1}')
gpgv --keyring "$keyring_descriptor" -- "$signature_descriptor" "$approval_descriptor" ||
    fail 'external approval signature verification failed'
[[ $(sha256sum "$approval_descriptor" | awk '{print $1}') == "$approval_hash_before" &&
    $(sha256sum "$signature_descriptor" | awk '{print $1}') == "$signature_hash_before" &&
    $(sha256sum "$keyring_descriptor" | awk '{print $1}') == "$keyring_hash_before" ]] ||
    fail 'approval inputs changed during signature verification'
expected_approval_keys='acceptance_artifacts
acceptance_resource_id
acceptance_share_id
app_container_id
authority_decision
backup_set
backup_set_sha256
caddy_container_id
monotonic_checkpoint
mysql_container_id
restore_acceptance'
[[ $(wc -l < "$approval_descriptor") -eq 11 &&
    $(sed 's/=.*//' "$approval_descriptor" | sort) == "$expected_approval_keys" ]] ||
    fail 'authenticated approval record key set is not exact'
set_checksum=$(sha256sum "$backup_set/SHA256SUMS" | awk '{print $1}')
[[ $(approval_value backup_set) == "$backup_set" ]] || fail 'approval record identifies another backup set'
[[ $(approval_value backup_set_sha256) == "$set_checksum" ]] || fail 'approval record identifies another backup-set checksum'
[[ $(approval_value authority_decision) == approve ]] || fail 'external authority did not approve publication'
[[ $(approval_value monotonic_checkpoint) =~ ^[^[:space:]]+$ ]] || fail 'approval record has no monotonic checkpoint'
[[ $(approval_value restore_acceptance) == PASS ]] || fail 'approval record does not authenticate a passing restore acceptance'
[[ $(approval_value acceptance_artifacts) == revoked_share,deleted_resource,logged_out_session ]] ||
    fail 'approval record does not authenticate acceptance cleanup'
for name in app_container_id caddy_container_id mysql_container_id; do
    [[ $(approval_value "$name") =~ ^[0-9a-f]{64}$ ]] || fail "approval record has an invalid $name"
done
for name in acceptance_share_id acceptance_resource_id; do
    [[ $(approval_value "$name") =~ ^[1-9][0-9]*$ ]] || fail "approval record has an invalid $name"
done

compose_base=(docker compose --project-name go-file-platform --env-file "$environment_file" -f "$deploy_dir/compose.yml")
compose_restore=("${compose_base[@]}" -f "$deploy_dir/compose.restore.yml")
"${compose_base[@]}" config --quiet
"${compose_restore[@]}" config --quiet
"${compose_restore[@]}" config --format json | python3 -c \
    'import json,sys; services=json.load(sys.stdin)["services"]; raise SystemExit(0 if all(service.get("ports") in (None, []) for service in services.values()) else 1)' ||
    fail 'restore Compose model publishes a service port'
base_hashes=$("${compose_base[@]}" config --hash '*') || fail 'could not calculate base Compose hashes'
restore_hashes=$("${compose_restore[@]}" config --hash '*') || fail 'could not calculate restore Compose hashes'
app_ref=$(manifest_value app_image_ref)
caddy_ref=$(manifest_value caddy_image_ref)
mysql_ref=$(manifest_value mysql_image_ref)
helper_ref=$(manifest_value data_helper_image_ref)
app_id=$(manifest_value app_image_id)
caddy_id=$(manifest_value caddy_image_id)
mysql_id=$(manifest_value mysql_image_id)
helper_id=$(manifest_value data_helper_image_id)
[[ $app_ref == "$APP_IMAGE" && $caddy_ref == "$CADDY_IMAGE" ]] ||
    fail 'current environment image pins differ from the backup'
configured_images=$("${compose_base[@]}" config --images | sort) || fail 'could not inspect configured images'
expected_images=$(printf '%s\n' "$app_ref" "$caddy_ref" "$mysql_ref" "$helper_ref" | sort)
[[ $configured_images == "$expected_images" ]] || fail 'current Compose model does not use the backed-up image set'
for spec in "$app_ref|$app_id" "$caddy_ref|$caddy_id" "$mysql_ref|$mysql_id" "$helper_ref|$helper_id"; do
    ref=${spec%|*}
    id=${spec#*|}
    [[ $ref =~ ^[^[:space:]]+@sha256:[0-9a-f]{64}$ && $id =~ ^sha256:[0-9a-f]{64}$ ]] ||
        fail 'backup image identity is invalid'
    [[ $(docker image inspect --format '{{.Id}}' "$ref") == "$id" ]] ||
        fail "local image ID differs from the backup: $ref"
done
hash_for() {
    local hashes=$1 service=$2 count value
    count=$(awk -v service="$service" '$1 == service { count++ } END { print count + 0 }' <<< "$hashes")
    [[ $count -eq 1 ]] || fail "Compose hash for $service is missing or ambiguous"
    value=$(awk -v service="$service" '$1 == service { print $2 }' <<< "$hashes")
    [[ $value =~ ^[0-9a-f]{64}$ ]] || fail "Compose hash for $service is invalid"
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
    local service=$1 container=$2 source=$3 destination=$4 key=${5:-} source_value read_write output digest
    [[ -f $source && ! -L $source ]] || fail "$service bind source is not a regular non-link file: $source"
    source_value=$(docker inspect --format "{{range .Mounts}}{{if and (eq .Type \"bind\") (eq .Destination \"${destination}\")}}{{println .Source}}{{end}}{{end}}" "$container") ||
        fail "could not inspect $service bind source at $destination"
    [[ $source_value == "$source" ]] || fail "$service bind source differs at $destination"
    read_write=$(docker inspect --format "{{range .Mounts}}{{if and (eq .Type \"bind\") (eq .Destination \"${destination}\")}}{{println .RW}}{{end}}{{end}}" "$container") ||
        fail "could not inspect $service bind access at $destination"
    [[ $read_write == false ]] || fail "$service bind is not read-only at $destination"
    output=$(sha256sum -- "$source") || fail "could not hash $service bind source at $destination"
    digest=${output%% *}
    if [[ -n $key ]]; then
        [[ $digest == "$(bind_digest_for "$key")" ]] || fail "$service host bind differs from the backup at $destination"
    fi
    output=$(docker cp "$container:$destination" - | tar -xOf - | sha256sum) ||
        fail "could not hash $service mounted bind at $destination"
    [[ ${output%% *} == "$digest" ]] || fail "$service mounted bind is stale or altered at $destination"
}

assert_all_bind_files() {
    local app_container=$1 caddy_container=$2 mysql_container=$3 init_container=$4
    assert_bind_destinations "$init_container" app-data-init '/run/gfp-init/app-data-init.sh'
    assert_bind_destinations "$app_container" app $'/run/mysql-ca/ca.pem\n/run/secrets/gfp/audit_hmac_key\n/run/secrets/gfp/csrf_hmac_key\n/run/secrets/gfp/mysql_dsn\n/run/secrets/gfp/session_hmac_key\n/run/secrets/gfp/share_hmac_key\n/run/secrets/gfp/token_hmac_key'
    assert_bind_destinations "$mysql_container" mysql $'/docker-entrypoint-initdb.d/10-gfp-app.sql\n/etc/mysql/conf.d/gfp.cnf\n/etc/mysql/gfp-ca.pem\n/etc/mysql/gfp-server-cert.pem\n/etc/mysql/gfp-server-key.pem\n/etc/mysql/gfp-startup.sql\n/run/secrets/mysql_app_password\n/run/secrets/mysql_health.cnf\n/run/secrets/mysql_root_password'
    assert_bind_destinations "$caddy_container" caddy '/etc/caddy/Caddyfile'

    assert_bind_file app-data-init "$init_container" "$deploy_dir/app-data-init.sh" /run/gfp-init/app-data-init.sh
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
for service in app caddy mysql; do
    [[ $(hash_for "$base_hashes" "$service") == "$(manifest_value "${service}_config_hash")" ]] ||
        fail "$service base Compose configuration differs from the backup"
    container=$("${compose_restore[@]}" ps -q "$service")
    [[ $container == "$(approval_value "${service}_container_id")" ]] ||
        fail "$service is not the exact externally approved acceptance container"
    [[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.config-hash"}}' "$container") == "$(hash_for "$restore_hashes" "$service")" ]] ||
        fail "$service no longer matches the accepted restore configuration"
    ports=$(docker inspect --format '{{json .HostConfig.PortBindings}}' "$container")
    [[ $ports == '{}' || $ports == null ]] || fail "$service acquired a host port before approval publication"
    [[ -z $(docker port "$container") ]] || fail "$service publishes a host port before approval publication"
done
accepted_init=$("${compose_restore[@]}" ps -aq app-data-init)
[[ $accepted_init =~ ^[0-9a-f]{64}$ ]] || fail 'could not identify the accepted app-data-init container'
[[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.config-hash"}}' "$accepted_init") == "$(hash_for "$restore_hashes" app-data-init)" &&
    $(docker inspect --format '{{.Config.Image}}' "$accepted_init") == "$helper_ref" &&
    $(docker inspect --format '{{.Image}}' "$accepted_init") == "$helper_id" &&
    $(docker inspect --format '{{.State.Running}}:{{.State.ExitCode}}' "$accepted_init") == false:0 ]] ||
    fail 'accepted app-data-init identity or completion state is invalid'
accepted_containers=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform | sort) ||
    fail 'could not enumerate accepted project containers'
expected_accepted_containers=$(printf '%s\n' "$accepted_init" \
    "$(approval_value app_container_id)" "$(approval_value caddy_container_id)" "$(approval_value mysql_container_id)" | sort)
[[ $accepted_containers == "$expected_accepted_containers" ]] || fail 'accepted project container set is not exact'
assert_all_bind_files "$(approval_value app_container_id)" "$(approval_value caddy_container_id)" \
    "$(approval_value mysql_container_id)" "$accepted_init"

"${compose_base[@]}" up -d --force-recreate --wait

for service in app caddy mysql; do
    container=$("${compose_base[@]}" ps -q "$service")
    [[ $container =~ ^[0-9a-f]{64}$ ]] || fail "could not identify the public $service container"
    [[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.config-hash"}}' "$container") == "$(hash_for "$base_hashes" "$service")" ]] ||
        fail "$service does not match the base Compose configuration after publication"
    [[ $(docker inspect --format '{{.Config.Image}}' "$container") == "$(manifest_value "${service}_image_ref")" &&
        $(docker inspect --format '{{.Image}}' "$container") == "$(manifest_value "${service}_image_id")" ]] ||
        fail "$service image identity differs after publication"
done
public_app=$("${compose_base[@]}" ps -q app)
public_caddy=$("${compose_base[@]}" ps -q caddy)
public_mysql=$("${compose_base[@]}" ps -q mysql)
public_init=$("${compose_base[@]}" ps -aq app-data-init)
[[ $public_init =~ ^[0-9a-f]{64}$ ]] || fail 'could not identify the public app-data-init container'
[[ $(docker inspect --format '{{index .Config.Labels "com.docker.compose.config-hash"}}' "$public_init") == "$(hash_for "$base_hashes" app-data-init)" &&
    $(docker inspect --format '{{.Config.Image}}' "$public_init") == "$helper_ref" &&
    $(docker inspect --format '{{.Image}}' "$public_init") == "$helper_id" &&
    $(docker inspect --format '{{.State.Running}}:{{.State.ExitCode}}' "$public_init") == false:0 ]] ||
    fail 'public app-data-init identity or completion state is invalid'
public_containers=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform | sort) ||
    fail 'could not enumerate public project containers'
expected_public_containers=$(printf '%s\n' "$public_init" "$public_app" "$public_caddy" "$public_mysql" | sort)
[[ $public_containers == "$expected_public_containers" ]] || fail 'public project container set is not exact'
assert_all_bind_files "$public_app" "$public_caddy" "$public_mysql" "$public_init"
for container in "$public_app" "$public_mysql"; do
    ports=$(docker inspect --format '{{json .HostConfig.PortBindings}}' "$container")
    [[ $ports == '{}' || $ports == null ]] || fail 'app or MySQL has host port bindings after publication'
    [[ -z $(docker port "$container") ]] || fail 'app or MySQL publishes a host port after publication'
done
for spec in \
    "database|$public_app|$public_mysql" \
    "edge|$public_caddy" \
    "proxy|$public_app|$public_caddy"; do
    IFS='|' read -r network first second <<< "$spec"
    actual=$(docker network inspect --format '{{range $id, $_ := .Containers}}{{println $id}}{{end}}' "go-file-platform_$network" | sort) ||
        fail "could not inspect public $network network membership"
    expected=$(printf '%s\n' "$first" ${second:+"$second"} | sort)
    [[ $actual == "$expected" ]] || fail "public $network network membership is not exact"
done
for spec in \
    "app_data|$public_init|$public_app" \
    "mysql_data|$public_mysql" \
    "caddy_data|$public_caddy" \
    "caddy_config|$public_caddy"; do
    IFS='|' read -r volume first second <<< "$spec"
    actual=$(docker ps --no-trunc -aq --filter "volume=go-file-platform_$volume" | sort) ||
        fail "could not inspect public $volume volume consumers"
    expected=$(printf '%s\n' "$first" ${second:+"$second"} | sort)
    [[ $actual == "$expected" ]] || fail "public $volume volume consumers are not exact"
done
[[ $(docker inspect --format '{{(index .NetworkSettings.Networks "go-file-platform_database").IPAddress}}|{{(index .NetworkSettings.Networks "go-file-platform_proxy").IPAddress}}' "$public_app") == '172.30.20.2|172.30.10.3' ]] ||
    fail 'public app network addresses differ'
[[ $(docker inspect --format '{{(index .NetworkSettings.Networks "go-file-platform_edge").IPAddress}}|{{(index .NetworkSettings.Networks "go-file-platform_proxy").IPAddress}}' "$public_caddy") == '172.30.30.2|172.30.10.2' ]] ||
    fail 'public Caddy network addresses differ'
[[ $(docker inspect --format '{{(index .NetworkSettings.Networks "go-file-platform_database").IPAddress}}' "$public_mysql") == '172.30.20.3' ]] ||
    fail 'public MySQL network address differs'
docker inspect --format '{{json .HostConfig.PortBindings}}' "$public_caddy" | python3 -c '
import json, sys
bindings = json.load(sys.stdin)
expected = {"80/tcp": "80", "443/tcp": "443", "443/udp": "443"}
assert set(bindings) == set(expected)
for port, host_port in expected.items():
    assert len(bindings[port]) == 1
    assert bindings[port][0]["HostPort"] == host_port
    assert bindings[port][0]["HostIp"] in ("", "0.0.0.0")
' || fail 'Caddy does not publish the exact approved port set'
[[ $(docker inspect --format '{{.State.Health.Status}}' "$public_caddy") == healthy ]] || fail 'public Caddy is not healthy'
[[ $(docker inspect --format '{{.State.Health.Status}}' "$public_mysql") == healthy ]] || fail 'public MySQL is not healthy'

printf 'restore_publication=PASS\napp_container_id=%s\ncaddy_container_id=%s\nmysql_container_id=%s\nbackup_set_sha256=%s\n' \
    "$public_app" "$public_caddy" "$public_mysql" "$set_checksum"
published=1
