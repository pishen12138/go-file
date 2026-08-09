# Production deployment

This directory defines one production topology: Caddy terminates public HTTPS,
one application process serves only Caddy, and pinned Oracle MySQL 8.4 stores
authoritative SQL state over a dedicated private TLS connection.

Only Caddy publishes host ports (`80/tcp`, `443/tcp`, and `443/udp`). The app
and MySQL have no published ports. Caddy has the fixed proxy address
`172.30.10.2`; the app trusts exactly `172.30.10.2/32`. MySQL is fixed at
`172.30.20.3`, matching both `DNS:mysql` and `IP:172.30.20.3` in its server
certificate. Change the three subnets only as a reviewed, coordinated change to
the Compose file, app proxy CIDR, MySQL bind address, health checks, and renewed
certificate SANs.

The Compose stack is intentionally single-replica. Do not scale `app`: its
exclusive database and intake leases, local rate limits, fixed IP, and volume
ownership require one process. The fixed address also makes accidental scaling
fail rather than silently weakening the proxy trust boundary.

## Prerequisites

- A Linux Docker host with Docker Engine and Docker Compose 5 or newer. Restore
  uses the Compose `!reset` tag to remove every host-port binding from every
  service in the merged restore model, and the
  acceptance gate rejects earlier Compose releases.
- Bash 4 or newer, GNU coreutils (including `realpath`, `stat`, `sha256sum`,
  `timeout`, and file-argument `sync`), GNU `find`, GNU `sed`, GNU `grep`, GNU
  `tar`, and util-linux `flock`/`namei`. The restore examples also use `awk`,
  `python3`, `mktemp`, and `gpgv` from GnuPG. The backup fails before stopping a
  service if its required implementations or backup-directory sync are
  unavailable.
- Public DNS for the exact `GFP_ORIGIN` host resolving to this host.
- Inbound TCP 80/443 and UDP 443; outbound HTTPS/DNS for Caddy ACME.
- No overlap between `172.30.10.0/28`, `172.30.20.0/28`, `172.30.30.0/28`, and host/VPN networks.
- An application image produced from the repository's existing `build/go-file` build-artifact flow and pushed under an immutable digest.
- OpenSSL 1.1.1 or newer. PowerShell 5.1 works for provisioning on Windows; PowerShell 7 is required to run the same script directly on Linux.

Run every Compose command below from `deploy`. Copy `.env.example` to `.env`,
replace the application placeholder, and review every value. `APP_IMAGE` and
`CADDY_IMAGE` are mandatory and must match this form:

```text
repository:informational-tag@sha256:64-lowercase-hex-digits
```

Compose has no floating image fallback. Confirm each digest through the trusted
registry and release process before deployment. `.env` contains paths and
deployment identity rather than passwords, but keep it operator-owned and do
not commit it. Paths in `.env` must be absolute, canonical, unquoted, free of
linked components, and preferably free of spaces; do not use `.`/`..` or a
trailing slash. `GFP_ORIGIN` must be an exact canonical HTTPS origin with a
lower-case host, standard port 443, and no path, query, fragment, or trailing
slash.

On the production Linux host, install the reviewed `deploy` directory under a
dedicated root-owned path such as `/opt/go-file-platform/deploy`. The selected
environment file, its directory, `BACKUP_DIR`, `SECRETS_DIR`, `MYSQL_TLS_DIR`,
and every ancestor to `/` must be root-owned and not group- or other-writable;
the three operator directories and `/etc/go-file-platform` should remain mode
`0700`. The deployment tree and protected operator files must contain no
symbolic or additional hard links, and every entry must be root-owned and not
group- or other-writable. For example, after reviewing the exact paths rather
than applying recursively to an unknown tree:

```sh
sudo chown -R root:root /opt/go-file-platform/deploy
sudo find /opt/go-file-platform/deploy -type d -exec chmod go-w -- {} +
sudo find /opt/go-file-platform/deploy -type f -exec chmod go-w -- {} +
sudo chown root:root /opt/go-file-platform/deploy/.env
sudo chmod 0600 /opt/go-file-platform/deploy/.env
sudo install -d -o root -g root -m 0700 /var/backups/go-file-platform
namei -l /opt/go-file-platform/deploy/.env
namei -l /etc/go-file-platform/secrets
namei -l /etc/go-file-platform/mysql-tls
namei -l /var/backups/go-file-platform
```

These ownership and mode checks prevent replacement by an unprivileged host
user; they are not a claim that a concurrently malicious root process can be
contained. Keep deployment, backup, and certificate-renewal administration in
the same trusted root boundary.

The MySQL image is repository-pinned in `compose.yml` to the Oracle MySQL 8.4
digest already used by this repository's live proof contract. Caddy access
logging is disabled by omission; Caddy still emits operational errors to its
container log. Its health check actively requests the exact origin's `/readyz`
through Caddy's local HTTPS listener; that endpoint checks both MySQL and intake
storage.

MySQL starts with `event_scheduler=DISABLED`, so a restored event cannot execute
before application verification. Its root-run `init_file` recreates the
repository-owned `gfp_guard.executable_objects_v1` procedure on every server
start, including starts with a non-empty or restored data volume, and resets the
direct `gfp_app@%` privileges to the reviewed set. The app authenticates that
procedure's definer, body, result schema, sentinel, and complete effective grant
inventory before migration or listening; any trigger, event, procedure,
function, role, object grant, grant option, or authority drift fails closed.
`SHOW_ROUTINE` is global but read-only and is used only to authenticate the
guard definition. The app does not receive `TRIGGER`, `EVENT`, or
`CREATE ROUTINE`.

## Provision Assets

Generated assets must be outside the worktree. The provisioning script refuses
paths inside it, refuses to overwrite existing directories, creates independent
43-character base64url values from 32 CSPRNG bytes, and creates a dedicated CA
plus a 397-day server certificate with `DNS:mysql` and `IP:172.30.20.3` SANs.
The CA private key is encrypted and is never mounted into a container.

On Windows PowerShell 5.1, use NTFS locations and a trusted OpenSSL installation:

```powershell
[void](New-Item -ItemType Directory -Path D:\gfp-operator)
powershell.exe -NoProfile -File .\deploy\scripts\Provision-OperatorAssets.ps1 `
  -SecretsDirectory D:\gfp-operator\secrets `
  -MySqlTlsDirectory D:\gfp-operator\mysql-tls
```

The script disables inherited ACLs and grants only the current operator and
Local System. Transfer the two directories to the Linux host over an
authenticated, encrypted channel. Do not deploy directly from a Windows/NTFS
bind mount: Linux containers may observe permissive synthetic modes, which the
application correctly rejects.

On Linux with PowerShell 7, run as root so numeric ownership is exact:

```sh
sudo install -d -o root -g root -m 0700 /etc/go-file-platform
sudo pwsh -NoProfile -File ./deploy/scripts/Provision-OperatorAssets.ps1 \
  -SecretsDirectory /etc/go-file-platform/secrets \
  -MySqlTlsDirectory /etc/go-file-platform/mysql-tls
```

If assets were generated or transferred by another process, enforce and inspect
these Linux properties before starting Compose. Do not blindly apply them to
unreviewed paths.

