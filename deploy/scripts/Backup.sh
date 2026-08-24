#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Backup.sh as root'
[[ $# -le 1 ]] || fail 'usage: Backup.sh [environment-file]'
(( BASH_VERSINFO[0] >= 4 )) || fail 'Backup.sh requires Bash 4 or newer'
[[ ${GFP_ALLOW_UNENCRYPTED_BACKUP_TEST_ONLY:-} == 1 ]] ||
    fail 'NO-GO: production backup generation requires an implemented encrypted-recipient and detached-signature workflow'
for utility in bash docker flock realpath stat find grep sed awk tar sha256sum sync install date mv chmod chown cp cmp sort dirname basename rm rmdir sleep wc python3; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
[[ $(stat --version 2>/dev/null) == *'GNU coreutils'* ]] || fail 'GNU coreutils are required'
[[ $(tar --version 2>/dev/null) == *'GNU tar'* ]] || fail 'GNU tar is required'
[[ $(flock --version 2>/dev/null) == flock\ from\ util-linux* ]] || fail 'util-linux flock is required'
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] || fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset'
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
docker_binary=$(command -v docker)
[[ ! -L /var/run/docker.sock && -S /var/run/docker.sock && $(stat -c '%u:%F' -- /var/run/docker.sock) == '0:socket' ]] ||
    fail '/var/run/docker.sock must be a root-owned Unix socket, not a link'
docker() { "$docker_binary" --host unix:///var/run/docker.sock "$@"; }
[[ $(docker info --format '{{.OSType}}') == linux ]] || fail 'the local Docker daemon must run Linux containers'
compose_version=$(docker compose version --short) || fail 'could not determine Docker Compose version'
[[ $compose_version =~ ^v?([0-9]+)\. && ${BASH_REMATCH[1]} -ge 5 ]] || fail 'Docker Compose 5 or newer is required'

deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
if [[ ${GFP_DEV_ALLOW_UNSUPPORTED_HOST:-} == 1 ]]; then
    bash "$deploy_dir/scripts/Check-Deployment-Host.sh" --dev-bypass
else
    bash "$deploy_dir/scripts/Check-Deployment-Host.sh" --require-supported
fi
environment_input=${1:-$deploy_dir/.env}
environment_lexical=$(realpath -m -s -- "$environment_input") || fail 'could not normalize the environment-file path'
environment_file=$(realpath -e -- "$environment_input") || fail 'environment file does not exist'
[[ $environment_lexical == "$environment_file" && -f $environment_file && ! -L $environment_file ]] ||
    fail 'environment file must be a canonical regular non-link file'
compose_file=$deploy_dir/compose.yml
mysql_image='mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6'
helper_image='debian:bookworm-slim@sha256:63a496b5d3b99214b39f5ed70eb71a61e590a77979c79cbee4faf991f8c0783e'

assert_secure_file() {
    local path=$1 label=$2 private=${3:-0} state uid mode links type
    [[ -f $path && ! -L $path && $(realpath -m -s -- "$path") == "$(realpath -e -- "$path")" ]] ||
        fail "$label must be a canonical regular non-link file"
    state=$(stat -Lc '%u:%a:%h:%F' -- "$path") || fail "could not inspect $label"
    IFS=: read -r uid mode links type <<< "$state"
    [[ $uid == 0 && $links == 1 && $type == 'regular file' ]] || fail "$label must be root-owned without additional hard links"
    if [[ $private -eq 1 ]]; then
        (( (8#$mode & 0077) == 0 )) || fail "$label must not be accessible by group or other"
    else
        (( (8#$mode & 0022) == 0 )) || fail "$label must not be group- or other-writable"
    fi
    assert_secure_directory_path "$(dirname -- "$path")" "$label"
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

canonical_directory() {
    local path=$1 label=$2 lexical canonical
    lexical=$(realpath -m -s -- "$path") || fail "could not normalize $label"
    canonical=$(realpath -e -- "$path") || fail "$label does not exist"
    [[ $path == "$canonical" && $lexical == "$canonical" && -d $canonical && ! -L $canonical ]] ||
        fail "$label must be a canonical non-link directory"
    printf '%s' "$canonical"
}

environment_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" "$environment_file" || true)
    [[ $count -eq 1 ]] || fail "$name must occur exactly once in the environment file"
    value=$(sed -n "s/^${name}=//p" "$environment_file")
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in the environment file"
    printf '%s' "$value"
}

environment_count() {
    grep -c "^$1=" "$environment_file" || true
}

optional_environment_value() {
    local name=$1 default=$2 count value
    count=$(environment_count "$name")
    [[ $count -le 1 ]] || fail "$name occurs more than once in the environment file"
    if [[ $count -eq 0 ]]; then
        printf '%s' "$default"
        return
    fi
    value=$(sed -n "s/^${name}=//p" "$environment_file")
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in the environment file"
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
    ) || fail 'could not calculate the deployment-tree digest'
    printf '%s' "${output%% *}"
}

compose() { docker compose --project-name go-file-platform --env-file "$environment_file" "${compose_files[@]}" "$@"; }

container_for() {
    local container
    container=$(compose ps -q "$1") || fail "could not identify the $1 container"
    [[ $container =~ ^[0-9a-f]{64}$ ]] || fail "$1 must have exactly one running full container ID"
    printf '%s' "$container"
}

container_value() {
    local value
    value=$(docker inspect --format "$2" "$1") || fail "could not inspect $3"
    [[ -n $value && $value != *$'\n'* ]] || fail "$3 returned an ambiguous value"
    printf '%s' "$value"
}

image_id_for() {
    local value
    value=$(docker image inspect --format '{{.Id}}' "$1") || fail "could not inspect $2 image"
    [[ $value =~ ^sha256:[0-9a-f]{64}$ ]] || fail "$2 image ID is invalid"
    printf '%s' "$value"
}

compose_hash_for() {
    local service=$1 count value
    count=$(awk -v service="$service" '$1 == service {count++} END {print count + 0}' <<< "$compose_hashes")
    [[ $count -eq 1 ]] || fail "Compose config hash for $service is missing or ambiguous"
    value=$(awk -v service="$service" '$1 == service {print $2}' <<< "$compose_hashes")
    [[ $value =~ ^[0-9a-f]{64}$ ]] || fail "Compose config hash for $service is invalid"
    printf '%s' "$value"
}

volume_for() {
    local value
    value=$(docker inspect --format "{{range .Mounts}}{{if eq .Destination \"$2\"}}{{println .Name}}{{end}}{{end}}" "$1") ||
        fail 'could not inspect application data volume'
    [[ $value =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*$ ]] || fail 'application data volume is missing or ambiguous'
    printf '%s' "$value"
}

declare -A bind_digests
verify_bind_file() {
    local service=$1 container=$2 source=$3 destination=$4 capture=${5:-1} key actual rw host mounted state owner mode links type
    key=$service:$destination
    [[ -f $source && ! -L $source ]] || fail "$service bind source must be a regular non-link file at $destination"
    state=$(stat -Lc '%u:%a:%h:%F' -- "$source") || fail "could not inspect $service bind source at $destination"
    IFS=: read -r owner mode links type <<< "$state"
    [[ $owner == 0 || $owner == 65532 || $owner == 999 ]] || fail "$service bind source owner is invalid at $destination"
    [[ $links == 1 && $type == 'regular file' ]] || fail "$service bind source has an unsafe type or hard link at $destination"
    (( (8#$mode & 0022) == 0 )) || fail "$service bind source is group- or other-writable at $destination"
    actual=$(docker inspect --format "{{range .Mounts}}{{if and (eq .Type \"bind\") (eq .Destination \"$destination\")}}{{println .Source}}{{end}}{{end}}" "$container") ||
        fail "could not inspect $service bind source at $destination"
    [[ $actual == "$source" ]] || fail "$service bind source differs at $destination"
    rw=$(docker inspect --format "{{range .Mounts}}{{if and (eq .Type \"bind\") (eq .Destination \"$destination\")}}{{println .RW}}{{end}}{{end}}" "$container") ||
        fail "could not inspect $service bind mode at $destination"
    [[ $rw == false ]] || fail "$service bind must be read-only at $destination"
    host=$(file_digest "$source" "$service bind source $destination")
    mounted=$(docker cp "$container:$destination" - | tar -xOf - | sha256sum) || fail "could not hash mounted $service bind at $destination"
    [[ ${mounted%% *} == "$host" ]] || fail "$service mounted bind differs at $destination"
    [[ $capture -eq 0 ]] || bind_digests[$key]=$host
}

assert_bind_destinations() {
    local actual
    actual=$(docker inspect --format '{{range .Mounts}}{{if eq .Type "bind"}}{{println .Destination}}{{end}}{{end}}' "$1" | sed '/^$/d' | sort) ||
        fail "could not inspect $2 bind destinations"
    [[ $actual == "$3" ]] || fail "$2 bind destinations are not exact"
}

verify_all_binds() {
    local app_destinations=$'/run/mysql-ca/ca.pem\n/run/secrets/gfp/audit_hmac_key\n/run/secrets/gfp/csrf_hmac_key\n/run/secrets/gfp/mysql_dsn\n/run/secrets/gfp/session_hmac_key\n/run/secrets/gfp/share_hmac_key\n/run/secrets/gfp/token_hmac_key'
    if [[ $GFP_TRANSPORT_MODE == direct-https || $GFP_TRANSPORT_MODE == direct-dual ]]; then
        app_destinations+=$'\n/run/transport/tls.crt\n/run/transport/tls.key'
    fi
    assert_bind_destinations "$app_container" app "$app_destinations"
    assert_bind_destinations "$mysql_container" mysql $'/docker-entrypoint-initdb.d/10-gfp-app.sql\n/etc/mysql/conf.d/gfp.cnf\n/etc/mysql/gfp-ca.pem\n/etc/mysql/gfp-server-cert.pem\n/etc/mysql/gfp-server-key.pem\n/etc/mysql/gfp-startup.sql\n/run/secrets/mysql_app_password\n/run/secrets/mysql_health.cnf\n/run/secrets/mysql_root_password'
    verify_bind_file app "$app_container" "$SECRETS_DIR/mysql_dsn" /run/secrets/gfp/mysql_dsn
    verify_bind_file app "$app_container" "$SECRETS_DIR/session_hmac_key" /run/secrets/gfp/session_hmac_key
    verify_bind_file app "$app_container" "$SECRETS_DIR/token_hmac_key" /run/secrets/gfp/token_hmac_key
    verify_bind_file app "$app_container" "$SECRETS_DIR/audit_hmac_key" /run/secrets/gfp/audit_hmac_key
    verify_bind_file app "$app_container" "$SECRETS_DIR/csrf_hmac_key" /run/secrets/gfp/csrf_hmac_key
    verify_bind_file app "$app_container" "$SECRETS_DIR/share_hmac_key" /run/secrets/gfp/share_hmac_key
    verify_bind_file app "$app_container" "$MYSQL_TLS_DIR/ca.pem" /run/mysql-ca/ca.pem
    verify_bind_file mysql "$mysql_container" "$deploy_dir/mysql/mysql.cnf" /etc/mysql/conf.d/gfp.cnf
    verify_bind_file mysql "$mysql_container" "$deploy_dir/mysql/init/10-gfp-app.sql" /docker-entrypoint-initdb.d/10-gfp-app.sql
    verify_bind_file mysql "$mysql_container" "$deploy_dir/mysql/startup/10-gfp-guard.sql" /etc/mysql/gfp-startup.sql
    verify_bind_file mysql "$mysql_container" "$SECRETS_DIR/mysql_root_password" /run/secrets/mysql_root_password
    verify_bind_file mysql "$mysql_container" "$SECRETS_DIR/mysql_app_password" /run/secrets/mysql_app_password
    verify_bind_file mysql "$mysql_container" "$SECRETS_DIR/mysql_health.cnf" /run/secrets/mysql_health.cnf
    verify_bind_file mysql "$mysql_container" "$MYSQL_TLS_DIR/ca.pem" /etc/mysql/gfp-ca.pem
    verify_bind_file mysql "$mysql_container" "$MYSQL_TLS_DIR/server-cert.pem" /etc/mysql/gfp-server-cert.pem
    verify_bind_file mysql "$mysql_container" "$MYSQL_TLS_DIR/server-key.pem" /etc/mysql/gfp-server-key.pem
    if [[ $GFP_TRANSPORT_MODE == direct-https || $GFP_TRANSPORT_MODE == direct-dual ]]; then
        verify_bind_file app "$app_container" "$GFP_TLS_CERT_FILE" /run/transport/tls.crt 0
        verify_bind_file app "$app_container" "$GFP_TLS_KEY_FILE" /run/transport/tls.key 0
    fi
}

archive_volume() {
    docker run --rm --network none --read-only --user 0:0 --cap-drop ALL --cap-add DAC_READ_SEARCH \
        --security-opt no-new-privileges --mount "type=volume,src=$1,dst=/source,readonly,volume-nocopy" \
        --entrypoint /bin/tar "$helper_image" --numeric-owner --xattrs --xattrs-include='user.*' -C /source -cf - . > "$2.partial"
    [[ -s $2.partial ]] || fail 'application data archive is empty'
    tar -tf "$2.partial" >/dev/null || fail 'application data archive is invalid'
    mv -- "$2.partial" "$2"
}

assert_secure_file "$environment_file" 'environment file' 1
assert_secure_directory_path "$deploy_dir" 'deployment directory'
python3 -I "$deploy_dir/scripts/Validate-Environment-Names.py" "$environment_file" >/dev/null ||
    fail 'environment file contains an unknown, duplicate, or malformed entry'
unsafe=$(find "$deploy_dir" \( \( ! -type f ! -type d \) -o \( -type f -links +1 \) -o ! -uid 0 -o -perm /0022 \) -print -quit) || fail 'could not inspect deployment tree'
[[ -z $unsafe ]] || fail "deployment tree is unsafe: $unsafe"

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
[[ $APP_IMAGE =~ ^[^[:space:]]+@sha256:[0-9a-f]{64}$ ]] || fail 'APP_IMAGE must be immutable'
for directory_name in SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR; do
    printf -v "$directory_name" '%s' "$(canonical_directory "${!directory_name}" "$directory_name")"
    export "$directory_name"
    assert_secure_directory_path "${!directory_name}" "$directory_name"
done
unsafe_operator_asset=$(find "$SECRETS_DIR" "$MYSQL_TLS_DIR" \
    \( \( ! -type f ! -type d \) -o \( -type f -links +1 \) \) -print -quit) || fail 'could not inspect operator assets'
[[ -z $unsafe_operator_asset ]] || fail "operator assets contain a link, special file, or hard link: $unsafe_operator_asset"
[[ $(stat -Lc '%u:%a:%F' -- "$BACKUP_DIR") == '0:700:directory' ]] || fail 'BACKUP_DIR must be root-owned mode 0700'
managed_directories=("$deploy_dir" "$SECRETS_DIR" "$MYSQL_TLS_DIR" "$BACKUP_DIR")
for ((i = 0; i < ${#managed_directories[@]}; i++)); do
    for ((j = i + 1; j < ${#managed_directories[@]}; j++)); do
        left=${managed_directories[$i]}; right=${managed_directories[$j]}
        [[ $left != "$right" && $left != "$right"/* && $right != "$left"/* ]] ||
            fail 'deployment, backup, and operator asset directories must be pairwise disjoint'
    done
done
for directory in "$SECRETS_DIR" "$MYSQL_TLS_DIR" "$BACKUP_DIR"; do
    [[ $environment_file != "$directory" && $environment_file != "$directory"/* ]] ||
        fail 'environment file must be outside backup and operator asset directories'
done

compose_files=(-f "$compose_file")
compose_overrides=()
case $GFP_TRANSPORT_MODE in
direct-http)
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE GFP_TRUSTED_PROXY_CIDRS; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with direct-http"
    done
    export GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT
    GFP_LISTEN_ADDR=$(environment_value GFP_LISTEN_ADDR)
    GFP_LISTEN_BIND=$(environment_value GFP_LISTEN_BIND)
    GFP_LISTEN_PORT=$(environment_value GFP_LISTEN_PORT)
    validate_endpoint "$GFP_LISTEN_ADDR" "$GFP_LISTEN_BIND" "$GFP_LISTEN_PORT" 3000 'direct HTTP'
    transport_override=$deploy_dir/compose.direct-http.yml
    transport_proxy_contract=none
    probe_scheme=http
    transport_endpoint_count=1
    transport_primary_kind=http
    transport_primary_listen_addr=$GFP_LISTEN_ADDR
    transport_primary_publish_bind=$GFP_LISTEN_BIND
    transport_primary_publish_port=$GFP_LISTEN_PORT
    transport_primary_target=3000
    transport_secondary_kind=none
    transport_secondary_target=none
    transport_secondary_listen_addr=none
    transport_secondary_publish_bind=none
    transport_secondary_publish_port=none
    transport_readiness_kind=http
    transport_http_listener_restore_policy=not-applicable
    ;;
direct-https)
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT GFP_TRUSTED_PROXY_CIDRS; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with direct-https"
    done
    export GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT
    GFP_LISTEN_ADDR=$(environment_value GFP_LISTEN_ADDR)
    GFP_LISTEN_BIND=$(environment_value GFP_LISTEN_BIND)
    GFP_LISTEN_PORT=$(environment_value GFP_LISTEN_PORT)
    validate_endpoint "$GFP_LISTEN_ADDR" "$GFP_LISTEN_BIND" "$GFP_LISTEN_PORT" 3000 'direct HTTPS'
    transport_override=$deploy_dir/compose.direct-https.yml
    transport_proxy_contract=none
    export GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE
    GFP_TLS_CERT_FILE=$(environment_value GFP_TLS_CERT_FILE)
    GFP_TLS_KEY_FILE=$(environment_value GFP_TLS_KEY_FILE)
    [[ $GFP_TLS_CERT_FILE = /* && $GFP_TLS_KEY_FILE = /* ]] || fail 'direct HTTPS certificate and key paths must be absolute'
    probe_scheme=https
    transport_endpoint_count=1
    transport_primary_kind=https
    transport_primary_listen_addr=$GFP_LISTEN_ADDR
    transport_primary_publish_bind=$GFP_LISTEN_BIND
    transport_primary_publish_port=$GFP_LISTEN_PORT
    transport_primary_target=3000
    transport_secondary_kind=none
    transport_secondary_target=none
    transport_secondary_listen_addr=none
    transport_secondary_publish_bind=none
    transport_secondary_publish_port=none
    transport_readiness_kind=https
    transport_http_listener_restore_policy=not-applicable
    ;;
direct-dual)
    for name in GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT GFP_TRUSTED_PROXY_CIDRS; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with direct-dual"
    done
    export GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT; do
        printf -v "$name" '%s' "$(environment_value "$name")"
        export "$name"
    done
    validate_endpoint "$GFP_HTTPS_LISTEN_ADDR" "$GFP_HTTPS_LISTEN_BIND" "$GFP_HTTPS_LISTEN_PORT" 3443 'direct dual HTTPS'
    validate_endpoint "$GFP_HTTP_LISTEN_ADDR" "$GFP_HTTP_LISTEN_BIND" "$GFP_HTTP_LISTEN_PORT" 3000 'direct dual HTTP'
    [[ $GFP_HTTPS_LISTEN_PORT != "$GFP_HTTP_LISTEN_PORT" ]] || fail 'direct-dual publication ports must differ'
    transport_override=$deploy_dir/compose.direct-dual.yml
    transport_proxy_contract=none
    export GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE
    GFP_TLS_CERT_FILE=$(environment_value GFP_TLS_CERT_FILE)
    GFP_TLS_KEY_FILE=$(environment_value GFP_TLS_KEY_FILE)
    [[ $GFP_TLS_CERT_FILE = /* && $GFP_TLS_KEY_FILE = /* ]] || fail 'direct dual certificate and key paths must be absolute'
    probe_scheme=https
    transport_endpoint_count=2
    transport_primary_kind=https
    transport_primary_listen_addr=$GFP_HTTPS_LISTEN_ADDR
    transport_primary_publish_bind=$GFP_HTTPS_LISTEN_BIND
    transport_primary_publish_port=$GFP_HTTPS_LISTEN_PORT
    transport_primary_target=3443
    transport_secondary_kind=http
    transport_secondary_target=3000
    transport_secondary_listen_addr=$GFP_HTTP_LISTEN_ADDR
    transport_secondary_publish_bind=$GFP_HTTP_LISTEN_BIND
    transport_secondary_publish_port=$GFP_HTTP_LISTEN_PORT
    transport_readiness_kind=https
    transport_http_listener_restore_policy=force-disabled
    ;;
trusted-proxy)
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with trusted-proxy"
    done
    export GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT
    GFP_LISTEN_ADDR=$(environment_value GFP_LISTEN_ADDR)
    GFP_LISTEN_BIND=$(environment_value GFP_LISTEN_BIND)
    GFP_LISTEN_PORT=$(environment_value GFP_LISTEN_PORT)
    validate_endpoint "$GFP_LISTEN_ADDR" "$GFP_LISTEN_BIND" "$GFP_LISTEN_PORT" 3000 'trusted proxy backend'
    [[ $GFP_LISTEN_BIND == 127.0.0.1 ]] || fail 'trusted-proxy backend publication must bind exactly to 127.0.0.1'
    transport_override=$deploy_dir/compose.trusted-proxy.yml
    export GFP_TRUSTED_PROXY_CIDRS
    GFP_TRUSTED_PROXY_CIDRS=$(environment_value GFP_TRUSTED_PROXY_CIDRS)
    [[ $GFP_TRUSTED_PROXY_CIDRS == 172.30.10.1/32 ]] ||
        fail 'GFP_TRUSTED_PROXY_CIDRS must be the fixed managed frontend gateway 172.30.10.1/32'
    transport_proxy_contract=$GFP_TRUSTED_PROXY_CIDRS
    probe_scheme=https
    transport_endpoint_count=1
    transport_primary_kind=proxy-backend
    transport_primary_listen_addr=$GFP_LISTEN_ADDR
    transport_primary_publish_bind=$GFP_LISTEN_BIND
    transport_primary_publish_port=$GFP_LISTEN_PORT
    transport_primary_target=3000
    transport_secondary_kind=none
    transport_secondary_target=none
    transport_secondary_listen_addr=none
    transport_secondary_publish_bind=none
    transport_secondary_publish_port=none
    transport_readiness_kind=internal-http
    transport_http_listener_restore_policy=not-applicable
    ;;
*) fail 'GFP_TRANSPORT_MODE is invalid' ;;
esac
[[ -f $transport_override && ! -L $transport_override ]] || fail 'transport override is unavailable'
compose_overrides+=("$transport_override")
compose_files+=(-f "$transport_override")
frontend_override=$deploy_dir/compose.frontend-managed.yml
[[ -f $frontend_override && ! -L $frontend_override ]] || fail 'managed frontend network override is unavailable'
compose_overrides+=("$frontend_override")
compose_files+=(-f "$frontend_override")
python3 -I "$deploy_dir/scripts/Validate-Authority.py" "$probe_scheme" "$GFP_PROBE_HOST" >/dev/null ||
    fail 'GFP_PROBE_HOST is not canonical for the selected transport'
if [[ $GFP_TRANSPORT_MODE == trusted-proxy ]]; then
    python3 -I "$deploy_dir/scripts/Validate-Authority.py" http "$GFP_PROBE_HOST" >/dev/null ||
        fail 'GFP_PROBE_HOST is not canonical for the internal HTTP probe'
fi

export GFP_ALLOWED_HOSTS
case $GFP_HOST_POLICY in
any)
    [[ $(environment_count GFP_ALLOWED_HOSTS) -eq 0 ]] || fail 'GFP_ALLOWED_HOSTS must be absent when GFP_HOST_POLICY=any'
    GFP_ALLOWED_HOSTS=
    transport_allowed_hosts=none
    ;;
allowlist)
    GFP_ALLOWED_HOSTS=$(environment_value GFP_ALLOWED_HOSTS)
    [[ $GFP_ALLOWED_HOSTS != *, ]] || fail 'GFP_ALLOWED_HOSTS contains an empty authority'
    IFS=, read -r -a allowed_hosts <<< "$GFP_ALLOWED_HOSTS"
    probe_allowed=0
    declare -A seen_hosts=()
    for authority in "${allowed_hosts[@]}"; do
        python3 -I "$deploy_dir/scripts/Validate-Authority.py" none "$authority" >/dev/null || fail 'GFP_ALLOWED_HOSTS contains a noncanonical authority'
        [[ -z ${seen_hosts[$authority]+x} ]] || fail 'GFP_ALLOWED_HOSTS contains a duplicate authority'
        seen_hosts[$authority]=1
        [[ $authority != "$GFP_PROBE_HOST" ]] || probe_allowed=1
    done
    [[ $probe_allowed -eq 1 ]] || fail 'GFP_PROBE_HOST must be included in GFP_ALLOWED_HOSTS'
    host_override=$deploy_dir/compose.host-allowlist.yml
    compose_overrides+=("$host_override")
    compose_files+=(-f "$host_override")
    transport_allowed_hosts=$GFP_ALLOWED_HOSTS
    ;;
*) fail 'GFP_HOST_POLICY must be any or allowlist' ;;
esac

GFP_HTTP_ACCESS=$(optional_environment_value GFP_HTTP_ACCESS disabled)
export GFP_HTTP_ACCESS GFP_INSECURE_HTTP_ACKNOWLEDGEMENT
ack_count=$(environment_count GFP_INSECURE_HTTP_ACKNOWLEDGEMENT)
if [[ $GFP_HTTP_ACCESS == full ]]; then
    [[ $ack_count -eq 1 ]] || fail 'full HTTP access requires GFP_INSECURE_HTTP_ACKNOWLEDGEMENT'
    GFP_INSECURE_HTTP_ACKNOWLEDGEMENT=$(environment_value GFP_INSECURE_HTTP_ACKNOWLEDGEMENT)
    [[ $GFP_INSECURE_HTTP_ACKNOWLEDGEMENT == 'I ACCEPT INSECURE HTTP' ]] || fail 'insecure HTTP acknowledgement is not exact'
    transport_http_acknowledged=true
else
    [[ $GFP_HTTP_ACCESS == disabled && $ack_count -eq 0 ]] || fail 'disabled HTTP access requires the acknowledgement to be absent'
    GFP_INSECURE_HTTP_ACKNOWLEDGEMENT=
    transport_http_acknowledged=false
fi
case $GFP_TRANSPORT_MODE in
direct-http) [[ $GFP_HTTP_ACCESS == full ]] || fail 'direct-http requires full HTTP access' ;;
direct-https) [[ $GFP_HTTP_ACCESS == disabled ]] || fail 'direct-https requires disabled HTTP access' ;;
direct-dual) [[ $GFP_HTTP_ACCESS == full ]] || fail 'direct-dual requires full HTTP access' ;;
trusted-proxy)
    if [[ $GFP_HTTP_ACCESS == full ]]; then
        http_override=$deploy_dir/compose.http-full.yml
        compose_overrides+=("$http_override")
        compose_files+=(-f "$http_override")
    fi
    ;;
esac
printf '%s\n' 'WARNING: creating an unencrypted, checksum-only test backup; this is not a production backup' >&2

lock_dir=/run/go-file-platform
[[ ! -L $lock_dir ]] || fail 'deployment lock directory must not be a link'
install -d -o root -g root -m 0700 -- "$lock_dir"
backup_lock=$lock_dir/backup.lock
renewal_lock=$MYSQL_TLS_DIR/private/renewal.lock
[[ ! -L $backup_lock && ! -L $renewal_lock ]] || fail 'deployment locks must not be links'
exec 9>>"$backup_lock"
chown root:root "$backup_lock"; chmod 0600 "$backup_lock"; flock -n -x 9 || fail 'another backup is already running'
exec 8>>"$renewal_lock"
chown root:root "$renewal_lock"; chmod 0600 "$renewal_lock"; flock -x 8 || fail 'could not acquire the renewal lock'
asset_arguments=("$SECRETS_DIR" "$MYSQL_TLS_DIR")
if [[ $GFP_TRANSPORT_MODE == direct-https || $GFP_TRANSPORT_MODE == direct-dual ]]; then
    asset_arguments+=("$GFP_TLS_CERT_FILE" "$GFP_TLS_KEY_FILE")
fi
python3 -I "$deploy_dir/scripts/Validate-Operator-Assets.py" "${asset_arguments[@]}" >/dev/null
bash "$deploy_dir/scripts/Verify-MySQL-PKI.sh" "$SECRETS_DIR" "$MYSQL_TLS_DIR" >/dev/null
if [[ $GFP_TRANSPORT_MODE == direct-https || $GFP_TRANSPORT_MODE == direct-dual ]]; then
    bash "$deploy_dir/scripts/Verify-Direct-TLS.sh" "$GFP_TLS_CERT_FILE" "$GFP_TLS_KEY_FILE" >/dev/null
fi

closed=0
topology_guard=1
cleanup() {
    local status=$? recovery_failed=0 closure_failed=0
    trap - EXIT HUP INT TERM
    trap '' HUP INT TERM
    set +e
    if [[ $status -ne 0 && $topology_guard -eq 1 ]]; then
        bash "$deploy_dir/scripts/Restore-CloseFrontends.sh" >/dev/null 2>&1 || closure_failed=1
        if [[ $closure_failed -eq 0 ]]; then
            printf '%s\n' 'backup topology validation failed; app is stopped and unpublished' >&2
        else
            printf '%s\n' 'CRITICAL: backup topology validation failed and unpublished frontend closure could not be proven' >&2
        fi
    elif [[ $closed -eq 1 ]]; then
        docker start "$app_container" >/dev/null 2>&1 || recovery_failed=1
        bash "$deploy_dir/scripts/Wait-AppReady.sh" "$environment_file" >/dev/null 2>&1 || recovery_failed=1
        if [[ $recovery_failed -ne 0 ]]; then
            bash "$deploy_dir/scripts/Restore-CloseFrontends.sh" >/dev/null 2>&1 || closure_failed=1
            if [[ $closure_failed -eq 0 ]]; then
                printf '%s\n' 'backup cleanup could not safely reopen the project; app remains stopped and unpublished' >&2
            else
                printf '%s\n' 'CRITICAL: backup cleanup failed and unpublished frontend closure could not be proven' >&2
            fi
        fi
    fi
    [[ $status -ne 0 || ( $recovery_failed -eq 0 && $closure_failed -eq 0 ) ]] || status=1
    [[ $closure_failed -eq 0 ]] || status=1
    exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

bash "$deploy_dir/scripts/Wait-AppReady.sh" "$environment_file" >/dev/null
compose config --quiet
configured_images=$(compose config --images | sort)
expected_images=$(printf '%s\n' "$APP_IMAGE" "$mysql_image" "$helper_image" | sort)
[[ $configured_images == "$expected_images" ]] || fail 'Compose image set is not exact'
compose_hashes=$(compose config --hash '*') || fail 'could not calculate live Compose service hashes'
[[ $(awk '{print $1}' <<< "$compose_hashes" | sort) == $'app\napp-data-init\nmysql' ]] || fail 'Compose service set is not exact'
app_live_config_hash=$(compose_hash_for app)
init_live_config_hash=$(compose_hash_for app-data-init)
mysql_live_config_hash=$(compose_hash_for mysql)
app_container=$(container_for app)
mysql_container=$(container_for mysql)
init_container=$(compose ps -aq app-data-init) || fail 'could not identify app-data-init container'
[[ $init_container =~ ^[0-9a-f]{64}$ ]] || fail 'app-data-init must have exactly one full container ID'
[[ $(container_value "$app_container" '{{.State.Running}}' 'app running state') == true ]] || fail 'app must be running before backup'
[[ $(container_value "$mysql_container" '{{.State.Running}}' 'MySQL running state') == true ]] || fail 'MySQL must be running before backup'
[[ $(container_value "$mysql_container" '{{.State.Health.Status}}' 'MySQL health') == healthy ]] || fail 'MySQL must be healthy before backup'
[[ $(container_value "$app_container" '{{.Config.Image}}' 'app image reference') == "$APP_IMAGE" ]] || fail 'app image reference differs from environment'
[[ $(container_value "$mysql_container" '{{.Config.Image}}' 'MySQL image reference') == "$mysql_image" ]] || fail 'MySQL image reference differs from deployment pin'
app_image_id=$(container_value "$app_container" '{{.Image}}' 'app image ID')
mysql_image_id=$(container_value "$mysql_container" '{{.Image}}' 'MySQL image ID')
[[ $app_image_id == "$(image_id_for "$APP_IMAGE" app)" ]] || fail 'app image ID differs from local pin'
[[ $mysql_image_id == "$(image_id_for "$mysql_image" MySQL)" ]] || fail 'MySQL image ID differs from local pin'
helper_image_id=$(image_id_for "$helper_image" 'data helper')
[[ $(container_value "$app_container" '{{index .Config.Labels "com.docker.compose.config-hash"}}' 'app Compose config hash') == "$app_live_config_hash" ]] ||
    fail 'app container does not match rendered Compose configuration'
[[ $(container_value "$mysql_container" '{{index .Config.Labels "com.docker.compose.config-hash"}}' 'MySQL Compose config hash') == "$mysql_live_config_hash" ]] ||
    fail 'MySQL container does not match rendered Compose configuration'
[[ $(container_value "$init_container" '{{index .Config.Labels "com.docker.compose.config-hash"}}' 'app-data-init Compose config hash') == "$init_live_config_hash" ]] ||
    fail 'app-data-init container does not match rendered Compose configuration'
[[ $(container_value "$init_container" '{{.Config.Image}}|{{.Image}}|{{.State.Running}}|{{.State.ExitCode}}' 'app-data-init state') == "$helper_image|$helper_image_id|false|0" ]] ||
    fail 'app-data-init helper image or completion state is invalid'
app_volume=$(volume_for "$app_container" /data)
[[ $app_volume == go-file-platform_app_data ]] || fail 'application data volume is not exact'
verify_all_binds
compose_hashes=$(compose config --format json | python3 -I "$deploy_dir/scripts/Portable-Compose-Hashes.py" "$deploy_dir") ||
    fail 'could not calculate portable Compose service hashes'
[[ $(awk '{print $1}' <<< "$compose_hashes" | sort) == $'app\napp-data-init\nmysql' ]] || fail 'portable Compose service set is not exact'
app_config_hash=$(compose_hash_for app)
init_config_hash=$(compose_hash_for app-data-init)
mysql_config_hash=$(compose_hash_for mysql)

all_containers=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform | sort) || fail 'could not enumerate project containers'
[[ $all_containers == "$(printf '%s\n' "$app_container" "$init_container" "$mysql_container" | sort)" ]] ||
    fail 'project container set includes legacy or unexpected containers'
for container in "$init_container" "$mysql_container"; do
    settings=$(docker inspect --format '{{.HostConfig.NetworkMode}}|{{json .HostConfig.PortBindings}}' "$container") || fail 'could not inspect project port bindings'
    network_mode=${settings%%|*}
    ports=${settings#*|}
    [[ $network_mode != host && $network_mode != container:* ]] || fail 'a project container shares a host or container network namespace'
    [[ $ports == '{}' || $ports == null ]] || fail 'a project container has host port bindings'
    published=$(docker port "$container") || fail 'could not inspect project published ports'
    [[ -z $published ]] || fail 'a project container publishes a host port'
done
app_ports=$(docker inspect --format '{{json .HostConfig.PortBindings}}' "$app_container") || fail 'could not inspect app port bindings'
python3 -I - "$app_ports" "$transport_primary_target" "$transport_primary_publish_bind" "$transport_primary_publish_port" \
    "$transport_secondary_kind" "$transport_secondary_target" "$transport_secondary_publish_bind" "$transport_secondary_publish_port" <<'PY' ||
    fail 'app transport publications are not exact'
import json, sys
bindings = json.loads(sys.argv[1])
primary_target, primary_bind, primary_port, secondary_kind, secondary_target, secondary_bind, secondary_port = sys.argv[2:]
expected = {primary_target + "/tcp": [{"HostIp": primary_bind, "HostPort": primary_port}]}
if secondary_kind != "none":
    expected[secondary_target + "/tcp"] = [{"HostIp": secondary_bind, "HostPort": secondary_port}]
raise SystemExit(0 if bindings == expected else 1)
PY
app_published=$(docker port "$app_container") || fail 'could not inspect app published ports'
[[ -n $app_published ]] || fail 'app transport ports are not published'
network_names=$(docker network ls --format '{{.Name}}') || fail 'could not enumerate project networks'
network_names=$(grep '^go-file-platform_' <<< "$network_names" | sort || true)
[[ $network_names == $'go-file-platform_database\ngo-file-platform_frontend' ]] || fail 'project network set includes legacy or unexpected networks'
database_members=$(docker network inspect --format '{{range $id, $_ := .Containers}}{{println $id}}{{end}}' go-file-platform_database | sed '/^$/d' | sort)
frontend_members=$(docker network inspect --format '{{range $id, $_ := .Containers}}{{println $id}}{{end}}' go-file-platform_frontend | sed '/^$/d' | sort)
[[ $database_members == "$(printf '%s\n' "$app_container" "$mysql_container" | sort)" && $frontend_members == "$app_container" ]] ||
    fail 'project network membership is not exact'
bash "$deploy_dir/scripts/Assert-Frontend-Network.sh" go-file-platform_frontend 172.30.10.0/28 172.30.10.1 >/dev/null
bash "$deploy_dir/scripts/Assert-Managed-Networks.sh" required required >/dev/null
volume_names=$(docker volume ls --format '{{.Name}}') || fail 'could not enumerate project volumes'
volume_names=$(grep '^go-file-platform_' <<< "$volume_names" | sort || true)
[[ $volume_names == $'go-file-platform_app_data\ngo-file-platform_mysql_data' ]] || fail 'project volume set includes legacy or unexpected volumes'
app_consumers=$(docker ps --no-trunc -aq --filter volume=go-file-platform_app_data | sort)
mysql_consumers=$(docker ps --no-trunc -aq --filter volume=go-file-platform_mysql_data | sort)
[[ $app_consumers == "$(printf '%s\n' "$app_container" "$init_container" | sort)" && $mysql_consumers == "$mysql_container" ]] ||
    fail 'project volume consumers are not exact'
topology_guard=0

environment_digest=$(file_digest "$environment_file" 'environment file')
environment_relative=
[[ $environment_file == "$deploy_dir"/* ]] && environment_relative=${environment_file#"$deploy_dir"/}
if [[ -e $deploy_dir/environment.env && $environment_file != "$deploy_dir/environment.env" ]]; then
    fail 'deployment tree contains reserved archive member environment.env'
fi
deployment_digest=$(deployment_tree_digest "$deploy_dir" "$environment_relative")

timestamp=$(date -u +%Y%m%dT%H%M%SZ)
partial=$BACKUP_DIR/.${timestamp}.partial
complete=$BACKUP_DIR/$timestamp
[[ ! -e $partial && ! -e $complete ]] || fail 'backup destination already exists'
install -d -o root -g root -m 0700 -- "$partial"

for key in "${!bind_digests[@]}"; do
    printf '%s sha256:%s\n' "$key" "${bind_digests[$key]}"
done | sort > "$partial/bind-files.txt"
[[ $(wc -l < "$partial/bind-files.txt") -eq 16 ]] || fail 'bind-file manifest is incomplete'

closed=1
docker stop "$app_container" >/dev/null
[[ $(container_value "$mysql_container" '{{.State.Running}}' 'MySQL running state before dump') == true ]] || fail 'MySQL stopped before dump'
docker exec "$mysql_container" mysqldump --defaults-extra-file=/run/secrets/mysql_health.cnf \
    --single-transaction --routines --triggers --events --hex-blob --set-gtid-purged=OFF gfp > "$partial/mysql.sql.partial"
[[ -s $partial/mysql.sql.partial ]] || fail 'database dump is empty'
mv -- "$partial/mysql.sql.partial" "$partial/mysql.sql"
archive_volume "$app_volume" "$partial/app-data.tar"

tar --numeric-owner -C "$SECRETS_DIR" -cf "$partial/secrets.tar.partial" .
tar -tf "$partial/secrets.tar.partial" >/dev/null; mv -- "$partial/secrets.tar.partial" "$partial/secrets.tar"
tar --numeric-owner -C "$SECRETS_DIR" --compare -f "$partial/secrets.tar" || fail 'secrets archive differs from captured files'
tar --numeric-owner --exclude='./private/renewal.lock' -C "$MYSQL_TLS_DIR" -cf "$partial/mysql-tls.tar.partial" .
tar -tf "$partial/mysql-tls.tar.partial" >/dev/null
[[ $(tar -tf "$partial/mysql-tls.tar.partial" | grep -Fxc './private/renewal.lock' || true) -eq 0 ]] || fail 'MySQL TLS archive contains renewal lock'
mv -- "$partial/mysql-tls.tar.partial" "$partial/mysql-tls.tar"
tar --numeric-owner -C "$MYSQL_TLS_DIR" --compare -f "$partial/mysql-tls.tar" || fail 'MySQL TLS archive differs from captured files'

environment_stage=$partial/.deploy-environment
install -d -o root -g root -m 0700 -- "$environment_stage"
cp -- "$environment_file" "$environment_stage/environment.env"
[[ $(file_digest "$environment_stage/environment.env" 'staged environment file') == "$environment_digest" ]] || fail 'environment changed during backup'
tar --numeric-owner -C "$deploy_dir" -cf "$partial/deploy-config.tar.partial" .
if [[ -n $environment_relative ]]; then
    tar --delete -f "$partial/deploy-config.tar.partial" "./$environment_relative"
fi
tar --numeric-owner -C "$environment_stage" -rf "$partial/deploy-config.tar.partial" environment.env
mv -- "$partial/deploy-config.tar.partial" "$partial/deploy-config.tar"
rm -rf -- "$environment_stage"

{
    printf 'manifest_version=6\n'
    printf 'deployment_tree_digest=%s\n' "$deployment_digest"
    printf 'app_container_id=%s\n' "$app_container"
    printf 'app_image_ref=%s\n' "$APP_IMAGE"
    printf 'app_image_id=%s\n' "$app_image_id"
    printf 'app_was_running=true\n'
    printf 'app_config_hash=%s\n' "$app_config_hash"
    printf 'app_data_init_config_hash=%s\n' "$init_config_hash"
    printf 'app_data_volume=%s\n' "$app_volume"
    printf 'mysql_container_id=%s\n' "$mysql_container"
    printf 'mysql_image_ref=%s\n' "$mysql_image"
    printf 'mysql_image_id=%s\n' "$mysql_image_id"
    printf 'mysql_was_running=true\n'
    printf 'mysql_config_hash=%s\n' "$mysql_config_hash"
    printf 'data_helper_image_ref=%s\n' "$helper_image"
    printf 'data_helper_image_id=%s\n' "$helper_image_id"
    printf 'transport_mode=%s\n' "$GFP_TRANSPORT_MODE"
    printf 'transport_host_policy=%s\n' "$GFP_HOST_POLICY"
    printf 'transport_allowed_hosts=%s\n' "$transport_allowed_hosts"
    printf 'transport_http_access=%s\n' "$GFP_HTTP_ACCESS"
    printf 'transport_http_acknowledged=%s\n' "$transport_http_acknowledged"
    printf 'transport_probe_host=%s\n' "$GFP_PROBE_HOST"
    printf 'transport_endpoint_count=%s\n' "$transport_endpoint_count"
    printf 'transport_primary_kind=%s\n' "$transport_primary_kind"
    printf 'transport_primary_listen_addr=%s\n' "$transport_primary_listen_addr"
    printf 'transport_primary_publish_bind=%s\n' "$transport_primary_publish_bind"
    printf 'transport_primary_publish_port=%s\n' "$transport_primary_publish_port"
    printf 'transport_secondary_kind=%s\n' "$transport_secondary_kind"
    printf 'transport_secondary_listen_addr=%s\n' "$transport_secondary_listen_addr"
    printf 'transport_secondary_publish_bind=%s\n' "$transport_secondary_publish_bind"
    printf 'transport_secondary_publish_port=%s\n' "$transport_secondary_publish_port"
    printf 'transport_readiness_kind=%s\n' "$transport_readiness_kind"
    printf 'transport_http_listener_restore_policy=%s\n' "$transport_http_listener_restore_policy"
    printf 'transport_trusted_proxy_cidrs=%s\n' "$transport_proxy_contract"
    printf 'edge_identity=external-unmanaged\n'
    printf 'backup_confidentiality=unencrypted-test-only\n'
    printf 'backup_authenticity=checksum-only-test-only\n'
} > "$partial/images.txt"

for spec in \
    "$partial/secrets.tar|./mysql_dsn|app:/run/secrets/gfp/mysql_dsn" \
    "$partial/secrets.tar|./session_hmac_key|app:/run/secrets/gfp/session_hmac_key" \
    "$partial/secrets.tar|./token_hmac_key|app:/run/secrets/gfp/token_hmac_key" \
    "$partial/secrets.tar|./audit_hmac_key|app:/run/secrets/gfp/audit_hmac_key" \
    "$partial/secrets.tar|./csrf_hmac_key|app:/run/secrets/gfp/csrf_hmac_key" \
    "$partial/secrets.tar|./share_hmac_key|app:/run/secrets/gfp/share_hmac_key" \
    "$partial/mysql-tls.tar|./ca.pem|app:/run/mysql-ca/ca.pem" \
    "$partial/mysql-tls.tar|./ca.pem|mysql:/etc/mysql/gfp-ca.pem" \
    "$partial/mysql-tls.tar|./server-cert.pem|mysql:/etc/mysql/gfp-server-cert.pem" \
    "$partial/mysql-tls.tar|./server-key.pem|mysql:/etc/mysql/gfp-server-key.pem" \
    "$partial/secrets.tar|./mysql_root_password|mysql:/run/secrets/mysql_root_password" \
    "$partial/secrets.tar|./mysql_app_password|mysql:/run/secrets/mysql_app_password" \
    "$partial/secrets.tar|./mysql_health.cnf|mysql:/run/secrets/mysql_health.cnf" \
    "$partial/deploy-config.tar|./mysql/mysql.cnf|mysql:/etc/mysql/conf.d/gfp.cnf" \
    "$partial/deploy-config.tar|./mysql/init/10-gfp-app.sql|mysql:/docker-entrypoint-initdb.d/10-gfp-app.sql" \
    "$partial/deploy-config.tar|./mysql/startup/10-gfp-guard.sql|mysql:/etc/mysql/gfp-startup.sql"; do
    IFS='|' read -r archive member key <<< "$spec"
    archived=$(tar -xOf "$archive" "$member" | sha256sum) || fail "could not hash archived bind: $key"
    [[ ${archived%% *} == "${bind_digests[$key]}" ]] || fail "archived bind differs from captured container: $key"
done

deploy_verify=$partial/.deploy-verify
install -d -o root -g root -m 0700 -- "$deploy_verify"
tar --numeric-owner -C "$deploy_verify" -xf "$partial/deploy-config.tar"
[[ $(file_digest "$deploy_verify/environment.env" 'environment file in deployment archive') == "$environment_digest" ]] ||
    fail 'deployment archive contains the wrong environment file'
archived_unsafe=$(find "$deploy_verify" \( \( ! -type f ! -type d \) -o \( -type f -links +1 \) \) -print -quit) ||
    fail 'could not inspect extracted deployment archive'
[[ -z $archived_unsafe ]] || fail "deployment archive contains an unsafe entry: $archived_unsafe"
[[ $(deployment_tree_digest "$deploy_verify" environment.env) == "$deployment_digest" ]] ||
    fail 'deployment archive does not equal the complete captured deployment tree'
archived_compose_files=(-f "$deploy_verify/compose.yml")
for override in "${compose_overrides[@]}"; do
    archived_compose_files+=(-f "$deploy_verify/$(basename -- "$override")")
done
docker compose --project-name go-file-platform --env-file "$deploy_verify/environment.env" \
    "${archived_compose_files[@]}" config --quiet
archived_images=$(docker compose --project-name go-file-platform --env-file "$deploy_verify/environment.env" \
    "${archived_compose_files[@]}" config --images | sort)
[[ $archived_images == "$expected_images" ]] || fail 'deployment archive Compose image set differs from the backup'
archived_hashes=$(docker compose --project-name go-file-platform --env-file "$deploy_verify/environment.env" \
    "${archived_compose_files[@]}" config --format json | python3 -I "$deploy_dir/scripts/Portable-Compose-Hashes.py" "$deploy_verify") ||
    fail 'could not calculate archived portable Compose service hashes'
[[ $archived_hashes == "$compose_hashes" ]] || fail 'deployment archive portable Compose hashes differ from the backup'
rm -rf -- "$deploy_verify"

(
    cd -- "$partial"
    sha256sum mysql.sql app-data.tar secrets.tar mysql-tls.tar deploy-config.tar images.txt bind-files.txt > SHA256SUMS.partial
    mv -- SHA256SUMS.partial SHA256SUMS
    sha256sum --strict -c SHA256SUMS >/dev/null
)
chmod 0600 -- "$partial"/*

docker start "$app_container" >/dev/null
bash "$deploy_dir/scripts/Wait-AppReady.sh" "$environment_file" >/dev/null
[[ $(compose ps -q app) == "$app_container" && $(compose ps -q mysql) == "$mysql_container" ]] || fail 'captured containers changed during backup'
[[ $(file_digest "$environment_file" 'environment file before publication') == "$environment_digest" ]] || fail 'environment changed before backup publication'
[[ $(deployment_tree_digest "$deploy_dir" "$environment_relative") == "$deployment_digest" ]] || fail 'deployment tree changed before backup publication'
sync "$partial"/* || fail 'could not sync every completed backup member'
sync "$partial" || fail 'could not sync the completed backup directory'
mv -- "$partial" "$complete"
if ! sync "$BACKUP_DIR"; then
    rollback_failed=0
    if ! mv -- "$complete" "$partial"; then
        chmod 0000 -- "$complete" || true
        rollback_failed=1
    fi
    sync "$BACKUP_DIR" || rollback_failed=1
    [[ $rollback_failed -eq 0 ]] || printf '%s\n' 'CRITICAL: failed backup publication could not be rolled back to its hidden partial path' >&2
    fail 'could not durably publish backup set'
fi
closed=0
trap - EXIT HUP INT TERM
printf 'backup_set=%s\n' "$complete"
