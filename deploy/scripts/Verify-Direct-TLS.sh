#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Verify-Direct-TLS.sh as root'
[[ $# -eq 2 ]] || fail 'usage: Verify-Direct-TLS.sh CERTIFICATE PRIVATE_KEY'
for utility in openssl sha256sum realpath; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
certificate=$(realpath -e -- "$1") || fail 'direct TLS certificate does not exist'
private_key=$(realpath -e -- "$2") || fail 'direct TLS private key does not exist'
[[ $1 == "$certificate" && $2 == "$private_key" ]] || fail 'direct TLS paths must be exact canonical paths'
key_public=$(openssl pkey -in "$private_key" -pubout 2>/dev/null | sha256sum) || fail 'could not read the direct TLS private key'
certificate_public=$(openssl x509 -in "$certificate" -pubkey -noout 2>/dev/null | sha256sum) || fail 'could not read the direct TLS certificate public key'
[[ ${key_public%% *} == "${certificate_public%% *}" ]] || fail 'direct TLS private key does not match its certificate'
printf '%s\n' 'direct_tls_keypair=PASS'