```sh
sudo chown root:root /etc/go-file-platform
sudo chmod 0700 /etc/go-file-platform
sudo chown root:root /etc/go-file-platform/secrets
sudo chmod 0700 /etc/go-file-platform/secrets
sudo chown 65532:65532 /etc/go-file-platform/secrets/{mysql_dsn,session_hmac_key,token_hmac_key,audit_hmac_key,csrf_hmac_key,share_hmac_key,bootstrap_secret}
sudo chmod 0400 /etc/go-file-platform/secrets/{mysql_dsn,session_hmac_key,token_hmac_key,audit_hmac_key,csrf_hmac_key,share_hmac_key,bootstrap_secret}
sudo chown root:root /etc/go-file-platform/secrets/{mysql_root_password,mysql_app_password,mysql_ca_key_password,mysql_health.cnf}
sudo chmod 0400 /etc/go-file-platform/secrets/{mysql_root_password,mysql_app_password,mysql_ca_key_password,mysql_health.cnf}

sudo chown root:root /etc/go-file-platform/mysql-tls
sudo chmod 0700 /etc/go-file-platform/mysql-tls
sudo chown root:root /etc/go-file-platform/mysql-tls/{ca.pem,server-cert.pem}
sudo chmod 0444 /etc/go-file-platform/mysql-tls/{ca.pem,server-cert.pem}
sudo chown 999:999 /etc/go-file-platform/mysql-tls/server-key.pem
sudo chmod 0400 /etc/go-file-platform/mysql-tls/server-key.pem
sudo chown -R root:root /etc/go-file-platform/mysql-tls/private
sudo chmod 0700 /etc/go-file-platform/mysql-tls/private
sudo chmod 0400 /etc/go-file-platform/mysql-tls/private/ca-key.pem
sudo chmod 0600 /etc/go-file-platform/mysql-tls/private/ca.srl
```

The Oracle image currently uses numeric UID/GID `999` for MySQL. Verify that
identity against the pinned image before first use and whenever intentionally
changing the digest:

```sh
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
sudo docker --host unix:///var/run/docker.sock run --rm --entrypoint sh \
  mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6 \
  -c 'id mysql'
```

MySQL capability reduction remains an open hardening item. `compose.yml` does
not currently guess a `cap_drop`/`cap_add` set for the pinned Oracle image. A
candidate change must be established by an executable Linux probe against this
exact digest: initialize an empty volume, start an existing volume, load the
root-run `init_file`, read the bind-mounted TLS key as UID 999, become healthy,
accept an application TLS connection, complete dump/import and restart tests,
and stop cleanly. Start the probe from `cap_drop: [ALL]`, add only a capability
whose absence causes a reproduced required operation to fail, and retain the
probe transcript with the digest. Until that end-to-end probe passes, leaving
the official image's runtime capability behavior unchanged is safer than an
untested allowlist.

Verify the PKI without exposing a private key or password:

```sh
openssl verify -trusted /etc/go-file-platform/mysql-tls/ca.pem -no-CAfile -no-CApath -purpose sslserver -verify_hostname mysql /etc/go-file-platform/mysql-tls/server-cert.pem
openssl verify -trusted /etc/go-file-platform/mysql-tls/ca.pem -no-CAfile -no-CApath -purpose sslserver -verify_ip 172.30.20.3 /etc/go-file-platform/mysql-tls/server-cert.pem
openssl x509 -in /etc/go-file-platform/mysql-tls/server-cert.pem -noout -dates -fingerprint -sha256
```

The generated `mysql_dsn` is a single line and uses `tls=true`; the application
replaces the driver's generic TLS behavior with an isolated trust pool loaded
only from `/run/mysql-ca/ca.pem`. All application secrets use `*_FILE`, including
the share HMAC key. MySQL's health check uses a root-only defaults-extra-file
over the local socket, so neither the health-check command nor container
inspection exposes a password.

Store an authenticated, encrypted offline escrow of both operator directories.
A database/data backup is not restorable without the same HMAC keys. Treat the
DSN, passwords, HMAC keys, bootstrap secret, CA password, CA key, and backup
contents as secrets. Never print them, place them in shell history, pass them as
command arguments, or commit them.

## Validate And Start

Validate interpolation and the rendered model before every start:

```sh
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
sudo bash ./scripts/Compose-Local.sh ./.env config --quiet
sudo bash ./scripts/Compose-Local.sh ./.env pull
```

Inspect `Compose-Local.sh ... config` if making a reviewed configuration change.
The wrapper rejects inherited Docker selectors, pins the root-owned local Unix
socket and project name, and gives the selected environment file authority over
the caller's shell variables. It also takes the backup lock and then the MySQL
renewal lock around every state-changing command. Read-only `config`, `ps`, and
`logs` calls do not take those locks. Use `With-Deployment-Locks.sh` when several
commands or an interactive workflow must hold one uninterrupted lock interval;
do not wrap `Backup.sh`, restore scripts, or `Renew-MySQLTLS.sh`, which coordinate
their own locks.
The `app-data-init` one-shot service initializes only a completely empty
`app_data` volume, then verifies `/data` and `/data/intake` are mode `0700` and
owned by numeric UID/GID `65532`. It also accepts an already conforming volume
without changing its contents. Unexpected top-level entries, links, or a
non-empty volume with incorrect ownership or modes fail closed before `app`
starts. The same gate rejects mutable `APP_IMAGE` and `CADDY_IMAGE` values on
ordinary starts as well as bootstrap. Do not bypass this dependency with
`--no-deps` or replace it with recursive `chown`.

Compose does not roll back an already-running service merely because a later
`app-data-init` run fails. If `docker compose ... up --wait` fails while the
existing app container remains running, treat that exact container as
last-known-good: the requested deployment did not succeed, do not claim the
new configuration is active, and diagnose the failed gate before another
change. Do not automatically stop that serving container in an attempted
rollback. On a new stack, or whenever `app` must be created or recreated, the
failed dependency prevents that ordinary app from starting, which is the
intended fail-closed behavior.
The first application start must include the bootstrap override because a fresh
database has no administrator:

```sh
sudo bash ./scripts/With-Deployment-Locks.sh ./.env \
  pwsh -NoProfile -File "$(pwd -P)/scripts/Invoke-Bootstrap.ps1" \
  -EnvironmentFile "$(realpath -e -- ./.env)"
```

The script prompts for the initial username and password, reads the one-time
secret from its file, sends the JSON body over the configured HTTPS origin, and
never places a password or bootstrap value in process arguments. After HTTP 201
it recreates `app` from the base Compose file, verifies that the bootstrap mount
is absent, waits for active readiness, and only then removes `bootstrap_secret`
from the host.

If the script is interrupted after bootstrap succeeds, remove the bootstrap
mount before any other operation:

```sh
DEPLOY_TARGET=/absolute/path/to/the-installed-deployment
ENV_FILE=/absolute/path/to/the-selected-environment-file
sudo bash "$DEPLOY_TARGET/scripts/With-Deployment-Locks.sh" "$ENV_FILE" \
  pwsh -NoProfile -File "$DEPLOY_TARGET/scripts/Invoke-Bootstrap.ps1" \
  -EnvironmentFile "$ENV_FILE" -RecoverCompletedBootstrap
```

The recovery switch never calls `/bootstrap` or starts the bootstrap override.
It recreates the normal app, proves both the bootstrap mount and environment
entry are absent, waits for health, revalidates the secret path, and then removes
the file. Use it only when the original command reached HTTP 201. Never use
`compose.bootstrap.yml` manually after installation: startup
deliberately fails if an installed database receives a bootstrap secret.

For normal starts and upgrades:

```sh
sudo bash ./scripts/Compose-Local.sh ./.env up -d --wait
sudo bash ./scripts/Compose-Local.sh ./.env ps
```

Always recreate MySQL when deploying a reviewed change to `mysql.cnf` or
`mysql/startup/10-gfp-guard.sql`; a container restart is sufficient only when
the existing container already has those exact bind mounts:

```sh
sudo bash ./scripts/With-Deployment-Locks.sh ./.env bash -c '
  set -Eeuo pipefail
  bash ./scripts/Compose-Local.sh ./.env up -d --no-deps --force-recreate --wait mysql
  bash ./scripts/Compose-Local.sh ./.env up -d --wait
'
```

Use `sudo bash ./scripts/Compose-Local.sh ./.env logs mysql app caddy` for
operational errors. The app
redacts startup causes by design; correlate failures with file ownership/modes,
certificate verification, the exact origin, and MySQL health. Do not add a
direct app/MySQL port while debugging.

## Backup

