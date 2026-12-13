"""Closed test-only quickstart archive; invoked by the locked gfpctl controller."""
import hashlib
import json
import os
import pathlib
import stat
import sys
import tarfile


def fail(message):
    raise SystemExit("invalid quickstart snapshot: " + message)


def digest(path):
    value = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1 << 20), b""):
            value.update(chunk)
    return value.hexdigest()


def files(root):
    entries = {}
    for directory in ("data", "secrets"):
        base = root / directory
        if not base.is_dir() or base.is_symlink():
            fail("missing volume directory")
        for current, dirs, names in os.walk(base, followlinks=False):
            directory_info = pathlib.Path(current).lstat()
            if directory_info.st_uid != 65532 or directory_info.st_gid != 65532 or stat.S_IMODE(directory_info.st_mode) != 0o700:
                fail("invalid directory permissions")
            for name in dirs + names:
                path = pathlib.Path(current) / name
                info = path.lstat()
                relative = path.relative_to(root).as_posix()
                if info.st_nlink != 1 and not stat.S_ISDIR(info.st_mode):
                    fail("hard link in volume")
                if stat.S_ISDIR(info.st_mode):
                    if info.st_uid != 65532 or info.st_gid != 65532 or stat.S_IMODE(info.st_mode) != 0o700:
                        fail("invalid directory permissions")
                elif stat.S_ISREG(info.st_mode):
                    if info.st_uid != 65532 or info.st_gid != 65532 or stat.S_IMODE(info.st_mode) not in (0o400, 0o600):
                        fail("invalid file permissions")
                    entries[relative] = digest(path)
                else:
                    fail("unsafe volume entry")
    expected_keys = {"secrets/" + name + "_hmac_key" for name in ("session", "token", "audit", "csrf", "share")}
    if set(p for p in entries if p.startswith("secrets/")) != expected_keys:
        fail("incomplete secrets volume")
    if "data/sqlite/gfp.sqlite3" not in entries:
        fail("missing database")
    for name in ("data/sqlite/gfp.sqlite3-wal", "data/sqlite/gfp.sqlite3-shm"):
        if name in entries:
            fail("uncheckpointed SQLite sidecar")
    return entries


def manifest(root, env, image):
    return {"schema": 1, "image": image, "environment_sha256": digest(env), "files": files(root)}


def main():
    op = sys.argv[1]
    root = pathlib.Path(sys.argv[2])
    if op == "seal":
        value = manifest(root, pathlib.Path(sys.argv[3]), sys.argv[4])
        (root / "manifest.json").write_text(json.dumps(value, sort_keys=True, separators=(",", ":")) + "\n", encoding="utf-8")
    elif op == "verify":
        recorded = json.loads((root / "manifest.json").read_text(encoding="utf-8"))
        if recorded != manifest(root, root / "environment.env", sys.argv[4]) or (root / "environment.env").read_bytes() != pathlib.Path(sys.argv[3]).read_bytes():
            fail("manifest or deployment environment differs")
    elif op == "archive":
        with tarfile.open(fileobj=sys.stdout.buffer, mode="w|") as archive:
            for path in sorted(root.rglob("*")):
                relative = path.relative_to(root).as_posix()
                info = archive.gettarinfo(str(path), arcname=relative)
                if not (info.isdir() or info.isfile()):
                    fail("unsafe archive member")
                if info.isfile():
                    with path.open("rb") as stream:
                        archive.addfile(info, stream)
                else:
                    archive.addfile(info)
    elif op == "extract":
        seen = set()
        directories = []
        with tarfile.open(fileobj=sys.stdin.buffer, mode="r|") as archive:
            for item in archive:
                name = item.name
                if name in seen or name.startswith("/") or any(part in ("", ".", "..") for part in name.split("/")):
                    fail("unsafe archive name")
                seen.add(name)
                if not (name in ("data", "secrets", "environment.env", "manifest.json") or name.startswith(("data/", "secrets/"))):
                    fail("unexpected archive member")
                target = root / name
                if item.isdir():
                    target.mkdir(mode=0o700)
                    directories.append((target, item.uid, item.gid, item.mode))
                elif item.isfile() and item.size <= 1 << 40 and target.parent.is_dir():
                    with target.open("xb") as output:
                        source = archive.extractfile(item)
                        remaining = item.size
                        while remaining:
                            data = source.read(min(1 << 20, remaining))
                            if not data:
                                fail("truncated archive member")
                            output.write(data)
                            remaining -= len(data)
                    if name.startswith(("data/", "secrets/")) and (item.uid != 65532 or item.gid != 65532 or item.mode & 0o777 not in (0o400, 0o600)):
                        fail("unsafe archive file metadata")
                    os.chown(target, item.uid, item.gid)
                    os.chmod(target, item.mode & 0o777)
                else:
                    fail("unsafe archive type")
        if {"data", "secrets", "environment.env", "manifest.json"} - seen:
            fail("incomplete archive")
        for target, uid, gid, mode in reversed(directories):
            if uid != 65532 or gid != 65532 or mode & 0o777 != 0o700:
                fail("unsafe archive directory metadata")
            os.chown(target, uid, gid)
            os.chmod(target, 0o700)
    else:
        fail("unknown operation")


if __name__ == "__main__":
    main()
