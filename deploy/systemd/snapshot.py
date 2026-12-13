#!/usr/bin/env python3
"""Offline SQLite/MySQL snapshots for the documented systemd/Compose layouts (Linux/root)."""
import argparse
import fcntl
import hashlib
import json
import os
from pathlib import Path
import pwd
import re
import shutil
import stat
import subprocess
import tarfile
import tempfile


def require(condition, message):
    if not condition:
        raise ValueError(message)


def run(*args, **kwargs):
    result = subprocess.run(args, stdout=kwargs.pop('stdout', subprocess.PIPE), stderr=subprocess.PIPE, **kwargs)
    # Only expose the application's fixed startup stage, never arbitrary output.
    detail = result.stderr.decode('utf8', 'replace').strip()
    stages = re.findall(r'^startup: [A-Za-z ]+ failed$', detail, re.M)
    safe_detail = stages[-1] if stages else ''
    require(result.returncode == 0, f'{args[0]} failed (exit {result.returncode}) {safe_detail}'.rstrip())
    return result.stdout


def digest(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def root_path(path, private=False):
    require(path.is_absolute() and path.resolve() == path, 'canonical absolute path required')
    for parent in path.parents:
        info = parent.stat()
        require(info.st_uid == 0 and info.st_gid == 0 and info.st_mode & 0o022 == 0,
                'path ancestors must be root-owned and not group/other writable')
    if path.exists():
        info = path.lstat()
        require(stat.S_ISREG(info.st_mode) and info.st_nlink == 1 and info.st_uid == 0,
                'root-owned single-link regular file required')
        require(info.st_mode & (0o077 if private else 0o022) == 0, 'unsafe file permissions')


def durable_json(path, value):
    fd, name = tempfile.mkstemp(prefix=path.name + '.', dir=path.parent)
    temp = Path(name)
    try:
        with os.fdopen(fd, 'w', encoding='utf8') as stream:
            json.dump(value, stream, sort_keys=True)
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temp, path)
        sync_dir(path.parent)
    finally:
        temp.unlink(missing_ok=True)


