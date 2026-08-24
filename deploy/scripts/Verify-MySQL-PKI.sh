#!/usr/bin/env bash
set -Eeuo pipefail

export LC_ALL=C
umask 077

fail() {
    printf '%s\n' "$1" >&2
    exit 1
}

[[ ${EUID} -eq 0 ]] || fail 'run Verify-MySQL-PKI.sh as root'
[[ $# -eq 2 ]] || fail 'usage: Verify-MySQL-PKI.sh SECRETS_DIR MYSQL_TLS_DIR'
for utility in openssl sha256sum realpath; do
    command -v "$utility" >/dev/null 2>&1 || fail "required utility is unavailable: $utility"
done
secrets=$(realpath -e -- "$1") || fail 'SECRETS_DIR does not exist'
tls=$(realpath -e -- "$2") || fail 'MYSQL_TLS_DIR does not exist'
[[ $1 == "$secrets" && $2 == "$tls" ]] || fail 'PKI paths must be exact canonical paths'
ca_password=$secrets/mysql_ca_key_password
ca_key=$tls/private/ca-key.pem
ca_certificate=$tls/ca.pem
server_key=$tls/server-key.pem
server_certificate=$tls/server-cert.pem

ca_key_public=$(openssl pkey -in "$ca_key" -passin "file:$ca_password" -pubout 2>/dev/null | sha256sum) || fail 'could not authenticate the MySQL CA private key'
ca_certificate_public=$(openssl x509 -in "$ca_certificate" -pubkey -noout 2>/dev/null | sha256sum) || fail 'could not read the MySQL CA certificate public key'
[[ ${ca_key_public%% *} == "${ca_certificate_public%% *}" ]] || fail 'MySQL CA private key does not match ca.pem'
server_key_public=$(openssl pkey -in "$server_key" -pubout 2>/dev/null | sha256sum) || fail 'could not read the MySQL server private key'
server_certificate_public=$(openssl x509 -in "$server_certificate" -pubkey -noout 2>/dev/null | sha256sum) || fail 'could not read the MySQL server certificate public key'
[[ ${server_key_public%% *} == "${server_certificate_public%% *}" ]] || fail 'MySQL server private key does not match its certificate'
openssl verify -trusted "$ca_certificate" -no-CAfile -no-CApath -purpose sslserver -verify_hostname mysql "$server_certificate" >/dev/null 2>&1 ||
    fail 'MySQL server certificate does not verify for DNS:mysql'
openssl verify -trusted "$ca_certificate" -no-CAfile -no-CApath -purpose sslserver -verify_ip 172.30.20.3 "$server_certificate" >/dev/null 2>&1 ||
    fail 'MySQL server certificate does not verify for IP:172.30.20.3'
printf '%s\n' 'mysql_pki_contract=PASS'
