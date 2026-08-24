#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ $# -eq 1 ]] || fail 'usage: Wait-AppReady.sh ENVIRONMENT_FILE'
for utility in curl realpath grep sed sleep python3; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
environment_file=$(realpath -e -- "$1") || fail 'environment file does not exist'
[[ $(realpath -m -s -- "$1") == "$environment_file" && -f $environment_file && ! -L $environment_file ]] ||
    fail 'environment-file path must be a canonical regular non-link file'
environment_count() {
    grep -c "^$1=" "$environment_file" || true
}
environment_value() {
    [[ $(environment_count "$1") -eq 1 ]] || fail "$1 must occur exactly once in the environment file"
    local value
    value=$(sed -n "s/^$1=//p" "$environment_file")
    [[ -n $value && $value != *$'\r'* ]] || fail "$1 is invalid in the environment file"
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
        host, listen_port = listen[1:closing], listen[closing + 2:]
        valid_shape = listen[closing + 1:closing + 2] == ":"
    else:
        host, listen_port = listen.rsplit(":", 1)
        valid_shape = True
    valid = valid_shape and str(ipaddress.ip_address(host)) == host and listen_port == expected_port
    valid = valid and str(ipaddress.ip_address(bind)) == bind
except (ValueError, IndexError):
    valid = False
raise SystemExit(0 if valid else 1)
PY
}

[[ $(environment_count GFP_ORIGIN) -eq 0 && $(environment_count GFP_TLS_MODE) -eq 0 ]] ||
    fail 'GFP_ORIGIN and GFP_TLS_MODE are rejected legacy variables'
mode=$(environment_value GFP_TRANSPORT_MODE)
authority=$(environment_value GFP_PROBE_HOST)
if [[ $mode == direct-dual ]]; then
    for name in GFP_LISTEN_ADDR GFP_LISTEN_BIND GFP_LISTEN_PORT; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name must be absent in direct-dual mode"
    done
    listen=$(environment_value GFP_HTTPS_LISTEN_ADDR)
    port=$(environment_value GFP_HTTPS_LISTEN_PORT)
    bind=$(environment_value GFP_HTTPS_LISTEN_BIND)
    http_listen=$(environment_value GFP_HTTP_LISTEN_ADDR)
    http_port=$(environment_value GFP_HTTP_LISTEN_PORT)
    http_bind=$(environment_value GFP_HTTP_LISTEN_BIND)
    validate_endpoint "$listen" "$bind" "$port" 3443 'direct dual HTTPS'
    validate_endpoint "$http_listen" "$http_bind" "$http_port" 3000 'direct dual HTTP'
    [[ $port != "$http_port" ]] || fail 'direct-dual publication ports must differ'
else
    for name in GFP_HTTPS_LISTEN_ADDR GFP_HTTPS_LISTEN_BIND GFP_HTTPS_LISTEN_PORT GFP_HTTP_LISTEN_ADDR GFP_HTTP_LISTEN_BIND GFP_HTTP_LISTEN_PORT; do
        [[ $(environment_count "$name") -eq 0 ]] || fail "$name must be absent outside direct-dual mode"
    done
    listen=$(environment_value GFP_LISTEN_ADDR)
    port=$(environment_value GFP_LISTEN_PORT)
    bind=$(environment_value GFP_LISTEN_BIND)
    validate_endpoint "$listen" "$bind" "$port" 3000 'application'
fi
case $bind in
0.0.0.0) probe_target=127.0.0.1 ;;
::) probe_target='[::1]' ;;
*:*) probe_target="[$bind]" ;;
*) probe_target=$bind ;;
esac

case $mode in
direct-http) scheme=http ;;
direct-https) scheme=https ;;
direct-dual) scheme=https ;;
trusted-proxy) scheme=https ;;
*) fail 'GFP_TRANSPORT_MODE must be direct-http, direct-https, direct-dual, or trusted-proxy' ;;
esac
probe_json=$(python3 -I "$script_dir/Validate-Authority.py" "$scheme" "$authority") || fail 'GFP_PROBE_HOST is not canonical for the selected readiness transport'
if [[ $mode == trusted-proxy ]]; then
    probe_json=$(python3 -I "$script_dir/Validate-Authority.py" http "$authority") || fail 'GFP_PROBE_HOST is not canonical for the internal HTTP probe'
    scheme=http
fi
probe_values=$(python3 -I -c 'import json,sys; value=json.load(sys.stdin); print(value["connect_host"]); print(value["url_port"])' <<< "$probe_json") ||
    fail 'could not parse validated probe authority'
mapfile -t probe_parts <<< "$probe_values"
[[ ${#probe_parts[@]} -eq 2 ]] || fail 'validated probe authority is incomplete'
connect_host=${probe_parts[0]}
url_port=${probe_parts[1]}
request=(curl --disable --noproxy '*' --silent --output /dev/null --write-out '%{http_code}' --max-time 15 --max-redirs 0)
if [[ $mode == direct-https || $mode == direct-dual ]]; then
    ca_count=$(environment_count GFP_PROBE_CA_FILE)
    [[ $ca_count -le 1 ]] || fail 'GFP_PROBE_CA_FILE occurs more than once in the environment file'
    if [[ $ca_count -eq 1 ]]; then
        ca_file=$(realpath -e -- "$(environment_value GFP_PROBE_CA_FILE)") || fail 'GFP_PROBE_CA_FILE does not exist'
        [[ -f $ca_file && ! -L $ca_file ]] || fail 'GFP_PROBE_CA_FILE must be a regular non-link file'
        request+=(--cacert "$ca_file")
    fi
fi
# connect-to preserves the validated Host authority while pinning the selected
# host publication. A trusted-proxy probe sends no forwarding metadata.
request+=(--connect-to "$connect_host:$url_port:$probe_target:$port" "$scheme://$authority/readyz")

deadline=$((SECONDS + 300))
while (( SECONDS < deadline )); do
    code=$("${request[@]}" 2>/dev/null || true)
    [[ $code == 204 ]] && { printf '%s\n' 'app_readiness=PASS'; exit 0; }
    sleep 3
done
fail 'application readiness did not become healthy within five minutes'