Back up MySQL, app data, and both Caddy volumes as one matching set. The Linux
script uses no password argument. It leaves the captured MySQL container
running for a `--single-transaction` dump over its local socket and stops only
captured app/Caddy containers that were running. On every exit it starts only
those exact container IDs; it never runs `compose up`, recreates a container,
or deploys configuration that may have changed during the backup. A service
that was stopped before backup remains stopped. A partial stop failure is
tracked per container and cleanup still tries an idempotent exact-ID start for
every captured running container whose stop result is interrupted or ambiguous.
Publication requires all three captured running states to equal their
pre-backup states.

The script first takes the nonblocking host-wide lock
`/run/go-file-platform/backup.lock`, then takes
`MYSQL_TLS_DIR/private/renewal.lock`. The renewal PowerShell script takes only
the latter lock. This one-way order avoids deadlock and prevents the MySQL TLS
tree from rotating while it is archived. `/run/go-file-platform` must be a
root-owned mode `0700` local host directory; both lock files are root-owned mode
`0600`. On Linux, PowerShell 7's `FileStream` with `FileShare.None` and
util-linux `flock` must use compatible whole-file `flock` locks; the Linux
renewal script fails before changing TLS if a separate util-linux process does
not observe its PowerShell lock. Do not add another tool that takes the renewal
lock and then the backup lock, and do not run renewal tooling that ignores
`renewal.lock`. The runtime renewal lock is deliberately excluded from
`mysql-tls.tar`. Keep `/run/go-file-platform` and `MYSQL_TLS_DIR/private` on
host-local filesystems with working whole-file `flock`; NFS/CIFS locking modes
are not supported by this runbook.

Run the fail-fast backup as root from the installed deployment directory. It
accepts an optional environment-file path; the selected file's exact bytes are
archived as `environment.env` inside `deploy-config.tar`, even when the input is
not named `.env`:

```sh
sudo bash ./scripts/Backup.sh ./.env
```

`DOCKER_HOST` and `DOCKER_CONTEXT` must be absent. The script rejects either
inherited selector, ignores TLS endpoint variables, pins every CLI operation to
the root-owned local Unix socket `/var/run/docker.sock`, and verifies that the
daemon runs Linux containers. It never follows a socket link or uses a selected
Docker context.

Before any stop, the script captures full app, Caddy, and MySQL container IDs,
their immutable `.Config.Image` references, actual `.Image` IDs, and
`com.docker.compose.config-hash` labels. Each live label must equal the current
`docker compose config --hash '*'` result for that service. It also requires the
exact expected bind destination, canonical host source, and read-only state for
every app secret/CA bind, MySQL secret/TLS/config/init/startup bind, and the
Caddyfile. Each host file is SHA-256 compared with the bytes observed through
the captured container before a stop, with its same-set archive member, and
again through that exact container after recovery. This rejects stale
single-file bind mounts, including a certificate renewed on the host without a
MySQL/app recreation. Repeated `compose ps` checks also require each service to
remain bound to its original full container ID. Secret contents are never
printed.

The image references must equal the rendered/configured pins and each container
image ID must equal an explicit local `docker image inspect` result. Every
failed inspect aborts. `images.txt` manifest version 3 records the unambiguous
references, image IDs, service hashes, historical container IDs, pre-backup
running states, historical captured volume names, data-helper reference/ID, and
the complete deployment-tree digest. That digest commits every file and
directory below the installed deployment root by type, relative path, numeric
UID/GID, mode, file size, and file SHA-256. The selected environment file is
committed separately as `environment.env`, so its original deployment-tree
location is excluded from this digest. The script measures the tree only after
both locks are held, proves the archive has the same digest, and measures the
installed tree again immediately before publication. The deployment archive is
therefore the complete current tree, including all restore scripts and any
future reviewed assets, rather than a fixed file list. `bind-files.txt` records
destination-scoped SHA-256 values for the 17 captured bind files without
recording their contents.

If any step fails, cleanup attempts to restore the exact pre-backup running
state and leaves only the hidden `.partial` directory for diagnosis. A visible
timestamped directory exists only after every member, image identity, and
checksum succeeds, stopped services are restored, and each member plus the
partial directory is synchronized. Publication then renames the set and accepts
success only after `BACKUP_DIR` is synchronized; on a sync failure the script
attempts to move it back to the hidden partial name. Failure to synchronize is
fatal; storage used for `BACKUP_DIR`
must implement the GNU `sync FILE`/`fsync` semantics relied on by this sequence.
`SHA256SUMS` binds the SQL dump, app and Caddy volumes, operator assets, selected
environment/deployment configuration, image manifest, and bind-file manifest
as one set. Every installer or operator process that mutates the installed
deployment tree must first take an exclusive whole-file `flock` on
`/run/go-file-platform/backup.lock` and hold it until the update and its
durability steps finish. This is the same outer lock used by `Backup.sh`; do not
rely only on the backup's final drift check, and preserve the documented
backup-before-renewal lock order if an operation also touches MySQL TLS. Named
volume archives preserve numeric ownership, modes, bytes, and `user.*` extended
attributes, including the app's durable artifact marker.

`SIGKILL` and host power loss cannot execute a shell trap. If either occurs,
leave the hidden partial set untouched and use its checksummed-on-completion
predecessor or inspect its `images.txt` manually. Start only an exact recorded
app/Caddy container ID whose `*_was_running=true`, after rechecking its recorded
`.Config.Image` and `.Image`; never use broad `compose up` as crash cleanup.
Copy completed sets to authenticated encrypted storage, enforce retention, and
perform scheduled restore drills. Independently escrow the operator directories
with an authenticated encryption/KMS tool that prompts for credentials; do not
put an encryption password in argv or reuse a service password.

Caddy's `caddy_data` contains its ACME account and certificates; `caddy_config`
contains autosaved runtime configuration. Both are included by the script using
the same stopped-volume method.

## Restore

Restore only during an approved outage from one authenticated, encrypted backup
set. Do not combine an SQL dump, assets, TLS files, deployment archive, Caddy
volume, or `images.txt` from different sets. Take a fresh safety backup of any
surviving target before replacement.

The preferred procedure is a clean recovery host or clean Docker project with
no pre-existing operator paths or target volumes. That lets the selected
secrets initialize a fresh MySQL data volume, avoiding an unsafe attempt to mix
restored password files with users retained in an old MySQL system database.
If an existing target must be retained, restore to a separate host/project and
switch traffic only after verification; this runbook intentionally does not
provide an in-place shortcut that deletes the only surviving copy.

First select and verify the set from within its directory. The subshell fixes
the checksum working-directory requirement: names in `SHA256SUMS` are relative
to the set, not the caller's current directory. Requiring the exact member list
prevents a valid but incomplete checksum file from silently omitting a member.

```sh
sudo -i
set -Eeuo pipefail
export LC_ALL=C
test "$EUID" -eq 0
if [[ -n ${DOCKER_HOST+x} || -n ${DOCKER_CONTEXT+x} ]]; then
  printf '%s\n' 'DOCKER_HOST and DOCKER_CONTEXT must be unset' >&2
  exit 1
fi
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
DOCKER_BINARY=$(command -v docker)
test ! -L /var/run/docker.sock -a -S /var/run/docker.sock
test "$(stat -c '%u:%F' -- /var/run/docker.sock)" = '0:socket'
docker() {
  "$DOCKER_BINARY" --host unix:///var/run/docker.sock "$@"
}
test "$(docker info --format '{{.OSType}}')" = linux
unset APP_IMAGE CADDY_IMAGE GFP_ORIGIN SECRETS_DIR MYSQL_TLS_DIR BACKUP_DIR
SET=/var/backups/go-file-platform/SET
assert_secure_directory_path() {
  local current=$1 state uid mode type
  while :; do
    state=$(stat -Lc '%u:%a:%F' -- "$current")
    IFS=: read -r uid mode type <<< "$state"
    test "$uid" = 0 -a "$type" = directory
    (( (8#$mode & 0022) == 0 ))
    test "$current" = / && break
    current=$(dirname -- "$current")
  done
}
test "$(realpath -m -s -- "$SET")" = "$(realpath -e -- "$SET")"
test "$(stat -Lc '%u:%a:%F' -- "$SET")" = '0:700:directory'
assert_secure_directory_path "$SET"
expected_members='mysql.sql
app-data.tar
caddy-data.tar
caddy-config.tar
secrets.tar
mysql-tls.tar
deploy-config.tar
images.txt
bind-files.txt'
test ! -L "$SET/SHA256SUMS"
test "$(stat -c '%u:%a:%h:%F' -- "$SET/SHA256SUMS")" = '0:600:1:regular file'
actual_members=$(awk '{name=$2; sub(/^\*/, "", name); print name}' "$SET/SHA256SUMS")
test "$actual_members" = "$expected_members"
expected_set_files=$(printf '%s\nSHA256SUMS\n' "$expected_members" | sort)
actual_set_files=$(find "$SET" -mindepth 1 -maxdepth 1 -printf '%f\n' | sort)
test "$actual_set_files" = "$expected_set_files"
for member in $expected_set_files; do
  test ! -L "$SET/$member"
  test "$(stat -c '%u:%a:%h:%F' -- "$SET/$member")" = '0:600:1:regular file'
done
(cd -- "$SET" && sha256sum --strict -c SHA256SUMS)
for archive in app-data.tar caddy-data.tar caddy-config.tar secrets.tar mysql-tls.tar deploy-config.tar; do
  tar -tf "$SET/$archive" >/dev/null
done
```

