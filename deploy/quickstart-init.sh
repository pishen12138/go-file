#!/bin/sh
set -eu

umask 077

fail() {
    printf '%s\n' 'quickstart volumes are outside the initialization contract' >&2
    exit 1
}

service_identity=65532:65532
key_names='session_hmac_key token_hmac_key audit_hmac_key csrf_hmac_key share_hmac_key'

printf '%s\n' "${GFP_APP_IMAGE_REF:-}" | grep -Eq '^[^[:space:]]+@sha256:[0-9a-f]{64}$' || fail

for root in /data /secrets; do
    test ! -L "$root" || fail
    test "$(stat -c '%F' -- "$root")" = directory || fail
done

unexpected_data=$(find /data -mindepth 1 -maxdepth 1 ! -name sqlite ! -name intake -print -quit) || fail
test -z "$unexpected_data" || fail
data_entries=$(find /data -mindepth 1 -maxdepth 1 -print | wc -l) || fail
case "$data_entries" in
0)
    case "$(stat -c '%a:%u:%g' -- /data)" in
        755:0:0|700:0:0|700:65532:65532) ;;
        *) fail ;;
    esac
    mkdir -m 0700 -- /data/sqlite /data/intake
    chown 65532:65532 -- /data /data/sqlite /data/intake
    chmod 0700 -- /data /data/sqlite /data/intake
    ;;
2)
    for directory in /data /data/sqlite /data/intake; do
        test ! -L "$directory" || fail
        test "$(stat -c '%F:%a:%u:%g' -- "$directory")" = "directory:700:$service_identity" || fail
    done
    ;;
*) fail ;;
esac

unexpected_secret=$(find /secrets -mindepth 1 -maxdepth 1 \
    ! -name session_hmac_key ! -name token_hmac_key ! -name audit_hmac_key \
    ! -name csrf_hmac_key ! -name share_hmac_key -print -quit) || fail
test -z "$unexpected_secret" || fail

key_count=0
for name in $key_names; do
    if test -e "/secrets/$name" || test -L "/secrets/$name"; then
        key_count=$((key_count + 1))
    fi
done

validate_key() {
    path=$1
    test ! -L "$path" || fail
    test "$(stat -c '%F:%a:%u:%g:%h' -- "$path")" = "regular file:400:$service_identity:1" || fail
    test "$(wc -c < "$path")" -eq 43 || fail
    grep -Eq '^[A-Za-z0-9_-]{43}$' "$path" || fail
    grep -Eq '^A{43}$' "$path" && fail
    return 0
}

case "$key_count" in
0)
    test ! -e /data/sqlite/gfp.sqlite3 && test ! -L /data/sqlite/gfp.sqlite3 || fail
    test -z "$(find /data/sqlite /data/intake -mindepth 1 -print -quit)" || fail
    test -z "$(find /secrets -mindepth 1 -print -quit)" || fail
    case "$(stat -c '%a:%u:%g' -- /secrets)" in
        755:0:0|700:0:0|700:65532:65532) ;;
        *) fail ;;
    esac
    chown 65532:65532 -- /secrets
    chmod 0700 -- /secrets
    for name in $key_names; do
        temporary="/secrets/.${name}.$$.partial"
        dd if=/dev/urandom bs=32 count=1 2>/dev/null | base64 | tr '+/' '-_' | tr -d '=\n' > "$temporary"
        chmod 0400 -- "$temporary"
        chown 65532:65532 -- "$temporary"
        validate_key "$temporary"
    done
    for left in $key_names; do
        for right in $key_names; do
            test "$left" = "$right" && continue
            cmp -s -- "/secrets/.${left}.$$.partial" "/secrets/.${right}.$$.partial" && fail
        done
    done
    for name in $key_names; do
        mv -- "/secrets/.${name}.$$.partial" "/secrets/$name"
    done
    ;;
5)
    test "$(stat -c '%F:%a:%u:%g' -- /secrets)" = "directory:700:$service_identity" || fail
    for name in $key_names; do
        validate_key "/secrets/$name"
    done
    ;;
*) fail ;;
esac

for directory in /data /data/sqlite /data/intake /secrets; do
    test "$(stat -c '%F:%a:%u:%g' -- "$directory")" = "directory:700:$service_identity" || fail
done
for name in $key_names; do
    validate_key "/secrets/$name"
done
for left in $key_names; do
    for right in $key_names; do
        test "$left" = "$right" && continue
        cmp -s -- "/secrets/$left" "/secrets/$right" && fail
    done
done
