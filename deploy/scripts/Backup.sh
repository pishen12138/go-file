#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

if [[ ${EUID} -ne 0 ]]; then
    fail 'run Backup.sh as root'
fi
if [[ $# -gt 1 ]]; then
    fail 'usage: Backup.sh [environment-file]'
fi
if ((BASH_VERSINFO[0] < 4)); then
    fail 'Backup.sh requires Bash 4 or newer'
fi
for utility in docker flock realpath stat find grep sed awk tar sha256sum sync install date mv chmod chown cp cmp sort dirname rm rmdir sleep wc openssl; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
if ! coreutils_version=$(stat --version 2>/dev/null); then
    fail 'GNU coreutils are required'
fi
[[ $coreutils_version == *'GNU coreutils'* ]] || fail 'GNU coreutils are required'
if ! tar_version=$(tar --version 2>/dev/null); then
    fail 'GNU tar is required'
fi
[[ $tar_version == *'GNU tar'* ]] || fail 'GNU tar is required'
if ! flock_version=$(flock --version 2>/dev/null); then
    fail 'util-linux flock is required'
fi
[[ $flock_version == flock\ from\ util-linux* ]] || fail 'util-linux flock is required'

[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] ||
    fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset; Backup.sh pins the local Docker socket'
unset DOCKER_HOST DOCKER_CONTEXT
unset DOCKER_TLS_VERIFY DOCKER_CERT_PATH
docker_binary=$(command -v docker)
docker_endpoint=unix:///var/run/docker.sock
docker_socket=/var/run/docker.sock
[[ ! -L $docker_socket && -S $docker_socket ]] ||
    fail '/var/run/docker.sock must be a Unix socket, not a link'
if ! docker_socket_state=$(stat -c '%u:%F' -- "$docker_socket"); then
    fail 'could not inspect /var/run/docker.sock'
fi
[[ $docker_socket_state == '0:socket' ]] || fail '/var/run/docker.sock must be a root-owned Unix socket'
docker() {
    "$docker_binary" --host "$docker_endpoint" "$@"
}
if ! docker_server_os=$(docker info --format '{{.OSType}}'); then
    fail 'could not contact the local Docker daemon through /var/run/docker.sock'
fi
[[ $docker_server_os == linux ]] || fail 'the local Docker daemon must run Linux containers'
if ! compose_version=$(docker compose version --short); then
    fail 'could not determine the Docker Compose version'
fi
[[ $compose_version =~ ^v?([0-9]+)\. ]] || fail 'Docker Compose returned an invalid version'
(( BASH_REMATCH[1] >= 5 )) || fail 'Docker Compose 5 or newer is required'

deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
environment_input=${1:-$deploy_dir/.env}
if ! environment_lexical=$(realpath -m -s -- "$environment_input"); then
    fail 'could not normalize the environment-file path'
fi
if ! environment_file=$(realpath -e -- "$environment_input"); then
    fail 'environment file does not exist'
fi
[[ $environment_lexical == "$environment_file" ]] || fail 'environment-file paths must not contain links'
compose_file=$deploy_dir/compose.yml
mysql_image='mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6'
data_helper_image='debian:bookworm-slim@sha256:63a496b5d3b99214b39f5ed70eb71a61e590a77979c79cbee4faf991f8c0783e'

assert_secure_file() {
    local path=$1 label=$2 state uid mode links type
    [[ ! -L $path ]] || fail "$label must not be a link"
    if ! state=$(stat -Lc '%u:%a:%h:%F' -- "$path"); then
        fail "could not inspect $label"
    fi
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

verify_mysql_pki_closure() {
    assert_secure_file "$MYSQL_TLS_DIR/ca.pem" 'MySQL CA certificate'
    assert_secure_file "$MYSQL_TLS_DIR/server-cert.pem" 'MySQL server certificate'
    assert_secure_file "$MYSQL_TLS_DIR/server-key.pem" 'MySQL server key'
    assert_secure_file "$MYSQL_TLS_DIR/private/ca-key.pem" 'MySQL CA key'
    assert_secure_file "$SECRETS_DIR/mysql_ca_key_password" 'MySQL CA key password'
    assert_single_certificate "$MYSQL_TLS_DIR/ca.pem" 'MySQL CA certificate'
    assert_single_certificate "$MYSQL_TLS_DIR/server-cert.pem" 'MySQL server certificate'
    openssl verify -trusted "$MYSQL_TLS_DIR/ca.pem" -no-CAfile -no-CApath -purpose sslserver \
        -verify_hostname mysql "$MYSQL_TLS_DIR/server-cert.pem" >/dev/null || fail 'MySQL certificate fails DNS verification'
    openssl verify -trusted "$MYSQL_TLS_DIR/ca.pem" -no-CAfile -no-CApath -purpose sslserver \
        -verify_ip 172.30.20.3 "$MYSQL_TLS_DIR/server-cert.pem" >/dev/null || fail 'MySQL certificate fails IP verification'
    cmp -s \
        <(openssl pkey -in "$MYSQL_TLS_DIR/server-key.pem" -pubout) \
        <(openssl x509 -in "$MYSQL_TLS_DIR/server-cert.pem" -pubkey -noout) || fail 'MySQL server key and certificate do not match'
    cmp -s \
        <(openssl pkey -in "$MYSQL_TLS_DIR/private/ca-key.pem" -passin "file:$SECRETS_DIR/mysql_ca_key_password" -pubout) \
        <(openssl x509 -in "$MYSQL_TLS_DIR/ca.pem" -pubkey -noout) || fail 'MySQL CA key and certificate do not match'
}

assert_secure_directory_path() {
    local current=$1 label=$2 state uid mode type
    while :; do
        if ! state=$(stat -Lc '%u:%a:%F' -- "$current"); then
            fail "could not inspect an ancestor of $label"
        fi
        IFS=: read -r uid mode type <<< "$state"
        [[ $uid == 0 && $type == directory ]] || fail "$label and its ancestors must be root-owned directories"
        (( (8#$mode & 0022) == 0 )) || fail "$label and its ancestors must not be group- or other-writable"
        [[ $current == / ]] && break
        current=$(dirname -- "$current")
    done
}

canonical_directory() {
    local path=$1 label=$2 lexical canonical
    if ! lexical=$(realpath -m -s -- "$path"); then
        fail "could not normalize $label"
    fi
    if ! canonical=$(realpath -e -- "$path"); then
        fail "$label does not exist"
    fi
    [[ $path == "$canonical" && $lexical == "$canonical" && -d $canonical ]] ||
        fail "$label must be a canonical non-link directory with no linked components"
    printf '%s' "$canonical"
}

paths_overlap() {
    [[ $1 == "$2" || $1 == "$2"/* || $2 == "$1"/* ]]
}

environment_value() {
    local name=$1 count value
    count=$(grep -c "^${name}=" "$environment_file" || true)
    [[ $count -eq 1 ]] || fail "$name must occur exactly once in $environment_file"
    value=$(sed -n "s/^${name}=//p" "$environment_file")
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in $environment_file"
    printf '%s' "$value"
}

compose() {
    docker compose --project-name go-file-platform --env-file "$environment_file" -f "$compose_file" "$@"
}

container_for() {
    local service=$1 container
    if ! container=$(compose ps -aq "$service"); then
        fail "could not identify the $service container"
    fi
    [[ $container =~ ^[0-9a-f]{64}$ ]] || fail "$service must have exactly one full container ID"
    printf '%s' "$container"
}

container_value() {
    local container=$1 format=$2 label=$3 value
    if ! value=$(docker inspect --format "$format" "$container"); then
        fail "could not inspect $label"
    fi
    [[ -n $value && $value != *$'\n'* ]] || fail "$label inspection returned an ambiguous value"
    printf '%s' "$value"
}

image_id_for() {
    local image=$1 label=$2 image_id
    if ! image_id=$(docker image inspect --format '{{.Id}}' "$image"); then
        fail "could not inspect the local $label image"
    fi
    [[ $image_id =~ ^sha256:[0-9a-f]{64}$ ]] || fail "$label image ID is invalid"
    printf '%s' "$image_id"
}

file_digest() {
    local path=$1 label=$2 output digest
    if ! output=$(sha256sum -- "$path"); then
        fail "could not hash $label"
    fi
    digest=${output%% *}
    [[ $digest =~ ^[0-9a-f]{64}$ ]] || fail "$label hash output is invalid"
    printf '%s' "$digest"
}

deployment_tree_digest() {
    local root=$1 excluded=${2:-} output digest path path_digest
    if ! output=$(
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
    ); then
        fail 'could not calculate the complete deployment-tree digest'
    fi
    digest=${output%% *}
    [[ $digest =~ ^[0-9a-f]{64}$ ]] || fail 'deployment-tree digest output is invalid'
    printf '%s' "$digest"
}

assert_secure_deployment_tree() {
    local unsafe
    if ! unsafe=$(find "$deploy_dir" \( \( ! -type f ! -type d \) -o \( -type f -links +1 \) -o ! -uid 0 -o -perm /0022 \) -print -quit); then
        fail 'could not validate the deployment tree'
    fi
    [[ -z $unsafe ]] ||
        fail "deployment tree entries must be root-owned, non-link, and not group- or other-writable: $unsafe"
}

container_file_digest() {
    local container=$1 path=$2 label=$3 output digest
    if ! output=$(docker cp "$container:$path" - | tar -xOf - | sha256sum); then
        fail "could not hash $label as mounted in its captured container"
    fi
    digest=${output%% *}
    [[ $digest =~ ^[0-9a-f]{64}$ ]] || fail "$label container hash output is invalid"
    printf '%s' "$digest"
}

archive_member_digest() {
    local archive=$1 member=$2 label=$3 output digest
    if ! output=$(tar -xOf "$archive" "$member" | sha256sum); then
        fail "could not hash archived $label"
    fi
    digest=${output%% *}
    [[ $digest =~ ^[0-9a-f]{64}$ ]] || fail "$label archive hash output is invalid"
    printf '%s' "$digest"
}

container_label() {
    local container=$1 name=$2 label=$3 value
    if ! value=$(docker inspect --format "{{index .Config.Labels \"${name}\"}}" "$container"); then
        fail "could not inspect $label"
    fi
    [[ $value =~ ^[0-9a-f]{64}$ ]] || fail "$label is missing or invalid"
    printf '%s' "$value"
}

compose_hash_for() {
    local hashes=$1 service=$2 count value
    count=$(awk -v service="$service" '$1 == service { count++ } END { print count + 0 }' <<< "$hashes")
    [[ $count -eq 1 ]] || fail "Compose config hash output for $service is missing or ambiguous"
    value=$(awk -v service="$service" '$1 == service { print $2 }' <<< "$hashes")
    [[ $value =~ ^[0-9a-f]{64}$ ]] || fail "Compose config hash for $service is invalid"
    printf '%s' "$value"
}

capture_compose_hashes() {
    local output services
    if ! output=$(compose config --hash '*'); then
        fail 'could not calculate Compose service config hashes'
    fi
    if awk 'NF != 2 || $2 !~ /^[0-9a-f]{64}$/ { exit 1 }' <<< "$output"; then
        :
    else
        fail 'Compose service config hash output is malformed'
    fi
    services=$(awk '{ print $1 }' <<< "$output" | sort)
    [[ $services == $'app\napp-data-init\ncaddy\nmysql' ]] ||
        fail 'Compose service config hash output does not contain the exact deployment services'
    printf '%s' "$output"
}

assert_exact_bind_destinations() {
    local container=$1 service=$2 expected=$3 actual
    if ! actual=$(docker inspect --format '{{range .Mounts}}{{if eq .Type "bind"}}{{println .Destination}}{{end}}{{end}}' "$container"); then
        fail "could not inspect $service bind destinations"
    fi
    actual=$(printf '%s\n' "$actual" | sed '/^$/d' | sort)
    [[ $actual == "$expected" ]] || fail "$service does not have the exact expected bind destinations"
}

declare -A captured_bind_digests

verify_bind_file() {
    local service=$1 container=$2 source=$3 destination=$4 key source_value read_write host_digest mounted_digest
    key=$service:$destination
    [[ -f $source && ! -L $source ]] || fail "$source must be a regular non-link bind source"
    if ! source_value=$(docker inspect --format "{{range .Mounts}}{{if and (eq .Type \"bind\") (eq .Destination \"${destination}\")}}{{println .Source}}{{end}}{{end}}" "$container"); then
        fail "could not inspect $service bind source at $destination"
    fi
    [[ $source_value == "$source" ]] || fail "$service bind source at $destination does not equal the expected host file"
    if ! read_write=$(docker inspect --format "{{range .Mounts}}{{if and (eq .Type \"bind\") (eq .Destination \"${destination}\")}}{{println .RW}}{{end}}{{end}}" "$container"); then
        fail "could not inspect $service bind access at $destination"
    fi
    [[ $read_write == false ]] || fail "$service bind at $destination must be read-only"
    host_digest=$(file_digest "$source" "$service bind source $destination")
    mounted_digest=$(container_file_digest "$container" "$destination" "$service bind $destination")
    [[ $mounted_digest == "$host_digest" ]] ||
        fail "$service bind at $destination differs between the host and captured container"
    if [[ -n ${captured_bind_digests[$key]+present} ]]; then
        [[ ${captured_bind_digests[$key]} == "$host_digest" ]] ||
            fail "$service bind source at $destination changed during backup"
    else
        captured_bind_digests[$key]=$host_digest
    fi
}

verify_all_bind_files() {
    assert_exact_bind_destinations "$app_container" app $'/run/mysql-ca/ca.pem\n/run/secrets/gfp/audit_hmac_key\n/run/secrets/gfp/csrf_hmac_key\n/run/secrets/gfp/mysql_dsn\n/run/secrets/gfp/session_hmac_key\n/run/secrets/gfp/share_hmac_key\n/run/secrets/gfp/token_hmac_key'
    assert_exact_bind_destinations "$mysql_container" mysql $'/docker-entrypoint-initdb.d/10-gfp-app.sql\n/etc/mysql/conf.d/gfp.cnf\n/etc/mysql/gfp-ca.pem\n/etc/mysql/gfp-server-cert.pem\n/etc/mysql/gfp-server-key.pem\n/etc/mysql/gfp-startup.sql\n/run/secrets/mysql_app_password\n/run/secrets/mysql_health.cnf\n/run/secrets/mysql_root_password'
    assert_exact_bind_destinations "$caddy_container" caddy '/etc/caddy/Caddyfile'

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

    verify_bind_file caddy "$caddy_container" "$deploy_dir/Caddyfile" /etc/caddy/Caddyfile
}

assert_archived_bind_file() {
    local archive=$1 member=$2 key=$3 label=$4 digest
    digest=$(archive_member_digest "$archive" "$member" "$label")
    [[ $digest == "${captured_bind_digests[$key]}" ]] || fail "archived $label differs from the captured container bind"
}

volume_for() {
    local container=$1 destination=$2 volume
    if ! volume=$(docker inspect --format "{{range .Mounts}}{{if eq .Destination \"${destination}\"}}{{println .Name}}{{end}}{{end}}" "$container"); then
        fail "could not inspect the volume mounted at $destination"
    fi
    [[ $volume =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*$ ]] || fail "the volume mounted at $destination is missing or ambiguous"
    printf '%s' "$volume"
}

archive_volume() {
    local volume=$1 output=$2
    docker run --rm --network none --read-only --user 0:0 --cap-drop ALL \
        --cap-add DAC_READ_SEARCH --security-opt no-new-privileges \
        --mount "type=volume,src=${volume},dst=/source,readonly,volume-nocopy" \
        --entrypoint /bin/tar "$data_helper_image" --numeric-owner \
        --xattrs --xattrs-include='user.*' -C /source -cf - . > "${output}.partial"
    [[ -s ${output}.partial ]] || fail "volume archive is empty: $volume"
    tar --xattrs --xattrs-include='user.*' -tf "${output}.partial" >/dev/null
    mv -- "${output}.partial" "$output"
}

restart_stopped() {
    local status=0 state
    if [[ $app_stopped -eq 1 ]]; then
        if ! state=$(docker inspect --format '{{.State.Running}}' "$app_container"); then
            printf '%s\n' "could not inspect captured app container $app_container during cleanup" >&2
            status=1
        elif [[ $state == true ]]; then
            app_stopped=0
        elif [[ $state == false ]] && docker start "$app_container" >/dev/null &&
            state=$(docker inspect --format '{{.State.Running}}' "$app_container") && [[ $state == true ]]; then
            app_stopped=0
        else
            printf '%s\n' "could not restart captured app container $app_container" >&2
            status=1
        fi
    fi
    if [[ $caddy_stopped -eq 1 ]]; then
        if ! state=$(docker inspect --format '{{.State.Running}}' "$caddy_container"); then
            printf '%s\n' "could not inspect captured caddy container $caddy_container during cleanup" >&2
            status=1
        elif [[ $state == true ]]; then
            caddy_stopped=0
        elif [[ $state == false ]] && docker start "$caddy_container" >/dev/null &&
            state=$(docker inspect --format '{{.State.Running}}' "$caddy_container") && [[ $state == true ]]; then
            caddy_stopped=0
        else
            printf '%s\n' "could not restart captured caddy container $caddy_container" >&2
            status=1
        fi
    fi
    if [[ $status -eq 0 ]]; then
        wait_for_health "$mysql_container" MySQL || status=1
        if [[ $caddy_was_running == true ]]; then
            wait_for_health "$caddy_container" caddy || status=1
        fi
    fi
    return "$status"
}

wait_for_health() {
    local container=$1 label=$2 attempt running health
    for ((attempt = 0; attempt < 150; attempt++)); do
        if running=$(docker inspect --format '{{.State.Running}}' "$container" 2>/dev/null) &&
            health=$(docker inspect --format '{{.State.Health.Status}}' "$container" 2>/dev/null) &&
            [[ $running == true && $health == healthy ]]; then
            return 0
        fi
        sleep 2
    done
    printf '%s\n' "$label container $container did not become healthy" >&2
    return 1
}

stop_if_running() {
    local service=$1 container=$2 was_running=$3 stop_status state
    [[ $was_running == true ]] || return 0
    case $service in
        app) app_stopped=1 ;;
        caddy) caddy_stopped=1 ;;
    esac
    if docker stop "$container" >/dev/null; then
        stop_status=0
    else
        stop_status=$?
    fi
    state=$(container_value "$container" '{{.State.Running}}' "$service running state after stop")
    if [[ $state == false ]]; then
        case $service in
            app) app_stopped=1 ;;
            caddy) caddy_stopped=1 ;;
        esac
    else
        case $service in
            app) app_stopped=0 ;;
            caddy) caddy_stopped=0 ;;
        esac
        fail "$service container did not stop"
    fi
    [[ $stop_status -eq 0 ]] || fail "docker reported that stopping $service failed"
}

assert_prebackup_states() {
    local app_running caddy_running mysql_running
    app_running=$(container_value "$app_container" '{{.State.Running}}' 'final app running state')
    caddy_running=$(container_value "$caddy_container" '{{.State.Running}}' 'final caddy running state')
    mysql_running=$(container_value "$mysql_container" '{{.State.Running}}' 'final MySQL running state')
    [[ $app_running == "$app_was_running" ]] || fail 'app did not return to its pre-backup running state'
    [[ $caddy_running == "$caddy_was_running" ]] || fail 'caddy did not return to its pre-backup running state'
    [[ $mysql_running == "$mysql_was_running" ]] || fail 'MySQL did not retain its pre-backup running state'
    wait_for_health "$mysql_container" MySQL || fail 'the captured MySQL container is not healthy after backup'
    if [[ $caddy_was_running == true ]]; then
        wait_for_health "$caddy_container" caddy || fail 'the captured caddy container is not healthy after backup'
    fi
}

assert_container_state() {
    local container=$1 service=$2 expected_running=$3 status health
    status=$(container_value "$container" '{{.State.Status}}' "$service container status")
    if [[ $expected_running == true ]]; then
        [[ $status == running ]] || fail "$service container is not in the running state"
    else
        [[ $status == exited || $status == created ]] || fail "$service stopped container is in an unsafe state"
    fi
    if [[ $service == mysql || ( $service == caddy && $expected_running == true ) ]]; then
        health=$(container_value "$container" '{{.State.Health.Status}}' "$service health status")
        [[ $health == healthy ]] || fail "$service container must be healthy before backup"
    fi
}

assert_current_configuration() {
    local hashes
    [[ $(container_for app) == "$app_container" ]] || fail 'the current app container changed during backup'
    [[ $(container_for caddy) == "$caddy_container" ]] || fail 'the current caddy container changed during backup'
    [[ $(container_for mysql) == "$mysql_container" ]] || fail 'the current MySQL container changed during backup'
    hashes=$(capture_compose_hashes)
    [[ $hashes == "$compose_hashes" ]] || fail 'rendered Compose service configuration changed during backup'
    [[ $(container_label "$app_container" com.docker.compose.config-hash 'app Compose config-hash label') == "$app_config_hash" ]] ||
        fail 'captured app container Compose configuration changed during backup'
    [[ $(container_label "$caddy_container" com.docker.compose.config-hash 'caddy Compose config-hash label') == "$caddy_config_hash" ]] ||
        fail 'captured caddy container Compose configuration changed during backup'
    [[ $(container_label "$mysql_container" com.docker.compose.config-hash 'MySQL Compose config-hash label') == "$mysql_config_hash" ]] ||
        fail 'captured MySQL container Compose configuration changed during backup'
    verify_all_bind_files
}

[[ -f $compose_file && ! -L $compose_file ]] || fail 'compose file must be a regular non-link file'
assert_secure_directory_path "$deploy_dir" 'deployment directory'
assert_secure_file "$environment_file" 'environment file'
assert_secure_directory_path "$(dirname -- "$environment_file")" 'environment-file directory'
environment_file_digest=$(file_digest "$environment_file" 'environment file')
deployment_environment_relative=
if [[ $environment_file == "$deploy_dir"/* ]]; then
    deployment_environment_relative=${environment_file#"$deploy_dir"/}
fi
if [[ -e $deploy_dir/environment.env && $environment_file != "$deploy_dir/environment.env" ]]; then
    fail 'deployment tree contains reserved archive member environment.env'
fi
assert_secure_deployment_tree

export APP_IMAGE CADDY_IMAGE GFP_ORIGIN SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR
APP_IMAGE=$(environment_value APP_IMAGE)
CADDY_IMAGE=$(environment_value CADDY_IMAGE)
GFP_ORIGIN=$(environment_value GFP_ORIGIN)
SECRETS_DIR=$(environment_value SECRETS_DIR)
MYSQL_TLS_DIR=$(environment_value MYSQL_TLS_DIR)
BACKUP_DIR=$(environment_value BACKUP_DIR)
[[ $(file_digest "$environment_file" 'environment file') == "$environment_file_digest" ]] ||
    fail 'environment file changed while it was read'

image_pattern='^[^[:space:]]+@sha256:[0-9a-f]{64}$'
[[ $APP_IMAGE =~ $image_pattern ]] || fail 'APP_IMAGE is not immutable'
[[ $CADDY_IMAGE =~ $image_pattern ]] || fail 'CADDY_IMAGE is not immutable'
[[ $SECRETS_DIR = /* && $MYSQL_TLS_DIR = /* && $BACKUP_DIR = /* ]] || fail 'operator paths must be absolute'
SECRETS_DIR=$(canonical_directory "$SECRETS_DIR" 'SECRETS_DIR')
MYSQL_TLS_DIR=$(canonical_directory "$MYSQL_TLS_DIR" 'MYSQL_TLS_DIR')
BACKUP_DIR=$(canonical_directory "$BACKUP_DIR" 'BACKUP_DIR')
export SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR
for directory in "$SECRETS_DIR" "$MYSQL_TLS_DIR" "$BACKUP_DIR"; do
    assert_secure_directory_path "$directory" "$directory"
done
assert_disjoint() {
    if paths_overlap "$1" "$2"; then
        fail 'deployment and operator directories must not contain one another'
    fi
}
assert_disjoint "$SECRETS_DIR" "$MYSQL_TLS_DIR"
assert_disjoint "$SECRETS_DIR" "$BACKUP_DIR"
assert_disjoint "$MYSQL_TLS_DIR" "$BACKUP_DIR"
assert_disjoint "$SECRETS_DIR" "$deploy_dir"
assert_disjoint "$MYSQL_TLS_DIR" "$deploy_dir"
assert_disjoint "$BACKUP_DIR" "$deploy_dir"
for directory in "$SECRETS_DIR" "$MYSQL_TLS_DIR" "$BACKUP_DIR"; do
    [[ $environment_file != "$directory"/* ]] || fail 'environment file must be outside operator directories'
done
if ! linked_asset=$(find "$SECRETS_DIR" "$MYSQL_TLS_DIR" \
    \( \( ! -type f ! -type d \) -o \( -type f -links +1 \) \) -print -quit); then
    fail 'could not inspect operator assets for special files or links'
fi
[[ -z $linked_asset ]] || fail "operator assets must contain only non-linked regular files and directories: $linked_asset"

lock_dir=/run/go-file-platform
[[ ! -L $lock_dir ]] || fail 'backup lock directory must not be a link'
install -d -o root -g root -m 0700 -- "$lock_dir"
[[ $(realpath -m -s -- "$lock_dir") == "$(realpath -e -- "$lock_dir")" ]] ||
    fail 'backup lock directory path must not contain links'
assert_secure_directory_path "$lock_dir" 'backup lock directory'
[[ $(stat -Lc '%u:%a:%F' -- "$lock_dir") == '0:700:directory' ]] || fail 'backup lock directory must be root-owned mode 0700'
backup_lock=$lock_dir/backup.lock
[[ ! -L $backup_lock ]] || fail 'backup lock file must not be a link'
if [[ -e $backup_lock ]]; then
    assert_secure_file "$backup_lock" 'backup lock file'
fi
exec 9>>"$backup_lock"
chown root:root -- "$backup_lock"
chmod 0600 -- "$backup_lock"
assert_secure_file "$backup_lock" 'backup lock file'
flock -n -x 9 || fail 'another backup is already running'

renewal_lock_dir=$MYSQL_TLS_DIR/private
[[ -d $renewal_lock_dir && ! -L $renewal_lock_dir ]] || fail 'MySQL renewal lock directory is unavailable'
assert_secure_directory_path "$renewal_lock_dir" 'MySQL renewal lock directory'
[[ $(stat -Lc '%u:%a:%F' -- "$renewal_lock_dir") == '0:700:directory' ]] || fail 'MySQL renewal lock directory must be root-owned mode 0700'
renewal_lock=$renewal_lock_dir/renewal.lock
[[ ! -L $renewal_lock ]] || fail 'MySQL renewal lock file must not be a link'
if [[ -e $renewal_lock ]]; then
    assert_secure_file "$renewal_lock" 'MySQL renewal lock file'
fi
exec 8>>"$renewal_lock"
chown root:root -- "$renewal_lock"
chmod 0600 -- "$renewal_lock"
assert_secure_file "$renewal_lock" 'MySQL renewal lock file'
flock -x 8 || fail 'could not acquire the MySQL renewal lock'
verify_mysql_pki_closure

# Fail before stopping anything if this filesystem cannot fsync the backup parent.
sync "$BACKUP_DIR" || fail 'BACKUP_DIR does not support the required directory sync'
assert_secure_deployment_tree
assert_secure_file "$environment_file" 'environment file'
deployment_tree_digest_before=$(deployment_tree_digest "$deploy_dir" "$deployment_environment_relative")
compose config --quiet
if ! configured_images=$(compose config --images); then
    fail 'could not inspect configured Compose images'
fi
configured_images=$(printf '%s\n' "$configured_images" | sort)
expected_images=$(printf '%s\n' "$APP_IMAGE" "$CADDY_IMAGE" "$mysql_image" "$data_helper_image" | sort)
[[ $configured_images == "$expected_images" ]] || fail 'rendered Compose images do not equal the pinned backup image set'
compose_hashes=$(capture_compose_hashes)
app_config_hash=$(compose_hash_for "$compose_hashes" app)
caddy_config_hash=$(compose_hash_for "$compose_hashes" caddy)
mysql_config_hash=$(compose_hash_for "$compose_hashes" mysql)

app_container=$(container_for app)
caddy_container=$(container_for caddy)
mysql_container=$(container_for mysql)
app_was_running=$(container_value "$app_container" '{{.State.Running}}' 'app running state')
caddy_was_running=$(container_value "$caddy_container" '{{.State.Running}}' 'caddy running state')
mysql_was_running=$(container_value "$mysql_container" '{{.State.Running}}' 'MySQL running state')
[[ $app_was_running == true || $app_was_running == false ]] || fail 'app running state is invalid'
[[ $caddy_was_running == true || $caddy_was_running == false ]] || fail 'caddy running state is invalid'
[[ $mysql_was_running == true ]] || fail 'the captured MySQL container must remain running for the dump'
assert_container_state "$app_container" app "$app_was_running"
assert_container_state "$caddy_container" caddy "$caddy_was_running"
assert_container_state "$mysql_container" mysql "$mysql_was_running"

[[ $(container_value "$app_container" '{{index .Config.Labels "com.docker.compose.project"}}' 'app Compose project label') == go-file-platform ]] ||
    fail 'captured app container has the wrong Compose project label'
[[ $(container_value "$caddy_container" '{{index .Config.Labels "com.docker.compose.project"}}' 'caddy Compose project label') == go-file-platform ]] ||
    fail 'captured caddy container has the wrong Compose project label'
[[ $(container_value "$mysql_container" '{{index .Config.Labels "com.docker.compose.project"}}' 'MySQL Compose project label') == go-file-platform ]] ||
    fail 'captured MySQL container has the wrong Compose project label'
[[ $(container_value "$app_container" '{{index .Config.Labels "com.docker.compose.service"}}' 'app Compose service label') == app ]] ||
    fail 'captured app container has the wrong Compose service label'
[[ $(container_value "$caddy_container" '{{index .Config.Labels "com.docker.compose.service"}}' 'caddy Compose service label') == caddy ]] ||
    fail 'captured caddy container has the wrong Compose service label'
[[ $(container_value "$mysql_container" '{{index .Config.Labels "com.docker.compose.service"}}' 'MySQL Compose service label') == mysql ]] ||
    fail 'captured MySQL container has the wrong Compose service label'
[[ $(container_label "$app_container" com.docker.compose.config-hash 'app Compose config-hash label') == "$app_config_hash" ]] ||
    fail 'captured app container does not match the rendered Compose service configuration'
[[ $(container_label "$caddy_container" com.docker.compose.config-hash 'caddy Compose config-hash label') == "$caddy_config_hash" ]] ||
    fail 'captured caddy container does not match the rendered Compose service configuration'
[[ $(container_label "$mysql_container" com.docker.compose.config-hash 'MySQL Compose config-hash label') == "$mysql_config_hash" ]] ||
    fail 'captured MySQL container does not match the rendered Compose service configuration'

app_image_ref=$(container_value "$app_container" '{{.Config.Image}}' 'app container image reference')
caddy_image_ref=$(container_value "$caddy_container" '{{.Config.Image}}' 'caddy container image reference')
mysql_image_ref=$(container_value "$mysql_container" '{{.Config.Image}}' 'MySQL container image reference')
[[ $app_image_ref == "$APP_IMAGE" ]] || fail 'captured app container does not use configured APP_IMAGE'
[[ $caddy_image_ref == "$CADDY_IMAGE" ]] || fail 'captured caddy container does not use configured CADDY_IMAGE'
[[ $mysql_image_ref == "$mysql_image" ]] || fail 'captured MySQL container does not use the pinned MySQL image'

app_image_id=$(container_value "$app_container" '{{.Image}}' 'app container image ID')
caddy_image_id=$(container_value "$caddy_container" '{{.Image}}' 'caddy container image ID')
mysql_image_id=$(container_value "$mysql_container" '{{.Image}}' 'MySQL container image ID')
app_local_image_id=$(image_id_for "$APP_IMAGE" app)
caddy_local_image_id=$(image_id_for "$CADDY_IMAGE" caddy)
mysql_local_image_id=$(image_id_for "$mysql_image" MySQL)
data_helper_image_id=$(image_id_for "$data_helper_image" 'data helper')
[[ $app_image_id == "$app_local_image_id" ]] || fail 'captured app image ID does not equal the inspected local image ID'
[[ $caddy_image_id == "$caddy_local_image_id" ]] || fail 'captured caddy image ID does not equal the inspected local image ID'
[[ $mysql_image_id == "$mysql_local_image_id" ]] || fail 'captured MySQL image ID does not equal the inspected local image ID'

app_volume=$(volume_for "$app_container" /data)
caddy_data_volume=$(volume_for "$caddy_container" /data)
caddy_config_volume=$(volume_for "$caddy_container" /config)
[[ $app_volume != "$caddy_data_volume" && $app_volume != "$caddy_config_volume" && $caddy_data_volume != "$caddy_config_volume" ]] ||
    fail 'captured application and Caddy volumes must be distinct'
verify_all_bind_files

timestamp=$(date -u +%Y%m%dT%H%M%SZ)
partial=$BACKUP_DIR/.${timestamp}.partial
complete=$BACKUP_DIR/$timestamp
[[ ! -e $partial && ! -e $complete ]] || fail 'backup destination already exists'
install -d -o root -g root -m 0700 -- "$partial"

for bind_key in "${!captured_bind_digests[@]}"; do
    printf '%s sha256:%s\n' "$bind_key" "${captured_bind_digests[$bind_key]}"
done | sort > "$partial/bind-files.txt"
[[ $(wc -l < "$partial/bind-files.txt") -eq 17 ]] || fail 'bind-file manifest is incomplete'

app_stopped=0
caddy_stopped=0
cleanup() {
    local status=$?
    trap - EXIT HUP INT TERM
    restart_stopped || status=1
    exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

{
    printf 'manifest_version=3\n'
    printf 'deployment_tree_digest=%s\n' "$deployment_tree_digest_before"
    printf 'app_container_id=%s\n' "$app_container"
    printf 'app_image_ref=%s\n' "$app_image_ref"
    printf 'app_image_id=%s\n' "$app_image_id"
    printf 'app_was_running=%s\n' "$app_was_running"
    printf 'app_config_hash=%s\n' "$app_config_hash"
    printf 'app_data_volume=%s\n' "$app_volume"
    printf 'caddy_container_id=%s\n' "$caddy_container"
    printf 'caddy_image_ref=%s\n' "$caddy_image_ref"
    printf 'caddy_image_id=%s\n' "$caddy_image_id"
    printf 'caddy_was_running=%s\n' "$caddy_was_running"
    printf 'caddy_config_hash=%s\n' "$caddy_config_hash"
    printf 'caddy_data_volume=%s\n' "$caddy_data_volume"
    printf 'caddy_config_volume=%s\n' "$caddy_config_volume"
    printf 'mysql_container_id=%s\n' "$mysql_container"
    printf 'mysql_image_ref=%s\n' "$mysql_image_ref"
    printf 'mysql_image_id=%s\n' "$mysql_image_id"
    printf 'mysql_was_running=%s\n' "$mysql_was_running"
    printf 'mysql_config_hash=%s\n' "$mysql_config_hash"
    printf 'data_helper_image_ref=%s\n' "$data_helper_image"
    printf 'data_helper_image_id=%s\n' "$data_helper_image_id"
} > "$partial/images.txt"

stop_if_running caddy "$caddy_container" "$caddy_was_running"
stop_if_running app "$app_container" "$app_was_running"
[[ $(container_value "$mysql_container" '{{.State.Running}}' 'MySQL running state before dump') == true ]] ||
    fail 'the captured MySQL container stopped before the dump'

docker exec "$mysql_container" mysqldump \
    --defaults-extra-file=/run/secrets/mysql_health.cnf \
    --single-transaction --routines --triggers --events --hex-blob \
    --set-gtid-purged=OFF gfp > "$partial/mysql.sql.partial"
[[ -s $partial/mysql.sql.partial ]] || fail 'database dump is empty'
mv -- "$partial/mysql.sql.partial" "$partial/mysql.sql"

archive_volume "$app_volume" "$partial/app-data.tar"
archive_volume "$caddy_data_volume" "$partial/caddy-data.tar"
archive_volume "$caddy_config_volume" "$partial/caddy-config.tar"

tar --numeric-owner -C "$SECRETS_DIR" -cf "$partial/secrets.tar.partial" .
[[ -s $partial/secrets.tar.partial ]] || fail 'secrets archive is empty'
tar -tf "$partial/secrets.tar.partial" >/dev/null
mv -- "$partial/secrets.tar.partial" "$partial/secrets.tar"
tar --numeric-owner --exclude='./private/renewal.lock' -C "$MYSQL_TLS_DIR" -cf "$partial/mysql-tls.tar.partial" .
[[ -s $partial/mysql-tls.tar.partial ]] || fail 'MySQL TLS archive is empty'
if ! tls_members=$(tar -tf "$partial/mysql-tls.tar.partial"); then
    fail 'could not inspect the MySQL TLS archive'
fi
if grep -Fxq './private/renewal.lock' <<< "$tls_members"; then
    fail 'MySQL TLS archive unexpectedly contains the runtime renewal lock'
fi
mv -- "$partial/mysql-tls.tar.partial" "$partial/mysql-tls.tar"

environment_stage=$partial/.deploy-environment
install -d -o root -g root -m 0700 -- "$environment_stage"
cp --preserve=mode,ownership,timestamps -- "$environment_file" "$environment_stage/environment.env"
cmp --silent -- "$environment_file" "$environment_stage/environment.env" || fail 'environment file changed while it was copied'
[[ $(file_digest "$environment_stage/environment.env" 'archived environment file') == "$environment_file_digest" ]] ||
    fail 'environment file changed after its values were validated'
tar --numeric-owner -C "$deploy_dir" -cf "$partial/deploy-config.tar.partial" .
if [[ -n $deployment_environment_relative ]]; then
    tar --delete -f "$partial/deploy-config.tar.partial" "./$deployment_environment_relative"
fi
tar --numeric-owner -C "$environment_stage" -rf "$partial/deploy-config.tar.partial" environment.env
[[ -s $partial/deploy-config.tar.partial ]] || fail 'deployment archive is empty'
tar -tf "$partial/deploy-config.tar.partial" >/dev/null
mv -- "$partial/deploy-config.tar.partial" "$partial/deploy-config.tar"
rm -- "$environment_stage/environment.env"
rmdir -- "$environment_stage"
deploy_verify=$partial/.deploy-verify
install -d -o root -g root -m 0700 -- "$deploy_verify"
tar --numeric-owner -C "$deploy_verify" -xf "$partial/deploy-config.tar"
[[ $(file_digest "$deploy_verify/environment.env" 'environment file in deployment archive') == "$environment_file_digest" ]] ||
    fail 'deployment archive contains the wrong environment file'
if ! archived_link=$(find "$deploy_verify" -type l -print -quit); then
    fail 'could not inspect the deployment archive for links'
fi
[[ -z $archived_link ]] || fail "deployment archive unexpectedly contains a link: $archived_link"
[[ $(deployment_tree_digest "$deploy_verify" environment.env) == "$deployment_tree_digest_before" ]] ||
    fail 'deployment archive does not equal the complete captured deployment tree'
docker compose --project-name go-file-platform --env-file "$deploy_verify/environment.env" \
    -f "$deploy_verify/compose.yml" config --quiet
if ! archived_images=$(docker compose --project-name go-file-platform \
    --env-file "$deploy_verify/environment.env" -f "$deploy_verify/compose.yml" config --images); then
    fail 'could not inspect images in the deployment archive'
fi
archived_images=$(printf '%s\n' "$archived_images" | sort)
[[ $archived_images == "$expected_images" ]] || fail 'deployment archive does not contain the pinned backup image set'
rm -rf -- "$deploy_verify"

assert_archived_bind_file "$partial/secrets.tar" ./mysql_dsn app:/run/secrets/gfp/mysql_dsn mysql_dsn
assert_archived_bind_file "$partial/secrets.tar" ./session_hmac_key app:/run/secrets/gfp/session_hmac_key session_hmac_key
assert_archived_bind_file "$partial/secrets.tar" ./token_hmac_key app:/run/secrets/gfp/token_hmac_key token_hmac_key
assert_archived_bind_file "$partial/secrets.tar" ./audit_hmac_key app:/run/secrets/gfp/audit_hmac_key audit_hmac_key
assert_archived_bind_file "$partial/secrets.tar" ./csrf_hmac_key app:/run/secrets/gfp/csrf_hmac_key csrf_hmac_key
assert_archived_bind_file "$partial/secrets.tar" ./share_hmac_key app:/run/secrets/gfp/share_hmac_key share_hmac_key
assert_archived_bind_file "$partial/secrets.tar" ./mysql_root_password mysql:/run/secrets/mysql_root_password mysql_root_password
assert_archived_bind_file "$partial/secrets.tar" ./mysql_app_password mysql:/run/secrets/mysql_app_password mysql_app_password
assert_archived_bind_file "$partial/secrets.tar" ./mysql_health.cnf mysql:/run/secrets/mysql_health.cnf mysql_health.cnf
assert_archived_bind_file "$partial/mysql-tls.tar" ./ca.pem app:/run/mysql-ca/ca.pem 'application MySQL CA'
assert_archived_bind_file "$partial/mysql-tls.tar" ./ca.pem mysql:/etc/mysql/gfp-ca.pem 'MySQL CA'
assert_archived_bind_file "$partial/mysql-tls.tar" ./server-cert.pem mysql:/etc/mysql/gfp-server-cert.pem 'MySQL server certificate'
assert_archived_bind_file "$partial/mysql-tls.tar" ./server-key.pem mysql:/etc/mysql/gfp-server-key.pem 'MySQL server key'
assert_archived_bind_file "$partial/deploy-config.tar" ./mysql/mysql.cnf mysql:/etc/mysql/conf.d/gfp.cnf mysql.cnf
assert_archived_bind_file "$partial/deploy-config.tar" ./mysql/init/10-gfp-app.sql mysql:/docker-entrypoint-initdb.d/10-gfp-app.sql 'MySQL initialization SQL'
assert_archived_bind_file "$partial/deploy-config.tar" ./mysql/startup/10-gfp-guard.sql mysql:/etc/mysql/gfp-startup.sql 'MySQL startup SQL'
assert_archived_bind_file "$partial/deploy-config.tar" ./Caddyfile caddy:/etc/caddy/Caddyfile Caddyfile
assert_current_configuration

(
    cd -- "$partial"
    sha256sum mysql.sql app-data.tar caddy-data.tar caddy-config.tar \
        secrets.tar mysql-tls.tar deploy-config.tar images.txt bind-files.txt > SHA256SUMS.partial
    mv -- SHA256SUMS.partial SHA256SUMS
    sha256sum --strict -c SHA256SUMS >/dev/null
)
chmod 0600 -- "$partial"/*

# Restore only the exact pre-existing containers before publishing the set.
restart_stopped || fail 'could not restore the pre-backup service state'
assert_prebackup_states
assert_current_configuration
[[ $(file_digest "$environment_file" 'environment file before publication') == "$environment_file_digest" ]] ||
    fail 'environment file changed before backup publication'
assert_secure_deployment_tree
assert_secure_file "$environment_file" 'environment file'
[[ $(deployment_tree_digest "$deploy_dir" "$deployment_environment_relative") == "$deployment_tree_digest_before" ]] ||
    fail 'complete deployment tree changed before backup publication'
sync "$partial"/* || fail 'could not sync every completed backup member'
sync "$partial" || fail 'could not sync the completed backup directory'
mv -- "$partial" "$complete"
if ! sync "$BACKUP_DIR"; then
    if mv -- "$complete" "$partial"; then
        sync "$BACKUP_DIR" || true
    fi
    fail 'could not durably publish the completed backup directory'
fi

trap - EXIT HUP INT TERM
printf 'backup_set=%s\n' "$complete"