Extract only to new root-owned staging directories before touching a target.
Inspect `tar -tvf` output as part of the recovery approval; checksums provide
integrity within the set, not authenticity by themselves.

```sh
STAGE=$(mktemp -d /root/gfp-restore.XXXXXXXX)
chmod 0700 "$STAGE"
install -d -o root -g root -m 0700 "$STAGE/deploy" "$STAGE/secrets" "$STAGE/mysql-tls"
tar --numeric-owner --same-owner -xpf "$SET/deploy-config.tar" -C "$STAGE/deploy"
tar --numeric-owner --same-owner -xpf "$SET/secrets.tar" -C "$STAGE/secrets"
tar --numeric-owner --same-owner -xpf "$SET/mysql-tls.tar" -C "$STAGE/mysql-tls"
test -f "$STAGE/deploy/environment.env" -a ! -L "$STAGE/deploy/environment.env"
test ! -e "$STAGE/mysql-tls/private/renewal.lock"
test -z "$(find "$STAGE/deploy" "$STAGE/secrets" "$STAGE/mysql-tls" \
  \( \( ! -type f ! -type d \) -o \( -type f -links +1 \) \) -print -quit)"
openssl verify -trusted "$STAGE/mysql-tls/ca.pem" -no-CAfile -no-CApath -purpose sslserver -verify_hostname mysql "$STAGE/mysql-tls/server-cert.pem"
openssl verify -trusted "$STAGE/mysql-tls/ca.pem" -no-CAfile -no-CApath -purpose sslserver -verify_ip 172.30.20.3 "$STAGE/mysql-tls/server-cert.pem"
cmp -s \
  <(openssl pkey -in "$STAGE/mysql-tls/server-key.pem" -pubout) \
  <(openssl x509 -in "$STAGE/mysql-tls/server-cert.pem" -pubkey -noout)
cmp -s \
  <(openssl pkey -in "$STAGE/mysql-tls/private/ca-key.pem" \
      -passin "file:$STAGE/secrets/mysql_ca_key_password" -pubout) \
  <(openssl x509 -in "$STAGE/mysql-tls/ca.pem" -pubkey -noout)
```

The last comparison is mandatory before any target replacement, volume
initialization, SQL import, or service start. It proves that the encrypted CA
private key is the key for the same-set `ca.pem` without printing either the key
or its password.

Enforce `images.txt` before deleting volume contents, importing SQL, replacing
operator assets, or opening traffic. The historical container IDs prove which
containers the backup captured; a clean recovery necessarily creates different
container IDs, so validate their format but do not pretend they can be reused.
The references and local image IDs must match exactly.

```sh
manifest_value() {
  local name=$1 count value
  count=$(grep -c "^${name}=" "$SET/images.txt" || true)
  if test "$count" -ne 1; then return 1; fi
  value=$(sed -n "s/^${name}=//p" "$SET/images.txt")
  if test -z "$value"; then return 1; fi
  printf '%s' "$value"
}
env_value() {
  local name=$1 count value
  count=$(grep -c "^${name}=" "$STAGE/deploy/environment.env" || true)
  if test "$count" -ne 1; then return 1; fi
  value=$(sed -n "s/^${name}=//p" "$STAGE/deploy/environment.env")
  if test -z "$value"; then return 1; fi
  printf '%s' "$value"
}
deployment_tree_digest() {
  local root=$1 excluded=${2:-} output digest path path_digest
  output=$(
    cd -- "$root"
    find . -mindepth 1 -printf '%p\0' | sort -z | while IFS= read -r -d '' path; do
      if [[ -n $excluded && $path = "./$excluded" ]]; then continue; fi
      if [[ -f $path && ! -L $path ]]; then
        printf 'file\0%s\0%s\0' "$path" "$(stat -Lc '%u:%g:%a:%s' -- "$path")"
        path_digest=$(sha256sum -- "$path")
        path_digest=${path_digest%% *}
        [[ $path_digest =~ ^[0-9a-f]{64}$ ]]
        printf '%s\0' "$path_digest"
      elif [[ -d $path && ! -L $path ]]; then
        printf 'directory\0%s\0%s\0' "$path" "$(stat -Lc '%u:%g:%a' -- "$path")"
      else
        exit 1
      fi
    done | sha256sum
  )
  digest=${output%% *}
  [[ $digest =~ ^[0-9a-f]{64}$ ]]
  printf '%s' "$digest"
}

test "$(wc -l < "$SET/images.txt")" -eq 22
test "$(manifest_value manifest_version)" = 3
DEPLOYMENT_TREE_DIGEST=$(manifest_value deployment_tree_digest)
[[ $DEPLOYMENT_TREE_DIGEST =~ ^[0-9a-f]{64}$ ]]
test "$(deployment_tree_digest "$STAGE/deploy" environment.env)" = "$DEPLOYMENT_TREE_DIGEST"
APP_REF=$(manifest_value app_image_ref)
CADDY_REF=$(manifest_value caddy_image_ref)
MYSQL_REF=$(manifest_value mysql_image_ref)
HELPER_REF=$(manifest_value data_helper_image_ref)
APP_ID=$(manifest_value app_image_id)
CADDY_ID=$(manifest_value caddy_image_id)
MYSQL_ID=$(manifest_value mysql_image_id)
HELPER_ID=$(manifest_value data_helper_image_id)
test "$APP_REF" = "$(env_value APP_IMAGE)"
test "$CADDY_REF" = "$(env_value CADDY_IMAGE)"
test "$MYSQL_REF" = 'mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6'
test "$HELPER_REF" = 'debian:bookworm-slim@sha256:63a496b5d3b99214b39f5ed70eb71a61e590a77979c79cbee4faf991f8c0783e'
for ref in "$APP_REF" "$CADDY_REF" "$MYSQL_REF" "$HELPER_REF"; do
  [[ $ref =~ ^[^[:space:]]+@sha256:[0-9a-f]{64}$ ]]
  docker pull "$ref"
done
for id in "$APP_ID" "$CADDY_ID" "$MYSQL_ID" "$HELPER_ID"; do
  [[ $id =~ ^sha256:[0-9a-f]{64}$ ]]
done
for service in app caddy mysql; do
  [[ $(manifest_value "${service}_container_id") =~ ^[0-9a-f]{64}$ ]]
  [[ $(manifest_value "${service}_config_hash") =~ ^[0-9a-f]{64}$ ]]
done
for service in app caddy; do
  [[ $(manifest_value "${service}_was_running") =~ ^(true|false)$ ]]
done
test "$(manifest_value mysql_was_running)" = true
for volume_name in app_data_volume caddy_data_volume caddy_config_volume; do
  [[ $(manifest_value "$volume_name") =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*$ ]]
done
test "$(docker image inspect --format '{{.Id}}' "$APP_REF")" = "$APP_ID"
test "$(docker image inspect --format '{{.Id}}' "$CADDY_REF")" = "$CADDY_ID"
test "$(docker image inspect --format '{{.Id}}' "$MYSQL_REF")" = "$MYSQL_ID"
test "$(docker image inspect --format '{{.Id}}' "$HELPER_REF")" = "$HELPER_ID"

compose_stage=(docker compose --project-name go-file-platform \
  --env-file "$STAGE/deploy/environment.env" -f "$STAGE/deploy/compose.yml")
"${compose_stage[@]}" config --quiet
CONFIGURED_IMAGES=$("${compose_stage[@]}" config --images | sort)
EXPECTED_IMAGES=$(printf '%s\n' "$APP_REF" "$CADDY_REF" "$MYSQL_REF" "$HELPER_REF" | sort)
test "$CONFIGURED_IMAGES" = "$EXPECTED_IMAGES"
test "$(wc -l < "$SET/bind-files.txt")" -eq 17
test -z "$(awk 'NF != 2 || $2 !~ /^sha256:[0-9a-f]{64}$/ { print; exit }' "$SET/bind-files.txt")"
```

