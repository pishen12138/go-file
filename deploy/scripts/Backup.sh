#!/usr/bin/env bash
set -Eeuo pipefail
set +m

export LC_ALL=C
umask 077
unset BASH_ENV ENV CDPATH GLOBIGNORE

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Backup.sh as root'
reference_test=0
if [[ ${1:-} == --reference-test ]]; then
    reference_test=1
    shift
fi
[[ $# -le 1 ]] || fail 'usage: Backup.sh [--reference-test] [environment-file]'
(( BASH_VERSINFO[0] >= 4 )) || fail 'Backup.sh requires Bash 4 or newer'
if [[ $reference_test -eq 1 ]]; then
    (( BASH_VERSINFO[0] > 5 || ( BASH_VERSINFO[0] == 5 && BASH_VERSINFO[1] >= 1 ) )) ||
        fail '--reference-test requires Bash 5.1 or newer'
    [[ ${GFP_ALLOW_REFERENCE_BACKUP_TEST_ONLY:-} == 1 ]] ||
        fail 'NO-GO: --reference-test requires GFP_ALLOW_REFERENCE_BACKUP_TEST_ONLY=1'
else
    [[ ${GFP_ALLOW_UNENCRYPTED_BACKUP_TEST_ONLY:-} == 1 ]] ||
        fail 'NO-GO: production backup generation requires an implemented encrypted-recipient and detached-signature workflow'
fi
for utility in bash docker flock realpath stat find grep sed awk tar sha256sum sync install date mv chmod chown cp cmp sort dirname basename rm rmdir sleep wc python3; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
if [[ $reference_test -eq 1 ]]; then
    for utility in mkfifo cat setpriv getent kill test timeout setsid; do
        command -v "$utility" >/dev/null 2>&1 || fail "required reference utility is unavailable: $utility"
    done
fi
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
helper_image='debian:bookworm-slim@sha256:a3bba7dc7dbcc1f37c2856c51fc9a7fac96608f50cb87b1b4e4d8b8c85ae988e'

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

reference_process_value() {
    local name=$1 value
    [[ -v $name ]] || fail "$name must be set in the process environment for --reference-test"
    value=${!name}
    [[ -n $value && $value != *$'\n'* && $value != *$'\r'* ]] || fail "$name is invalid"
    printf '%s' "$value"
}

reference_uid_is_active() {
    local status name real effective saved filesystem
    for status in /proc/[0-9]*/status; do
        [[ -r $status ]] || continue
        while read -r name real effective saved filesystem _; do
            if [[ $name == Uid: && ( $real == "$GFP_REFERENCE_UID" || $effective == "$GFP_REFERENCE_UID" ||
                $saved == "$GFP_REFERENCE_UID" || $filesystem == "$GFP_REFERENCE_UID" ) ]]; then
                return 0
            fi
        done < "$status"
    done
    return 1
}

reference_tar() {
    local root=$1
    shift
    tar --format=posix --sort=name --numeric-owner \
        --pax-option='exthdr.name=%d/PaxHeaders/%f,delete=atime,delete=ctime' \
        "$@" -C "$root" -cf - .
}

reference_mysql_sql() {
    docker exec "$mysql_container" mysqldump --defaults-extra-file=/run/secrets/mysql_health.cnf \
        --single-transaction --routines --triggers --events --hex-blob --set-gtid-purged=OFF \
        --skip-comments --order-by-primary gfp
}

reference_app_data() {
    docker start --attach "$reference_helper_container"
}

reference_create_app_data_container() {
    local container_id existing
    existing=$(timeout --signal=KILL 30 "$docker_binary" --host unix:///var/run/docker.sock ps -aq \
        --filter "name=^/${reference_helper_container}$") || {
        reference_cleanup_failed=1
        return 1
    }
    [[ -z $existing ]] || return 1
    container_id=$(timeout --signal=TERM --kill-after=5s 30 "$docker_binary" --host unix:///var/run/docker.sock create \
        --rm --log-driver none --network none --read-only --user 0:0 --cap-drop ALL --cap-add DAC_READ_SEARCH \
        --name "$reference_helper_container" \
        --security-opt no-new-privileges --mount "type=volume,src=$app_volume,dst=/source,readonly,volume-nocopy" \
        --entrypoint /bin/tar "$helper_image" --format=posix --sort=name --numeric-owner --xattrs --xattrs-include='user.*' \
        --pax-option='exthdr.name=%d/PaxHeaders/%f,delete=atime,delete=ctime' -C /source -cf - .) || {
        reference_cleanup_failed=1
        return 1
    }
    [[ $container_id =~ ^[0-9a-f]{64}$ ]] || {
        reference_cleanup_failed=1
        return 1
    }
}

reference_secrets() {
    reference_tar "$SECRETS_DIR"
}

reference_mysql_tls() {
    reference_tar "$MYSQL_TLS_DIR" --exclude='./private/renewal.lock'
}

reference_deploy_config() {
    local arguments=()
    [[ -z $environment_relative ]] || arguments+=(--exclude="./$environment_relative")
    reference_tar "$deploy_dir" "${arguments[@]}"
}

reference_environment() {
    cat -- "$environment_file"
}

reference_images() {
    printf '%s\n' 'manifest_version=6'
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
    printf 'backup_confidentiality=recipient-encrypted-reference-test-only\n'
    printf 'backup_authenticity=detached-signature-reference-test-only\n'
}

reference_bind_files() {
    [[ -n ${reference_bind_manifest:-} ]] || return 1
    printf '%s\n' "$reference_bind_manifest"
}

reference_current_bind_files() {
    local key
    for key in "${!bind_digests[@]}"; do
        printf '%s sha256:%s\n' "$key" "${bind_digests[$key]}"
    done | sort
}

reference_database_lock() {
    local marker
    reference_database_lock_name=gfp-reference-${GFP_REFERENCE_ARTIFACT_ID}
    coproc GFP_REFERENCE_DATABASE_LOCK {
        docker exec -i "$mysql_container" mysql --defaults-extra-file=/run/secrets/mysql_health.cnf \
            --batch --skip-column-names --raw --unbuffered --skip-reconnect
    }
    reference_database_lock_pid=$GFP_REFERENCE_DATABASE_LOCK_PID
    reference_database_lock_input=${GFP_REFERENCE_DATABASE_LOCK[1]}
    reference_database_lock_output=${GFP_REFERENCE_DATABASE_LOCK[0]}
    printf "FLUSH TABLES WITH READ LOCK; SELECT IF(GET_LOCK('%s', 0) = 1, CONCAT('GFP_REFERENCE_DATABASE_LOCKED:', CONNECTION_ID()), 'GFP_REFERENCE_DATABASE_LOCK_FAILED');\n" \
        "$reference_database_lock_name" >&"$reference_database_lock_input"
    if ! IFS= read -r -t 30 marker <&"$reference_database_lock_output" || [[ ! $marker =~ ^GFP_REFERENCE_DATABASE_LOCKED:([1-9][0-9]*)$ ]]; then
        reference_database_unlock 0
        fail 'could not acquire the continuous reference database read lock'
    fi
    reference_database_connection_id=${BASH_REMATCH[1]}
}

reference_database_lock_is_held() {
    local state
    [[ -n ${reference_database_connection_id:-} ]] || return 1
    state=$(timeout --signal=KILL 30 "$docker_binary" --host unix:///var/run/docker.sock exec "$mysql_container" \
        mysql --defaults-extra-file=/run/secrets/mysql_health.cnf \
        --batch --skip-column-names --raw --skip-reconnect --execute="SELECT COALESCE(CAST(IS_USED_LOCK('$reference_database_lock_name') AS CHAR), 'UNLOCKED');") || return 1
    [[ $state == "$reference_database_connection_id" ]]
}

reference_database_lock_is_released() {
    local state
    state=$(timeout --signal=KILL 30 "$docker_binary" --host unix:///var/run/docker.sock exec "$mysql_container" \
        mysql --defaults-extra-file=/run/secrets/mysql_health.cnf \
        --batch --skip-column-names --raw --skip-reconnect --execute="SELECT COALESCE(CAST(IS_USED_LOCK('$reference_database_lock_name') AS CHAR), 'UNLOCKED');") || return 1
    [[ $state == UNLOCKED ]]
}

reference_database_unlock() {
    local require_held=${1:-1} status=0 pid terminate=0
    [[ -n ${reference_database_lock_pid:-} ]] || return 0
    pid=$reference_database_lock_pid
    if [[ $require_held -eq 1 ]]; then
        reference_database_lock_is_held || status=1
    fi
    if [[ -n ${reference_database_lock_input:-} ]]; then
        printf "UNLOCK TABLES; DO RELEASE_LOCK('%s');\nquit\n" "$reference_database_lock_name" >&"$reference_database_lock_input" 2>/dev/null || status=1
        exec {reference_database_lock_input}>&-
        reference_database_lock_input=
    else
        status=1
        terminate=1
    fi
    set +e
    reference_wait_child "$pid" "$terminate"
    [[ $? -eq 0 ]] || status=1
    set -e
    [[ -z ${reference_database_lock_output:-} ]] || exec {reference_database_lock_output}<&-
    reference_database_lock_output=
    if [[ $reference_child_wait_completed -eq 1 ]] && reference_database_lock_is_released; then
        reference_database_lock_pid=
        reference_database_connection_id=
    else
        reference_database_cleanup_failed=1
        status=1
    fi
    [[ $status -eq 0 ]]
}

reference_close_fifo_descriptors() {
    exec 18>&- 19>&- 20>&- 21>&- 22>&- 23>&- 24>&- 25>&- 26>&- 27>&-
}

reference_wait_child() {
    local pid=$1 terminate=${2:-0} group=${3:-} attempt state status group_failed=0
    reference_child_wait_completed=0
    [[ $terminate -eq 0 ]] || reference_signal_child "$pid" TERM "$group"
    for ((attempt = 0; attempt < 50; attempt++)); do
        reference_child_state state "$pid"
        if [[ -z $state || $state == Z ]]; then
            reference_child_wait_completed=1
            if [[ -n $group ]] && reference_process_group_has_live_member "$group" "$pid"; then
                reference_cleanup_failed=1
                reference_stop_process_group "$group" "$pid" || true
                group_failed=1
            fi
            wait "$pid" 2>/dev/null
            status=$?
            [[ $group_failed -eq 0 ]] || return 1
            return "$status"
        fi
        sleep 0.1
    done
    reference_signal_child "$pid" KILL "$group"
    for ((attempt = 0; attempt < 50; attempt++)); do
        reference_child_state state "$pid"
        if [[ -z $state || $state == Z ]]; then
            reference_child_wait_completed=1
            if [[ -n $group ]] && reference_process_group_has_live_member "$group" "$pid"; then
                reference_cleanup_failed=1
                reference_stop_process_group "$group" "$pid" || true
            fi
            wait "$pid" 2>/dev/null || true
            return 1
        fi
        sleep 0.1
    done
    reference_cleanup_failed=1
    [[ -z $group ]] || reference_stop_process_group "$group" "$pid"
    return 1
}

reference_stop_process_group() {
    local group=$1 leader=$2 attempt
    kill -TERM -- "-$group" 2>/dev/null || true
    for ((attempt = 0; attempt < 50; attempt++)); do
        reference_process_group_has_live_member "$group" "$leader" || return 0
        sleep 0.1
    done
    kill -KILL -- "-$group" 2>/dev/null || true
    for ((attempt = 0; attempt < 50; attempt++)); do
        reference_process_group_has_live_member "$group" "$leader" || return 0
        sleep 0.1
    done
    reference_cleanup_failed=1
    return 1
}

reference_process_group_has_live_member() {
    local group=$1 leader=$2 stat pid rest state parent process_group
    for stat in /proc/[0-9]*/stat; do
        [[ -r $stat ]] || continue
        pid=${stat#/proc/}
        pid=${pid%/stat}
        [[ $pid != "$leader" ]] || continue
        rest=$(sed -n 's/^.*) //p' "$stat" 2>/dev/null || true)
        [[ -n $rest ]] || continue
        read -r state parent process_group _ <<< "$rest"
        if [[ $process_group == "$group" && $state != Z ]]; then
            return 0
        fi
    done
    return 1
}

reference_child_state() {
    local result=$1 pid=$2 name value detected= parent=
    if [[ -r /proc/$pid/status ]]; then
        while read -r name value _; do
            [[ $name != State: ]] || detected=$value
            [[ $name != PPid: ]] || parent=$value
        done < "/proc/$pid/status"
    fi
    [[ $parent == "$$" ]] || detected=
    printf -v "$result" '%s' "$detected"
}

reference_signal_child() {
    local pid=$1 signal=$2 group=${3:-} state
    reference_child_state state "$pid"
    if [[ -n $state ]]; then
        if [[ -n $group ]]; then
            kill -"$signal" -- "-$group" 2>/dev/null || true
        elif [[ $state != Z ]]; then
            kill -"$signal" "$pid" 2>/dev/null || true
        fi
    fi
}

reference_forget_database_lock() {
    [[ -z ${reference_database_lock_input:-} ]] || exec {reference_database_lock_input}>&-
    [[ -z ${reference_database_lock_output:-} ]] || exec {reference_database_lock_output}<&-
    reference_database_lock_input=
    reference_database_lock_output=
    reference_database_lock_pid=
    if reference_database_lock_is_released; then
        reference_database_connection_id=
        return 0
    fi
    reference_database_cleanup_failed=1
    return 1
}

reference_remove_fifo_directory() {
    local directory=${1:-}
    [[ -n $directory && $directory == /run/go-file-platform-reference/* ]] || return 0
    rm -f -- "$directory/.ready" "$directory/.start" \
        "$directory/mysql.sql" "$directory/app-data.tar" "$directory/secrets.tar" "$directory/mysql-tls.tar" \
        "$directory/deploy-config.tar" "$directory/environment.env" "$directory/images.txt" "$directory/bind-files.txt"
    rmdir -- "$directory" 2>/dev/null || true
}

reference_remove_helper_container() {
    local container=${reference_helper_container:-} remaining
    [[ -n $container ]] || return 0
    remaining=$(timeout --signal=KILL 30 "$docker_binary" --host unix:///var/run/docker.sock ps -aq --filter "name=^/${container}$") || {
        reference_cleanup_failed=1
        return 1
    }
    if [[ -n $remaining ]] && ! timeout --signal=KILL 30 "$docker_binary" --host unix:///var/run/docker.sock rm -f "$container" >/dev/null 2>&1; then
        reference_cleanup_failed=1
        return 1
    fi
    remaining=$(timeout --signal=KILL 30 "$docker_binary" --host unix:///var/run/docker.sock ps -aq --filter "name=^/${container}$") || {
        reference_cleanup_failed=1
        return 1
    }
    if [[ -n $remaining ]]; then
        reference_cleanup_failed=1
        return 1
    fi
    reference_helper_container=
}

reference_cancel_pass() {
    local pid=$1 directory=$2 consumer_running=${3:-1} producer=${reference_producer_pid:-} group=${reference_producer_group:-}
    reference_cli_pid=
    reference_fifo_dir=
    reference_producer_pid=
    reference_producer_group=
    [[ $consumer_running -eq 0 ]] || reference_signal_child "$pid" TERM
    reference_close_fifo_descriptors
    [[ -z $producer ]] || reference_wait_child "$producer" 1 "$group" || true
    [[ $consumer_running -eq 0 ]] || reference_wait_child "$pid" 0 || true
    reference_remove_helper_container || true
    reference_remove_fifo_directory "$directory"
}

reference_cancel_reconciliation() {
    local pid=${reference_reconcile_pid:-}
    reference_reconcile_pid=
    [[ -z $pid ]] || reference_wait_child "$pid" 1 || true
}

reference_run_member() {
    local pid=$1 directory=$2 fifo=$3 descriptor=$4 producer=$5 producer_pid finished= status
    if [[ $fifo == app-data.tar ]] && ! reference_create_app_data_container; then
        reference_cancel_pass "$pid" "$directory" 1
        fail 'reference app-data helper container could not be created with known outcome'
    fi
    BASH_ENV=/dev/null ENV=/dev/null setsid --wait bash -ceu '
        rest=$(sed -n "s/^.*) //p" "/proc/$$/stat")
        read -r _ _ process_group session _ <<< "$rest"
        [[ $process_group == "$$" && $session == "$$" ]]
        "$1"
    ' _ "$producer" > "$directory/$fifo" &
    producer_pid=$!
    reference_producer_pid=$producer_pid
    reference_producer_group=$producer_pid
    set +e
    wait -n -p finished "$producer_pid" "$pid" "$reference_database_lock_pid"
    status=$?
    set -e
    if [[ $finished != "$producer_pid" ]]; then
        if [[ $finished == "$pid" ]]; then
            reference_cli_pid=
            reference_fifo_dir=
        else
            reference_forget_database_lock
        fi
        reference_producer_pid=
        reference_producer_group=
        reference_wait_child "$producer_pid" 1 "$producer_pid" || true
        if [[ $finished == "$pid" ]]; then
            reference_cancel_pass "$pid" "$directory" 0
        else
            reference_cancel_pass "$pid" "$directory" 1
        fi
        fail "reference payload consumer or database lock failed before producer completion: $fifo"
    fi
    reference_producer_pid=
    reference_producer_group=
    if [[ $status -ne 0 ]]; then
        reference_cancel_pass "$pid" "$directory" 1
        fail "reference payload producer failed: $fifo"
    fi
    if [[ $fifo == app-data.tar ]] && ! reference_remove_helper_container; then
        reference_cancel_pass "$pid" "$directory" 1
        fail 'reference app-data helper container absence could not be proven after producer completion'
    fi
    case $descriptor in
    20) exec 20>&- ;; 21) exec 21>&- ;; 22) exec 22>&- ;; 23) exec 23>&- ;;
    24) exec 24>&- ;; 25) exec 25>&- ;; 26) exec 26>&- ;; 27) exec 27>&- ;;
    *) reference_cancel_pass "$pid" "$directory"; fail 'reference FIFO descriptor is invalid' ;;
    esac
}

reference_run_pass() {
    local pass=$1
    shift
    local directory=/run/go-file-platform-reference/${GFP_REFERENCE_ARTIFACT_ID}-${pass} pid ready status finished=
    reference_helper_container=gfp-reference-${GFP_REFERENCE_ARTIFACT_ID}-${pass}-app-data
    [[ ! -L /run/go-file-platform-reference ]] || fail 'reference FIFO root must not be a link'
    if [[ ! -e /run/go-file-platform-reference ]]; then
        install -d -o root -g root -m 0711 -- /run/go-file-platform-reference
    fi
    [[ $(stat -Lc '%u:%g:%a:%F' -- /run/go-file-platform-reference) == '0:0:711:directory' ]] ||
        fail 'reference FIFO root is unsafe'
    [[ ! -e $directory ]] || fail "reference FIFO directory already exists: $directory"
    install -d -o "$GFP_REFERENCE_UID" -g "$GFP_REFERENCE_GID" -m 0700 -- "$directory"
    for fifo in .ready .start mysql.sql app-data.tar secrets.tar mysql-tls.tar deploy-config.tar environment.env images.txt bind-files.txt; do
        mkfifo -m 0600 -- "$directory/$fifo"
        chown "$GFP_REFERENCE_UID:$GFP_REFERENCE_GID" -- "$directory/$fifo"
    done
    exec 18<>"$directory/.start"
    exec 19<>"$directory/.ready"
    setpriv --reuid="$GFP_REFERENCE_UID" --regid="$GFP_REFERENCE_GID" --clear-groups -- \
        "$GFP_REFERENCE_BACKUPARTIFACT" "$@" --reference-test --fifo-dir "$directory" 18>&- 19>&- &
    pid=$!
    reference_cli_pid=$pid
    reference_fifo_dir=$directory
    if ! IFS= read -r -t 30 ready <&19 || [[ $ready != READY ]]; then
        reference_cancel_pass "$pid" "$directory" 1
        fail 'reference payload consumer did not become ready'
    fi
    exec 20>"$directory/mysql.sql"
    exec 21>"$directory/app-data.tar"
    exec 22>"$directory/secrets.tar"
    exec 23>"$directory/mysql-tls.tar"
    exec 24>"$directory/deploy-config.tar"
    exec 25>"$directory/environment.env"
    exec 26>"$directory/images.txt"
    exec 27>"$directory/bind-files.txt"
    printf 'START\n' >&18
    exec 18>&- 19>&-
    reference_run_member "$pid" "$directory" mysql.sql 20 reference_mysql_sql
    reference_run_member "$pid" "$directory" app-data.tar 21 reference_app_data
    reference_run_member "$pid" "$directory" secrets.tar 22 reference_secrets
    reference_run_member "$pid" "$directory" mysql-tls.tar 23 reference_mysql_tls
    reference_run_member "$pid" "$directory" deploy-config.tar 24 reference_deploy_config
    reference_run_member "$pid" "$directory" environment.env 25 reference_environment
    reference_run_member "$pid" "$directory" images.txt 26 reference_images
    reference_run_member "$pid" "$directory" bind-files.txt 27 reference_bind_files
    set +e
    wait -n -p finished "$pid" "$reference_database_lock_pid"
    status=$?
    set -e
    if [[ $finished != "$pid" ]]; then
        reference_forget_database_lock
        reference_cancel_pass "$pid" "$directory" 1
        fail "reference database lock failed before $pass completion"
    fi
    reference_cli_pid=
    reference_fifo_dir=
    reference_helper_container=
    reference_close_fifo_descriptors
    reference_remove_fifo_directory "$directory"
    printf '\n'
    [[ $status -eq 0 ]] || fail "reference payload $pass failed"
}

reference_verify_source_closure() {
    local expected_binds=$1 label=$2
    reference_database_lock_is_held || fail "continuous reference database read lock was lost $label"
    [[ $(file_digest "$environment_file" "environment file $label") == "$environment_digest" ]] ||
        fail "environment changed $label"
    [[ $(deployment_tree_digest "$deploy_dir" "$environment_relative") == "$deployment_digest" ]] ||
        fail "deployment tree changed $label"
    [[ $(deployment_tree_digest "$SECRETS_DIR") == "$reference_secrets_digest" ]] || fail "secrets changed $label"
    [[ $(deployment_tree_digest "$MYSQL_TLS_DIR" private/renewal.lock) == "$reference_mysql_tls_digest" ]] ||
        fail "MySQL TLS assets changed $label"
    verify_all_binds
    [[ $(reference_current_bind_files) == "$expected_binds" ]] || fail "bind sources changed $label"
    reference_database_lock_is_held || fail "continuous reference database read lock was lost after source closure $label"
}

reference_reconcile() {
    local pid finished= status
    reference_database_lock_is_held || fail 'continuous reference database read lock was lost before reference reconciliation'
    setpriv --reuid="$GFP_REFERENCE_UID" --regid="$GFP_REFERENCE_GID" --clear-groups -- \
        "$GFP_REFERENCE_BACKUPARTIFACT" reference reconcile-commit \
            --root "$GFP_REFERENCE_BACKEND_ROOT" \
            --policy "$GFP_REFERENCE_POLICY_FILE" \
            --registry "$GFP_REFERENCE_KEY_REGISTRY" \
            --identity-file "$GFP_REFERENCE_IDENTITY_FILE" &
    pid=$!
    reference_reconcile_pid=$pid
    set +e
    wait -n -p finished "$pid" "$reference_database_lock_pid"
    status=$?
    set -e
    if [[ $finished != "$pid" ]]; then
        reference_forget_database_lock || true
        reference_cancel_reconciliation
        fail 'reference database lock failed during reconciliation'
    fi
    reference_reconcile_pid=
    [[ $status -eq 0 ]] || fail 'reference reconciliation failed'
    reference_database_lock_is_held || fail 'continuous reference database read lock was lost after reference reconciliation'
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
if [[ $reference_test -eq 1 ]]; then
    for name in GFP_REFERENCE_BACKUPARTIFACT GFP_REFERENCE_BACKEND_ROOT GFP_REFERENCE_KEY_REGISTRY \
        GFP_REFERENCE_SIGNING_KEY_FILE GFP_REFERENCE_IDENTITY_FILE GFP_REFERENCE_POLICY_FILE GFP_REFERENCE_ARTIFACT_ID \
        GFP_REFERENCE_POLICY_ID GFP_REFERENCE_BACKUP_POINT_ID GFP_REFERENCE_CANDIDATE_SHA256 \
        GFP_REFERENCE_RECIPIENT_KEY_IDS GFP_REFERENCE_SIGNING_KEY_ID GFP_REFERENCE_UID GFP_REFERENCE_GID; do
        printf -v "$name" '%s' "$(reference_process_value "$name")"
    done
    export GFP_REFERENCE_BACKUPARTIFACT GFP_REFERENCE_BACKEND_ROOT GFP_REFERENCE_KEY_REGISTRY
    export GFP_REFERENCE_SIGNING_KEY_FILE GFP_REFERENCE_IDENTITY_FILE GFP_REFERENCE_POLICY_FILE GFP_REFERENCE_ARTIFACT_ID
    export GFP_REFERENCE_POLICY_ID GFP_REFERENCE_BACKUP_POINT_ID GFP_REFERENCE_CANDIDATE_SHA256
    export GFP_REFERENCE_RECIPIENT_KEY_IDS GFP_REFERENCE_SIGNING_KEY_ID GFP_REFERENCE_UID GFP_REFERENCE_GID
    [[ $GFP_REFERENCE_ARTIFACT_ID =~ ^[0-9a-f]{32}$ && $GFP_REFERENCE_POLICY_ID =~ ^[0-9a-f]{32}$ &&
        $GFP_REFERENCE_BACKUP_POINT_ID =~ ^[0-9a-f]{32}$ && $GFP_REFERENCE_CANDIDATE_SHA256 =~ ^[0-9a-f]{64}$ ]] ||
        fail 'reference artifact, policy, backup-point, or candidate identifier is invalid'
    [[ $GFP_REFERENCE_SIGNING_KEY_ID =~ ^ed25519:[0-9a-f]{64}$ ]] || fail 'GFP_REFERENCE_SIGNING_KEY_ID is invalid'
    [[ $GFP_REFERENCE_UID =~ ^[1-9][0-9]{0,9}$ && $GFP_REFERENCE_GID =~ ^[1-9][0-9]{0,9}$ ]] ||
        fail 'GFP_REFERENCE_UID and GFP_REFERENCE_GID must be non-root decimal IDs'
    reference_account=$(getent passwd "$GFP_REFERENCE_UID") || fail 'GFP_REFERENCE_UID does not identify a local account'
    IFS=: read -r account_name _ account_uid account_gid _ _ account_shell <<< "$reference_account"
    [[ $account_name == gfp-backup-reference && $account_uid == "$GFP_REFERENCE_UID" && $account_gid == "$GFP_REFERENCE_GID" &&
        ( $account_shell == /usr/sbin/nologin || $account_shell == /bin/false ) ]] ||
        fail 'reference account must be gfp-backup-reference with the requested primary group and a non-login shell'
    reference_uid_is_active && fail 'reference account is already in use by another process'
    reference_recipient_arguments=()
    IFS=, read -r -a reference_recipient_ids <<< "$GFP_REFERENCE_RECIPIENT_KEY_IDS"
    [[ ${#reference_recipient_ids[@]} -gt 0 ]] || fail 'GFP_REFERENCE_RECIPIENT_KEY_IDS is empty'
    declare -A reference_seen_recipients=()
    for key_id in "${reference_recipient_ids[@]}"; do
        [[ $key_id =~ ^age-x25519:[0-9a-f]{64}$ && -z ${reference_seen_recipients[$key_id]+x} ]] ||
            fail 'GFP_REFERENCE_RECIPIENT_KEY_IDS is invalid or contains a duplicate'
        reference_seen_recipients[$key_id]=1
        reference_recipient_arguments+=(--recipient-key-id "$key_id")
    done
    [[ $GFP_REFERENCE_BACKUPARTIFACT = /* && $GFP_REFERENCE_POLICY_FILE = /* ]] || fail 'reference helper and policy paths must be absolute'
    [[ $(realpath -m -s -- "$GFP_REFERENCE_BACKUPARTIFACT") == "$GFP_REFERENCE_BACKUPARTIFACT" ]] || fail 'reference helper path is not canonical'
    assert_secure_file "$GFP_REFERENCE_BACKUPARTIFACT" 'reference backup helper'
    [[ -x $GFP_REFERENCE_BACKUPARTIFACT ]] || fail 'reference backup helper is not executable'
    GFP_REFERENCE_BACKEND_ROOT=$(canonical_directory "$GFP_REFERENCE_BACKEND_ROOT" GFP_REFERENCE_BACKEND_ROOT)
    GFP_REFERENCE_KEY_REGISTRY=$(realpath -e -- "$GFP_REFERENCE_KEY_REGISTRY") || fail 'reference key registry does not exist'
    GFP_REFERENCE_SIGNING_KEY_FILE=$(realpath -e -- "$GFP_REFERENCE_SIGNING_KEY_FILE") || fail 'reference signing key does not exist'
    GFP_REFERENCE_IDENTITY_FILE=$(realpath -e -- "$GFP_REFERENCE_IDENTITY_FILE") || fail 'reference identity does not exist'
    [[ $(stat -Lc '%u:%g:%a:%h:%F' -- "$GFP_REFERENCE_KEY_REGISTRY") == "$GFP_REFERENCE_UID:$GFP_REFERENCE_GID:400:1:regular file" ]] ||
        fail 'reference key registry must be owned by the dedicated identity with mode 0400 and one link'
    [[ $(stat -Lc '%u:%g:%a:%h:%F' -- "$GFP_REFERENCE_SIGNING_KEY_FILE") == "$GFP_REFERENCE_UID:$GFP_REFERENCE_GID:400:1:regular file" ]] ||
        fail 'reference signing key must be owned by the dedicated identity with mode 0400 and one link'
    [[ $(stat -Lc '%u:%g:%a:%h:%F' -- "$GFP_REFERENCE_IDENTITY_FILE") == "$GFP_REFERENCE_UID:$GFP_REFERENCE_GID:400:1:regular file" ]] ||
        fail 'reference identity must be owned by the dedicated identity with mode 0400 and one link'
    reference_policy_parent=$(canonical_directory "$(dirname -- "$GFP_REFERENCE_POLICY_FILE")" 'reference policy parent')
    [[ $(stat -Lc '%u:%g:%a:%F' -- "$GFP_REFERENCE_BACKEND_ROOT") == "$GFP_REFERENCE_UID:$GFP_REFERENCE_GID:700:directory" &&
        $(stat -Lc '%u:%g:%a:%F' -- "$reference_policy_parent") == "$GFP_REFERENCE_UID:$GFP_REFERENCE_GID:700:directory" ]] ||
        fail 'reference backend and policy parent must be dedicated-identity-owned mode 0700 directories'
    [[ $GFP_REFERENCE_POLICY_FILE == "$reference_policy_parent/$GFP_REFERENCE_ARTIFACT_ID.json" && ! -e $GFP_REFERENCE_POLICY_FILE ]] ||
        fail 'reference policy path must be canonical and unused'
    [[ $GFP_REFERENCE_BACKEND_ROOT != "$reference_policy_parent" &&
        $GFP_REFERENCE_BACKEND_ROOT != "$reference_policy_parent"/* && $reference_policy_parent != "$GFP_REFERENCE_BACKEND_ROOT"/* ]] ||
        fail 'reference backend and policy parent must be disjoint'
    for path in "$GFP_REFERENCE_BACKEND_ROOT" "$reference_policy_parent"; do
        [[ $path != "$deploy_dir" && $path != "$deploy_dir"/* && $deploy_dir != "$path"/* &&
            $path != "$SECRETS_DIR" && $path != "$SECRETS_DIR"/* && $SECRETS_DIR != "$path"/* &&
            $path != "$MYSQL_TLS_DIR" && $path != "$MYSQL_TLS_DIR"/* && $MYSQL_TLS_DIR != "$path"/* &&
            $path != "$BACKUP_DIR" && $path != "$BACKUP_DIR"/* && $BACKUP_DIR != "$path"/* ]] ||
            fail 'reference backend and policy directories must be disjoint from deployment and source assets'
    done
    setpriv --reuid="$GFP_REFERENCE_UID" --regid="$GFP_REFERENCE_GID" --clear-groups -- \
        "$GFP_REFERENCE_BACKUPARTIFACT" --version >/dev/null || fail 'reference identity cannot execute the backup helper'
    for path in "$GFP_REFERENCE_KEY_REGISTRY" "$GFP_REFERENCE_SIGNING_KEY_FILE" "$GFP_REFERENCE_IDENTITY_FILE"; do
        setpriv --reuid="$GFP_REFERENCE_UID" --regid="$GFP_REFERENCE_GID" --clear-groups -- cat -- "$path" >/dev/null ||
            fail 'reference identity cannot read a required private input'
    done
    for path in "$GFP_REFERENCE_BACKEND_ROOT" "$reference_policy_parent"; do
        setpriv --reuid="$GFP_REFERENCE_UID" --regid="$GFP_REFERENCE_GID" --clear-groups -- test -w "$path" ||
            fail 'reference identity cannot write a required private directory'
    done
fi
if [[ $reference_test -eq 1 ]]; then
    printf '%s\n' 'WARNING: creating a local reference encrypted backup; production_capable=false, off_host=false, production_gate=NO_GO' >&2
else
    printf '%s\n' 'WARNING: creating an unencrypted, checksum-only test backup; this is not a production backup' >&2
fi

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
if [[ $reference_test -eq 1 ]]; then
    setpriv --reuid="$GFP_REFERENCE_UID" --regid="$GFP_REFERENCE_GID" --clear-groups -- \
        "$GFP_REFERENCE_BACKUPARTIFACT" reference validate-backend --root "$GFP_REFERENCE_BACKEND_ROOT" >/dev/null ||
        fail 'reference backend did not pass dedicated-identity preflight'
fi

closed=0
topology_guard=1
reference_cli_pid=
reference_fifo_dir=
reference_helper_container=
reference_producer_pid=
reference_producer_group=
reference_cleanup_failed=0
reference_child_wait_completed=0
reference_database_cleanup_failed=0
reference_database_lock_pid=
reference_database_lock_input=
reference_database_lock_output=
reference_database_lock_name=
reference_database_connection_id=
reference_reconcile_pid=
cleanup() {
    local status=$? recovery_failed=0 closure_failed=0
    trap - EXIT HUP INT TERM
    trap '' HUP INT TERM
    set +e
    if [[ -n $reference_cli_pid ]]; then
        reference_cancel_pass "$reference_cli_pid" "$reference_fifo_dir"
        reference_cli_pid=
        reference_fifo_dir=
    fi
    if [[ -n $reference_reconcile_pid ]]; then
        reference_cancel_reconciliation
    fi
    if [[ -n $reference_database_lock_pid ]]; then
        reference_database_unlock 0 || recovery_failed=1
    fi
    [[ $reference_cleanup_failed -eq 0 ]] || recovery_failed=1
    [[ $reference_database_cleanup_failed -eq 0 ]] || recovery_failed=1
    if [[ $status -ne 0 && $topology_guard -eq 1 ]]; then
        bash "$deploy_dir/scripts/Restore-CloseFrontends.sh" >/dev/null 2>&1 || closure_failed=1
        if [[ $closure_failed -eq 0 ]]; then
            printf '%s\n' 'backup topology validation failed; app is stopped and unpublished' >&2
        else
            printf '%s\n' 'CRITICAL: backup topology validation failed and unpublished frontend closure could not be proven' >&2
        fi
    elif [[ $closed -eq 1 ]]; then
        if [[ $recovery_failed -eq 0 ]]; then
            docker start "$app_container" >/dev/null 2>&1 || recovery_failed=1
            bash "$deploy_dir/scripts/Wait-AppReady.sh" "$environment_file" >/dev/null 2>&1 || recovery_failed=1
        fi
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

if [[ $reference_test -eq 1 ]]; then
    captured_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    closed=1
    docker stop "$app_container" >/dev/null
    [[ $(container_value "$mysql_container" '{{.State.Running}}' 'MySQL running state before reference measurement') == true ]] ||
        fail 'MySQL stopped before reference measurement'
    reference_database_lock
    verify_all_binds
    reference_bind_manifest=$(reference_current_bind_files)
    environment_digest=$(file_digest "$environment_file" 'environment file after reference lock')
    deployment_digest=$(deployment_tree_digest "$deploy_dir" "$environment_relative")
    reference_secrets_digest=$(deployment_tree_digest "$SECRETS_DIR")
    reference_mysql_tls_digest=$(deployment_tree_digest "$MYSQL_TLS_DIR" private/renewal.lock)
    export docker_binary mysql_container reference_helper_container app_volume helper_image helper_image_id SECRETS_DIR MYSQL_TLS_DIR
    export deploy_dir environment_relative environment_file reference_bind_manifest deployment_digest
    export app_container APP_IMAGE app_image_id app_config_hash init_config_hash mysql_image mysql_image_id mysql_config_hash
    export GFP_TRANSPORT_MODE GFP_HOST_POLICY transport_allowed_hosts GFP_HTTP_ACCESS transport_http_acknowledged GFP_PROBE_HOST
    export transport_endpoint_count transport_primary_kind transport_primary_listen_addr transport_primary_publish_bind
    export transport_primary_publish_port transport_secondary_kind transport_secondary_listen_addr transport_secondary_publish_bind
    export transport_secondary_publish_port transport_readiness_kind transport_http_listener_restore_policy transport_proxy_contract
    export -f docker reference_tar reference_mysql_sql reference_app_data reference_secrets reference_mysql_tls
    export -f reference_deploy_config reference_environment reference_images reference_bind_files
    reference_run_pass measure reference measure-application \
        --registry "$GFP_REFERENCE_KEY_REGISTRY" \
        --out "$GFP_REFERENCE_POLICY_FILE" \
        --artifact-id "$GFP_REFERENCE_ARTIFACT_ID" \
        --policy-id "$GFP_REFERENCE_POLICY_ID" \
        --candidate-sha256 "$GFP_REFERENCE_CANDIDATE_SHA256" \
        --backup-point-id "$GFP_REFERENCE_BACKUP_POINT_ID" \
        --captured-at "$captured_at" \
        --transport-mode "$GFP_TRANSPORT_MODE" \
        "${reference_recipient_arguments[@]}" \
        --signing-key-id "$GFP_REFERENCE_SIGNING_KEY_ID"
    reference_verify_source_closure "$reference_bind_manifest" 'before reference seal'
    reference_run_pass seal reference seal-application \
        --root "$GFP_REFERENCE_BACKEND_ROOT" \
        --policy "$GFP_REFERENCE_POLICY_FILE" \
        --registry "$GFP_REFERENCE_KEY_REGISTRY" \
        --signing-key-file "$GFP_REFERENCE_SIGNING_KEY_FILE"
    reference_verify_source_closure "$reference_bind_manifest" 'before reference reconciliation'
    reference_reconcile
    printf '\n'
    reference_verify_source_closure "$reference_bind_manifest" 'before reference completion'
    reference_database_unlock || fail 'could not release the continuous reference database read lock'
    [[ $(file_digest "$environment_file" 'environment file after reference seal') == "$environment_digest" ]] ||
        fail 'environment changed during reference backup'
    [[ $(deployment_tree_digest "$deploy_dir" "$environment_relative") == "$deployment_digest" ]] ||
        fail 'deployment tree changed during reference backup'
    docker start "$app_container" >/dev/null
    bash "$deploy_dir/scripts/Wait-AppReady.sh" "$environment_file" >/dev/null
    [[ $(compose ps -q app) == "$app_container" && $(compose ps -q mysql) == "$mysql_container" ]] ||
        fail 'captured containers changed during reference backup'
    closed=0
    trap - EXIT HUP INT TERM
    printf 'artifact_id=%s\npolicy=%s\nproduction_capable=false\noff_host=false\nproduction_gate=NO_GO\n' \
        "$GFP_REFERENCE_ARTIFACT_ID" "$GFP_REFERENCE_POLICY_FILE"
    exit 0
fi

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
