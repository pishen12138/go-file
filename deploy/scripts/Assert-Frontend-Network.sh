#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Assert-Frontend-Network.sh as root'
[[ $# -eq 3 ]] || fail 'usage: Assert-Frontend-Network.sh NETWORK_NAME SUBNET GATEWAY'
for utility in docker stat python3; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
case "$1|$2|$3" in
go-file-platform_frontend\|172.30.10.0/28\|172.30.10.1|go-file-platform-quickstart_frontend\|172.30.11.0/28\|172.30.11.1) ;;
*) fail 'frontend network identity is not an approved deployment contract' ;;
esac
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] || fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset'
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
docker_binary=$(command -v docker)
[[ ! -L /var/run/docker.sock && -S /var/run/docker.sock && $(stat -c '%u:%F' -- /var/run/docker.sock) == '0:socket' ]] ||
    fail '/var/run/docker.sock must be a root-owned Unix socket, not a link'
network_json=$("$docker_binary" --host unix:///var/run/docker.sock network inspect "$1") || fail 'could not inspect the frontend network'
python3 -I -c '
import ipaddress, json, sys

name, subnet_text, gateway_text = sys.argv[1:]
values = json.load(sys.stdin)
assert len(values) == 1
network = values[0]
assert network["Name"] == name
assert network["Driver"] == "bridge" and network["Scope"] == "local"
assert network.get("Internal") is False and network.get("Attachable") is False and network.get("Ingress") is False
assert network.get("EnableIPv6") in (False, None)
assert network.get("Options") in ({}, None)
ipam = network["IPAM"]
assert ipam["Driver"] == "default" and ipam.get("Options") in ({}, None)
configs = ipam["Config"]
assert len(configs) == 1
config = configs[0]
assert set(config) <= {"Subnet", "Gateway", "IPRange", "AuxiliaryAddresses"}
assert config["Subnet"] == subnet_text and config["Gateway"] == gateway_text
assert config.get("IPRange") in (None, "") and config.get("AuxiliaryAddresses") in (None, {})
subnet = ipaddress.ip_network(subnet_text, strict=True)
gateway = ipaddress.ip_address(gateway_text)
assert gateway in subnet
labels = network.get("Labels") or {}
project = "go-file-platform-quickstart" if name.startswith("go-file-platform-quickstart_") else "go-file-platform"
assert labels.get("com.docker.compose.project") == project
assert labels.get("com.docker.compose.network") == "frontend"
for container in (network.get("Containers") or {}).values():
    address = ipaddress.ip_interface(container["IPv4Address"])
    assert address.network == subnet and address.ip != gateway
' "$1" "$2" "$3" <<< "$network_json" || fail 'frontend network does not match its fixed trust contract'
printf '%s\n' 'frontend_network_contract=PASS'