The post-install `tar --compare` commands below compare every archived
deployment, secret, and TLS member without printing secret contents. For named
volumes, GNU tar `--compare` checks member bytes and ordinary file metadata but
does not promise an extended-attribute comparison. The mandatory
`operator restore-rebind` subsequently authenticates and repairs each retained
artifact's `user.go-file-artifact` marker before the app can listen. Because the
procedure starts from new staging and destination directories, an unexpected
extra member is rejected before staging and cannot be introduced by a
pre-existing destination. Do not replace an existing destination unless the
separate-host recovery and safety-backup decision has been approved.

```sh
DEPLOY_TARGET=/opt/go-file-platform/restore-deploy
SECRETS_DIR=$(env_value SECRETS_DIR)
MYSQL_TLS_DIR=$(env_value MYSQL_TLS_DIR)
BACKUP_DIR=$(env_value BACKUP_DIR)
canonical_new_path() {
  local path=$1 ancestor
  test "${path#/}" != "$path"
  test "$path" = "$(realpath -m -s -- "$path")"
  test ! -e "$path"
  ancestor=$(dirname -- "$path")
  while test ! -e "$ancestor"; do ancestor=$(dirname -- "$ancestor"); done
  test "$ancestor" = "$(realpath -e -- "$ancestor")"
}
for path in "$DEPLOY_TARGET" "$SECRETS_DIR" "$MYSQL_TLS_DIR"; do
  canonical_new_path "$path"
done
test "$BACKUP_DIR" = "$(realpath -m -s -- "$BACKUP_DIR")"
test "$BACKUP_DIR" = "$(realpath -e -- "$BACKUP_DIR")"
test "$SECRETS_DIR" != "$MYSQL_TLS_DIR"
test "$(dirname -- "$SECRETS_DIR")" = "$(dirname -- "$MYSQL_TLS_DIR")"
for first in "$DEPLOY_TARGET" "$SECRETS_DIR" "$MYSQL_TLS_DIR"; do
  for second in "$DEPLOY_TARGET" "$SECRETS_DIR" "$MYSQL_TLS_DIR" "$SET" "$STAGE" "$BACKUP_DIR"; do
    test "$first" = "$second" && continue
    case "$first/" in "$second/"*) exit 1 ;; esac
    case "$second/" in "$first/"*) exit 1 ;; esac
  done
done
DEPLOY_ROOT=$(dirname -- "$DEPLOY_TARGET")
OPERATOR_ROOT=$(dirname -- "$SECRETS_DIR")
test ! -e "$DEPLOY_ROOT" -a ! -e "$OPERATOR_ROOT"
assert_secure_directory_path "$(dirname -- "$DEPLOY_ROOT")"
assert_secure_directory_path "$(dirname -- "$OPERATOR_ROOT")"
assert_secure_directory_path "$BACKUP_DIR"

test ! -L /run/go-file-platform
install -d -o root -g root -m 0700 /run/go-file-platform
test "$(stat -Lc '%u:%a:%F' /run/go-file-platform)" = '0:700:directory'
exec 9>>/run/go-file-platform/backup.lock
chown root:root /run/go-file-platform/backup.lock
chmod 0600 /run/go-file-platform/backup.lock
flock -x 9
install -o root -g root -m 0600 /dev/null "$STAGE/mysql-tls/private/renewal.lock"
exec 8>>"$STAGE/mysql-tls/private/renewal.lock"
flock -x 8

install -d -o root -g root -m 0700 "$DEPLOY_ROOT" "$OPERATOR_ROOT"
test "$(stat -c '%d' "$STAGE/deploy")" = "$(stat -c '%d' "$DEPLOY_ROOT")"
test "$(stat -c '%d' "$STAGE/secrets")" = "$(stat -c '%d' "$OPERATOR_ROOT")"
test "$(stat -c '%d' "$STAGE/mysql-tls")" = "$(stat -c '%d' "$OPERATOR_ROOT")"
mv -- "$STAGE/deploy" "$DEPLOY_TARGET"
mv -- "$STAGE/secrets" "$SECRETS_DIR"
mv -- "$STAGE/mysql-tls" "$MYSQL_TLS_DIR"
test "$MYSQL_TLS_DIR/private/renewal.lock" -ef /proc/$$/fd/8
test "$(stat -c '%u:%F' "$DEPLOY_TARGET/environment.env")" = '0:regular file'
ENV_MODE=$(stat -c '%a' "$DEPLOY_TARGET/environment.env")
(( (8#$ENV_MODE & 0022) == 0 ))
tar --numeric-owner -C "$DEPLOY_TARGET" --compare -f "$SET/deploy-config.tar"
tar --numeric-owner -C "$SECRETS_DIR" --compare -f "$SET/secrets.tar"
tar --numeric-owner -C "$MYSQL_TLS_DIR" --compare -f "$SET/mysql-tls.tar"
find "$DEPLOY_TARGET" "$SECRETS_DIR" "$MYSQL_TLS_DIR" -type f -exec sync {} +
find "$DEPLOY_TARGET" "$SECRETS_DIR" "$MYSQL_TLS_DIR" -type d -exec sync {} +
sync "$DEPLOY_ROOT" "$OPERATOR_ROOT"
assert_secure_directory_path "$DEPLOY_TARGET"
assert_secure_directory_path "$SECRETS_DIR"
assert_secure_directory_path "$MYSQL_TLS_DIR"
assert_secure_directory_path "$BACKUP_DIR"
namei -l "$DEPLOY_TARGET/environment.env" "$SECRETS_DIR" "$MYSQL_TLS_DIR" "$BACKUP_DIR"
```

Keep scheduled backup and renewal jobs disabled for the whole restore. Use the
selected deployment and environment paths from this point onward. Create only
stopped helper/Caddy containers to obtain the exact target volume names, then
replace and compare all three file-state volumes before starting an app or
Caddy. The helper has no network, mounts no secrets, and retains only the
capabilities needed to clear and restore numeric ownership/modes.

