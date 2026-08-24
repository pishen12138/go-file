#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Restore-Publish.sh as root'
[[ $# -ge 3 ]] || fail 'usage: Restore-Publish.sh ENVIRONMENT_FILE DEPLOY_TARGET BACKUP_SET [APPROVAL_INPUT...]'
deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
bash "$deploy_dir/scripts/Verify-BackupSet.sh" "$2" "$3" >/dev/null
bash "$deploy_dir/scripts/Restore-CloseFrontends.sh" >/dev/null
fail 'NO-GO: publication requires encrypted backup authenticity verification and an approved unpublished acceptance transport; app remains stopped'
