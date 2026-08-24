#!/usr/bin/env python3
import re
import sys


ALLOWED = {
    "APP_IMAGE",
    "BACKUP_DIR",
    "GFP_ALLOWED_HOSTS",
    "GFP_HOST_POLICY",
    "GFP_HTTP_ACCESS",
    "GFP_HTTP_LISTEN_ADDR",
    "GFP_HTTP_LISTEN_BIND",
    "GFP_HTTP_LISTEN_PORT",
    "GFP_HTTPS_LISTEN_ADDR",
    "GFP_HTTPS_LISTEN_BIND",
    "GFP_HTTPS_LISTEN_PORT",
    "GFP_INSECURE_HTTP_ACKNOWLEDGEMENT",
    "GFP_LISTEN_ADDR",
    "GFP_LISTEN_BIND",
    "GFP_LISTEN_PORT",
    "GFP_PROBE_CA_FILE",
    "GFP_PROBE_HOST",
    "GFP_TLS_CERT_FILE",
    "GFP_TLS_KEY_FILE",
    "GFP_TRANSPORT_MODE",
    "GFP_TRUSTED_PROXY_CIDRS",
    "MYSQL_TLS_DIR",
    "SECRETS_DIR",
}


if len(sys.argv) != 2:
    raise SystemExit(1)
try:
    contents = open(sys.argv[1], "rb").read()
except OSError:
    raise SystemExit(1)
if b"\x00" in contents or b"\r" in contents:
    raise SystemExit(1)
seen = set()
for line in contents.split(b"\n"):
    if not line or line.startswith(b"#"):
        continue
    match = re.fullmatch(rb"([A-Z][A-Z0-9_]*)=(.+)", line)
    if match is None:
        raise SystemExit(1)
    name = match.group(1).decode("ascii")
    if name not in ALLOWED or name in seen:
        raise SystemExit(1)
    seen.add(name)
print("environment_name_contract=PASS")