```sh
ENV_FILE=$DEPLOY_TARGET/environment.env
COMPOSE_BASE=(docker compose --project-name go-file-platform --env-file "$ENV_FILE" -f "$DEPLOY_TARGET/compose.yml")
COMPOSE_RESTORE=("${COMPOSE_BASE[@]}" -f "$DEPLOY_TARGET/compose.restore.yml")
PROJECT_CONTAINERS=$(docker ps -aq --filter label=com.docker.compose.project=go-file-platform)
ALL_NETWORK_NAMES=$(docker network ls --format '{{.Name}}')
PROJECT_NETWORKS=$(docker network ls -q --filter label=com.docker.compose.project=go-file-platform)
ALL_VOLUME_NAMES=$(docker volume ls --format '{{.Name}}')
PROJECT_VOLUMES=$(docker volume ls -q --filter label=com.docker.compose.project=go-file-platform)
test -z "$PROJECT_CONTAINERS"
test -z "$(grep '^go-file-platform_' <<< "$ALL_NETWORK_NAMES" || true)"
test -z "$PROJECT_NETWORKS"
test -z "$(grep '^go-file-platform_' <<< "$ALL_VOLUME_NAMES" || true)"
test -z "$PROJECT_VOLUMES"
"${COMPOSE_RESTORE[@]}" config --quiet
COMPOSE_VERSION=$(docker compose version --short)
[[ $COMPOSE_VERSION =~ ^v?([0-9]+)\. ]]
(( BASH_REMATCH[1] >= 5 ))
"${COMPOSE_RESTORE[@]}" config --format json | python3 -c \
  'import json,sys; services=json.load(sys.stdin)["services"]; raise SystemExit(0 if all(service.get("ports") in (None, []) for service in services.values()) else 1)'
"${COMPOSE_RESTORE[@]}" create app-data-init
"${COMPOSE_RESTORE[@]}" create --no-deps caddy
INIT_CONTAINER=$("${COMPOSE_RESTORE[@]}" ps -aq app-data-init)
CADDY_CONTAINER=$("${COMPOSE_RESTORE[@]}" ps -aq caddy)
test -n "$INIT_CONTAINER" -a -n "$CADDY_CONTAINER"
test "$(docker inspect --format '{{.State.Running}}' "$INIT_CONTAINER")" = false
test "$(docker inspect --format '{{.State.Running}}' "$CADDY_CONTAINER")" = false
test "$(docker inspect --format '{{.Config.Image}}' "$INIT_CONTAINER")" = "$HELPER_REF"
test "$(docker inspect --format '{{.Image}}' "$INIT_CONTAINER")" = "$HELPER_ID"
test "$(docker inspect --format '{{.Config.Image}}' "$CADDY_CONTAINER")" = "$CADDY_REF"
test "$(docker inspect --format '{{.Image}}' "$CADDY_CONTAINER")" = "$CADDY_ID"

volume_for() {
  local container=$1 destination=$2 volume
  volume=$(docker inspect --format \
    "{{range .Mounts}}{{if eq .Destination \"${destination}\"}}{{println .Name}}{{end}}{{end}}" \
    "$container")
  [[ $volume =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*$ ]]
  printf '%s' "$volume"
}
wait_healthy() {
  local container=$1 attempt health
  for ((attempt = 0; attempt < 150; attempt++)); do
    health=$(docker inspect --format '{{.State.Health.Status}}' "$container" 2>/dev/null) || health=
    test "$health" = healthy && return 0
    sleep 2
  done
  return 1
}
APP_VOLUME=$(volume_for "$INIT_CONTAINER" /data)
CADDY_DATA_VOLUME=$(volume_for "$CADDY_CONTAINER" /data)
CADDY_CONFIG_VOLUME=$(volume_for "$CADDY_CONTAINER" /config)
test "$APP_VOLUME" != "$CADDY_DATA_VOLUME"
test "$APP_VOLUME" != "$CADDY_CONFIG_VOLUME"
test "$CADDY_DATA_VOLUME" != "$CADDY_CONFIG_VOLUME"

restore_volume() {
  local volume=$1 archive=$2
  docker run --rm -i --network none --read-only --user 0:0 --cap-drop ALL \
    --cap-add CHOWN --cap-add DAC_OVERRIDE --cap-add FOWNER \
    --security-opt no-new-privileges \
    --mount "type=volume,src=${volume},dst=/target,volume-nocopy" \
    --entrypoint /bin/sh "$HELPER_REF" \
    -c 'set -eu; find /target -mindepth 1 -exec rm -rf -- {} +; tar --numeric-owner --same-owner --xattrs --xattrs-include="user.*" -C /target -xpf -; find /target -type f -exec sync {} +; find /target -type d -exec sync {} +' \
    < "$SET/$archive"
  docker run --rm -i --network none --read-only --user 0:0 --cap-drop ALL \
    --cap-add DAC_READ_SEARCH --security-opt no-new-privileges \
    --mount "type=volume,src=${volume},dst=/target,readonly,volume-nocopy" \
    --entrypoint /bin/tar "$HELPER_REF" --numeric-owner --xattrs \
    --xattrs-include='user.*' --compare -C /target -f - \
    < "$SET/$archive"
}
restore_volume "$APP_VOLUME" app-data.tar
restore_volume "$CADDY_DATA_VOLUME" caddy-data.tar
restore_volume "$CADDY_CONFIG_VOLUME" caddy-config.tar
docker start -a "$INIT_CONTAINER"
test "$(docker inspect --format '{{.State.ExitCode}}' "$INIT_CONTAINER")" = 0
docker run --rm -i --network none --read-only --user 0:0 --cap-drop ALL \
  --cap-add DAC_READ_SEARCH --security-opt no-new-privileges \
  --mount "type=volume,src=${APP_VOLUME},dst=/target,readonly,volume-nocopy" \
  --entrypoint /bin/tar "$HELPER_REF" --numeric-owner --xattrs \
  --xattrs-include='user.*' --compare -C /target -f - \
  < "$SET/app-data.tar"
```

Now initialize a fresh MySQL volume with the restored same-set secrets/TLS,
import the same-set SQL, cleanly stop and synchronize that exact volume, and
start the same MySQL container so the pinned `init_file` re-establishes the
guard and reviewed grants. Event execution stays disabled. Keep the normal app
and Caddy stopped. Install the fail-closed trap before the first start; it stops
and then re-inspects every full project-scoped app/Caddy ID, repeats discovery
and closure proof up to three times, and never removes a volume. The standalone
closure script pins and revalidates the local Docker socket itself, ignores
repeated ordinary termination signals once closure starts, and reports a
critical failure rather than claiming closure if any captured ID becomes
uninspectable or remains running.

```sh
restore_failed() {
  local status=$?
  trap - EXIT ERR HUP INT TERM
  if bash "$DEPLOY_TARGET/scripts/Restore-CloseFrontends.sh"; then
    printf '%s\n' \
      'Restore remains closed. Diagnose the stable stage.' \
      'Use Restore-Retry.sh only if the initial SQL import completed successfully.' >&2
  else
    printf '%s\n' 'CRITICAL: restore failed and frontend closure could not be proven' >&2
    status=1
  fi
  exit "$status"
}
trap restore_failed EXIT ERR
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

"${COMPOSE_RESTORE[@]}" up -d --wait mysql
MYSQL_CONTAINER=$("${COMPOSE_RESTORE[@]}" ps -q mysql)
test -n "$MYSQL_CONTAINER"
test "$(docker inspect --format '{{.Config.Image}}' "$MYSQL_CONTAINER")" = "$MYSQL_REF"
test "$(docker inspect --format '{{.Image}}' "$MYSQL_CONTAINER")" = "$MYSQL_ID"
MYSQL_VOLUME=$(volume_for "$MYSQL_CONTAINER" /var/lib/mysql)
GFP_SCHEMA_STATE=$(
  docker exec "$MYSQL_CONTAINER" \
    mysql --defaults-extra-file=/run/secrets/mysql_health.cnf \
    --batch --skip-column-names -e '
SELECT
  (SELECT COUNT(*)
     FROM information_schema.schemata
    WHERE schema_name = "gfp"
      AND default_character_set_name = "utf8mb4"
      AND default_collation_name = "utf8mb4_bin"),
  (SELECT COUNT(*) FROM information_schema.tables
    WHERE table_schema = "gfp")
  + (SELECT COUNT(*) FROM information_schema.routines
      WHERE routine_schema = "gfp")
  + (SELECT COUNT(*) FROM information_schema.events
      WHERE event_schema = "gfp")
  + (SELECT COUNT(*) FROM information_schema.triggers
      WHERE trigger_schema = "gfp");'
)
test "$GFP_SCHEMA_STATE" = $'1\t0'
if ! docker exec -i "$MYSQL_CONTAINER" \
  mysql --defaults-extra-file=/run/secrets/mysql_health.cnf gfp \
  < "$SET/mysql.sql"; then
  printf '%s\n' \
    'The initial SQL import failed and may have left a partial database.' \
    'Keep frontends closed and restart from a new clean recovery project and MySQL volume.' >&2
  false
fi
docker stop "$MYSQL_CONTAINER" >/dev/null
docker run --rm --network none --read-only --user 0:0 --cap-drop ALL \
  --cap-add DAC_READ_SEARCH --security-opt no-new-privileges \
  --mount "type=volume,src=${MYSQL_VOLUME},dst=/target,readonly,volume-nocopy" \
  --entrypoint /bin/sh "$HELPER_REF" \
  -c 'set -eu; find /target -type f -exec sync {} +; find /target -type d -exec sync {} +'
docker start "$MYSQL_CONTAINER" >/dev/null
wait_healthy "$MYSQL_CONTAINER"

"${COMPOSE_BASE[@]}" run --rm --no-deps app operator restore-rebind
docker stop "$MYSQL_CONTAINER" >/dev/null
for volume in "$APP_VOLUME" "$MYSQL_VOLUME"; do
  docker run --rm --network none --read-only --user 0:0 --cap-drop ALL \
    --cap-add DAC_READ_SEARCH --security-opt no-new-privileges \
    --mount "type=volume,src=${volume},dst=/target,readonly,volume-nocopy" \
    --entrypoint /bin/sh "$HELPER_REF" \
    -c 'set -eu; find /target -type f -exec sync {} +; find /target -type d -exec sync {} +'
done
docker start "$MYSQL_CONTAINER" >/dev/null
wait_healthy "$MYSQL_CONTAINER"
"${COMPOSE_RESTORE[@]}" up -d --wait
"${COMPOSE_RESTORE[@]}" ps
```