def sync_dir(path):
    fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def compose_identity(text, name, account):
    # Manual starts use deployment.env; snapshots must address the same bind mounts and account.
    for key, value in (('GFP_INSTANCE', name), ('GFP_UID', account.pw_uid), ('GFP_GID', account.pw_gid)):
        require(re.findall(rf'^{key}=(.*)$', text, re.M) == [str(value)], f'{key} does not match this installation')
    images = re.findall(r'^APP_IMAGE=(.*)$', text, re.M)
    require(len(images) == 1 and re.fullmatch(r'[^\s$]+@sha256:[0-9a-f]{64}', images[0]), 'immutable app image required')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--instance', default='go-file-platform', help='fixed layout basename')
    parser.add_argument('--user', default='gfp', help='existing service account')
    parser.add_argument('--database', choices=('sqlite', 'mysql'), default='sqlite')
    parser.add_argument('--deployment', choices=('systemd', 'compose'), default='systemd')
    commands = parser.add_subparsers(dest='action', required=True)
    backup = commands.add_parser('backup')
    backup.add_argument('--recipient', required=True)
    backup.add_argument('--output', type=Path, required=True)
    restore = commands.add_parser('restore')
    restore.add_argument('--identity', type=Path, required=True)
    restore.add_argument('--archive', type=Path, required=True)
    for command in (restore, commands.add_parser('finalize')):
        command.add_argument('--admin', required=True)
        command.add_argument('--password-file', type=Path, required=True)
    args = parser.parse_args()
    require(os.geteuid() == 0, 'root required')
    require(hasattr(tarfile, 'data_filter'), 'Python tarfile.data_filter required; install current Python security updates')
    require(re.fullmatch(r'[a-z][a-z0-9-]{2,48}', args.instance), 'invalid instance')
    require(re.fullmatch(r'[a-z][a-z0-9-]{0,48}', args.user), 'invalid service user')
    account = pwd.getpwnam(args.user)
    require(account.pw_uid != 0, 'non-root service user required')
    os.umask(0o077)
    name = args.instance
    unit = Path('/etc/systemd/system') / (name + '.service')
    marker = Path('/etc') / (name + '.restore-pending')
    roots = {'config': Path('/etc') / name, 'data': Path('/var/lib') / name,
             'bin': Path('/usr/local/lib') / name}
    config = roots['config'] / 'config.yaml'
    binary = roots['bin'] / 'gfp'
    mysql = args.database == 'mysql'
    compose = args.deployment == 'compose'
    if args.action != 'backup':
        # Check before copying data or letting Compose create a missing bind source.
        password = args.password_file
        require(password.is_absolute() and password.resolve() == password and password.is_file(),
                'existing canonical recovery password file required')
        require(not any(password.is_relative_to(root) for root in roots.values()),
                'recovery password file must be outside installation')
        info = password.stat()
        require(info.st_uid == account.pw_uid and stat.S_IMODE(info.st_mode) == 0o400,
                'recovery password file must be service-owned and mode 0400')
    if not mysql:
        if compose:
            require(not os.path.lexists(unit) and not os.path.lexists(marker), 'conflicting systemd SQLite installation or pending operation')
        else:
            require(not os.path.lexists(roots['config'] / 'deployment.env'), 'use --deployment compose for Compose SQLite')
    state_dir = Path('/etc') / (name + '-state')
    if mysql:
        require(account.pw_uid != 999 and account.pw_gid != 999, 'service account must not use MySQL uid/gid 999')
    if mysql or compose:
        require(not state_dir.is_symlink(), 'unsafe state directory')
        if not state_dir.exists():
            state_dir.mkdir(mode=0o755)
            state_dir.chmod(0o755)
        info = state_dir.stat()
        require(info.st_uid == 0 and info.st_gid == 0 and stat.S_IMODE(info.st_mode) == 0o755,
                'state directory must be root:root 0755 so the service can check the fence')
        root_path(state_dir / 'pending')
        marker = state_dir / 'pending'
    # One lock for every snapshot operation. The unit separately blocks starts
    # while restore is incomplete; root must not launch the binary by hand.
    lock_path = Path('/run') / (name + '-snapshot.lock')
    root_path(lock_path)
    with lock_path.open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        if not compose:
            root_path(unit)
        root_path(marker)
        expected = (Path(__file__).with_name('gfp.service').read_text()
                    .replace('User=gfp', 'User=' + args.user).replace('Group=gfp', 'Group=' + args.user)
                    .replace('go-file-platform', name))
        if mysql or compose:
            expected = expected.replace('/etc/' + name + '.restore-pending', str(marker))
        # Old MySQL archives record the original unit. Never install it from a backup.
        archived_unit = expected
        if mysql and not compose:
            expected = expected.replace('ExecStartPre=/usr/bin/test ! -e ',
                                        f'ExecStartPre=/usr/bin/test -x {state_dir}\nExecStartPre=/usr/bin/test ! -e ')
        if not compose:
            require(unit.read_text() == expected, 'unit differs from supported template; migrate it explicitly first')
            require(run('systemctl', 'show', unit.name, '-p', 'FragmentPath', '--value').decode().strip() == str(unit), 'unexpected loaded unit')
            require(not run('systemctl', 'show', unit.name, '-p', 'DropInPaths', '--value').strip(), 'unit drop-ins are unsupported')

        def docker(*command, **kwargs):
            return run('docker', '--host', 'unix:///var/run/docker.sock', *command, **kwargs)

        def dc(*command):
            root_path(roots['config'] / 'deployment.env', private=True)
            compose_identity((roots['config'] / 'deployment.env').read_text(), name, account)
            # The root-owned env file, not the caller's shell, selects images/ports.
            environment = {key: value for key, value in os.environ.items()
                           if key not in ('APP_IMAGE', 'MYSQL_IMAGE', 'MYSQL_PORT')
                           and not key.startswith(('COMPOSE_', 'DOCKER_'))}
            return docker('compose', '--project-name', name, '--env-file', str(roots['config'] / 'deployment.env'),
                          '-f', str(Path(__file__).with_name(f'compose.{args.database}.yml')), *command,
                          env={**environment, 'GFP_INSTANCE': name, 'GFP_UID': str(account.pw_uid), 'GFP_GID': str(account.pw_gid)})

        def mysql_command(client, *command, **kwargs):
            container = json.loads(docker('inspect', name + '-mysql-1'))[0]
            require(container['State']['Running'], 'MySQL container unavailable')
            image = container['Config']['Image']
            require(image.endswith('/mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6') or image == 'mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6', 'unexpected MySQL image')
            labels = container['Config']['Labels'] or {}
            require(labels.get('com.docker.compose.project') == name and labels.get('com.docker.compose.service') == 'mysql', 'MySQL project mismatch')
            require(any(mount['Destination'] == '/var/lib/mysql' and mount['Type'] == 'volume'
                        and mount.get('Name') == name + '_mysql_data' for mount in container['Mounts']), 'MySQL volume mismatch')
            if config.exists():
                require(f'  mysql_dsn_file: "{roots["config"]}/mysql.dsn"' in config.read_text(), 'unsupported MySQL DSN path')
                dsn = re.fullmatch(r'gfp_app:[A-Za-z0-9_-]+@tcp\(127\.0\.0\.1:([0-9]+)\)/gfp\?parseTime=true&tls=true&loc=UTC&multiStatements=false',
                                   (roots['config'] / 'mysql.dsn').read_text().strip())
                require(dsn is not None, 'unsupported MySQL DSN; use the fixed TLS loopback profile')
                require(container['HostConfig']['PortBindings'].get('3306/tcp') == [{'HostIp': '127.0.0.1', 'HostPort': dsn[1]}], 'MySQL listener does not match application DSN')
            return docker('exec', '-i', name + '-mysql-1', client, '--defaults-extra-file=/run/gfp/root.cnf', *command, **kwargs)

        def app(*command):
            if compose:
                mount = ('--volume', str(args.password_file) + ':' + str(args.password_file) + ':ro') if command[0] == 'operator' else ()
                return dc('run', '--rm', '--no-deps', '-T', *mount, '--entrypoint', '/go-file', 'app', *command)
            return run('runuser', '-u', args.user, '--', str(binary), *command)

        def stop():
            if compose:
                dc('stop', 'app')
                require(not dc('ps', '--status', 'running', '-q', 'app').strip(), 'app still running')
                return
            run('systemctl', 'stop', unit.name)
            require(run('systemctl', 'show', unit.name, '-p', 'ActiveState', '--value').strip() == b'inactive', 'service not stopped')
            require(run('systemctl', 'show', unit.name, '-p', 'MainPID', '--value').strip() == b'0', 'service process remains')

        def validate_layout():
            root_path(config)
            root_path(binary)
            text = config.read_text()
            require(re.search(r'^  dialect: ' + args.database + r'\s*$', text, re.M), 'database profile mismatch')
            if not mysql:
                require(f'  sqlite_path: "{roots["data"]}/gfp.sqlite"' in text, 'unsupported SQLite path')
            require(f'  intake_root: "{roots["data"]}/intake"' in text, 'unsupported intake path')
            # No credentials or TLS assets may live outside the backed-up tree.
            for line in text.splitlines():
                if re.match(r'\s+\w+_file:', line):
                    match = re.fullmatch(r'\s+\w+_file: "([^"\n]+)"', line)
                    require(match and Path(match[1]).is_relative_to(roots['config']), 'external file reference unsupported')
            if mysql and not compose:
                root_path(roots['config'] / 'deployment.env', private=True)
                env_text = (roots['config'] / 'deployment.env').read_text()
                require(re.search(r'^APP_IMAGE=[^\s]+@sha256:[0-9a-f]{64}$', env_text, re.M), 'immutable app image required')
            app('config', 'validate', '--config', str(config))
            if mysql:
                require(mysql_command('mysql', '-NBe', "SELECT CONCAT(SUBSTRING_INDEX(VERSION(),'.',2),'|',@@event_scheduler)").strip() == b'8.4|DISABLED', 'MySQL 8.4 with disabled scheduler required')

        def inventory():
            items = {}
            for category, root in roots.items():
                require(root.is_dir() and root.resolve() == root, 'unsafe installation directory')
                for path in [root, *sorted(root.rglob('*'))]:
                    info = path.lstat()
                    require(not path.is_symlink() and (path.is_dir() or path.is_file()), 'unsupported filesystem entry')
                    require(not any(key.startswith('system.posix_acl') for key in os.listxattr(path)), 'ACL unsupported')
                    allowed_ids = (0, account.pw_uid, 999) if mysql else (0, account.pw_uid)
                    allowed_groups = (0, account.pw_gid, 999) if mysql else (0, account.pw_gid)
                    require(info.st_uid in allowed_ids and info.st_gid in allowed_groups, 'unexpected owner')
                    mode = stat.S_IMODE(info.st_mode)
                    require(mode & 0o7022 == 0, 'unsafe mode')
                    key = category + '/' + path.relative_to(root).as_posix()
                    item = {'directory': path.is_dir(), 'mode': mode,
                            'user': 'root' if info.st_uid == 0 else 'mysql' if mysql and info.st_uid == 999 else 'service',
                            'group': 'root' if info.st_gid == 0 else 'mysql' if mysql and info.st_gid == 999 else 'service'}
                    if path.is_file():
                        require(info.st_nlink == 1, 'hard link unsupported')
                        item.update(size=info.st_size, sha256=digest(path))
                    items[key] = item
            return items

        def finalize():
            require(marker.exists(), 'no pending restore')
            state = json.loads(marker.read_text())
            require(state == {'phase': 'ready', 'instance': name, 'user': args.user}, 'restore copy incomplete; retain marker and investigate')
            stop()
            validate_layout()
            # The application's strict password-file reader enforces 0400 and
            # ownership; never accept the password itself as a CLI argument.
            app('operator', 'restore-rebind', args.admin, '--password-file', str(args.password_file), '--config', str(config))
            marker.unlink()
            sync_dir(marker.parent)
            print('PASS restore finalized; service remains stopped')

        if args.action == 'finalize':
            finalize()
            return
        backup_state = {'phase': 'backup', 'instance': name, 'user': args.user}
        if marker.exists():
            require(args.action == 'backup' and json.loads(marker.read_text()) == backup_state,
                    'operation pending: retry backup only for backup; finalize only for ready; preserve copying for investigation')
        if args.action == 'backup':
            root_path(args.output, private=True)
            require(not args.output.exists(), 'output already exists')
            require(not any(args.output.is_relative_to(path) for path in roots.values()), 'backup output must be outside installation')
            require(re.fullmatch(r'age1[0-9a-z]{58}', args.recipient), 'invalid age recipient')
            validate_layout()
            if not marker.exists():
                durable_json(marker, backup_state)
            stop()
            with tempfile.TemporaryDirectory(prefix=name + '-backup-', dir='/var/lib') as stage_name:
                stage = Path(stage_name)
                if not mysql:
                    run('runuser', '-u', args.user, '--', 'python3', '-I', '-c',
                        'import sqlite3,sys; db=sqlite3.connect("file:" + sys.argv[1] + "?mode=rw", uri=True); '
                        'assert db.execute("PRAGMA wal_checkpoint(TRUNCATE)").fetchone()[0] == 0; '
                        'assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",); db.close()',
                        str(roots['data'] / 'gfp.sqlite'))
                    require(not any((roots['data'] / ('gfp.sqlite' + suffix)).exists() for suffix in ('-wal', '-shm')), 'SQLite sidecars remain')
                app('doctor', '--config', str(config))
                if mysql:
                    # Single writer app is fenced and stopped. Dump only the
                    # application schema; accounts/guard are independently bootstrapped.
                    with (stage / 'mysql.sql').open('xb') as outgoing:
                        mysql_command('mysqldump', '--single-transaction', '--hex-blob', '--set-gtid-purged=OFF', '--no-tablespaces', 'gfp', stdout=outgoing)
                items = inventory()
                manifest = {'schema': 1, 'instance': name, 'user': args.user, 'unit': expected, 'files': items,
                            'database': args.database, 'deployment': args.deployment}
                if mysql:
                    manifest['mysql_sha256'] = digest(stage / 'mysql.sql')
                (stage / 'manifest.json').write_text(json.dumps(manifest, sort_keys=True))
                plain = stage / 'snapshot.tar'
                with tarfile.open(plain, 'w') as archive:
                    archive.add(stage / 'manifest.json', arcname='manifest.json')
                    if mysql:
                        archive.add(stage / 'mysql.sql', arcname='mysql.sql')
                    for category, root in roots.items():
                        archive.add(root, arcname=category)
                require(inventory() == items, 'installation changed during backup')
                partial = args.output.with_name(args.output.name + '.partial')
                require(not partial.exists() and not partial.is_symlink(), 'partial output already exists; preserve and inspect it')
                created_partial = False
                try:
                    with plain.open('rb') as incoming, partial.open('xb') as outgoing:
                        created_partial = True
                        process = subprocess.run(['age', '-r', args.recipient], stdin=incoming, stdout=outgoing, stderr=subprocess.PIPE)
                        require(process.returncode == 0, 'age encryption failed')
                        outgoing.flush()
                        os.fsync(outgoing.fileno())
                    os.link(partial, args.output)
                    sync_dir(args.output.parent)
                finally:
                    if created_partial and partial.exists():
                        partial.unlink()
            marker.unlink()
            sync_dir(marker.parent)
            print('PASS encrypted backup; service remains stopped')
            return
        root_path(args.identity, private=True)
        root_path(args.archive, private=True)
        require(all(not path.exists() and not path.is_symlink() for path in roots.values()), 'restore requires absent config/data/bin directories')
        with tempfile.TemporaryDirectory(prefix=name + '-restore-', dir='/var/lib') as stage_name:
            stage = Path(stage_name)
            plain = stage / 'snapshot.tar'
            with plain.open('xb') as outgoing:
                process = subprocess.run(['age', '-d', '-i', str(args.identity), str(args.archive)], stdout=outgoing, stderr=subprocess.PIPE)
                require(process.returncode == 0, 'age decryption failed')
            extracted = stage / 'extracted'
            extracted.mkdir()
            with tarfile.open(plain) as archive:
                seen = set()
                for member in archive:
                    path = Path(member.name)
                    require(not path.is_absolute() and '..' not in path.parts and member.name not in seen, 'unsafe/duplicate archive member')
                    require(member.name == path.as_posix(), 'noncanonical archive member')
                    require(member.isdir() or member.isfile(), 'archive links/devices unsupported')
                    require(path.parts and path.parts[0] in (*roots, 'manifest.json', *(['mysql.sql'] if mysql else [])), 'unexpected archive path')
                    require(path.parts[0] != 'manifest.json' or member.name == 'manifest.json' and member.isfile(), 'invalid manifest member')
                    require(path.parts[0] != 'mysql.sql' or member.name == 'mysql.sql' and member.isfile(), 'invalid database member')
                    seen.add(member.name)
                    archive.extract(member, extracted, filter='data')
            manifest = json.loads((extracted / 'manifest.json').read_text())
            require(manifest['schema'] == 1 and manifest['instance'] == name and manifest['user'] == args.user and manifest['unit'] in (expected, archived_unit), 'manifest deployment mismatch')
            require(manifest['database'] == args.database and manifest['deployment'] == args.deployment, 'snapshot profile mismatch')
            if mysql:
                require(digest(extracted / 'mysql.sql') == manifest['mysql_sha256'], 'database hash mismatch')
                require(mysql_command('mysql', '-NBe', "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='gfp'").strip() == b'0', 'restore requires empty application schema')
            actual = set()
            for category in roots:
                base = extracted / category
                require(base.is_dir(), 'archive directory missing')
                for path in [base, *sorted(base.rglob('*'))]:
                    key = category + '/' + path.relative_to(base).as_posix()
                    actual.add(key)
                    item = manifest['files'][key]
                    require(item['directory'] == path.is_dir(), 'archive type mismatch')
                    owner_types = ('root', 'service', 'mysql') if mysql else ('root', 'service')
                    require(item['user'] in owner_types and item['group'] in owner_types, 'archive owner invalid')
                    require(isinstance(item['mode'], int) and 0 <= item['mode'] <= 0o777 and item['mode'] & 0o022 == 0, 'archive mode invalid')
                    if path.is_file():
                        require(path.stat().st_size == item['size'] and digest(path) == item['sha256'], 'archive hash mismatch')
            require(actual == set(manifest['files']), 'manifest file set mismatch')
            durable_json(marker, {'phase': 'copying', 'instance': name, 'user': args.user})
            if not compose:
                stop()
            else:
                # Before configuration exists, Compose cannot be evaluated.
                require(not docker('ps', '-q', '--filter', 'label=com.docker.compose.project=' + name,
                                   '--filter', 'label=com.docker.compose.service=app').strip(), 'app remains running')
            for category, destination in roots.items():
                shutil.copytree(extracted / category, destination)
                for path in [destination, *destination.rglob('*')]:
                    item = manifest['files'][category + '/' + path.relative_to(destination).as_posix()]
                    os.chown(path, {'root': 0, 'service': account.pw_uid, 'mysql': 999}[item['user']], {'root': 0, 'service': account.pw_gid, 'mysql': 999}[item['group']])
                    path.chmod(item['mode'])
            if mysql:
                with (extracted / 'mysql.sql').open('rb') as incoming:
                    mysql_command('mysql', '--binary-mode', 'gfp', stdin=incoming)
            # Persist copied files before allowing finalization after interruption.
            os.sync()
            durable_json(marker, {'phase': 'ready', 'instance': name, 'user': args.user})
            finalize()


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError, KeyError, tarfile.TarError) as error:
        # No subprocess output: credential-bearing HTTP URLs must stay private.
        raise SystemExit('native snapshot failed: ' + str(error))
