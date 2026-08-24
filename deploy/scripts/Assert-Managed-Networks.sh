#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Assert-Managed-Networks.sh as root'
[[ $# -eq 2 ]] || fail 'usage: Assert-Managed-Networks.sh APP_REQUIREMENT MYSQL_REQUIREMENT'
case $1 in optional|required) ;; *) fail 'APP_REQUIREMENT must be optional or required' ;; esac
case $2 in optional|required) ;; *) fail 'MYSQL_REQUIREMENT must be optional or required' ;; esac
for utility in docker stat python3 grep sort; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
[[ -z ${DOCKER_HOST+x} && -z ${DOCKER_CONTEXT+x} ]] || fail 'DOCKER_HOST and DOCKER_CONTEXT must be unset'
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
docker_binary=$(command -v docker)
[[ ! -L /var/run/docker.sock && -S /var/run/docker.sock && $(stat -c '%u:%F' -- /var/run/docker.sock) == '0:socket' ]] ||
    fail '/var/run/docker.sock must be a root-owned Unix socket, not a link'
docker() { "$docker_binary" --host unix:///var/run/docker.sock "$@"; }

all_names=$(docker network ls --format '{{.Name}}') || fail 'could not enumerate Docker networks'
project_names=$(grep '^go-file-platform_' <<< "$all_names" | sort || true)
for name in $project_names; do
    case $name in go-file-platform_database|go-file-platform_frontend) ;; *) fail 'managed project network set contains an unknown network' ;; esac
done

network_names=()
grep -Fxq go-file-platform_database <<< "$project_names" && network_names+=(go-file-platform_database)
grep -Fxq go-file-platform_frontend <<< "$project_names" && network_names+=(go-file-platform_frontend)
if [[ $2 == required ]]; then
    [[ " ${network_names[*]} " == *' go-file-platform_database '* ]] || fail 'required managed database network is absent'
fi
if [[ $1 == required ]]; then
    [[ " ${network_names[*]} " == *' go-file-platform_frontend '* ]] || fail 'required managed frontend network is absent'
