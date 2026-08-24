#!/usr/bin/env python3
import errno
import os
import pathlib
import re
import stat
import sys


def fail(message: str) -> None:
    print(message, file=sys.stderr)
    raise SystemExit(1)


def no_acl(path: pathlib.Path) -> bool:
    for name in ("system.posix_acl_access", "system.posix_acl_default"):
        try:
            os.getxattr(path, name, follow_symlinks=False)
            return False
        except OSError as error:
            if error.errno not in (errno.ENODATA, errno.ENOTSUP, errno.EOPNOTSUPP):
                return False
    return True


def exact_path(raw: str, kind: str) -> pathlib.Path:
    path = pathlib.Path(raw)
    if not path.is_absolute() or os.path.realpath(path) != str(path) or path.is_symlink():
        fail(f"{kind} must be an exact canonical non-link path")
    return path


def exact_state(path: pathlib.Path, uid: int, gid: int, mode: int, directory: bool = False) -> None:
    try:
        value = path.lstat()
    except OSError:
        fail(f"operator asset is unavailable: {path}")
    type_ok = stat.S_ISDIR(value.st_mode) if directory else stat.S_ISREG(value.st_mode) and value.st_nlink == 1
    if not type_ok or value.st_uid != uid or value.st_gid != gid or stat.S_IMODE(value.st_mode) != mode or not no_acl(path):
        fail(f"operator asset has unsafe identity, mode, type, link count, or ACL: {path}")


if len(sys.argv) not in (3, 5):
    fail("usage: Validate-Operator-Assets.py SECRETS_DIR MYSQL_TLS_DIR [TLS_CERT TLS_KEY]")

secrets = exact_path(sys.argv[1], "SECRETS_DIR")
tls = exact_path(sys.argv[2], "MYSQL_TLS_DIR")
exact_state(secrets, 0, 0, 0o700, True)
exact_state(tls, 0, 0, 0o700, True)

app_secrets = {
    "mysql_dsn",
    "session_hmac_key",
    "token_hmac_key",
    "audit_hmac_key",
    "csrf_hmac_key",
    "share_hmac_key",
}
root_secrets = {"mysql_root_password", "mysql_app_password", "mysql_ca_key_password", "mysql_health.cnf"}
try:
    secret_members = {value.name for value in secrets.iterdir()}
except OSError:
    fail("could not enumerate SECRETS_DIR")
if secret_members != app_secrets | root_secrets:
    fail("SECRETS_DIR member set is not exact; bootstrap and unknown files must be absent")
for name in app_secrets:
    exact_state(secrets / name, 65532, 65532, 0o400)
for name in root_secrets:
    exact_state(secrets / name, 0, 0, 0o400)

try:
    tls_members = {value.name for value in tls.iterdir()}
except OSError:
    fail("could not enumerate MYSQL_TLS_DIR")
if tls_members != {"ca.pem", "server-cert.pem", "server-key.pem", "private"}:
    fail("MYSQL_TLS_DIR top-level member set is not exact")
exact_state(tls / "ca.pem", 0, 0, 0o444)
exact_state(tls / "server-cert.pem", 0, 0, 0o444)
exact_state(tls / "server-key.pem", 999, 999, 0o400)
private = tls / "private"
exact_state(private, 0, 0, 0o700, True)

try:
    private_members = {value.name for value in private.iterdir()}
except OSError:
    fail("could not enumerate MySQL private TLS assets")
base_private = {"ca-key.pem", "ca.srl", "renewal.lock"}
extra_private = private_members - base_private
key_pattern = re.compile(r"server-key-([0-9]{8}T[0-9]{6}Z-[0-9a-f]{32})[.]pem")
cert_pattern = re.compile(r"server-cert-([0-9]{8}T[0-9]{6}Z-[0-9a-f]{32})[.]pem")
key_suffixes = {match.group(1) for name in extra_private if (match := key_pattern.fullmatch(name))}
cert_suffixes = {match.group(1) for name in extra_private if (match := cert_pattern.fullmatch(name))}
expected_extra = {f"server-key-{value}.pem" for value in key_suffixes} | {f"server-cert-{value}.pem" for value in cert_suffixes}
if extra_private != expected_extra or key_suffixes != cert_suffixes:
    fail("MySQL private TLS history contains an unknown or unpaired member")
exact_state(private / "ca-key.pem", 0, 0, 0o400)
exact_state(private / "ca.srl", 0, 0, 0o600)
exact_state(private / "renewal.lock", 0, 0, 0o600)
for name in extra_private:
    exact_state(private / name, 0, 0, 0o400)

if len(sys.argv) == 5:
    certificate = exact_path(sys.argv[3], "direct TLS certificate")
    key = exact_path(sys.argv[4], "direct TLS private key")
    exact_state(certificate, 0, 0, 0o444)
    exact_state(key, 65532, 65532, 0o400)

print("operator_asset_contract=PASS")
