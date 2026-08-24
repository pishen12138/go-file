#!/usr/bin/env python3
import hashlib
import json
import os
import sys


if len(sys.argv) != 2:
    raise SystemExit(1)

root = sys.argv[1]
if not os.path.isabs(root) or os.path.realpath(root) != root:
    raise SystemExit(1)
model = json.load(sys.stdin)
services = model.get("services")
if not isinstance(services, dict):
    raise SystemExit(1)


def normalize(value):
    if isinstance(value, dict):
        return {key: normalize(item) for key, item in value.items()}
    if isinstance(value, list):
        return [normalize(item) for item in value]
    if isinstance(value, str) and (value == root or value.startswith(root + "/")):
        return "${DEPLOY_ROOT}" + value[len(root) :]
    return value


for name in sorted(services):
    encoded = json.dumps(normalize(services[name]), sort_keys=True, separators=(",", ":"), ensure_ascii=True).encode("ascii")
    print(name, hashlib.sha256(encoded).hexdigest())
