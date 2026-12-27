# Deployment guide

**中文入口：[第一次安装与日常维护](../docs/deployment.md)**。新实例使用 `systemd/` 下的固定目录方案。下方 `gfpctl`、quickstart 和 managed stack 是其他布局，命令和备份不能混用。

> [!WARNING]
> **Status: Internal Alpha / Developer Preview / NO-GO.**
> This deployment tree is not approved for public exposure, production data,
> or a release. Production backup and restore are intentionally blocked. Use
> only an isolated evaluation host and disposable data.

The V1 deployment target is defined by
[`../docs/support-matrix.md`](../docs/support-matrix.md): SQLite and MySQL 8.4,
Docker Compose and systemd, Ubuntu 24.04 and Debian 12, with HTTP and HTTPS as
supported transports. This directory still reflects the transitional security
MVP implementation. A target appearing in the V1 matrix does not mean the
corresponding current asset has passed V1 acceptance.

For a new isolated installation using encrypted snapshots, choose one fixed-directory profile:

| Application | SQLite | Oracle MySQL 8.4 in Compose |
|---|---|---|
| systemd | [Native installation](systemd/README.md) | [MySQL with systemd](systemd/MYSQL.md) |
| Compose | [SQLite with Compose](systemd/SQLITE-COMPOSE.md) | [MySQL with Compose](systemd/MYSQL.md) |

