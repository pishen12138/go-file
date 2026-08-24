#!/usr/bin/env python3
import ipaddress
import json
import re
import sys


def fail() -> None:
    raise SystemExit(1)


if len(sys.argv) != 3 or sys.argv[1] not in {"none", "http", "https"}:
    fail()

scheme, authority = sys.argv[1:]
if not authority or not authority.isascii() or authority.strip() != authority or any(ord(value) < 32 or ord(value) == 127 for value in authority):
    fail()
if any(value in authority for value in "@/?#\\%"):
    fail()

host = authority
port = ""
if authority.startswith("["):
    closing = authority.find("]")
    if closing < 2:
        fail()
    host = authority[1:closing]
    remainder = authority[closing + 1 :]
    if remainder:
        if not remainder.startswith(":") or len(remainder) == 1:
            fail()
        port = remainder[1:]
    try:
        address = ipaddress.ip_address(host)
    except ValueError:
        fail()
    if address.version != 6 or address.compressed != host:
        fail()
    canonical_host = f"[{host}]"
else:
    if authority.count(":") > 1:
        fail()
    if ":" in authority:
        host, port = authority.split(":", 1)
    if not host or host.endswith("."):
        fail()
    try:
        address = ipaddress.ip_address(host)
    except ValueError:
        address = None
    if address is not None:
        if address.version != 4 or address.compressed != host:
            fail()
    else:
        if all(value == "." or "0" <= value <= "9" for value in host):
            fail()
        if len(host) > 253:
            fail()
        for label in host.split("."):
            if not label or len(label) > 63 or label[0] == "-" or label[-1] == "-" or re.fullmatch(r"[a-z0-9-]+", label) is None:
                fail()
    canonical_host = host

if port:
    if not port.isdigit() or str(int(port)) != port or not 1 <= int(port) <= 65535:
        fail()
    if scheme == "http" and port == "80" or scheme == "https" and port == "443":
        fail()

canonical = canonical_host + ((":" + port) if port else "")
if canonical != authority:
    fail()
default_port = "80" if scheme == "http" else "443" if scheme == "https" else ""
print(json.dumps({"authority": canonical, "connect_host": canonical_host, "url_port": port or default_port}, separators=(",", ":")))
