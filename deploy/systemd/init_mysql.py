"""Provision credentials and a private database CA for a new fixed-directory instance."""
import os
from pathlib import Path
import pwd
import secrets
import stat
import subprocess


def provision(root, account, ca_dir):
    mysql = root / 'mysql'
    for path in (root, mysql, ca_dir.parent):
        info = path.lstat()
        if (path.resolve() != path or not stat.S_ISDIR(info.st_mode) or info.st_uid != 0
                or info.st_gid != 0 or info.st_mode & 0o022
                or any(x.startswith('system.posix_acl') for x in os.listxattr(path))):
            raise SystemExit('Unsafe directory: ' + str(path))
    if account.pw_uid in (0, 999) or account.pw_gid in (0, 999):
        raise SystemExit('Dedicated application account required')
    if os.path.lexists(root / 'mysql.dsn') or os.path.lexists(ca_dir) or any(
            p.name not in ('server.cnf', 'startup.sql') for p in mysql.iterdir()):
        raise SystemExit('Existing MySQL files found. No files replaced.')
    sql = Path(__file__).resolve().parents[1] / 'mysql'
    guard = (sql / 'startup/10-gfp-guard.sql').read_text()
    grants = (sql / 'init/10-gfp-app.sql').read_text()
    os.umask(0o077)
    ca_dir.mkdir(mode=0o700)

    def openssl(*args):
        subprocess.run(['/usr/bin/openssl', *args], cwd=ca_dir, check=True)

    openssl('req', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:P-256', '-nodes', '-x509',
            '-days', '3650', '-subj', '/CN=GFP MySQL CA', '-addext', 'basicConstraints=critical,CA:TRUE',
            '-addext', 'keyUsage=critical,keyCertSign,cRLSign', '-keyout', 'ca.key', '-out', 'ca.pem')
    openssl('req', '-newkey', 'rsa:2048', '-nodes', '-subj', '/CN=localhost',
            '-addext', 'subjectAltName=IP:127.0.0.1', '-addext', 'extendedKeyUsage=serverAuth',
            '-keyout', 'server-key.pem', '-out', 'server.csr')
    openssl('x509', '-req', '-in', 'server.csr', '-CA', 'ca.pem', '-CAkey', 'ca.key',
            '-copy_extensions', 'copy', '-days', '365', '-out', 'server-cert.pem')
    openssl('verify', '-trusted', 'ca.pem', '-purpose', 'sslserver', '-verify_ip', '127.0.0.1', 'server-cert.pem')
    root_secret, app_secret = secrets.token_hex(32), secrets.token_hex(32)
    files = {
        mysql / 'root-password': root_secret,
        mysql / 'root.cnf': '[client]\nuser=root\npassword='+root_secret+'\nprotocol=socket\n',
        root / 'mysql.dsn': 'gfp_app:'+app_secret+'@tcp(127.0.0.1:33307)/gfp?parseTime=true&tls=true&loc=UTC&multiStatements=false',
        mysql / 'bootstrap.sql': 'CREATE DATABASE gfp CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;\n'
            +"CREATE USER 'gfp_app'@'%' IDENTIFIED BY '"+app_secret+"' REQUIRE SSL;\n" + guard + grants,
    }
    for name in ('ca.pem', 'server-cert.pem', 'server-key.pem'):
        files[mysql / name] = (ca_dir / name).read_text()
    for path, text in files.items():
        with path.open('x') as stream:
            stream.write(text)
        path.chmod(0o444 if path.name == 'ca.pem' else 0o400)
        if path.name in ('server-cert.pem', 'server-key.pem'):
            os.chown(path, 999, 999)
        elif path.name == 'mysql.dsn':
            os.chown(path, account.pw_uid, account.pw_gid)
    (ca_dir / 'server-key.pem').unlink()
    print('MySQL credentials prepared. Store the CA directory offline:', ca_dir)


if __name__ == '__main__':
    if os.geteuid() != 0:
        raise SystemExit('Run as root on a new installation only')
    provision(Path('/etc/go-file-platform'), pwd.getpwnam('gfp'), Path('/var/backups/gfp/mysql-ca'))