These profiles use `systemd/snapshot.py`. Keep the complete `systemd/` directory together:
the MySQL template inherits the app service from `compose.sqlite.yml`. The historical
quickstart volume archives and managed stack backups below are not interchangeable with these snapshots.
As of 2026-11-01, Debian 13 isolated checks bound to one development source
snapshot and application binary cover encrypted
backup/restore, both MySQL application launch methods, Nginx proxy headers/log
redaction, and same-schema upgrade/executable-failure fallback. MySQL itself
still runs in Compose even with a native systemd application. These are
development checks, not clean-host or release-candidate acceptance. See the
[development evidence index](../docs/development-plan.md#统一开发快照回归2026-11-01)
for exact source/binary hashes and results.

The historical controllers below manage two separate Compose topologies:

| Topology | Compose project | Database | Intended use |
|---|---|---|---|
| SQLite quickstart | `go-file-platform-quickstart` | SQLite in `app_data` | Local evaluation only |
| Managed stack | `go-file-platform` | Pinned Oracle MySQL 8.4 | Deployment development and acceptance testing |

The new `systemd/compose.mysql.yml` fixed-directory profile is a third,
independent development path, not an overlay for either historical controller.
Its default project name overlaps the historical managed project: use a separate
host/daemon or a unique instance name after checking existing resources. Do not
combine their Compose files, projects, volumes, or control scripts. The
quickstart has no supported backup or restore workflow. The managed stack has
test-only backup plumbing, but no production-safe backup or complete restore.

## Host requirements

The deployment controllers accept only Linux `amd64` on Ubuntu 24.04 LTS or
Debian 12. Other Linux `amd64` distributions are untested and fail closed.
Non-Linux hosts and non-`amd64` architectures are unsupported.

`GFP_DEV_ALLOW_UNSUPPORTED_HOST=1` enables an explicit, auditable development
bypass only for an otherwise parseable Linux `amd64` host. It does not make the
host supported and must not be used for production evidence.

Required host tooling includes:

- Docker Engine running Linux containers.
- Docker Compose 5 or newer.
- Bash 4 or newer, Python 3, curl, OpenSSL, PowerShell 7, GNU coreutils, GNU
  `find`, `grep`, `sed`, and `tar`, plus util-linux `flock`.
- A locally built or trusted-registry application image referenced by an
  immutable digest in the form `repository@sha256:<64-lowercase-hex>`.

Every controller must run as root. It rejects `DOCKER_HOST` and
`DOCKER_CONTEXT`, ignores inherited Docker TLS selectors, and pins Docker to the
root-owned, non-link Unix socket `/var/run/docker.sock`. Do not replace this
with a remote daemon or selected context.

The deployment uses these fixed bridge networks. Check for overlap with host,
VPN, and existing Docker networks before starting:

| Project | Network | Subnet | Gateway |
|---|---|---|---|
| Managed | `frontend` | `172.30.10.0/28` | `172.30.10.1` |
| Managed | `database` | `172.30.20.0/28` | `172.30.20.1` |
| Quickstart | `frontend` | `172.30.11.0/28` | `172.30.11.1` |

The managed MySQL service is fixed at `172.30.20.3` and the managed app at
`172.30.20.2`. The MySQL certificate contains `DNS:mysql` and
`IP:172.30.20.3`; changing this network requires coordinated certificate and
configuration changes.

## Protected paths

Install the reviewed `deploy` tree under a dedicated root-owned path, such as
`/opt/go-file-platform/deploy`. Environment files must be canonical regular
files with no link components, owned by root, with one hard link, and not
group- or other-writable. Mode `0600` is recommended.

Operator assets must be outside the source worktree. Keep deployment, operator
asset, certificate, Docker, and backup administration in the same trusted root
boundary. These checks do not attempt to contain a concurrently malicious root
process.

Example preparation:

```sh
sudo install -d -o root -g root -m 0700 /etc/go-file-platform
sudo install -d -o root -g root -m 0700 /var/backups/go-file-platform
sudo chown -R root:root /opt/go-file-platform/deploy
sudo find /opt/go-file-platform/deploy -type d -exec chmod go-w -- {} +
sudo find /opt/go-file-platform/deploy -type f -exec chmod go-w -- {} +
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
```

Never put a password, token, private key, DSN, or bootstrap secret in the
environment file, command arguments, shell history, Compose YAML, or logs.

## Transport modes

Both topologies select exactly one transport through `GFP_TRANSPORT_MODE`.
Listener addresses and publication binds must use canonical IP addresses, not
DNS names.

The current assets provide four transitional transport profiles. V1 requires
functional parity for direct HTTP, direct HTTPS, and trusted reverse-proxy
HTTPS. `direct-dual` remains an optional compatibility profile rather than a
core V1 matrix dimension. No profile is production-approved by configuration
alone; it must pass the applicable candidate-bound runtime checks. This does
not change the repository's current `NO-GO` status.

| Mode | Container listener | Required publication | Readiness and initial setup |
|---|---|---|---|
| `direct-http` | HTTP `:3000` | One host port | HTTP |
| `direct-https` | HTTPS `:3000` | One host port | HTTPS |
| `direct-dual` | HTTPS `:3443`, HTTP `:3000` | Two different host ports | Always HTTPS |
| `trusted-proxy` | HTTP `:3000` | Loopback backend only | Internal HTTP readiness; external HTTPS bootstrap |

All modes use a fixed Compose `frontend` bridge. Direct modes do not trust
forwarding headers. `trusted-proxy` trusts only the fixed Docker gateway `/32`
and requires the host publication to bind exactly to `127.0.0.1`. Any host
process that can connect to that loopback backend is inside the proxy trust
boundary, so use a dedicated, access-controlled host.

### Direct HTTP

`direct-http` requires all single-endpoint variables and the exact risk
acknowledgement:

```text
GFP_TRANSPORT_MODE=direct-http
GFP_LISTEN_ADDR=0.0.0.0:3000
GFP_LISTEN_BIND=127.0.0.1
GFP_LISTEN_PORT=3000
GFP_HTTP_ACCESS=full
GFP_INSECURE_HTTP_ACKNOWLEDGEMENT=I ACCEPT INSECURE HTTP
```

TLS file, trusted-proxy, and dual-endpoint variables must be absent. This mode
sends passwords, sessions, tokens, uploads, and downloads in cleartext. Keep it
on a controlled network and make the risk visible to every administrator and
user. `GFP_INSECURE_HTTP_ACKNOWLEDGEMENT` is a configuration guard against
accidental enablement; V1 does not require a detached signature, approval-key
registry, durable claim, or expiry controller. HTTP still requires the same
functional, authorization, CSRF, Host-policy, logging, and deployment tests as
HTTPS. The repository remains `NO-GO` until the complete V1 candidate matrix,
not a separate cryptographic HTTP approval protocol, passes.

### Direct HTTPS

`direct-https` uses the three single-endpoint variables and administrator-owned
TLS files:

```text
GFP_TRANSPORT_MODE=direct-https
GFP_LISTEN_ADDR=0.0.0.0:3000
GFP_LISTEN_BIND=0.0.0.0
GFP_LISTEN_PORT=443
GFP_HTTP_ACCESS=disabled
GFP_TLS_CERT_FILE=/etc/go-file-platform/transport/server-cert.pem
GFP_TLS_KEY_FILE=/etc/go-file-platform/transport/server-key.pem
```

Dual-endpoint and trusted-proxy variables must be absent. The deployment requires the
certificate to have exact mode `0444` and the private key to have exact mode
`0400`, no POSIX ACL, and one hard link. Because the container runs as UID/GID
`65532`, a typical usable host ownership is root for the certificate and
`65532:65532` for the private key. Keep all ancestors root-owned and not
group- or other-writable.

The deployment does not issue, renew, escrow, or back up these transport TLS
files. If a private CA is used, set `GFP_PROBE_CA_FILE` to a canonical host CA
file used by readiness and bootstrap curl calls.

Production evidence must independently connect to the published endpoint and
bind its canonical authority, certificate chain and fingerprint, validity,
candidate response identity, and exact host publication to the release record.

### Direct dual

`direct-dual` rejects all single-endpoint variables and requires all six
endpoint variables:

```text
GFP_TRANSPORT_MODE=direct-dual
GFP_HTTPS_LISTEN_ADDR=0.0.0.0:3443
GFP_HTTPS_LISTEN_BIND=0.0.0.0
GFP_HTTPS_LISTEN_PORT=443
GFP_HTTP_LISTEN_ADDR=0.0.0.0:3000
GFP_HTTP_LISTEN_BIND=0.0.0.0
GFP_HTTP_LISTEN_PORT=80
GFP_HTTP_ACCESS=full
GFP_INSECURE_HTTP_ACKNOWLEDGEMENT=I ACCEPT INSECURE HTTP
GFP_TLS_CERT_FILE=/etc/go-file-platform/transport/server-cert.pem
GFP_TLS_KEY_FILE=/etc/go-file-platform/transport/server-key.pem
```

The published HTTPS and HTTP ports must differ. Publication of the HTTP port
does not mean the durable HTTP listener is enabled. Fresh installation,
and restore force it disabled; ordinary restart or upgrade preserves the
durable administrator-selected state. Operator readiness and bootstrap use
HTTPS, and the administrator listener control plane is HTTPS-only. Once enabled,
the HTTP endpoint exposes the complete ordinary application surface, including
login, probes, tokens, uploads, and downloads; the warning and acceptance tests
must cover all of that cleartext traffic.

An authenticated administrator can change the HTTP listener only through the
HTTPS control plane. The operation requires the current password, CSRF
protection, the current `state_version` for compare-and-swap, and one exact
confirmation phrase:

```text
ENABLE_CLEARTEXT_HTTP_EXPOSURE_V1
DISABLE_HTTP_AND_CONTINUE_VIA_HTTPS_V1
```

The corresponding endpoints are `GET /admin/listeners/http` and
`PUT /admin/listeners/http`. Disabling HTTP rotates the Session authority; the
operator must continue through HTTPS.

The environment acknowledgement and authenticated confirmation phrase are
operational guards against accidental enablement. V1 does not require the
historical detached, one-time, candidate/endpoint/expiry-bound approval record.
The HTTP endpoint must instead pass the same V1 functional and security matrix
as direct HTTP, while preserving its explicit cleartext warning. `direct-dual`
is optional compatibility scope and does not block the core V1 matrix.

### Trusted proxy

`trusted-proxy` is for an administrator-managed Nginx, Caddy, Traefik, or other
edge on the same host. The repository does not install, reload, renew, back up,
or restore that edge.

Managed stack settings:

```text
GFP_TRANSPORT_MODE=trusted-proxy
GFP_LISTEN_ADDR=0.0.0.0:3000
GFP_LISTEN_BIND=127.0.0.1
GFP_LISTEN_PORT=3000
GFP_HTTP_ACCESS=disabled
GFP_TRUSTED_PROXY_CIDRS=172.30.10.1/32
```

Quickstart uses `GFP_TRUSTED_PROXY_CIDRS=172.30.11.1/32` instead. No other
trusted CIDR is accepted by the deployment controllers.

The edge must:

- Terminate HTTPS and route to `http://127.0.0.1:3000`.
- Replace `Host` with one reviewed canonical public authority.
- Remove inbound `Forwarded`, `X-Real-IP`, and `X-Forwarded-Host`.
- Replace `X-Forwarded-For` with exactly one client IP.
- Set exactly one `X-Forwarded-Proto: https` value.
- Disable URI logging for `/s/*`, because share paths contain bearer tokens.

Administrator-owned examples are in `examples/proxy/nginx.conf` and
`examples/proxy/Caddyfile`. Review them before use; no script installs or
reloads them. The edge must already serve the `GFP_PROBE_HOST` HTTPS authority
before managed online bootstrap, because bootstrap traverses the external edge.
Production evidence must also read back the external edge from an independent
trusted control and bind the canonical HTTPS authority, certificate identity,
forwarded-header replacement, loopback-only backend publication, Share-path log
redaction, and candidate response identity to the release record.

### Host policy

`GFP_HOST_POLICY=any` requires `GFP_ALLOWED_HOSTS` to be absent. It still uses
strict canonical authority parsing.

`GFP_HOST_POLICY=allowlist` requires a comma-separated, duplicate-free list of
canonical authorities. `GFP_PROBE_HOST` must be included. In `direct-dual`, add
both public HTTP and HTTPS authorities if they differ. Default ports must be
omitted, while non-default ports must be explicit.

`GFP_HOST_POLICY=any` is intended for local evaluation. A V1 deployment should
use `allowlist` whenever its externally reachable authority is known, including
for `direct-http` and an enabled `direct-dual` HTTP endpoint. No detached
approval record is required.

Browsers do not send Fetch Metadata from an untrustworthy plain-HTTP origin.
State-changing HTTP requests therefore still require the exact current
`Origin` but may omit `Sec-Fetch-Site` completely. Password login and every
state change using an existing Session also retain CSRF validation; bootstrap
uses its one-time secret, while login begin only issues origin-bound
preauthentication credentials. If `Sec-Fetch-Site` is present on HTTP, it must
be the single exact value `same-origin`. HTTPS always requires the header and
the same exact value. This compatibility rule does not weaken Host allowlisting,
scheme-bound cookies, Origin validation, or applicable CSRF validation. HTTP
remains insecure cleartext transport even after it passes the V1 matrix.

## SQLite quickstart

Quickstart is a local evaluation path, not the managed MySQL deployment. It has
two services (`quickstart-init` and `app`) and two volumes (`app_data` and
`app_secrets`). SQLite is stored at `/data/sqlite/gfp.sqlite3`; intake files are
under `/data/intake`.

The initializer runs without a network and creates five independent 32-byte
HMAC keys only when both volumes are in a valid first-use state. It accepts an
already complete key set without rotating it. Partial keys, unknown files,
links, extra hard links, unsafe ownership or modes, a database without keys, or
unexpected first-use data fail closed.

Prepare a dedicated environment file:

```sh
DEPLOY=/opt/go-file-platform/deploy
ENV=/etc/go-file-platform/quickstart.env

sudo install -o root -g root -m 0600 \
  "$DEPLOY/.env.quickstart.example" "$ENV"
sudoedit "$ENV"
```

Replace `APP_IMAGE` with an immutable digest and configure exactly one transport.
Then perform the offline, unpublished installation from a real terminal:

```sh
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
sudo bash "$DEPLOY/gfpctl" "$ENV" setup
```

`setup` prompts for the administrator username, password, and password
confirmation. Password input is hidden and never enters argv, environment,
Compose YAML, or a persisted setup container. Setup uses `network_mode: none`
and publishes no ports.

Start and inspect the quickstart:

```sh
sudo bash "$DEPLOY/gfpctl" "$ENV" up
sudo bash "$DEPLOY/gfpctl" "$ENV" ready
sudo bash "$DEPLOY/gfpctl" "$ENV" ps
sudo bash "$DEPLOY/gfpctl" "$ENV" logs
```

`up` recreates the app and waits up to five minutes for HTTP 204 from `/readyz`.
On failure, it removes the app and proves no frontend remains published.

Stop the quickstart while preserving both volumes:

```sh
sudo bash "$DEPLOY/gfpctl" "$ENV" down
```

There is no supported reset command. Do not add `-v`, manually remove the
volumes, or point managed scripts at the quickstart project. There is no
supported quickstart backup or restore.

An **isolated test-only** `gfpctl ENV backup RECIPIENT OUTPUT` /
`gfpctl ENV restore IDENTITY BACKUP ADMIN` prototype is guarded by
`GFP_ALLOW_QUICKSTART_RESTORE_TEST_ONLY=1` and currently accepts direct HTTP
only. It holds the quickstart lifecycle lock, stops the app before copying the
SQLite/data and secret volumes, writes an age-encrypted test archive with a
versioned SHA-256 inventory, and requires absent quickstart volumes for restore.
The restore operator runs without a network or published ports; failure leaves
the secrets volume marked pending so normal `up` cannot initialize it. The
recovery password is read from a terminal; the protected-file hook
`GFP_QUICKSTART_TEST_PASSWORD_FILE` is only for isolated test automation.
The temporary plaintext staging area is root-only and erased on normal exit;
an interrupted host may require manual cleanup. Do not use this prototype for
production data or existing quickstart instances. It does not restore
deployment assets or direct TLS/proxy identity. Isolated multi-account HTTP
drills have restored Blob/thumbnail Derivative bytes, revoked old Sessions,
scoped API Tokens, file/folder Shares and Publications, and confirmed
revocation survives restart. Tampered ciphertext, missing Blob/key and an
invalid recovery administrator were rejected; the last left a pending marker
that blocked `up`. These are Debian 13 development drills, not target-host or
P10 candidate acceptance. The explicit test-only
`GFP_QUICKSTART_TEST_INTERRUPT_AFTER_PENDING=1` hook stops the restore process
after creating the pending marker. Its SIGTERM fail-closed drill and the
missing-manifest test passed on Debian 13 in development, including restart
revocation and cleanup. `GFP_QUICKSTART_TEST_INTERRUPT_AFTER_COPY=1` also
passed at the point after both volumes are copied but before offline
finalization: the copied database/files remained gated by pending. A manifest
with valid JSON but an incorrect schema value was rejected before allocation.
These checks do not establish power-loss, SIGKILL, every crash-point or invalid
JSON coverage.
Deployment assets and other deployment/database combinations remain open.

The isolated drill also tests `GFP_QUICKSTART_TEST_INTERRUPT_AFTER_FINALIZE=1`:
after the offline operator succeeds, SIGTERM leaves pending in place and `up`
still refuses startup. Do not manually remove pending to bypass a failed or
interrupted restore. The disposable drill removes only its own failed volumes
and retries from the original encrypted backup; this is not an in-place resume
procedure for an existing installation.

### Recovery control assets (development procedure)

The snapshot does not contain its restore controller. Preserve a trusted copy of
the matching deployment tree and environment configuration separately, encrypted
before transfer, together with access to the exact application/helper image
digests and the age identity. Keep the identity separate from the backup.
On an isolated empty target, reconstruct the controller in a root-owned protected
directory and restore the exact environment bytes: the snapshot verifier checks
both the environment and image identity before allocating volumes. Verify the
host, image availability and absence of project resources before restoring.
Complete offline finalization before `up`, then check readiness, content hashes,
old-credential/link rejection and restart persistence.

A Debian 13 drill independently encrypted the deployment tree and configuration,
deleted their originals, reconstructed the tree at a new path, then used it for
the full restore and restart checks. The images, age identity and Docker host
remained available. This proves control-asset reconstruction on that host, not
clean-host recovery, independent image retrieval, TLS/proxy recovery or a
production-supported runbook.

A subsequent same-host drill removed the application image/tag, proved its
image ID absent from a successful Docker image listing, then pulled the exact
backup-bound digest from the isolated loopback registry. Image ID and RepoDigest
matched before restore; content, credential revocation, restart and cleanup
checks passed. Registry storage and cached layers remained available (the pull
reported existing layers), so this is not a cold-image or independent-host test.

## Managed MySQL stack

The managed topology contains `app-data-init`, `mysql`, and `app`. MySQL has no
published host port, requires TLS 1.2 or TLS 1.3, and uses a private internal
network. The app is intentionally single-replica. Do not scale it.

### Configure

Create the managed environment file and replace every placeholder:

```sh
DEPLOY=/opt/go-file-platform/deploy
ENV=/etc/go-file-platform/environment.env

sudo install -o root -g root -m 0600 "$DEPLOY/.env.example" "$ENV"
sudoedit "$ENV"
```

`APP_IMAGE`, `SECRETS_DIR`, `MYSQL_TLS_DIR`, and `BACKUP_DIR` are mandatory.
Paths must be absolute and should be canonical, link-free, root-protected, and
outside the deployment tree. The secrets and MySQL TLS directories must be
sibling directories under one dedicated mode `0700` operator root.
Unknown, duplicate, malformed, and legacy environment entries are rejected.

### Provision operator assets

The provisioner refuses to overwrite either output directory. On Linux, run it
as root from the reviewed deployment tree:

```sh
sudo pwsh -NoProfile -File "$DEPLOY/scripts/Provision-OperatorAssets.ps1" \
  -SecretsDirectory /etc/go-file-platform/secrets \
  -MySqlTlsDirectory /etc/go-file-platform/mysql-tls
```

It generates independent passwords and HMAC keys, a one-time bootstrap secret,
a private MySQL CA, and the MySQL server certificate. Expected Linux ownership
and mode highlights are:

| Assets | Owner | Mode |
|---|---:|---:|
| App secret files and initial `bootstrap_secret` | `65532:65532` | `0400` |
| MySQL passwords, CA password, health config | `0:0` | `0400` |
| MySQL CA and server certificate | `0:0` | `0444` |
| MySQL server private key | `999:999` | `0400` |
| Encrypted CA private key | `0:0` | `0400` |
| CA serial | `0:0` | `0600` |

Verify the reported public certificate fingerprints through an independent
operator record. Never print or inspect secret file contents.

### Validate and bootstrap

Validate the selected transport model and pull exact images:

```sh
unset DOCKER_HOST DOCKER_CONTEXT DOCKER_TLS_VERIFY DOCKER_CERT_PATH
sudo bash "$DEPLOY/scripts/Compose-Local.sh" "$ENV" config --quiet
sudo bash "$DEPLOY/scripts/Compose-Local.sh" "$ENV" pull
```

The managed first-install controller currently uses a one-time online bootstrap
workflow. It prompts for the initial administrator and passes the payload on
standard input rather than argv or a temporary payload file:

```sh
sudo bash "$DEPLOY/scripts/With-Deployment-Locks.sh" "$ENV" \
  pwsh -NoProfile -File "$DEPLOY/scripts/Invoke-Bootstrap.ps1" \
  -EnvironmentFile "$ENV"
```

After HTTP 201, the controller closes the frontend, recreates the ordinary app,
proves the bootstrap mount and environment entry are gone, waits for readiness,
and removes the host `bootstrap_secret`.

If the command is interrupted only after the original request definitely
returned HTTP 201, complete the transition with:

```sh
sudo bash "$DEPLOY/scripts/With-Deployment-Locks.sh" "$ENV" \
  pwsh -NoProfile -File "$DEPLOY/scripts/Invoke-Bootstrap.ps1" \
  -EnvironmentFile "$ENV" -RecoverCompletedBootstrap
```

Do not use recovery when the commit result is unknown. Do not run
`compose.bootstrap.yml` manually; an installed database rejects a bootstrap
secret.

### Start and operate

Normal start or upgrade:

```sh
sudo bash "$DEPLOY/scripts/Compose-Local.sh" "$ENV" up -d --wait
sudo bash "$DEPLOY/scripts/Wait-AppReady.sh" "$ENV"
sudo bash "$DEPLOY/scripts/Compose-Local.sh" "$ENV" ps
```

`up --wait` alone is insufficient because the app has no Compose healthcheck.
`Wait-AppReady.sh` must report `app_readiness=PASS`; `/readyz` verifies both the
database and intake storage.

Operational logs:

```sh
sudo bash "$DEPLOY/scripts/Compose-Local.sh" "$ENV" logs mysql app
```

Stop without deleting volumes:

```sh
sudo bash "$DEPLOY/scripts/Compose-Local.sh" "$ENV" stop
```

`Compose-Local.sh` accepts only `config`, `pull`, `up`, `stop`, `down`, `ps`,
and `logs`. Lifecycle arguments are also allowlisted: `up` accepts only
`-d`/`--detach`, `--wait`, `--no-deps`, `--force-recreate`, and the `app` or
`mysql` service names; `stop` and `down` accept only the service names, with
`--remove-orphans` additionally accepted for `down`. Dry-run, scale,
no-start, no-recreate, arbitrary option-value pairs, and volume deletion are
rejected. The wrapper does not expose `run`, `rm`, or `exec`. Never use direct
`docker volume rm` or another command that removes `go-file-platform_app_data`
or `go-file-platform_mysql_data`.

Before and after lifecycle changes, the controller validates the actual local
Docker networks and every running or stopped container configured to consume
them. The database network must remain an internal Compose-owned bridge at
`172.30.20.0/28`; the frontend must remain the fixed transport bridge; only
the expected app and MySQL containers with their fixed database addresses may
consume those networks. A failed proof closes and removes the app rather than
leaving a potentially published frontend.

The wrapper takes `/run/go-file-platform/backup.lock` and then
`MYSQL_TLS_DIR/private/renewal.lock` for state-changing Compose commands.
Read-only `config`, `ps`, and `logs` do not take those locks. Use
`With-Deployment-Locks.sh` for a multi-command operation that needs one
continuous lock interval; do not wrap scripts that already manage their own
locks.

Renew the managed MySQL certificate with:

```sh
sudo bash "$DEPLOY/scripts/Renew-MySQLTLS.sh" "$ENV"
```

The script closes frontends, renews the server certificate, recreates MySQL and
the app, and waits for readiness. Direct transport certificates are independent
administrator assets. After replacing them atomically under the same path,
force-recreate the app and rerun readiness so the new keypair is loaded.

## Backup and restore status

### Production backup is blocked

`Backup.sh` exits before backup work unless an explicit test-only profile is
selected. There is no production-capable off-host backend or production trusted
control workflow. The default path remains the legacy unencrypted test set;
checksums inside that set provide neither authenticity nor protection from an
attacker who can replace the whole set.

The test-only gate `GFP_ALLOW_UNENCRYPTED_BACKUP_TEST_ONLY=1` must never be used
for production data. A generated test set is classified exactly as:

```text
backup_confidentiality=unencrypted-test-only
backup_authenticity=checksum-only-test-only
```

It contains the SQL dump, application data, all secret-directory contents,
MySQL TLS material including the CA private key and password, the environment
file, deployment tree, image identities, and bind-file digests. Treat every
member as a high-impact secret. Administrator-owned direct TLS files and the
external proxy identity are not included and require separate authenticated,
encrypted escrow.

The isolated `--reference-test` profile requires both the literal CLI flag and
the process-only `GFP_ALLOW_REFERENCE_BACKUP_TEST_ONLY=1` gate. It keeps the app
stopped and the backup/renewal locks held while it regenerates all eight
canonical members twice. Pass one streams only into framing/hash measurement and
creates Policy V2. Pass two streams freshly generated members directly into age
encryption; any payload digest/size difference aborts before commit. It creates
no plaintext SQL, tar, environment, manifest, or complete payload file. The
reference commit is immediately reconciled through independent encrypted
readback before the app restarts.

Reference inputs are process environment values, not deployment `.env` names:

```text
GFP_ALLOW_REFERENCE_BACKUP_TEST_ONLY=1
GFP_REFERENCE_BACKUPARTIFACT=/absolute/formal/backupartifact
GFP_REFERENCE_BACKEND_ROOT=/absolute/existing/reference-root
GFP_REFERENCE_KEY_REGISTRY=/absolute/registry.json
GFP_REFERENCE_SIGNING_KEY_FILE=/absolute/signing.seed
GFP_REFERENCE_IDENTITY_FILE=/absolute/recipient.identity
GFP_REFERENCE_POLICY_FILE=/absolute/private-policy-dir/<artifact-id>.json
GFP_REFERENCE_ARTIFACT_ID=<32 lowercase hex>
GFP_REFERENCE_POLICY_ID=<32 lowercase hex>
GFP_REFERENCE_BACKUP_POINT_ID=<32 lowercase hex>
GFP_REFERENCE_CANDIDATE_SHA256=<64 lowercase hex>
GFP_REFERENCE_RECIPIENT_KEY_IDS=<comma-separated active age key IDs>
GFP_REFERENCE_SIGNING_KEY_ID=<active Ed25519 backup-signing key ID>
GFP_REFERENCE_UID=<gfp-backup-reference non-login account numeric UID>
GFP_REFERENCE_GID=<that account's primary numeric GID>
```

The dedicated local account name is exactly `gfp-backup-reference`. The backend
root and policy directory must be disjoint dedicated-identity-owned
mode `0700` directories. Registry, signing seed, and readback identity must be
dedicated-identity-owned mode `0400` single-link files. The helper runs under
that dedicated non-login identity; the app-data producer disables Docker
logging, and root-only Docker producers write only to
dedicated-identity private pass directories below the root-owned non-listable
`/run/go-file-platform-reference`. The profile result always
states `off_host=false`, `production_capable=false`, and
`production_gate=NO_GO`; it is reference test evidence, never a production
backup or release authorization.

The dedicated UID must have no process before the profile starts. The script
revalidates the complete secrets, MySQL TLS, deployment, environment, and bind
source closure while the application is stopped and the continuous database
lock is held. Do not run another job under that account or mutate operator
assets during the profile.
If bounded cleanup cannot prove the uniquely named helper container absent, the
script leaves the app stopped and closes the frontend instead of restoring
writes under unknown helper state.
The app-data container is synchronously created with a bounded command before
its producer session starts; streaming uses only `docker start --attach`, so a
cancelled producer cannot leave a late daemon-side create request. The MySQL
session disables reconnect and every lock proof compares the named-lock owner
to the exact acquisition `CONNECTION_ID()`.

Schema v6 requires exactly 37 keys in `images.txt`:

```text
app_config_hash
app_container_id
app_data_init_config_hash
app_data_volume
app_image_id
app_image_ref
app_was_running
backup_authenticity
backup_confidentiality
data_helper_image_id
data_helper_image_ref
deployment_tree_digest
edge_identity
manifest_version
mysql_config_hash
mysql_container_id
mysql_image_id
mysql_image_ref
mysql_was_running
transport_allowed_hosts
transport_endpoint_count
transport_host_policy
transport_http_access
transport_http_acknowledged
transport_http_listener_restore_policy
transport_mode
transport_primary_kind
transport_primary_listen_addr
transport_primary_publish_bind
transport_primary_publish_port
transport_probe_host
transport_readiness_kind
transport_secondary_kind
transport_secondary_listen_addr
transport_secondary_publish_bind
transport_secondary_publish_port
transport_trusted_proxy_cidrs
```

For `direct-dual`, the manifest records HTTPS as primary, HTTP as secondary,
HTTPS readiness, and `force-disabled` as the HTTP listener restore policy.

### Current production restore is blocked

There is no complete supported restore runbook in the current deployment tree.
`Verify-BackupSet.sh` rejects checksum-only sets by default.
`Restore-Acceptance.sh` always leaves the app stopped, and
`Restore-Publish.sh` always refuses publication under the historical security
MVP contract.

`Restore-Retry.sh` is not a restore entry point. It must run from a separate,
trusted control deployment rather than from the restored target. It only
resumes a narrowly defined, already staged test-only restore after deployment, operator assets,
volumes, and SQL were restored by an external procedure. A passing retry still
leaves the app stopped, with no published ports and no frontend network members.
Do not construct a production recovery procedure around it.

P9 in `docs/development-plan.md` will replace this blocked path with the V1
baseline: encrypted backup, a versioned SHA-256 manifest, complete clean-host
restore, sampled file verification, and rollback documentation for SQLite and
MySQL 8.4 under both deployment methods. The existing high-assurance detached
artifact protocol may remain experimental, but it is not the only acceptable
V1 implementation. Until the baseline is implemented and drilled, production
backup and restore remain `NO-GO`.

## Required acceptance evidence

Before changing this status, retain Linux `amd64` evidence for at least:

- `bash -n` and `sh -n` over every deployment shell script.
- PowerShell parser validation for every `.ps1` file.
- Real `docker compose config` for all current Compose assets. Runtime release
  evidence is required for the V1 core profiles; optional `direct-dual` remains
  a compatibility smoke test unless selected for a deployment.
- Quickstart first initialization, idempotent re-entry, partial-key rejection,
  interactive setup, readiness failure closure, and volume-preserving down.
- Managed MySQL bootstrap, restart, migration, TLS renewal, and readiness.
- If `direct-dual` remains in the release, a compatibility smoke test covering
  HTTPS-only administration and durable HTTP state; it is not a core V1 matrix
  dimension.
- Trusted-proxy forwarding-header rejection and loopback-only backend behavior.
- Clean-host encrypted backup and restore drills for the V1 baseline are
  implemented; the experimental detached artifact profile is tested separately
  when retained.

Passing source-level or static topology tests does not replace these runtime
gates. The repository-wide `NO-GO` status remains authoritative.
