#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)
# shellcheck source=Check-Deployment-Host.sh
source "$script_dir/Check-Deployment-Host.sh"

fixtures=$(mktemp -d)
trap 'rm -rf -- "$fixtures"' EXIT

fixture() {
    local name=$1 contents=$2 path
    path=$fixtures/$name
    printf '%s' "$contents" > "$path"
    printf '%s\n' "$path"
}

assert_result() {
    local label=$1 expected_rc=$2 expected_status=$3 mode=$4 kernel=$5 architecture=$6 path=$7
    local stdout stderr rc

    if stdout=$(check_deployment_host "$mode" "$kernel" "$architecture" "$path" 2> "$fixtures/stderr"); then
        rc=0
    else
        rc=$?
    fi
    stderr=$(< "$fixtures/stderr")
    if [[ $rc -ne $expected_rc ]]; then
        printf 'FAIL %s: exit=%s, want=%s, stderr=%s\n' "$label" "$rc" "$expected_rc" "$stderr" >&2
        exit 1
    fi
    if [[ -n $stdout ]]; then
        printf 'FAIL %s: checker polluted stdout: %s\n' "$label" "$stdout" >&2
        exit 1
    fi
    if [[ $stderr != "$expected_status"* ]]; then
        printf 'FAIL %s: stderr=%s, want status=%s\n' "$label" "$stderr" "$expected_status" >&2
        exit 1
    fi
}

ubuntu=$(fixture ubuntu $'ID=ubuntu\nVERSION_ID="24.04"\n')
ubuntu_point=$(fixture ubuntu-point $'ID="ubuntu"\nVERSION_ID="24.04.2"\n')
debian=$(fixture debian $'ID=debian\nVERSION_ID="12"\n')
debian_point=$(fixture debian-point $'ID=debian\nVERSION_ID="12.11"\n')
old_debian=$(fixture old-debian $'ID=debian\nVERSION_ID="11"\n')
new_debian=$(fixture new-debian $'ID=debian\nVERSION_ID="13"\n')
old_ubuntu=$(fixture old-ubuntu $'ID=ubuntu\nVERSION_ID="22.04"\n')
derivative=$(fixture derivative $'ID=linuxmint\nID_LIKE="ubuntu debian"\nVERSION_ID="24.04"\n')
id_like_only=$(fixture id-like-only $'ID_LIKE=ubuntu\nVERSION_ID="24.04"\n')
missing_version=$(fixture missing-version $'ID=ubuntu\nPRETTY_NAME="Ubuntu"\n')
duplicate_id=$(fixture duplicate-id $'ID=ubuntu\nID=debian\nVERSION_ID="24.04"\n')
duplicate_version=$(fixture duplicate-version $'ID=ubuntu\nVERSION_ID="24.04"\nVERSION_ID="24.04.1"\n')
malformed_id=$(fixture malformed-id $'ID="ubuntu linux"\nVERSION_ID="24.04"\n')
shadow_id=$(fixture shadow-id $'ID=ubuntu\n ID =debian\nVERSION_ID="24.04"\n')
malformed_version=$(fixture malformed-version $'ID=ubuntu\nVERSION_ID="24.04";echo unsafe\n')
nul_value=$fixtures/nul-value
printf 'ID=ubu\0ntu\nVERSION_ID="24.04"\n' > "$nul_value"
malicious=$fixtures/malicious
marker=$fixtures/executed
printf 'ID=$(touch %s)\nVERSION_ID="24.04"\n' "$marker" > "$malicious"

assert_result 'Ubuntu 24.04' 0 SUPPORTED_HOST require-supported Linux x86_64 "$ubuntu"
assert_result 'Ubuntu point release' 0 SUPPORTED_HOST require-supported Linux amd64 "$ubuntu_point"
assert_result 'Debian 12' 0 SUPPORTED_HOST require-supported Linux x86_64 "$debian"
assert_result 'Debian point release' 0 SUPPORTED_HOST require-supported Linux amd64 "$debian_point"
assert_result 'Debian 11 required' 1 UNTESTED_HOST require-supported Linux x86_64 "$old_debian"
assert_result 'Debian 13 required' 1 UNTESTED_HOST require-supported Linux x86_64 "$new_debian"
assert_result 'other version report' 0 UNTESTED_HOST report Linux x86_64 "$old_ubuntu"
assert_result 'other version required' 1 UNTESTED_HOST require-supported Linux x86_64 "$old_ubuntu"
assert_result 'other version explicit development bypass' 0 UNTESTED_HOST dev-bypass Linux x86_64 "$old_ubuntu"
assert_result 'derivative report' 0 UNTESTED_HOST report Linux x86_64 "$derivative"
assert_result 'derivative required' 1 UNTESTED_HOST require-supported Linux x86_64 "$derivative"
assert_result 'ID_LIKE only report' 1 UNTESTED_HOST report Linux x86_64 "$id_like_only"
assert_result 'ID_LIKE only' 1 UNTESTED_HOST require-supported Linux x86_64 "$id_like_only"
assert_result 'missing VERSION_ID report' 1 UNTESTED_HOST report Linux x86_64 "$missing_version"
assert_result 'missing VERSION_ID' 1 UNTESTED_HOST require-supported Linux x86_64 "$missing_version"
assert_result 'duplicate ID report' 1 UNTESTED_HOST report Linux x86_64 "$duplicate_id"
assert_result 'duplicate ID' 1 UNTESTED_HOST require-supported Linux x86_64 "$duplicate_id"
assert_result 'duplicate VERSION_ID report' 1 UNTESTED_HOST report Linux x86_64 "$duplicate_version"
assert_result 'duplicate VERSION_ID' 1 UNTESTED_HOST require-supported Linux x86_64 "$duplicate_version"
assert_result 'malformed ID report' 1 UNTESTED_HOST report Linux x86_64 "$malformed_id"
assert_result 'malformed ID' 1 UNTESTED_HOST require-supported Linux x86_64 "$malformed_id"
assert_result 'shadow malformed ID' 1 UNTESTED_HOST report Linux x86_64 "$shadow_id"
assert_result 'malformed VERSION_ID report' 1 UNTESTED_HOST report Linux x86_64 "$malformed_version"
assert_result 'malformed VERSION_ID' 1 UNTESTED_HOST require-supported Linux x86_64 "$malformed_version"
assert_result 'NUL value report' 1 UNTESTED_HOST report Linux x86_64 "$nul_value"
assert_result 'NUL value' 1 UNTESTED_HOST require-supported Linux x86_64 "$nul_value"
assert_result 'malicious ID' 1 UNTESTED_HOST require-supported Linux x86_64 "$malicious"
[[ ! -e $marker ]] || { printf 'FAIL malicious os-release content was executed\n' >&2; exit 1; }
assert_result 'arm64' 1 UNSUPPORTED_HOST report Linux arm64 "$ubuntu"
assert_result 'Windows' 1 UNSUPPORTED_HOST report Windows_NT x86_64 "$ubuntu"
assert_result 'Darwin' 1 UNSUPPORTED_HOST report Darwin x86_64 "$ubuntu"

printf 'Check-Deployment-Host tests passed\n'
