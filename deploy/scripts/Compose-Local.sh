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

[[ ${EUID} -eq 0 ]] || fail 'run Compose-Local.sh as root'
[[ $# -ge 2 ]] || fail 'usage: Compose-Local.sh ENVIRONMENT_FILE COMPOSE_ARGUMENT...'
for utility in docker realpath stat grep sed install chown chmod flock python3; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] ||
    fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset; Compose-Local.sh pins the local Docker socket'
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
docker_binary=$(command -v docker)
[[ ! -L /var/run/docker.sock && -S /var/run/docker.sock && $(stat -c '%u:%F' -- /var/run/docker.sock) == '0:socket' ]] ||
    fail '/var/run/docker.sock must be a root-owned Unix socket, not a link'
docker() { "$docker_binary" --host unix:///var/run/docker.sock "$@"; }
[[ $(docker info --format '{{.OSType}}') == linux ]] || fail 'the local Docker daemon must run Linux containers'

close_frontend_after_validation_failure() {
    local message=$1
    bash "$script_dir/Restore-CloseFrontends.sh" >/dev/null 2>&1 ||
        fail "CRITICAL: $message and unpublished frontend closure could not be proven"
    fail "$message; frontend was closed"
}

assert_existing_frontend_contract() {
    local frontend_names
    if ! frontend_names=$(docker network ls --filter 'name=^go-file-platform_frontend$' --format '{{.Name}}'); then
        close_frontend_after_validation_failure 'frontend network enumeration failed'
    fi
    [[ -z $frontend_names || $frontend_names == go-file-platform_frontend ]] ||
        close_frontend_after_validation_failure 'frontend network enumeration was ambiguous'
    if [[ $frontend_names == go-file-platform_frontend ]] &&
        ! bash "$script_dir/Assert-Frontend-Network.sh" go-file-platform_frontend 172.30.10.0/28 172.30.10.1 >/dev/null; then
        close_frontend_after_validation_failure 'frontend network validation failed'
    fi
}

assert_existing_frontend_contract

environment_input=$1
shift
environment_lexical=$(realpath -m -s -- "$environment_input") || fail 'could not normalize the environment-file path'
environment_file=$(realpath -e -- "$environment_input") || fail 'environment file does not exist'
[[ $environment_lexical == "$environment_file" && -f $environment_file && ! -L $environment_file ]] ||
    fail 'environment file must be a canonical regular non-link file'
state=$(stat -Lc '%u:%a:%h:%F' -- "$environment_file") || fail 'could not inspect the environment file'
IFS=: read -r uid mode links type <<< "$state"
[[ $uid == 0 && $links == 1 && $type == 'regular file' ]] || fail 'environment file must be root-owned without hard links'
(( (8#$mode & 0022) == 0 )) || fail 'environment file must not be group- or other-writable'
current=$(dirname -- "$environment_file")
while :; do
    state=$(stat -Lc '%u:%a:%F' -- "$current") || fail 'could not inspect environment-file ancestors'
    IFS=: read -r uid mode type <<< "$state"
    [[ $uid == 0 && $type == directory ]] || fail 'environment-file ancestors must be root-owned directories'
    (( (8#$mode & 0022) == 0 )) || fail 'environment-file ancestors must not be group- or other-writable'
    [[ $current == / ]] && break
    current=$(dirname -- "$current")
done
python3 -I "$script_dir/Validate-Environment-Names.py" "$environment_file" >/dev/null ||
    fail 'environment file contains an unknown, duplicate, or malformed entry'

deploy_dir=$(cd -- "$script_dir/.." && pwd -P)
compose_file=$deploy_dir/compose.yml
[[ -f $compose_file && ! -L $compose_file ]] || fail 'compose file must be a regular non-link file'

environment_count() {
    grep -c "^$1=" "$environment_file" || true
}
environment_value() {
    local name=$1 count value
    count=$(environment_count "$name")
    [[ $count -eq 1 ]] || fail "$name must occur exactly once in $environment_file"
    value=$(sed -n "s/^${name}=//p" "$environment_file")
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in $environment_file"
    printf '%s' "$value"
}
optional_environment_value() {
    local name=$1 default=$2 count value
    count=$(environment_count "$name")
    [[ $count -le 1 ]] || fail "$name occurs more than once in $environment_file"
    if [[ $count -eq 0 ]]; then
        printf '%s' "$default"
        return
    fi
    value=$(sed -n "s/^${name}=//p" "$environment_file")
    [[ -n $value && $value != *$'\r'* ]] || fail "$name is invalid in $environment_file"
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
[[ $APP_IMAGE =~ ^[^[:space:]]+@sha256:[0-9a-f]{64}$ ]] || fail 'APP_IMAGE must be an immutable reference'
for path in "$SECRETS_DIR" "$MYSQL_TLS_DIR" "$BACKUP_DIR"; do
    [[ $path = /* && $path != *$'\r'* ]] || fail 'operator paths must be absolute'
done

case $GFP_TRANSPORT_MODE in
direct-http)
    transport_primary_kind=http
    transport_secondary_kind=none
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE GFP_TRUSTED_PROXY_CIDRS; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with direct-http"
    done
    export GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT
    GFP_LISTEN_ADDR=$(environment_value GFP_LISTEN_ADDR)
    GFP_LISTEN_BIND=$(environment_value GFP_LISTEN_BIND)
    GFP_LISTEN_PORT=$(environment_value GFP_LISTEN_PORT)
    validate_endpoint "$GFP_LISTEN_ADDR" "$GFP_LISTEN_BIND" "$GFP_LISTEN_PORT" 3000 'direct HTTP'
    transport_override=$deploy_dir/compose.direct-http.yml
    probe_scheme=http
    ;;
direct-https)
    transport_primary_kind=https
    transport_secondary_kind=none
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT GFP_TRUSTED_PROXY_CIDRS; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with direct-https"
    done
    export GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT
    GFP_LISTEN_ADDR=$(environment_value GFP_LISTEN_ADDR)
    GFP_LISTEN_BIND=$(environment_value GFP_LISTEN_BIND)
    GFP_LISTEN_PORT=$(environment_value GFP_LISTEN_PORT)
    validate_endpoint "$GFP_LISTEN_ADDR" "$GFP_LISTEN_BIND" "$GFP_LISTEN_PORT" 3000 'direct HTTPS'
    export GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE
    GFP_TLS_CERT_FILE=$(environment_value GFP_TLS_CERT_FILE)
    GFP_TLS_KEY_FILE=$(environment_value GFP_TLS_KEY_FILE)
    [[ $GFP_TLS_CERT_FILE = /* && $GFP_TLS_KEY_FILE = /* ]] || fail 'direct HTTPS certificate and key paths must be absolute'
    transport_override=$deploy_dir/compose.direct-https.yml
    probe_scheme=https
    ;;
direct-dual)
    transport_primary_kind=https
    transport_secondary_kind=http
    for name in GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name must be absent in direct-dual mode"
    done
    [[ $(environment_count GFP_TRUSTED_PROXY_CIDRS) -eq 0 ]] || fail 'GFP_TRUSTED_PROXY_CIDRS is incompatible with direct-dual'
    export GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT; do
        printf -v "$name" '%s' "$(environment_value "$name")"
        export "$name"
    done
    validate_endpoint "$GFP_HTTPS_LISTEN_ADDR" "$GFP_HTTPS_LISTEN_BIND" "$GFP_HTTPS_LISTEN_PORT" 3443 'direct dual HTTPS'
    validate_endpoint "$GFP_HTTP_LISTEN_ADDR" "$GFP_HTTP_LISTEN_BIND" "$GFP_HTTP_LISTEN_PORT" 3000 'direct dual HTTP'
    [[ $GFP_HTTPS_LISTEN_ADDR != "$GFP_HTTP_LISTEN_ADDR" ]] || fail 'direct-dual listener addresses must differ'
    [[ $GFP_HTTPS_LISTEN_PORT != "$GFP_HTTP_LISTEN_PORT" ]] || fail 'direct-dual publication ports must differ'
    export GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE
    GFP_TLS_CERT_FILE=$(environment_value GFP_TLS_CERT_FILE)
    GFP_TLS_KEY_FILE=$(environment_value GFP_TLS_KEY_FILE)
    [[ $GFP_TLS_CERT_FILE = /* && $GFP_TLS_KEY_FILE = /* ]] || fail 'direct dual certificate and key paths must be absolute'
    transport_override=$deploy_dir/compose.direct-dual.yml
    probe_scheme=https
    ;;
trusted-proxy)
    transport_primary_kind=proxy-backend
    transport_secondary_kind=none
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT GFP_TLS_CERT_FILE GFP_TLS_KEY_FILE; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name is incompatible with trusted-proxy"
    done
    export GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT
    GFP_LISTEN_ADDR=$(environment_value GFP_LISTEN_ADDR)
    GFP_LISTEN_BIND=$(environment_value GFP_LISTEN_BIND)
    GFP_LISTEN_PORT=$(environment_value GFP_LISTEN_PORT)
    validate_endpoint "$GFP_LISTEN_ADDR" "$GFP_LISTEN_BIND" "$GFP_LISTEN_PORT" 3000 'trusted proxy backend'
    [[ $GFP_LISTEN_BIND == 127.0.0.1 ]] || fail 'trusted-proxy backend publication must bind exactly to 127.0.0.1'
    export GFP_TRUSTED_PROXY_CIDRS
    GFP_TRUSTED_PROXY_CIDRS=$(environment_value GFP_TRUSTED_PROXY_CIDRS)
    [[ $GFP_TRUSTED_PROXY_CIDRS == 172.30.10.1/32 ]] ||
        fail 'GFP_TRUSTED_PROXY_CIDRS must be the fixed managed frontend gateway 172.30.10.1/32'
    transport_override=$deploy_dir/compose.trusted-proxy.yml
    probe_scheme=https
    ;;
*) fail 'GFP_TRANSPORT_MODE must be direct-http, direct-https, direct-dual, or trusted-proxy' ;;
esac
[[ -f $transport_override && ! -L $transport_override ]] || fail 'transport override must be a regular non-link file'
python3 -I "$script_dir/Validate-Authority.py" "$probe_scheme" "$GFP_PROBE_HOST" >/dev/null || fail 'GFP_PROBE_HOST is not canonical for the selected transport'
if [[ $GFP_TRANSPORT_MODE == trusted-proxy ]]; then
    python3 -I "$script_dir/Validate-Authority.py" http "$GFP_PROBE_HOST" >/dev/null ||
        fail 'GFP_PROBE_HOST is not canonical for the internal HTTP probe'
fi

frontend_override=$deploy_dir/compose.frontend-managed.yml
[[ -f $frontend_override && ! -L $frontend_override ]] || fail 'managed frontend network override must be a regular non-link file'
compose_files=(-f "$compose_file" -f "$transport_override" -f "$frontend_override")
export GFP_ALLOWED_HOSTS
case $GFP_HOST_POLICY in
any)
    [[ $(environment_count GFP_ALLOWED_HOSTS) -eq 0 ]] || fail 'GFP_ALLOWED_HOSTS must be absent when GFP_HOST_POLICY=any'
    GFP_ALLOWED_HOSTS=
    ;;
allowlist)
    GFP_ALLOWED_HOSTS=$(environment_value GFP_ALLOWED_HOSTS)
    [[ $GFP_ALLOWED_HOSTS != *, ]] || fail 'GFP_ALLOWED_HOSTS contains an empty authority'
    IFS=, read -r -a allowed_hosts <<< "$GFP_ALLOWED_HOSTS"
    probe_allowed=0
    declare -A seen_hosts=()
    for authority in "${allowed_hosts[@]}"; do
        python3 -I "$script_dir/Validate-Authority.py" none "$authority" >/dev/null || fail 'GFP_ALLOWED_HOSTS contains a noncanonical authority'
        [[ -z ${seen_hosts[$authority]+x} ]] || fail 'GFP_ALLOWED_HOSTS contains a duplicate authority'
        seen_hosts[$authority]=1
        [[ $authority != "$GFP_PROBE_HOST" ]] || probe_allowed=1
    done
    [[ $probe_allowed -eq 1 ]] || fail 'GFP_PROBE_HOST must be included in GFP_ALLOWED_HOSTS'
    compose_files+=(-f "$deploy_dir/compose.host-allowlist.yml")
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
else
    [[ $GFP_HTTP_ACCESS == disabled && $ack_count -eq 0 ]] || fail 'disabled HTTP access requires the acknowledgement to be absent'
    GFP_INSECURE_HTTP_ACKNOWLEDGEMENT=
fi
case $GFP_TRANSPORT_MODE in
direct-http)
    [[ $GFP_HTTP_ACCESS == full ]] || fail 'direct-http requires GFP_HTTP_ACCESS=full and the exact acknowledgement'
    ;;
direct-https)
    [[ $GFP_HTTP_ACCESS == disabled ]] || fail 'direct-https requires GFP_HTTP_ACCESS=disabled'
    ;;
direct-dual)
    [[ $GFP_HTTP_ACCESS == full ]] || fail 'direct-dual requires GFP_HTTP_ACCESS=full and the exact acknowledgement'
    ;;
trusted-proxy)
    [[ $GFP_HTTP_ACCESS != full ]] || compose_files+=(-f "$deploy_dir/compose.http-full.yml")
    ;;
esac

compose_command=$1
[[ $compose_command != -* ]] || fail 'the Compose command must be the first argument; command-leading global options are not allowed'
case $compose_command in
config|pull|up|stop|down|ps|logs) ;;
*) fail 'Compose command is not accepted by the managed deployment controller' ;;
esac
if [[ $compose_command == down ]]; then
    for argument in "$@"; do
        case $argument in
        -v|--volumes|--volumes=*|-[^-]*v*) fail 'Compose volume deletion flags are not accepted by Compose-Local.sh' ;;
        esac
    done
fi
if [[ $compose_command == up ]]; then
    up_requires_app=1
    app_service_selected=0
    mysql_service_selected=0
    for argument in "$@"; do
        case $argument in
        up|-d|--detach|--wait|--no-deps|--force-recreate) ;;
        app) app_service_selected=1 ;;
        mysql) mysql_service_selected=1 ;;
        *) fail 'Compose up argument is not accepted by the managed deployment controller' ;;
        esac
    done
    if [[ $mysql_service_selected -eq 1 && $app_service_selected -eq 0 ]]; then
        up_requires_app=0
    fi
fi
if [[ $compose_command == stop ]]; then
    for argument in "$@"; do
        case $argument in
        stop|app|mysql) ;;
        *) fail 'Compose stop argument is not accepted by the managed deployment controller' ;;
        esac
    done
fi
if [[ $compose_command == down ]]; then
    for argument in "$@"; do
        case $argument in
        down|app|mysql|--remove-orphans) ;;
        *) fail 'Compose down argument is not accepted by the managed deployment controller' ;;
        esac
    done
fi
case $compose_command in
config|ps|logs) read_only_command=1 ;;
*) read_only_command=0 ;;
esac
if [[ $read_only_command -eq 0 ]]; then
    [[ $(realpath -m -s -- "$MYSQL_TLS_DIR") == "$(realpath -e -- "$MYSQL_TLS_DIR")" && -d $MYSQL_TLS_DIR ]] ||
        fail 'MYSQL_TLS_DIR must be a canonical existing directory for a state-changing command'
    if [[ $GFP_TRANSPORT_MODE == direct-https || $GFP_TRANSPORT_MODE == direct-dual ]]; then
        for path in "$GFP_TLS_CERT_FILE" "$GFP_TLS_KEY_FILE"; do
            [[ $(realpath -m -s -- "$path") == "$(realpath -e -- "$path")" && -f $path && ! -L $path ]] ||
                fail 'direct HTTPS certificate and key must be canonical regular non-link files'
        done
    fi
    private_tls=$MYSQL_TLS_DIR/private
    [[ -d $private_tls && ! -L $private_tls && $(stat -Lc '%u:%a:%F' -- "$private_tls") == '0:700:directory' ]] ||
        fail 'MySQL private TLS directory must be root-owned mode 0700'
    lock_dir=/run/go-file-platform
    [[ ! -L $lock_dir ]] || fail 'deployment lock directory must not be a link'
    install -d -o root -g root -m 0700 -- "$lock_dir"
    backup_lock=$lock_dir/backup.lock
    renewal_lock=$private_tls/renewal.lock
    if [[ ${GFP_DEPLOYMENT_LOCKS_HELD:-} == 1 ]]; then
        [[ -e /proc/$$/fd/9 && -e /proc/$$/fd/8 && $backup_lock -ef /proc/$$/fd/9 && $renewal_lock -ef /proc/$$/fd/8 ]] ||
            fail 'inherited deployment lock descriptors do not identify the required lock files'
        flock -n -x 9 || fail 'the inherited backup lock descriptor is not usable'
        flock -n -x 8 || fail 'the inherited renewal lock descriptor is not usable'
    else
        [[ ! -L $backup_lock && ! -L $renewal_lock ]] || fail 'deployment lock files must not be links'
        exec 9>>"$backup_lock"; chown root:root -- "$backup_lock"; chmod 0600 -- "$backup_lock"; flock -x 9
        exec 8>>"$renewal_lock"; chown root:root -- "$renewal_lock"; chmod 0600 -- "$renewal_lock"; flock -x 8
    fi
fi
unset GFP_DEPLOYMENT_LOCKS_HELD GFP_BACKUP_LOCK_HELD
if [[ $read_only_command -eq 0 ]]; then
    assert_existing_frontend_contract
    if ! bash "$script_dir/Assert-Managed-Networks.sh" optional optional >/dev/null; then
        close_frontend_after_validation_failure 'managed network validation failed before the Compose operation'
    fi
fi

rendered=$(docker compose --project-name go-file-platform --env-file "$environment_file" "${compose_files[@]}" config --format json) ||
    fail 'could not render the Compose model'
python3 -I -c '
import json, sys
m = json.load(sys.stdin)
mode, host_policy, allowed_hosts, http_access, proxy_cidrs, primary_kind, primary_addr, primary_bind, primary_port, secondary_kind, secondary_addr, secondary_bind, secondary_port = sys.argv[1:]
assert set(m["services"]) == {"app-data-init", "app", "mysql"}
assert set(m["networks"]) == {"database", "frontend"}
assert set(m["volumes"]) == {"app_data", "mysql_data"}
frontend_ipam = m["networks"]["frontend"]["ipam"]["config"]
assert len(frontend_ipam) == 1 and frontend_ipam[0]["subnet"] == "172.30.10.0/28" and frontend_ipam[0]["gateway"] == "172.30.10.1"
app = m["services"]["app"]
ports = {value["name"]: value for value in app.get("ports", [])}
expected = {primary_kind: (primary_addr.rsplit(":", 1)[1], primary_bind, primary_port)}
if secondary_kind != "none":
    expected[secondary_kind] = (secondary_addr.rsplit(":", 1)[1], secondary_bind, secondary_port)
assert set(ports) == set(expected)
for name, (target, bind, published) in expected.items():
    value = ports[name]
    assert str(value["target"]) == target and str(value["published"]) == published and value["host_ip"] == bind and value["protocol"] == "tcp"
frontend_attachment = app["networks"].get("frontend") or {}
assert isinstance(frontend_attachment, dict) and "ipv4_address" not in frontend_attachment
environment = app["environment"]
assert "GFP_ORIGIN" not in environment and "GFP_TLS_MODE" not in environment
assert environment["GFP_TRANSPORT_MODE"] == mode
assert environment["GFP_HOST_POLICY"] == host_policy
assert environment["GFP_HTTP_ACCESS"] == http_access
if mode == "direct-dual":
    assert "GFP_LISTEN_ADDR" not in environment
    assert environment["GFP_HTTPS_LISTEN_ADDR"] == primary_addr and environment["GFP_HTTP_LISTEN_ADDR"] == secondary_addr
else:
    assert environment["GFP_LISTEN_ADDR"] == primary_addr
    assert "GFP_HTTPS_LISTEN_ADDR" not in environment and "GFP_HTTP_LISTEN_ADDR" not in environment
if host_policy == "any":
    assert "GFP_ALLOWED_HOSTS" not in environment
else:
    assert environment["GFP_ALLOWED_HOSTS"] == allowed_hosts
if http_access == "full":
    assert environment["GFP_INSECURE_HTTP_ACKNOWLEDGEMENT"] == "I ACCEPT INSECURE HTTP"
else:
    assert "GFP_INSECURE_HTTP_ACKNOWLEDGEMENT" not in environment
mount_targets = {value["target"] for value in app.get("volumes", []) if isinstance(value, dict) and "target" in value}
if mode == "direct-http":
    assert "GFP_TLS_CERT_FILE" not in environment and "GFP_TLS_KEY_FILE" not in environment and "GFP_TRUSTED_PROXY_CIDRS" not in environment
    assert "/run/transport/tls.crt" not in mount_targets and "/run/transport/tls.key" not in mount_targets
elif mode in ("direct-https", "direct-dual"):
    assert environment["GFP_TLS_CERT_FILE"] == "/run/transport/tls.crt" and environment["GFP_TLS_KEY_FILE"] == "/run/transport/tls.key"
    assert "GFP_TRUSTED_PROXY_CIDRS" not in environment
    assert "/run/transport/tls.crt" in mount_targets and "/run/transport/tls.key" in mount_targets
else:
    assert "GFP_TLS_CERT_FILE" not in environment and "GFP_TLS_KEY_FILE" not in environment
    assert environment["GFP_TRUSTED_PROXY_CIDRS"] == proxy_cidrs
' "$GFP_TRANSPORT_MODE" "$GFP_HOST_POLICY" "$GFP_ALLOWED_HOSTS" "$GFP_HTTP_ACCESS" "${GFP_TRUSTED_PROXY_CIDRS:-}" \
    "$transport_primary_kind" "${GFP_HTTPS_LISTEN_ADDR:-$GFP_LISTEN_ADDR}" "${GFP_HTTPS_LISTEN_BIND:-$GFP_LISTEN_BIND}" "${GFP_HTTPS_LISTEN_PORT:-$GFP_LISTEN_PORT}" \
    "$transport_secondary_kind" "${GFP_HTTP_LISTEN_ADDR:-none}" "${GFP_HTTP_LISTEN_BIND:-none}" "${GFP_HTTP_LISTEN_PORT:-none}" <<< "$rendered" ||
    fail 'Compose model differs from the selected transport contract'

compose_version=$(docker compose version --short) || fail 'could not determine the Docker Compose version'
[[ $compose_version =~ ^v?([0-9]+)\. ]] || fail 'Docker Compose returned an invalid version'
(( BASH_REMATCH[1] >= 5 )) || fail 'Docker Compose 5 or newer is required'

app_hashes=$(docker compose --project-name go-file-platform --env-file "$environment_file" "${compose_files[@]}" config --hash app) ||
    fail 'could not calculate the expected app Compose hash'
expected_app_config_hash=$(awk '$1 == "app" {count++; value=$2} END {if (count == 1) print value}' <<< "$app_hashes")
[[ $expected_app_config_hash =~ ^[0-9a-f]{64}$ ]] || fail 'expected app Compose hash is invalid'

assert_running_app_if_present() {
    local ids app_id inspect_json published
    ids=$(docker ps --no-trunc -aq --filter label=com.docker.compose.project=go-file-platform \
        --filter label=com.docker.compose.service=app) || return 1
    [[ -n $ids ]] || return 0
    [[ $ids =~ ^[0-9a-f]{64}$ ]] || return 1
    app_id=$ids
    inspect_json=$(docker inspect "$app_id") || return 1
    python3 -I -c '
import ipaddress, json, sys

expected_hash, image, primary_addr, primary_bind, primary_port, secondary_kind, secondary_addr, secondary_bind, secondary_port = sys.argv[1:]
values = json.load(sys.stdin)
if len(values) != 1:
    raise SystemExit(1)
value = values[0]
labels = value["Config"].get("Labels") or {}
valid = value["State"].get("Running") is True
valid = valid and value["Config"].get("Image") == image
valid = valid and labels.get("com.docker.compose.project") == "go-file-platform"
valid = valid and labels.get("com.docker.compose.service") == "app"
valid = valid and labels.get("com.docker.compose.container-number") == "1"
valid = valid and labels.get("com.docker.compose.oneoff", "").lower() == "false"
valid = valid and labels.get("com.docker.compose.config-hash") == expected_hash
network_mode = value["HostConfig"].get("NetworkMode", "")
valid = valid and network_mode != "host" and not network_mode.startswith("container:")
expected_ports = {primary_addr.rsplit(":", 1)[1] + "/tcp": [{"HostIp": primary_bind, "HostPort": primary_port}]}
if secondary_kind != "none":
    expected_ports[secondary_addr.rsplit(":", 1)[1] + "/tcp"] = [{"HostIp": secondary_bind, "HostPort": secondary_port}]
valid = valid and value["HostConfig"].get("PortBindings") == expected_ports
networks = value["NetworkSettings"].get("Networks") or {}
valid = valid and set(networks) == {"go-file-platform_database", "go-file-platform_frontend"}
try:
    database = ipaddress.ip_address(networks["go-file-platform_database"]["IPAddress"])
    frontend = ipaddress.ip_address(networks["go-file-platform_frontend"]["IPAddress"])
    valid = valid and database == ipaddress.ip_address("172.30.20.2")
    valid = valid and frontend in ipaddress.ip_network("172.30.10.0/28") and frontend != ipaddress.ip_address("172.30.10.1")
except (KeyError, ValueError):
    valid = False
raise SystemExit(0 if valid else 1)
' "$expected_app_config_hash" "$APP_IMAGE" "${GFP_HTTPS_LISTEN_ADDR:-$GFP_LISTEN_ADDR}" \
        "${GFP_HTTPS_LISTEN_BIND:-$GFP_LISTEN_BIND}" "${GFP_HTTPS_LISTEN_PORT:-$GFP_LISTEN_PORT}" \
        "$transport_secondary_kind" "${GFP_HTTP_LISTEN_ADDR:-none}" "${GFP_HTTP_LISTEN_BIND:-none}" "${GFP_HTTP_LISTEN_PORT:-none}" \
        <<< "$inspect_json" || return 1
    published=$(docker port "$app_id" 2>/dev/null) || return 1
    [[ -n $published ]]
}

operation_complete=0
cleanup_operation() {
    local status=$? closure_failed=0
    trap - EXIT HUP INT TERM
    trap '' HUP INT TERM
    if [[ ( $compose_command == up || $compose_command == stop || $compose_command == down ) && $operation_complete -ne 1 ]]; then
        bash "$script_dir/Restore-CloseFrontends.sh" >/dev/null 2>&1 || closure_failed=1
        if [[ $closure_failed -ne 0 ]]; then
            printf '%s\n' 'CRITICAL: Compose startup did not complete and unpublished frontend closure could not be proven' >&2
            status=1
        fi
    fi
    exit "$status"
}
trap cleanup_operation EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

set +e
"$docker_binary" --host unix:///var/run/docker.sock compose --project-name go-file-platform \
    --env-file "$environment_file" "${compose_files[@]}" "$@"
compose_status=$?
set -e
if [[ $compose_status -ne 0 ]]; then
    if [[ $compose_command == up || $compose_command == stop || $compose_command == down ]]; then
        bash "$script_dir/Restore-CloseFrontends.sh" >/dev/null 2>&1 ||
            fail 'CRITICAL: Compose failed and unpublished frontend closure could not be proven'
        fail 'Compose operation failed; frontend was closed'
    fi
    exit "$compose_status"
fi
assert_existing_frontend_contract
if [[ $compose_command == up ]]; then
    app_requirement=required
    [[ $up_requires_app -eq 1 ]] || app_requirement=optional
    bash "$script_dir/Assert-Managed-Networks.sh" "$app_requirement" required >/dev/null ||
        fail 'managed networks or members differ from the required post-start state'
    if [[ $up_requires_app -eq 1 ]] && ! assert_running_app_if_present; then
        fail 'actual app container differs from the rendered transport contract'
    fi
elif [[ $compose_command == stop || $compose_command == down ]]; then
    bash "$script_dir/Restore-CloseFrontends.sh" >/dev/null ||
        fail 'managed lifecycle command completed but frontend closure could not be proven'
    bash "$script_dir/Assert-Managed-Networks.sh" optional optional >/dev/null ||
        fail 'managed lifecycle command left an invalid managed network state'
fi
operation_complete=1
trap - EXIT HUP INT TERM
