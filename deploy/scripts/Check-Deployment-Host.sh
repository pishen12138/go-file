#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C

parse_host_id() {
    local raw=$1
    local unquoted='^[a-z0-9][a-z0-9._-]*$'
    local double_quoted='^"([a-z0-9][a-z0-9._-]*)"$'
    local single_quoted="^'([a-z0-9][a-z0-9._-]*)'$"

    if [[ $raw =~ $unquoted ]]; then
        printf '%s' "$raw"
    elif [[ $raw =~ $double_quoted || $raw =~ $single_quoted ]]; then
        printf '%s' "${BASH_REMATCH[1]}"
    else
        return 1
    fi
}

parse_host_version_id() {
    local raw=$1
    local unquoted='^[0-9A-Za-z][0-9A-Za-z._+-]*$'
    local double_quoted='^"([0-9A-Za-z][0-9A-Za-z._+-]*)"$'
    local single_quoted="^'([0-9A-Za-z][0-9A-Za-z._+-]*)'$"

    if [[ $raw =~ $unquoted ]]; then
        printf '%s' "$raw"
    elif [[ $raw =~ $double_quoted || $raw =~ $single_quoted ]]; then
        printf '%s' "${BASH_REMATCH[1]}"
    else
        return 1
    fi
}

parse_os_release() {
    local path=$1 line raw parsed nul_prefix
    local id='' version_id=''
    local id_count=0 version_id_count=0
    local id_malformed=0 version_id_malformed=0

    CHECK_HOST_ID=''
    CHECK_HOST_VERSION_ID=''
    CHECK_HOST_PARSE_ERROR=''

    if [[ ! -f $path || ! -r $path ]]; then
        CHECK_HOST_PARSE_ERROR='unreadable_os_release'
        return 1
    fi
    if IFS= read -r -d '' nul_prefix < "$path"; then
        CHECK_HOST_PARSE_ERROR='malformed_os_release'
        return 1
    fi

    while IFS= read -r line || [[ -n $line ]]; do
        case $line in
        ID=*)
            ((id_count += 1))
            raw=${line#ID=}
            if parsed=$(parse_host_id "$raw"); then
                id=$parsed
            else
                id_malformed=1
            fi
            ;;
        VERSION_ID=*)
            ((version_id_count += 1))
            raw=${line#VERSION_ID=}
            if parsed=$(parse_host_version_id "$raw"); then
                version_id=$parsed
            else
                version_id_malformed=1
            fi
            ;;
        *)
            if [[ $line =~ ^[[:space:]]*ID[[:space:]]*= ]]; then
                ((id_count += 1))
                id_malformed=1
            elif [[ $line =~ ^[[:space:]]*VERSION_ID[[:space:]]*= ]]; then
                ((version_id_count += 1))
                version_id_malformed=1
            fi
            ;;
        esac
    done < "$path"

    if (( id_count == 0 )); then
        CHECK_HOST_PARSE_ERROR='missing_id'
    elif (( id_count > 1 )); then
        CHECK_HOST_PARSE_ERROR='duplicate_id'
    elif (( id_malformed != 0 )); then
        CHECK_HOST_PARSE_ERROR='malformed_id'
    elif (( version_id_count == 0 )); then
        CHECK_HOST_PARSE_ERROR='missing_version_id'
    elif (( version_id_count > 1 )); then
        CHECK_HOST_PARSE_ERROR='duplicate_version_id'
    elif (( version_id_malformed != 0 )); then
        CHECK_HOST_PARSE_ERROR='malformed_version_id'
    else
        CHECK_HOST_ID=$id
        CHECK_HOST_VERSION_ID=$version_id
        return 0
    fi
    return 1
}

# Tests source this file and pass fixtures directly to this pure host check.
# The production CLI below always uses uname and /etc/os-release.
check_deployment_host() {
    local mode=$1 kernel=$2 architecture=$3 os_release=$4
    local normalized_arch

    if [[ $mode != report && $mode != require-supported && $mode != dev-bypass ]]; then
        printf 'UNSUPPORTED_HOST reason=invalid_check_mode\n' >&2
        return 2
    fi
    if [[ $kernel != Linux ]]; then
        printf 'UNSUPPORTED_HOST reason=non_linux kernel=%q arch=%q\n' "$kernel" "$architecture" >&2
        return 1
    fi
    case $architecture in
    amd64|x86_64) normalized_arch=amd64 ;;
    *)
        printf 'UNSUPPORTED_HOST reason=unsupported_arch kernel=Linux arch=%q\n' "$architecture" >&2
        return 1
        ;;
    esac

    if ! parse_os_release "$os_release"; then
        printf 'UNTESTED_HOST reason=%s arch=%s\n' "$CHECK_HOST_PARSE_ERROR" "$normalized_arch" >&2
        return 1
    fi

    if [[ $CHECK_HOST_ID == ubuntu && $CHECK_HOST_VERSION_ID =~ ^24[.]04([.][0-9]+)*$ ]] ||
        [[ $CHECK_HOST_ID == debian && $CHECK_HOST_VERSION_ID =~ ^12([.][0-9]+)*$ ]]; then
        printf 'SUPPORTED_HOST id=%s version_id=%s arch=%s\n' \
            "$CHECK_HOST_ID" "$CHECK_HOST_VERSION_ID" "$normalized_arch" >&2
        return 0
    fi

    printf 'UNTESTED_HOST reason=outside_allowlist id=%s version_id=%s arch=%s\n' \
        "$CHECK_HOST_ID" "$CHECK_HOST_VERSION_ID" "$normalized_arch" >&2
    if [[ $mode == dev-bypass ]]; then
        printf 'DEV_HOST_BYPASS active=true id=%s version_id=%s arch=%s\n' \
            "$CHECK_HOST_ID" "$CHECK_HOST_VERSION_ID" "$normalized_arch" >&2
        return 0
    fi
    [[ $mode == report ]]
}

main() {
    local mode=require-supported kernel architecture

    if [[ $# -gt 1 || ( $# -eq 1 && $1 != --require-supported && $1 != --dev-bypass ) ]]; then
        printf 'usage: Check-Deployment-Host.sh [--require-supported|--dev-bypass]\n' >&2
        return 2
    fi
    if [[ ${1:-} == --dev-bypass ]]; then
        mode=dev-bypass
    fi
    if ! kernel=$(uname -s) || ! architecture=$(uname -m); then
        printf 'UNSUPPORTED_HOST reason=host_detection_failed\n' >&2
        return 1
    fi
    check_deployment_host "$mode" "$kernel" "$architecture" /etc/os-release
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then
    main "$@"
fi