An explicitly approved pre-authority snapshot that has a valid historical audit
HMAC chain but whose `install.bootstrap` event lacks `key_set_binding` must be
sealed exactly once before the `operator restore-rebind` line above. This is an
exceptional legacy conversion, not part of the current manifest-v3 matching-set
format and not an automatic startup migration. Keep the normal app and Caddy
stopped. Select an existing active administrator by exact username and prepare a
new password in a root-owned mode `0600` regular file outside the backup set;
the file must contain only the password bytes, with no line terminator. While
the restore shell still holds descriptors 9 and 8, run:

```sh
LEGACY_RECOVERY_USERNAME=admin
LEGACY_PASSWORD_FILE=/root/gfp-legacy-recovery-password
test -n "$LEGACY_RECOVERY_USERNAME"
test -f "$LEGACY_PASSWORD_FILE" -a ! -L "$LEGACY_PASSWORD_FILE"
test "$(stat -Lc '%u:%a:%h:%F' "$LEGACY_PASSWORD_FILE")" = '0:600:1:regular file'
"${COMPOSE_BASE[@]}" run --rm --no-deps -T app \
  operator legacy-seal "$LEGACY_RECOVERY_USERNAME" < "$LEGACY_PASSWORD_FILE"
"${COMPOSE_BASE[@]}" run --rm --no-deps app operator restore-rebind
```

The password is read only from standard input; never place it in argv, an
environment variable, shell history, or Compose configuration. The seal command
never opens a listener. It first verifies the complete old audit chain with the
configured audit key and rejects a modern, already sealed, unknown-shape,
wrong-key, tampered, uninstalled, or unfinished-restore database. In one
transaction it reconciles authenticated legacy Resource/Share rows, deletes all
pre-seal Sessions and API Tokens, revokes every pre-seal Share, increments the
global Session epoch, replaces the selected administrator's password, replaces
every other password verifier and marks every other user for password reset,
then appends the key-set, cutoff, Share projection, and per-user authority seal
records. Ordinary startup remains fail-closed until that transaction and its
full modern projection verification succeed. The transaction is single-use and
every repeated invocation fails closed. If the client loses the MySQL commit
response, the still-running operator performs a full read-only confirmation
with no short audit-history timeout before reporting success.

Run the operator from base `compose.yml` only: never add
`compose.bootstrap.yml` or mount a bootstrap secret during recovery. Restoring
a file archive creates new native filesystem identities even when ownership,
modes, and bytes compare successfully; `operator restore-rebind` is therefore
mandatory before normal startup.

This fail-closed procedure requires both same-set Caddy volumes. A new empty
Caddy state cannot generally complete ACME HTTP/TLS challenges while the
restore override correctly removes its host ports, so it cannot satisfy the
mandatory internal HTTPS acceptance gate. Reacquiring Caddy state is a separate
approved recovery design, not an option that may be substituted into these
steps. Never mix restored `caddy_data` with a new `caddy_config`, or vice versa.

`operator restore-rebind` never opens a listener. It verifies the current v4
schema and full audit chain, then atomically reconciles any authenticated legacy
Resource/Share projection and appends the durable restore-begin marker in one
database transaction. It authenticates the SQL inventory, repairs each retained
file's platform marker and native-identity binding, and then atomically finalizes
the restore. Finalization
revokes every active restored Session, API Token, and Share, increments the
global Session epoch, appends `operator.restore_finalize`, and verifies the
completed chain. This credential invalidation is mandatory even when restoring
the original HMAC keys; old Share URLs do not remain valid.

After the initial SQL import has completed successfully, if the ordinary
restore operator, no-port restore startup, or acceptance is interrupted or
fails, keep Caddy and the normal app stopped, preserve the database and all
volumes, and diagnose the stable stage error. Retry from any new root shell with
only two literal canonical paths; do not reconstruct or inherit the prior
shell's functions, arrays, image variables, or Docker selection:

```sh
unset DOCKER_HOST DOCKER_CONTEXT
bash /opt/go-file-platform/restore-deploy/scripts/Restore-Retry.sh \
  /opt/go-file-platform/restore-deploy \
  /var/backups/go-file-platform/SET
```

`Restore-Retry.sh` pins the root-owned local socket, requires a Linux daemon and
Compose 5 or newer, reacquires the backup lock and then the installed renewal
lock, and reconstructs all environment values and Compose commands from those
two arguments. Before running the resumable operator it revalidates exact set
membership and checksums, manifest v3 and the complete installed deployment
tree, deployment/secret/TLS archives, image references and IDs, isolated TLS
trust and both installed keypairs, backed-up base service hashes, the four exact
project volumes, and the three exact project networks. No extra entry is allowed
in the installed deployment, secrets, or TLS trees except the runtime renewal
lock excluded from the backup. The networks must retain the expected Compose
labels, bridge/IPAM topology, exact subnets and `.1` gateways, internal flags,
and empty options; any extra prefixed or project-labeled network or volume is
rejected. Every failure invokes the same proven frontend closure logic. A
retry first starts and authenticates only MySQL under no-port restore Compose,
so it also recovers an interruption while MySQL was stopped for synchronization.
A passing retry leaves the stack only on no-port restore Compose and prints the
exact app, Caddy, and MySQL IDs for the audit record.

`Restore-Retry.sh` intentionally has no username or password input and never
initiates a legacy seal. If an approved legacy seal fails before commit, do not
run the retry script yet: diagnose the stable seal stage and rerun the exact
stdin-based seal command under both deployment locks. If the operator process
itself terminates while the commit result is unknown, do not repeat the seal:
first establish from the authenticated database state whether the unique seal
event committed. Once the seal command reports success, any later restore
interruption is handled by `Restore-Retry.sh` in the same way as a current
authority snapshot.

The initial `mysql.sql` import is deliberately not resumable. The runbook first
proves that the fresh image-created `gfp` schema has the expected charset and
collation and contains no table, routine, event, or trigger; it never drops a
database. `Restore-Retry.sh` is valid only after that one import returned
success. If import fails or is interrupted, preserve the failed target for
diagnosis, keep the frontends closed, and restart from another clean recovery
project and fresh MySQL volume. Do not issue an ad hoc `DROP DATABASE` and do not
run `Restore-Retry.sh` against a partial import.

