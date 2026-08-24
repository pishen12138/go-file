#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Restore-Acceptance.sh as root'
[[ $# -eq 3 ]] || fail 'usage: Restore-Acceptance.sh ENVIRONMENT_FILE DEPLOY_TARGET BACKUP_SET'
deploy_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
bash "$deploy_dir/scripts/Verify-BackupSet.sh" "$2" "$3" >/dev/null
bash "$deploy_dir/scripts/Restore-CloseFrontends.sh" >/dev/null
fail 'NO-GO: phase-one restore has no approved unpublished application acceptance transport; app remains stopped'
