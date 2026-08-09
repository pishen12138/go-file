#!/bin/sh
set -eu

fail() {
    printf '%s\n' 'app data volume is outside the initialization contract' >&2
    exit 1
}

for image in "${GFP_APP_IMAGE_REF:-}" "${GFP_CADDY_IMAGE_REF:-}"; do
    printf '%s\n' "$image" | grep -Eq '^[^[:space:]]+@sha256:[0-9a-f]{64}$' || fail
done

test ! -L /data || fail
test "$(stat -c '%F' -- /data)" = directory || fail
test -z "$(find /data -mindepth 1 -maxdepth 1 ! -name intake -print -quit)" || fail

if test -e /data/intake || test -L /data/intake; then
    test ! -L /data/intake || fail
    test "$(stat -c '%F' -- /data/intake)" = directory || fail
    if test "$(stat -c '%a:%u:%g' -- /data)" = 700:65532:65532 &&
        test "$(stat -c '%a:%u:%g' -- /data/intake)" = 700:65532:65532; then
        exit 0
    fi
    test -z "$(find /data/intake -mindepth 1 -print -quit)" || fail
else
    test -z "$(find /data -mindepth 1 -print -quit)" || fail
fi

for path in /data /data/intake; do
    if test -e "$path"; then
        case "$(stat -c '%a:%u:%g' -- "$path")" in
            755:0:0|700:0:0|700:65532:65532) ;;
            *) fail ;;
        esac
    fi
done

mkdir -m 0700 -p -- /data/intake
chmod 0700 -- /data/intake /data
chown 65532:65532 -- /data/intake /data
test "$(stat -c '%a:%u:%g' -- /data)" = 700:65532:65532 || fail
test "$(stat -c '%a:%u:%g' -- /data/intake)" = 700:65532:65532 || fail