fi
[[ ${#network_names[@]} -gt 0 ]] || {
    printf '%s\n' 'managed_network_contract=PASS' 'networks=absent'
    exit 0
}

network_json=$(docker network inspect "${network_names[@]}") || fail 'could not inspect managed Docker networks'
container_output=$(docker ps --no-trunc -aq) || fail 'could not enumerate Docker containers'
container_ids=()
while IFS= read -r container; do
    [[ -z $container ]] && continue
    [[ $container =~ ^[0-9a-f]{64}$ ]] || fail 'Docker returned an invalid container identity'
    container_ids+=("$container")
done <<< "$container_output"
container_json='[]'
if [[ ${#container_ids[@]} -gt 0 ]]; then
    container_json=$(docker inspect "${container_ids[@]}") || fail 'could not inspect Docker container network configuration'
fi

printf '%s\0%s' "$network_json" "$container_json" | python3 -I -c '
import ipaddress, json, sys

app_requirement, mysql_requirement = sys.argv[1:]
parts = sys.stdin.buffer.read().split(b"\0")
if len(parts) != 2:
    raise SystemExit(1)
networks = {value["Name"]: value for value in json.loads(parts[0])}
containers = {value["Id"]: value for value in json.loads(parts[1])}

contracts = {
    "go-file-platform_database": {
        "internal": True,
        "subnet": "172.30.20.0/28",
        "gateway": "172.30.20.1",
        "network_label": "database",
    },
    "go-file-platform_frontend": {
        "internal": False,
        "subnet": "172.30.10.0/28",
        "gateway": "172.30.10.1",
        "network_label": "frontend",
    },
}
for name, network in networks.items():
    contract = contracts.get(name)
    if contract is None:
        raise SystemExit(1)
    valid = network.get("Driver") == "bridge" and network.get("Scope") == "local"
    valid = valid and network.get("Internal") is contract["internal"]
    valid = valid and network.get("Attachable") is False and network.get("Ingress") is False
    valid = valid and network.get("EnableIPv6") in (False, None)
    valid = valid and network.get("Options") in ({}, None)
    ipam = network.get("IPAM") or {}
    configs = ipam.get("Config") or []
    valid = valid and ipam.get("Driver") == "default" and ipam.get("Options") in ({}, None)
    valid = valid and len(configs) == 1
    if len(configs) == 1:
        config = configs[0]
        valid = valid and set(config) <= {"Subnet", "Gateway", "IPRange", "AuxiliaryAddresses"}
        valid = valid and config.get("Subnet") == contract["subnet"] and config.get("Gateway") == contract["gateway"]
        valid = valid and config.get("IPRange") in (None, "") and config.get("AuxiliaryAddresses") in (None, {})
    labels = network.get("Labels") or {}
    valid = valid and labels.get("com.docker.compose.project") == "go-file-platform"
    valid = valid and labels.get("com.docker.compose.network") == contract["network_label"]
    if not valid:
        raise SystemExit(1)

live_members = {
    name: set((network.get("Containers") or {}).keys())
    for name, network in networks.items()
}
services = {}
configured_members = {name: set() for name in contracts}
for container_id, value in containers.items():
    attached = value["NetworkSettings"].get("Networks") or {}
    managed_attached = set(attached) & set(contracts)
    if not managed_attached:
        continue
    labels = value["Config"].get("Labels") or {}
    service = labels.get("com.docker.compose.service")
    valid = labels.get("com.docker.compose.project") == "go-file-platform"
    valid = valid and service in {"app", "mysql"}
    valid = valid and labels.get("com.docker.compose.container-number") == "1"
    valid = valid and labels.get("com.docker.compose.oneoff", "").lower() == "false"
    requirement = app_requirement if service == "app" else mysql_requirement
    valid = valid and (requirement != "required" or value["State"].get("Running") is True)
    if not valid or service in services:
        raise SystemExit(1)
    running = value["State"].get("Running") is True
    services[service] = (container_id, running)
    expected = {"go-file-platform_database", "go-file-platform_frontend"} if service == "app" else {"go-file-platform_database"}
    if set(attached) != expected or not expected <= set(networks):
        raise SystemExit(1)
    for name in expected:
        configured_members[name].add(container_id)
    if running:
        try:
            database_ip = ipaddress.ip_address(attached["go-file-platform_database"]["IPAddress"])
            if database_ip != ipaddress.ip_address("172.30.20.2" if service == "app" else "172.30.20.3"):
                raise SystemExit(1)
            if service == "app":
                frontend_ip = ipaddress.ip_address(attached["go-file-platform_frontend"]["IPAddress"])
                if frontend_ip not in ipaddress.ip_network("172.30.10.0/28") or frontend_ip == ipaddress.ip_address("172.30.10.1"):
                    raise SystemExit(1)
        except (KeyError, ValueError):
            raise SystemExit(1)

for name, members in live_members.items():
    running_configured = {
        container_id for container_id in configured_members[name]
        if any(value[0] == container_id and value[1] for value in services.values())
    }
    if not running_configured <= members or not members <= configured_members[name]:
        raise SystemExit(1)
    network = networks[name]
    subnet = ipaddress.ip_network(contracts[name]["subnet"])
    for container_id, endpoint in (network.get("Containers") or {}).items():
        service = next((key for key, value in services.items() if value[0] == container_id), None)
        if service is None:
            raise SystemExit(1)
        try:
            address = ipaddress.ip_interface(endpoint["IPv4Address"])
        except (KeyError, ValueError):
            raise SystemExit(1)
        if address.network != subnet:
            raise SystemExit(1)
        if name == "go-file-platform_database":
            expected_ip = ipaddress.ip_address("172.30.20.2" if service == "app" else "172.30.20.3")
            if address.ip != expected_ip:
                raise SystemExit(1)
        elif service != "app" or address.ip == ipaddress.ip_address("172.30.10.1"):
            raise SystemExit(1)
if app_requirement == "required" and ("app" not in services or not services["app"][1]):
    raise SystemExit(1)
if mysql_requirement == "required" and ("mysql" not in services or not services["mysql"][1]):
    raise SystemExit(1)
' "$1" "$2" || fail 'managed Docker networks or members differ from the fixed isolation contract'

printf '%s\n' 'managed_network_contract=PASS'
