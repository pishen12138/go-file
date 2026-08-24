#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Verify-BackupSet.sh as root'
[[ $# -eq 2 ]] || fail 'usage: Verify-BackupSet.sh DEPLOY_TARGET BACKUP_SET'
[[ ${GFP_ALLOW_UNENCRYPTED_BACKUP_TEST_ONLY:-} == 1 ]] ||
    fail 'NO-GO: schema-v6 checksum-only test backups are not production backups; encrypted-recipient and signature verification are required'
for utility in realpath stat grep sed awk sha256sum sort dirname find wc tar python3 docker openssl; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] || fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset'
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
docker_binary=$(command -v docker)
[[ ! -L /var/run/docker.sock && -S /var/run/docker.sock && $(stat -c '%u:%F' -- /var/run/docker.sock) == '0:socket' ]] ||
    fail '/var/run/docker.sock must be a root-owned Unix socket, not a link'
docker() { "$docker_binary" --host unix:///var/run/docker.sock "$@"; }
[[ $(docker info --format '{{.OSType}}') == linux ]] || fail 'the local Docker daemon must run Linux containers'
compose_version=$(docker compose version --short) || fail 'could not determine Docker Compose version'
[[ $compose_version =~ ^v?([0-9]+)\. && ${BASH_REMATCH[1]} -ge 5 ]] || fail 'Docker Compose 5 or newer is required'
control_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
canonical_directory() {
    local input=$1 label=$2 lexical canonical
    lexical=$(realpath -m -s -- "$input") || fail "could not normalize $label"
    canonical=$(realpath -e -- "$input") || fail "$label does not exist"
    [[ $input == "$canonical" && $lexical == "$canonical" && -d $canonical && ! -L $canonical ]] ||
        fail "$label must be an exact canonical non-link directory"
    printf '%s' "$canonical"
}

assert_secure_ancestors() {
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
    [[ -f $path && ! -L $path && $(realpath -m -s -- "$path") == "$(realpath -e -- "$path")" ]] ||
        fail "$label must be a canonical regular non-link file"
    state=$(stat -Lc '%u:%a:%h:%F' -- "$path") || fail "could not inspect $label"
    IFS=: read -r uid mode links type <<< "$state"
    [[ $uid == 0 && $links == 1 && $type == 'regular file' ]] || fail "$label must be root-owned without additional hard links"
    (( (8#$mode & 0077) == 0 )) || fail "$label must not be accessible by group or other"
}

assert_trusted_code_file() {
    local path=$1 state uid mode links type
    [[ -f $path && ! -L $path && $(realpath -m -s -- "$path") == "$(realpath -e -- "$path")" ]] ||
        fail "trusted control helper must be a canonical regular non-link file: $path"
    state=$(stat -Lc '%u:%a:%h:%F' -- "$path") || fail "could not inspect trusted control helper: $path"
    IFS=: read -r uid mode links type <<< "$state"
    [[ $uid == 0 && $links == 1 && $type == 'regular file' ]] ||
        fail "trusted control helper must be root-owned without additional hard links: $path"
    (( (8#$mode & 0022) == 0 )) || fail "trusted control helper must not be group- or other-writable: $path"
    assert_secure_ancestors "$(dirname -- "$path")" 'trusted control helper'
}

assert_secure_ancestors "$control_dir" 'trusted control deployment'
for helper in Check-Deployment-Host.sh Verify-BackupSet.sh Restore-CloseFrontends.sh Assert-Frontend-Network.sh Assert-Managed-Networks.sh \
    Validate-Environment-Names.py Validate-Authority.py Validate-Operator-Assets.py Verify-MySQL-PKI.sh \
    Verify-Direct-TLS.sh Portable-Compose-Hashes.py; do
    assert_trusted_code_file "$control_dir/scripts/$helper"
done
if [[ ${GFP_DEV_ALLOW_UNSUPPORTED_HOST:-} == 1 ]]; then
    bash "$control_dir/scripts/Check-Deployment-Host.sh" --dev-bypass
else
    bash "$control_dir/scripts/Check-Deployment-Host.sh" --require-supported
fi

environment_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" "$ENV_FILE" || true)
    [[ $count -eq 1 ]] || fail "$name is missing or ambiguous in the restored environment file"
    value=$(sed -n "s/^${name}=//p" "$ENV_FILE")
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in the restored environment file"
    printf '%s' "$value"
}

environment_count() {
    grep -c "^$1=" "$ENV_FILE" || true
}

optional_environment_value() {
    local name=$1 default=$2 count value
    count=$(environment_count "$name")
    [[ $count -le 1 ]] || fail "$name is ambiguous in the restored environment file"
    if [[ $count -eq 0 ]]; then
        printf '%s' "$default"
        return
    fi
    value=$(sed -n "s/^${name}=//p" "$ENV_FILE")
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in the restored environment file"
    printf '%s' "$value"
}

validate_endpoint() {
    local listen=$1 bind=$2 published=$3 target=$4 label=$5
    [[ $published =~ ^[1-9][0-9]{0,4}$ && $published -le 65535 ]] || fail "$label publication port is invalid"
    python3 -I - "$listen" "$bind" "$target" <<'PY' || fail "$label listener and publication bind must contain canonical IP addresses"
import ipaddress, sys
listen, bind, expected_port = sys.argv[1:]
try:
    if listen.startswith("["):
        closing = listen.index("]")
        host, port = listen[1:closing], listen[closing + 2:]
        valid_shape = listen[closing + 1:closing + 2] == ":"
    else:
        host, port = listen.rsplit(":", 1)
        valid_shape = True
    valid = valid_shape and str(ipaddress.ip_address(host)) == host and port == expected_port
    valid = valid and str(ipaddress.ip_address(bind)) == bind
except (ValueError, IndexError):
    valid = False
raise SystemExit(0 if valid else 1)
PY
}

manifest_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" "$SET/images.txt" || true)
    [[ $count -eq 1 ]] || fail "$name is missing or ambiguous in images.txt"
    value=$(sed -n "s/^${name}=//p" "$SET/images.txt")
    [[ -n $value ]] || fail "$name is empty in images.txt"
    printf '%s' "$value"
}

file_digest() {
    local output
    output=$(sha256sum -- "$1") || fail "could not hash $2"
    [[ ${output%% *} =~ ^[0-9a-f]{64}$ ]] || fail "invalid SHA-256 output for $2"
    printf '%s' "${output%% *}"
}

deployment_tree_digest() {
    local root=$1 excluded=${2:-} output path path_digest
    output=$(
        cd -- "$root"
        find . -mindepth 1 -printf '%p\0' | sort -z | while IFS= read -r -d '' path; do
            [[ -n $excluded && $path == "./$excluded" ]] && continue
            if [[ -f $path && ! -L $path ]]; then
                printf 'file\0%s\0%s\0' "$path" "$(stat -Lc '%u:%g:%a:%s' -- "$path")"
                path_digest=$(sha256sum -- "$path") || exit 1
                printf '%s\0' "${path_digest%% *}"
            elif [[ -d $path && ! -L $path ]]; then
                printf 'directory\0%s\0%s\0' "$path" "$(stat -Lc '%u:%g:%a' -- "$path")"
            else
                exit 1
            fi
        done | sha256sum
    ) || fail 'could not calculate the installed deployment-tree digest'
    printf '%s' "${output%% *}"
}

assert_exact_archive_tree() {
    local root=$1 archive=$2
    shift 2
    python3 -I - "$root" "$archive" "$@" <<'PY' || fail "installed tree differs from archive: $root"
import os, pathlib, stat, sys, tarfile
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
for directory, directories, files in os.walk(root, followlinks=False):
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
    tar --numeric-owner -C "$root" --compare -f "$archive" >/dev/null || fail "installed files differ from archive: $root"
}

DEPLOY_TARGET=$(canonical_directory "$1" DEPLOY_TARGET)
SET=$(canonical_directory "$2" 'backup set')
[[ $control_dir != "$DEPLOY_TARGET" && $control_dir != "$DEPLOY_TARGET"/* && $DEPLOY_TARGET != "$control_dir"/* ]] ||
    fail 'run verification from a separate trusted control deployment, never from DEPLOY_TARGET'
assert_secure_ancestors "$DEPLOY_TARGET" DEPLOY_TARGET
assert_secure_ancestors "$SET" 'backup set'
[[ $(stat -Lc '%u:%a:%F' -- "$SET") == '0:700:directory' ]] || fail 'backup set must be root-owned mode 0700'
ENV_FILE=$DEPLOY_TARGET/environment.env
assert_secure_file "$ENV_FILE" 'restored environment file'

expected_members='mysql.sql
app-data.tar
secrets.tar
mysql-tls.tar
deploy-config.tar
images.txt
bind-files.txt'
assert_secure_file "$SET/SHA256SUMS" 'backup checksum manifest'
actual_members=$(awk '{name=$2; sub(/^\*/, "", name); print name}' "$SET/SHA256SUMS")
[[ $actual_members == "$expected_members" ]] || fail 'backup checksum member list is not exact; legacy backup sets are unsupported'
expected_set_files=$(printf '%s\nSHA256SUMS\n' "$expected_members" | sort)
actual_set_files=$(find "$SET" -mindepth 1 -maxdepth 1 -printf '%f\n' | sort)
[[ $actual_set_files == "$expected_set_files" ]] || fail 'backup set member list is not exact'
for member in $expected_set_files; do
    assert_secure_file "$SET/$member" "backup member $member"
    [[ $(stat -c '%a' -- "$SET/$member") == 600 ]] || fail "backup member must be mode 0600: $member"
done
(cd -- "$SET" && sha256sum --strict -c SHA256SUMS >/dev/null) || fail 'backup-set checksum verification failed'

expected_manifest_keys='app_config_hash
app_container_id
app_data_init_config_hash
app_data_volume
app_image_id
app_image_ref
app_was_running
backup_authenticity
backup_confidentiality
data_helper_image_id
data_helper_image_ref
deployment_tree_digest
edge_identity
manifest_version
mysql_config_hash
mysql_container_id
mysql_image_id
mysql_image_ref
mysql_was_running
transport_allowed_hosts
transport_endpoint_count
transport_host_policy
transport_http_access
transport_http_acknowledged
transport_http_listener_restore_policy
transport_mode
transport_primary_kind
transport_primary_listen_addr
transport_primary_publish_bind
transport_primary_publish_port
transport_probe_host
transport_readiness_kind
transport_secondary_kind
transport_secondary_listen_addr
transport_secondary_publish_bind
transport_secondary_publish_port
transport_trusted_proxy_cidrs'
actual_manifest_keys=$(sed 's/=.*//' "$SET/images.txt" | sort)
[[ $actual_manifest_keys == "$expected_manifest_keys" && $(wc -l < "$SET/images.txt") -eq 37 ]] ||
    fail 'backup manifest key set is not schema v6'
[[ $(manifest_value manifest_version) == 6 ]] || fail 'backup manifest version 6 is required; legacy manifests are unsupported'
[[ $(manifest_value edge_identity) == external-unmanaged ]] || fail 'backup incorrectly claims ownership of edge identity'
[[ $(manifest_value backup_confidentiality) == unencrypted-test-only &&
    $(manifest_value backup_authenticity) == checksum-only-test-only ]] || fail 'backup safety classification is invalid'
for service in app mysql; do
    [[ $(manifest_value "${service}_container_id") =~ ^[0-9a-f]{64}$ ]] || fail "recorded $service container ID is invalid"
    [[ $(manifest_value "${service}_config_hash") =~ ^[0-9a-f]{64}$ ]] || fail "recorded $service config hash is invalid"
done
for name in app_image_id mysql_image_id data_helper_image_id; do
    [[ $(manifest_value "$name") =~ ^sha256:[0-9a-f]{64}$ ]] || fail "recorded $name is invalid"
done
[[ $(manifest_value app_data_init_config_hash) =~ ^[0-9a-f]{64}$ ]] || fail 'recorded app-data-init config hash is invalid'
[[ $(manifest_value app_was_running) == true && $(manifest_value mysql_was_running) == true ]] || fail 'backup must record running app and MySQL containers'
[[ $(manifest_value app_data_volume) == go-file-platform_app_data ]] || fail 'recorded app data volume is invalid'
[[ $(manifest_value deployment_tree_digest) =~ ^[0-9a-f]{64}$ ]] || fail 'recorded deployment-tree digest is invalid'

# Authenticate the complete installed tree against the already checksummed
# archive before invoking any path beneath DEPLOY_TARGET.
assert_exact_archive_tree "$DEPLOY_TARGET" "$SET/deploy-config.tar"
[[ $(deployment_tree_digest "$DEPLOY_TARGET" environment.env) == "$(manifest_value deployment_tree_digest)" ]] ||
    fail 'installed deployment tree differs from matching backup set'
python3 -I "$control_dir/scripts/Validate-Environment-Names.py" "$ENV_FILE" >/dev/null ||
    fail 'restored environment file contains an unknown, duplicate, or malformed entry'

[[ $(environment_count GFP_ORIGIN) -eq 0 && $(environment_count GFP_TLS_MODE) -eq 0 ]] ||
    fail 'GFP_ORIGIN and GFP_TLS_MODE are rejected legacy variables'
unset APP_IMAGE GFP_TRANSPORT_MODE GFP_HOST_POLICY GFP_PROBE_HOST GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT
unset GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT
unset GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE GFP_TRUSTED_PROXY_CIDRS GFP_ALLOWED_HOSTS GFP_HTTP_ACCESS GFP_INSECURE_HTTP_ACKNOWLEDGEMENT
export APP_IMAGE GFP_TRANSPORT_MODE GFP_HOST_POLICY GFP_PROBE_HOST
export SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR
for name in APP_IMAGE GFP_TRANSPORT_MODE GFP_HOST_POLICY GFP_PROBE_HOST SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR; do
    printf -v "$name" '%s' "$(environment_value "$name")"
    export "$name"
done
[[ $APP_IMAGE =~ ^[^[:space:]]+@sha256:[0-9a-f]{64}$ && $(manifest_value app_image_ref) == "$APP_IMAGE" ]] || fail 'restored APP_IMAGE differs from backup identity'
for directory_name in SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR; do
    printf -v "$directory_name" '%s' "$(canonical_directory "${!directory_name}" "$directory_name")"
    export "$directory_name"
    assert_secure_ancestors "${!directory_name}" "$directory_name"
done
compose_files=(-f "$DEPLOY_TARGET/compose.yml")
case $GFP_TRANSPORT_MODE in
direct-http)
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE GFP_TRUSTED_PROXY_CIDRS; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with restored direct-http"
    done
    export GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT
    GFP_LISTEN_ADDR=$(environment_value GFP_LISTEN_ADDR)
    GFP_LISTEN_BIND=$(environment_value GFP_LISTEN_BIND)
    GFP_LISTEN_PORT=$(environment_value GFP_LISTEN_PORT)
    validate_endpoint "$GFP_LISTEN_ADDR" "$GFP_LISTEN_BIND" "$GFP_LISTEN_PORT" 3000 'restored direct HTTP'
    transport_override=$DEPLOY_TARGET/compose.direct-http.yml
    probe_scheme=http
    [[ $(manifest_value transport_trusted_proxy_cidrs) == none ]] || fail 'direct HTTP backup records a proxy contract'
    transport_endpoint_count=1
    transport_primary_kind=http
    transport_primary_listen_addr=$GFP_LISTEN_ADDR
    transport_primary_publish_bind=$GFP_LISTEN_BIND
    transport_primary_publish_port=$GFP_LISTEN_PORT
    transport_secondary_kind=none
    transport_secondary_listen_addr=none
    transport_secondary_publish_bind=none
    transport_secondary_publish_port=none
    transport_readiness_kind=http
    transport_http_listener_restore_policy=not-applicable
    ;;
direct-https)
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT GFP_TRUSTED_PROXY_CIDRS; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with restored direct-https"
    done
    export GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT
    GFP_LISTEN_ADDR=$(environment_value GFP_LISTEN_ADDR)
    GFP_LISTEN_BIND=$(environment_value GFP_LISTEN_BIND)
    GFP_LISTEN_PORT=$(environment_value GFP_LISTEN_PORT)
    validate_endpoint "$GFP_LISTEN_ADDR" "$GFP_LISTEN_BIND" "$GFP_LISTEN_PORT" 3000 'restored direct HTTPS'
    transport_override=$DEPLOY_TARGET/compose.direct-https.yml
    probe_scheme=https
    [[ $(manifest_value transport_trusted_proxy_cidrs) == none ]] || fail 'direct HTTPS backup records a proxy contract'
    export GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE
    GFP_TLS_CERT_FILE=$(environment_value GFP_TLS_CERT_FILE)
    GFP_TLS_KEY_FILE=$(environment_value GFP_TLS_KEY_FILE)
    [[ $GFP_TLS_CERT_FILE = /* && $GFP_TLS_KEY_FILE = /* ]] || fail 'restored direct HTTPS certificate and key paths must be absolute'
    transport_endpoint_count=1
    transport_primary_kind=https
    transport_primary_listen_addr=$GFP_LISTEN_ADDR
    transport_primary_publish_bind=$GFP_LISTEN_BIND
    transport_primary_publish_port=$GFP_LISTEN_PORT
    transport_secondary_kind=none
    transport_secondary_listen_addr=none
    transport_secondary_publish_bind=none
    transport_secondary_publish_port=none
    transport_readiness_kind=https
    transport_http_listener_restore_policy=not-applicable
    ;;
direct-dual)
    for name in GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT GFP_TRUSTED_PROXY_CIDRS; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with restored direct-dual"
    done
    export GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT; do
        printf -v "$name" '%s' "$(environment_value "$name")"
        export "$name"
    done
    validate_endpoint "$GFP_HTTPS_LISTEN_ADDR" "$GFP_HTTPS_LISTEN_BIND" "$GFP_HTTPS_LISTEN_PORT" 3443 'restored direct dual HTTPS'
    validate_endpoint "$GFP_HTTP_LISTEN_ADDR" "$GFP_HTTP_LISTEN_BIND" "$GFP_HTTP_LISTEN_PORT" 3000 'restored direct dual HTTP'
    [[ $GFP_HTTPS_LISTEN_PORT != "$GFP_HTTP_LISTEN_PORT" ]] || fail 'restored direct-dual publication ports must differ'
    transport_override=$DEPLOY_TARGET/compose.direct-dual.yml
    probe_scheme=https
    [[ $(manifest_value transport_trusted_proxy_cidrs) == none ]] || fail 'direct dual backup records a proxy contract'
    export GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE
    GFP_TLS_CERT_FILE=$(environment_value GFP_TLS_CERT_FILE)
    GFP_TLS_KEY_FILE=$(environment_value GFP_TLS_KEY_FILE)
    [[ $GFP_TLS_CERT_FILE = /* && $GFP_TLS_KEY_FILE = /* ]] || fail 'restored direct dual certificate and key paths must be absolute'
    transport_endpoint_count=2
    transport_primary_kind=https
    transport_primary_listen_addr=$GFP_HTTPS_LISTEN_ADDR
    transport_primary_publish_bind=$GFP_HTTPS_LISTEN_BIND
    transport_primary_publish_port=$GFP_HTTPS_LISTEN_PORT
    transport_secondary_kind=http
    transport_secondary_listen_addr=$GFP_HTTP_LISTEN_ADDR
    transport_secondary_publish_bind=$GFP_HTTP_LISTEN_BIND
    transport_secondary_publish_port=$GFP_HTTP_LISTEN_PORT
    transport_readiness_kind=https
    transport_http_listener_restore_policy=force-disabled
    ;;
trusted-proxy)
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with restored trusted-proxy"
    done
    export GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT
    GFP_LISTEN_ADDR=$(environment_value GFP_LISTEN_ADDR)
    GFP_LISTEN_BIND=$(environment_value GFP_LISTEN_BIND)
    GFP_LISTEN_PORT=$(environment_value GFP_LISTEN_PORT)
    validate_endpoint "$GFP_LISTEN_ADDR" "$GFP_LISTEN_BIND" "$GFP_LISTEN_PORT" 3000 'restored trusted proxy backend'
    [[ $GFP_LISTEN_BIND == 127.0.0.1 ]] || fail 'restored trusted-proxy backend publication must bind exactly to 127.0.0.1'
    transport_override=$DEPLOY_TARGET/compose.trusted-proxy.yml
    probe_scheme=https
    export GFP_TRUSTED_PROXY_CIDRS
    GFP_TRUSTED_PROXY_CIDRS=$(environment_value GFP_TRUSTED_PROXY_CIDRS)
    [[ $GFP_TRUSTED_PROXY_CIDRS == 172.30.10.1/32 ]] ||
        fail 'restored GFP_TRUSTED_PROXY_CIDRS must be the fixed managed frontend gateway 172.30.10.1/32'
    [[ $(manifest_value transport_trusted_proxy_cidrs) == "$GFP_TRUSTED_PROXY_CIDRS" ]] || fail 'restored trusted-proxy contract differs from backup'
    transport_endpoint_count=1
    transport_primary_kind=proxy-backend
    transport_primary_listen_addr=$GFP_LISTEN_ADDR
    transport_primary_publish_bind=$GFP_LISTEN_BIND
    transport_primary_publish_port=$GFP_LISTEN_PORT
    transport_secondary_kind=none
    transport_secondary_listen_addr=none
    transport_secondary_publish_bind=none
    transport_secondary_publish_port=none
    transport_readiness_kind=internal-http
    transport_http_listener_restore_policy=not-applicable
    ;;
*) fail 'restored transport mode is invalid' ;;
esac
[[ $(manifest_value transport_mode) == "$GFP_TRANSPORT_MODE" &&
    $(manifest_value transport_host_policy) == "$GFP_HOST_POLICY" &&
    $(manifest_value transport_probe_host) == "$GFP_PROBE_HOST" &&
    $(manifest_value transport_endpoint_count) == "$transport_endpoint_count" &&
    $(manifest_value transport_primary_kind) == "$transport_primary_kind" &&
    $(manifest_value transport_primary_listen_addr) == "$transport_primary_listen_addr" &&
    $(manifest_value transport_primary_publish_bind) == "$transport_primary_publish_bind" &&
    $(manifest_value transport_primary_publish_port) == "$transport_primary_publish_port" &&
    $(manifest_value transport_secondary_kind) == "$transport_secondary_kind" &&
    $(manifest_value transport_secondary_listen_addr) == "$transport_secondary_listen_addr" &&
    $(manifest_value transport_secondary_publish_bind) == "$transport_secondary_publish_bind" &&
    $(manifest_value transport_secondary_publish_port) == "$transport_secondary_publish_port" &&
    $(manifest_value transport_readiness_kind) == "$transport_readiness_kind" &&
    $(manifest_value transport_http_listener_restore_policy) == "$transport_http_listener_restore_policy" ]] ||
    fail 'restored transport endpoint contract differs from backup'
compose_files+=(-f "$transport_override")
frontend_override=$DEPLOY_TARGET/compose.frontend-managed.yml
[[ -f $frontend_override && ! -L $frontend_override ]] || fail 'restored managed frontend network override is unavailable'
compose_files+=(-f "$frontend_override")
python3 -I "$control_dir/scripts/Validate-Authority.py" "$probe_scheme" "$GFP_PROBE_HOST" >/dev/null ||
    fail 'restored GFP_PROBE_HOST is not canonical for the selected transport'
if [[ $GFP_TRANSPORT_MODE == trusted-proxy ]]; then
    python3 -I "$control_dir/scripts/Validate-Authority.py" http "$GFP_PROBE_HOST" >/dev/null ||
        fail 'restored GFP_PROBE_HOST is not canonical for the internal HTTP probe'
fi

export GFP_ALLOWED_HOSTS
case $GFP_HOST_POLICY in
any)
    [[ $(environment_count GFP_ALLOWED_HOSTS) -eq 0 && $(manifest_value transport_allowed_hosts) == none ]] ||
        fail 'restored any-host policy contains an allowlist'
    GFP_ALLOWED_HOSTS=
    ;;
allowlist)
    GFP_ALLOWED_HOSTS=$(environment_value GFP_ALLOWED_HOSTS)
    [[ $GFP_ALLOWED_HOSTS != *, ]] || fail 'restored GFP_ALLOWED_HOSTS contains an empty authority'
    IFS=, read -r -a allowed_hosts <<< "$GFP_ALLOWED_HOSTS"
    probe_allowed=0
    declare -A seen_hosts=()
    for authority in "${allowed_hosts[@]}"; do
        python3 -I "$control_dir/scripts/Validate-Authority.py" none "$authority" >/dev/null || fail 'restored GFP_ALLOWED_HOSTS contains a noncanonical authority'
        [[ -z ${seen_hosts[$authority]+x} ]] || fail 'restored GFP_ALLOWED_HOSTS contains a duplicate authority'
        seen_hosts[$authority]=1
        [[ $authority != "$GFP_PROBE_HOST" ]] || probe_allowed=1
    done
    [[ $probe_allowed -eq 1 ]] || fail 'restored GFP_PROBE_HOST is not included in GFP_ALLOWED_HOSTS'
    [[ $(manifest_value transport_allowed_hosts) == "$GFP_ALLOWED_HOSTS" ]] || fail 'restored allowed-host contract differs from backup'
    compose_files+=(-f "$DEPLOY_TARGET/compose.host-allowlist.yml")
    ;;
*) fail 'restored host policy is invalid' ;;
esac

GFP_HTTP_ACCESS=$(optional_environment_value GFP_HTTP_ACCESS disabled)
export GFP_HTTP_ACCESS GFP_INSECURE_HTTP_ACKNOWLEDGEMENT
[[ $(manifest_value transport_http_access) == "$GFP_HTTP_ACCESS" ]] || fail 'restored HTTP access contract differs from backup'
if [[ $GFP_HTTP_ACCESS == full ]]; then
    GFP_INSECURE_HTTP_ACKNOWLEDGEMENT=$(environment_value GFP_INSECURE_HTTP_ACKNOWLEDGEMENT)
    [[ $GFP_INSECURE_HTTP_ACKNOWLEDGEMENT == 'I ACCEPT INSECURE HTTP' &&
        $(manifest_value transport_http_acknowledged) == true ]] || fail 'restored HTTP acknowledgement differs from backup'
    [[ $GFP_TRANSPORT_MODE != trusted-proxy ]] || compose_files+=(-f "$DEPLOY_TARGET/compose.http-full.yml")
else
    [[ $GFP_HTTP_ACCESS == disabled && $(environment_count GFP_INSECURE_HTTP_ACKNOWLEDGEMENT) -eq 0 &&
        $(manifest_value transport_http_acknowledged) == false ]] || fail 'restored disabled HTTP contract is invalid'
    GFP_INSECURE_HTTP_ACKNOWLEDGEMENT=
fi
case $GFP_TRANSPORT_MODE in
direct-http) [[ $GFP_HTTP_ACCESS == full ]] || fail 'restored direct-http access contract is invalid' ;;
direct-https) [[ $GFP_HTTP_ACCESS == disabled ]] || fail 'restored direct-https access contract is invalid' ;;
direct-dual) [[ $GFP_HTTP_ACCESS == full ]] || fail 'restored direct-dual access contract is invalid' ;;
esac

expected_bind_keys='app:/run/mysql-ca/ca.pem
app:/run/secrets/gfp/audit_hmac_key
app:/run/secrets/gfp/csrf_hmac_key
app:/run/secrets/gfp/mysql_dsn
app:/run/secrets/gfp/session_hmac_key
app:/run/secrets/gfp/share_hmac_key
app:/run/secrets/gfp/token_hmac_key
mysql:/docker-entrypoint-initdb.d/10-gfp-app.sql
mysql:/etc/mysql/conf.d/gfp.cnf
mysql:/etc/mysql/gfp-ca.pem
mysql:/etc/mysql/gfp-server-cert.pem
mysql:/etc/mysql/gfp-server-key.pem
mysql:/etc/mysql/gfp-startup.sql
mysql:/run/secrets/mysql_app_password
mysql:/run/secrets/mysql_health.cnf
mysql:/run/secrets/mysql_root_password'
[[ $(wc -l < "$SET/bind-files.txt") -eq 16 ]] || fail 'backup bind-file manifest has the wrong length'
awk 'NF != 2 || $2 !~ /^sha256:[0-9a-f]{64}$/ { exit 1 }' "$SET/bind-files.txt" || fail 'backup bind-file manifest is malformed'
[[ $(awk '{print $1}' "$SET/bind-files.txt" | sort) == "$expected_bind_keys" ]] || fail 'backup bind-file key set is not exact'

bind_digest_for() {
    local key=$1 count value
    count=$(awk -v key="$key" '$1 == key {count++} END {print count + 0}' "$SET/bind-files.txt")
    [[ $count -eq 1 ]] || fail "backup bind digest is missing or ambiguous: $key"
    value=$(awk -v key="$key" '$1 == key {print $2}' "$SET/bind-files.txt")
    printf '%s' "${value#sha256:}"
}
assert_bind_digest() {
    [[ $(file_digest "$2" "$1") == "$(bind_digest_for "$1")" ]] || fail "installed bind file differs from backup: $1"
}
assert_bind_digest app:/run/secrets/gfp/mysql_dsn "$SECRETS_DIR/mysql_dsn"
assert_bind_digest app:/run/secrets/gfp/session_hmac_key "$SECRETS_DIR/session_hmac_key"
assert_bind_digest app:/run/secrets/gfp/token_hmac_key "$SECRETS_DIR/token_hmac_key"
assert_bind_digest app:/run/secrets/gfp/audit_hmac_key "$SECRETS_DIR/audit_hmac_key"
assert_bind_digest app:/run/secrets/gfp/csrf_hmac_key "$SECRETS_DIR/csrf_hmac_key"
assert_bind_digest app:/run/secrets/gfp/share_hmac_key "$SECRETS_DIR/share_hmac_key"
assert_bind_digest app:/run/mysql-ca/ca.pem "$MYSQL_TLS_DIR/ca.pem"
assert_bind_digest mysql:/run/secrets/mysql_root_password "$SECRETS_DIR/mysql_root_password"
assert_bind_digest mysql:/run/secrets/mysql_app_password "$SECRETS_DIR/mysql_app_password"
assert_bind_digest mysql:/run/secrets/mysql_health.cnf "$SECRETS_DIR/mysql_health.cnf"
assert_bind_digest mysql:/etc/mysql/gfp-ca.pem "$MYSQL_TLS_DIR/ca.pem"
assert_bind_digest mysql:/etc/mysql/gfp-server-cert.pem "$MYSQL_TLS_DIR/server-cert.pem"
assert_bind_digest mysql:/etc/mysql/gfp-server-key.pem "$MYSQL_TLS_DIR/server-key.pem"
assert_bind_digest mysql:/etc/mysql/conf.d/gfp.cnf "$DEPLOY_TARGET/mysql/mysql.cnf"
assert_bind_digest mysql:/docker-entrypoint-initdb.d/10-gfp-app.sql "$DEPLOY_TARGET/mysql/init/10-gfp-app.sql"
assert_bind_digest mysql:/etc/mysql/gfp-startup.sql "$DEPLOY_TARGET/mysql/startup/10-gfp-guard.sql"

assert_exact_archive_tree "$SECRETS_DIR" "$SET/secrets.tar"
assert_exact_archive_tree "$MYSQL_TLS_DIR" "$SET/mysql-tls.tar" private/renewal.lock
asset_arguments=("$SECRETS_DIR" "$MYSQL_TLS_DIR")
if [[ $GFP_TRANSPORT_MODE == direct-https || $GFP_TRANSPORT_MODE == direct-dual ]]; then
    asset_arguments+=("$GFP_TLS_CERT_FILE" "$GFP_TLS_KEY_FILE")
fi
python3 -I "$control_dir/scripts/Validate-Operator-Assets.py" "${asset_arguments[@]}" >/dev/null
bash "$control_dir/scripts/Verify-MySQL-PKI.sh" "$SECRETS_DIR" "$MYSQL_TLS_DIR" >/dev/null
if [[ $GFP_TRANSPORT_MODE == direct-https || $GFP_TRANSPORT_MODE == direct-dual ]]; then
    bash "$control_dir/scripts/Verify-Direct-TLS.sh" "$GFP_TLS_CERT_FILE" "$GFP_TLS_KEY_FILE" >/dev/null
fi

compose=(docker compose --project-name go-file-platform --env-file "$ENV_FILE" "${compose_files[@]}")
"${compose[@]}" config --quiet
service_hashes=$("${compose[@]}" config --format json | python3 -I "$control_dir/scripts/Portable-Compose-Hashes.py" "$DEPLOY_TARGET") ||
    fail 'could not calculate installed portable Compose service hashes'
[[ $(awk '{print $1}' <<< "$service_hashes" | sort) == $'app\napp-data-init\nmysql' ]] || fail 'installed Compose service set is not exact'
for service in app mysql; do
    hash=$(awk -v service="$service" '$1 == service {print $2}' <<< "$service_hashes")
    [[ $hash == "$(manifest_value "${service}_config_hash")" ]] || fail "installed $service Compose configuration differs from backup"
done
init_hash=$(awk '$1 == "app-data-init" {print $2}' <<< "$service_hashes")
[[ $init_hash == "$(manifest_value app_data_init_config_hash)" ]] || fail 'installed app-data-init Compose configuration differs from backup'
configured_images=$("${compose[@]}" config --images | sort)
expected_images=$(printf '%s\n' "$(manifest_value app_image_ref)" "$(manifest_value mysql_image_ref)" "$(manifest_value data_helper_image_ref)" | sort)
[[ $configured_images == "$expected_images" ]] || fail 'installed Compose image set differs from backup'
for spec in app mysql data_helper; do
    ref=$(manifest_value "${spec}_image_ref")
    expected_id=$(manifest_value "${spec}_image_id")
    actual_id=$(docker image inspect --format '{{.Id}}' "$ref") || fail "could not inspect installed $spec image"
    [[ $actual_id == "$expected_id" ]] || fail "installed $spec image ID differs from backup"
done
printf '%s\n' 'backup_set_verification=PASS' 'classification=unencrypted-checksum-only-test'
