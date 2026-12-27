"""Create the five application keys for a new fixed-directory installation."""
import os
from pathlib import Path
import pwd
import secrets
import stat


def create_keys(directory):
    info = directory.lstat()
    if (not stat.S_ISDIR(info.st_mode) or directory.resolve() != directory
            or info.st_uid != os.geteuid() or info.st_gid != os.getegid()
            or stat.S_IMODE(info.st_mode) != 0o700):
        raise SystemExit('Expected a real, service-owned directory with mode 0700')
    paths = [directory / (name + '.key') for name in ('session', 'token', 'audit', 'csrf', 'share')]
    if any(os.path.lexists(path) for path in paths):
        raise SystemExit('Existing key path found. Stop and check the installation; no keys replaced.')
    for path in paths:
        with os.fdopen(os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o400), 'wb') as stream:
            stream.write(secrets.token_urlsafe(32).encode('ascii'))


if __name__ == '__main__':
    if os.geteuid() == 0 or pwd.getpwuid(os.geteuid()).pw_name != 'gfp':
        raise SystemExit('Run as the gfp service account, not as root')
    create_keys(Path('/etc/go-file-platform/secrets'))
    print('Created five application keys')