The operator journal is resumable. Normal startup
rejects an unfinished restore, dangling prepare record, unbound artifact, wrong
audit key, altered projection, or unrelated audit activity during the restore.
Do not manually clear operator audit records or edit artifact identities.

Before the outage, save one still-valid browser Session value and its paired
CSRF cookie value, one API Token, and one Share URL in separate root-owned mode
`0600` files; these are rejection probes, not backup members. The Session must
be the complete `gfs_v1_..._...` value, and the paired CSRF file must contain
the exact `__Host-gfs_csrf` cookie value from that Session. Also retain the ID
and SHA-256 of one small authorized Resource and make the current administrator
password available through a root-owned mode `0600` file. Every credential and
password file must contain only its exact value with no added line terminator.
Never place those values in argv.

Run the acceptance gate through the restored Caddy container. It first proves
the exact live app, Caddy, and MySQL containers have the expected project,
service, image, and merged-restore Compose hashes. It also proves that no service
publishes a host port, the complete project container set is exact, all network
members and volume consumers are exact, and every mounted bind has the same
bytes as its same-set manifest entry. It then proves all three old credential
forms are rejected, performs
a fresh password login, verifies the historical Resource metadata and download
SHA-256, creates/downloads/revokes a new Share, and uploads/downloads/deletes a
controlled file. Before success it rechecks the same exact container identities,
hashes, health, and no-port state. It stores sensitive curl configuration only
in root-owned mode `0700` local temporary storage and Caddy's private `/tmp`
tmpfs, bypasses every proxy setting for every request, and removes both on exit.
It authenticates cleanup on failure whenever possible. Success is reported only
after the acceptance Share is revoked, the uploaded Resource is deleted, and
the new Session is logged out; retain the emitted Share ID, Resource ID, and
`acceptance_artifacts` line in the recovery audit record.

```sh
export GFP_DEPLOYMENT_LOCKS_HELD=1
install -o root -g root -m 0600 /dev/null /root/gfp-restore-acceptance.record
bash "$DEPLOY_TARGET/scripts/Restore-Acceptance.sh" \
  "$ENV_FILE" /root/gfp-current-admin-password \
  HISTORICAL_RESOURCE_ID HISTORICAL_RESOURCE_SHA256 \
  /root/gfp-old-session /root/gfp-old-csrf \
  /root/gfp-old-api-token /root/gfp-old-share-url \
  "$SET" admin | tee /root/gfp-restore-acceptance.record
```

The inherited descriptor 9 must still identify the selected backup lock and
descriptor 8 the installed renewal lock. The script verifies both before use;
the marker alone is not sufficient. A standalone acceptance invocation from a
new shell omits `GFP_DEPLOYMENT_LOCKS_HELD` and acquires both locks itself.

If acceptance, post-import operator execution, or post-import no-port startup
fails, its own trap or the outer restore trap must prove every captured/current
project app and Caddy container stopped. Treat a `CRITICAL` closure message as
unresolved exposure, not a normal restore failure. Preserve MySQL and all
volumes. After diagnosis, run the literal `Restore-Retry.sh` command above and
then rerun acceptance. A pre-import or import failure instead requires a new
clean recovery target as described above. Never substitute base Compose while
retrying and never use `down -v`.

A valid historical database snapshot also restores the password hashes, user
status, and audit anchor that existed at that point. The database alone has no
monotonic external checkpoint with which to distinguish an approved restore
from a rollback to an older internally consistent snapshot. After technical
acceptance, obtain and verify a recorded approval from the independent current
account/password authority and external monotonic checkpoint owner. The
approval must identify this exact backup-set checksum and recovery-point
boundary. If the authority rejects the snapshot or cannot establish the
boundary, run the standalone closure command below and do not publish:

```sh
unset DOCKER_HOST DOCKER_CONTEXT
bash "$DEPLOY_TARGET/scripts/Restore-CloseFrontends.sh"
```

The signed approval record must copy the complete successful acceptance output
verbatim and add exactly one `authority_decision=approve` line plus one
non-empty, whitespace-free `monotonic_checkpoint=...` line. No other key is
accepted. Sign that record with the approved organizational key outside this
host. The publication script passes an already-open `/proc/.../fd/7` to `gpgv`,
so detached-signature verification authenticates pinned bytes rather than
reopening a replaceable record path.

Only after that external approval may the base Compose model acquire host ports.
Invoke the publication gate with the root-owned mode `0600` approval record and
an explicit verifier command. This `gpgv` example assumes the detached signature
and approved keyring have already been installed and reviewed:

```sh
APPROVAL_RECORD=/root/gfp-restore-approval.record
APPROVAL_SIGNATURE=/root/gfp-restore-approval.record.sig
APPROVAL_KEYRING=/root/gfp-restore-authority.gpg
bash "$DEPLOY_TARGET/scripts/Restore-Publish.sh" \
  "$ENV_FILE" "$SET" "$APPROVAL_RECORD" \
  "$APPROVAL_SIGNATURE" "$APPROVAL_KEYRING"
trap - EXIT ERR HUP INT TERM
exec 8>&-
exec 9>&-
```

`Restore-Publish.sh` reacquires or verifies the deployment locks, revalidates the
complete matching set, installed deployment/secrets/TLS trees, local image IDs,
accepted container IDs and no-port state after signature verification, then
force-recreates the complete base stack so every single-file bind uses the
validated current inode. It reports success only after the exact four-container
project, service hashes, image identities, health, network membership, and the
complete public port set pass. Any failure proves app/Caddy closure.
After a reported PASS, the parent restore shell removes its own fail-closed trap
and releases the renewal lock before the backup lock. Do not omit those final
three lines: the child cannot modify its parent's traps or descriptors.

Do not use `docker compose down -v` as a cleanup or recovery shortcut: it
irreversibly deletes named application, database, and Caddy volumes. Ordinary
shutdown uses `Compose-Local.sh ... down` without `-v`, or
`Compose-Local.sh ... stop` when preserving network/container identities is
useful. The wrapper takes both lifecycle locks for either operation.

## Renew MySQL TLS

Monitor both `ca.pem` and `server-cert.pem`, and renew the server certificate
before 30 days remain. The renewal script
uses the encrypted CA key through its password file, preserves the CA and SANs,
requires the CA to remain valid for the full 397-day leaf lifetime, verifies the
new certificate, installs it, and retains the previous keypair in the root-only
`private` directory. It serializes concurrent renewal attempts and never puts a
password in argv.

```sh
DEPLOY_TARGET=/absolute/path/to/the-installed-deployment
ENV_FILE=/absolute/path/to/the-selected-environment-file
test "$(realpath -e -- "$DEPLOY_TARGET")" = "$DEPLOY_TARGET"
test "$(realpath -e -- "$ENV_FILE")" = "$ENV_FILE"
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
sudo bash "$DEPLOY_TARGET/scripts/Renew-MySQLTLS.sh" "$ENV_FILE"
```

`Renew-MySQLTLS.sh` holds the outer backup lock from before certificate change
through service recreation. The PowerShell transaction takes the renewal lock,
then the wrapper reacquires it before changing containers. Recreation, not a
simple restart, is required because replacing a host file does not update an
existing single-file bind mount. Any failure proves app/Caddy closure. Once the
new certificate has passed a backup and restore checkpoint, move obsolete
retained server keys to authenticated encrypted archival storage or securely
dispose of them under operator policy.

On Linux, renewal requires GNU file-argument `sync`. It synchronizes the CA
serial update, replacement files, rollback pair, transaction marker, each
rename target, and their parent directories in recovery order. A successful
return therefore means the new pair and marker removal crossed the required
power-loss durability barriers; a retained marker drives verified rollback on
the next invocation.

The dedicated CA is valid for ten years. CA rotation is a separate planned
trust migration: generate a new CA and server certificate outside the worktree,
replace both MySQL's CA/keypair and the app's mounted CA in one outage, recreate
MySQL and app, and retain the old CA material until rollback is no longer
allowed. Never mount `private/ca-key.pem` or its password into any container.
