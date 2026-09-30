# Backup Artifact Wire Contract

This document is a subordinate implementation reference for
`internal/backupartifact` and `cmd/backupartifact`. The current V1 product-scope
authority is `docs/product-requirements.md`; the baseline backup and restore
work is defined by `docs/security-model.md` and `docs/development-plan.md`.
This helper is an optional high-assurance profile, not the only acceptable V1
backup implementation. Nothing here makes the reference filesystem backend
production-capable or authorizes backup, restore, publication, or rollback
operations.

## Status And Scope

- The helper implements streaming age X25519 encryption for one or more
  recipients and a detached Ed25519 envelope signature.
- The helper does not expose a plaintext decrypt command. `seal` accepts the
  payload only on standard input.
- The standalone `backupartifact` Linux artifact is built through
  `cmd/buildartifact -artifact=backupartifact` from the same clean candidate,
  version, toolchain, and module graph as `go-file`. `backupartifact --version`
  reports that embedded candidate identity.
- The helper artifact is not included in the application container image.
- The filesystem adapter is Linux-only and always reports
  `production_capable=false` and `off_host=false`.
- The filesystem adapter is connected only to the guarded `Backup.sh
  --reference-test` profile. It is not connected to any restore script, the
  application runtime, or a production storage service.
- A successful reference-backend result leaves the production gate at
  `NO_GO`.

## Closed JSON Rules

Every record is UTF-8 JSON without a BOM, leading or trailing whitespace,
duplicate member name, unknown member, alias, `null`, or trailing data. Each
record must byte-equal the implementation's canonical encoding of its decoded
typed value. Objects use the member order shown below; arrays retain their
defined order; integers use unsigned base-10 notation without exponent,
fraction, sign, or leading zero. All currently permitted strings are ASCII.

The following scalar notation is used:

- `ID` is exactly 32 lowercase hexadecimal characters.
- `H64` is exactly 64 lowercase hexadecimal characters.
- `U53` is a JSON integer in `1..9007199254740991` unless narrowed below.
- `UTC` is exactly `YYYY-MM-DDTHH:MM:SSZ` and must parse to the same UTC value.
- `B64URL(n)` is canonical, unpadded RFC 4648 base64url decoding to exactly
  `n` bytes.
- `AGE_KEY_ID` is `age-x25519:` followed by `H64`.
- `ED25519_KEY_ID` is `ed25519:` followed by `H64`.

The implementation rejects any record over 1 MiB. A V1 opaque payload must be
in `1..1099511627776` bytes (1 TiB); a V2 canonical application payload must be
in `577..1099511627776` bytes. Ciphertext must be no larger than the payload
protocol maximum plus age chunk authentication overhead and 1 MiB of bounded
header allowance.

## Key Registry

`GFP_BACKUP_KEY_REGISTRY_V1`:

```text
{
  "keys": [KeyRecord, ...],
  "registry_id": ID,
  "registry_version": U53,
  "schema": "GFP_BACKUP_KEY_REGISTRY_V1"
}
```

`keys` is nonempty and strictly ordered by `key_id`. Public key material may
not be reused across purposes.

An age encryption `KeyRecord` is exactly:

```text
{
  "algorithm": "age-X25519",
  "key_id": AGE_KEY_ID,
  "purpose": "backup-encryption",
  "recipient": canonical age X25519 recipient,
  "state": "active" | "decrypt-only" | "revoked"
}
```

Its key ID is lowercase SHA-256 of the canonical recipient string. A new
policy may select only `active` recipients. Verification may use `active` or
`decrypt-only`; `revoked` always fails.

An Ed25519 `KeyRecord` is exactly:

```text
{
  "algorithm": "Ed25519",
  "key_id": ED25519_KEY_ID,
  "public_key": B64URL(32),
  "purpose": "backup-signing" | "publication-approval",
  "state": "active" | "revoked"
}
```

Its key ID is lowercase SHA-256 of the PKIX DER public key. Backup policy and
artifact verification accept only an active `backup-signing` key. A
`publication-approval` key cannot sign a backup artifact.

## Policy And Signature

`GFP_BACKUP_POLICY_V1` and `GFP_BACKUP_POLICY_V2` have the same closed fields:

```text
{
  "artifact_id": ID,
  "artifact_kind": "application-backup" | "transport-identity",
  "backup_point_id": ID,
  "candidate_sha256": H64,
  "captured_at": UTC,
  "payload_contract_sha256": H64,
  "payload_sha256": H64,
  "payload_size": 1..1099511627776 (V1) | 577..1099511627776 (V2),
  "policy_id": ID,
  "recipient_set_sha256": H64,
  "recipients": [RecipientRecord, ...],
  "schema": "GFP_BACKUP_POLICY_V1" | "GFP_BACKUP_POLICY_V2",
  "signing_key_id": ED25519_KEY_ID,
  "transport_mode": "direct-http" | "direct-https" | "direct-dual" | "trusted-proxy"
}
```

Each `RecipientRecord` is exactly `{"key_id":AGE_KEY_ID,"recipient":STRING}`.
The array is nonempty, strictly ordered by key ID, and contains no duplicate
recipient. `recipient_set_sha256` is SHA-256 over ASCII
`gfp:backup-recipient-set:v1\n` followed by the canonical recipient-array
bytes.

`GFP_BACKUP_POLICY_V1` retains the original opaque-payload semantics for
`transport-identity` and previously created reference-only
`application-backup` artifacts. `GFP_BACKUP_POLICY_V2` is accepted only for
`application-backup`, requires the canonical application payload contract
below, and enables framing validation during both seal and independent
readback. `NewPolicy` emits V1 for `transport-identity` and V2 for
`application-backup`. A V1 reference artifact is not V2 evidence and cannot be
used as release-candidate backup proof. New V1 application seals are rejected;
V1 application policy validation, readback, and claim CLI results use an
explicit `LEGACY_APPLICATION_*_REFERENCE_READBACK_ONLY` status.

`GFP_BACKUP_ENVELOPE_V1`:

```text
{
  "artifact_id": ID,
  "ciphertext_sha256": H64,
  "ciphertext_size": positive bounded integer,
  "encryption_algorithm": "age-X25519",
  "payload_sha256": H64,
  "payload_size": 1..1099511627776,
  "policy_sha256": H64,
  "schema": "GFP_BACKUP_ENVELOPE_V1"
}
```

`GFP_BACKUP_SIGNATURE_V1`:

```text
{
  "algorithm": "Ed25519",
  "envelope_sha256": H64,
  "key_id": ED25519_KEY_ID,
  "schema": "GFP_BACKUP_SIGNATURE_V1",
  "signature": B64URL(64)
}
```

The Ed25519 input is the exact ASCII domain
`gfp:backup-artifact-envelope:v1\n` followed by the canonical envelope bytes.

## Canonical Application Payload

A `GFP_BACKUP_POLICY_V2` `application-backup` policy must set
`payload_contract_sha256` to
`8619826ca54cad1403dec639bfc20939f9fd1415ad9c05fd54db37a80b17fa27`.
This is lowercase SHA-256 over the exact ASCII preimage below, with no BOM,
LF line endings, and the shown final LF. The two occurrences of `\n` are two
literal ASCII characters, backslash and lowercase `n`, not embedded line
feeds.

```text
contract=GFP_APPLICATION_BACKUP_PAYLOAD_CONTRACT_V1
contract-bytes=ASCII:no-BOM:LF-lines:final-LF
payload-schema=GFP_APPLICATION_BACKUP_PAYLOAD_V1
integer-encoding=unsigned-big-endian
escape-notation=backslash-n-means-one-line-feed-octet
octet-notation=two-lowercase-hex-digits-for-one-octet
magic=GFP_APPLICATION_BACKUP_PAYLOAD_V1\n
minimum-encoded-size=577
maximum-encoded-size=1099511627776
chunk-size=1048576
stream=magic:member-0:member-1:member-2:member-3:member-4:member-5:member-6:member-7:global-end:EOF
member-0=mysql.sql
member-1=app-data.tar
member-2=secrets.tar
member-3=mysql-tls.tar
member-4=deploy-config.tar
member-5=environment.env
member-6=images.txt
member-7=bind-files.txt
member-name-encoding=ASCII
member-grammar=member-begin:zero-or-more-member-chunk:member-end
member-begin=01:uint8-ordinal:uint8-name-length:name
member-begin-rules=ordinal-fixed-by-stream:name-length-exact:name-exact
member-chunk=02:uint8-ordinal:uint32-sequence:uint32-length:data
member-chunk-rules=ordinal-fixed-by-stream:sequence-starts-0:sequence-increments-1:length-1..1048576:each-nonfinal-chunk-length-1048576
empty-member=zero-chunks:chunk-count-0:size-0:sha256-e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
member-end=03:uint8-ordinal:uint32-chunk-count:uint64-size:sha256-32
member-end-rules=ordinal-fixed-by-stream:chunk-count-exact:size-exact:sha256-over-member-data
global-end=04:uint8-member-count:uint64-member-data-size:uint64-encoded-size:manifest-sha256-32
global-end-rules=exactly-once:member-count-8:member-data-size-sum-exact:encoded-size-includes-magic-all-frames-and-global-end-and-equals-stream-size
manifest-domain=gfp:application-backup-payload-manifest:v1\n
manifest-entry=name:00:uint64-size:sha256-32
manifest-rules=one-entry-per-member-in-fixed-stream-order:sha256-over-domain-and-all-entries
sha256-encoding=32-raw-octets
payload-size=complete-encoded-stream-octet-count
payload-sha256=sha256-over-complete-encoded-stream
closed-world-rule=unknown-duplicate-missing-out-of-order-or-additional-member-or-frame-rejected
trailing-rule=global-end-followed-by-exact-EOF:no-extension-frames:no-trailing-octets
```

Both V2 seal and independent readback parse and validate this framing from the
same bounded plaintext stream that is encrypted or hashed. They do not create
a plaintext payload file or expose member bytes as output.

All integers below are unsigned big-endian. The stream begins with the exact
ASCII bytes `GFP_APPLICATION_BACKUP_PAYLOAD_V1\n`, followed by these eight
members in fixed zero-based ordinal order:

```text
0 mysql.sql
1 app-data.tar
2 secrets.tar
3 mysql-tls.tar
4 deploy-config.tar
5 environment.env
6 images.txt
7 bind-files.txt
```

Each member begins with:

```text
01 | ordinal:u8 | name_length:u8 | name:name_length
```

Member data is split independently of producer `Read` boundaries into
1,048,576-byte chunks. Every chunk except the final chunk of a member must have
that exact size. An empty member has no chunk frame. Chunk sequence starts at
zero:

```text
02 | ordinal:u8 | sequence:u32 | length:u32 | data:length
```

Each member ends with a trailer that binds its canonical name/ordinal through
the enclosing order and binds its content directly:

```text
03 | ordinal:u8 | chunk_count:u32 | size:u64 | sha256:32
```

After all eight members, the stream has exactly one global trailer:

```text
04 | member_count:u8 | member_data_size:u64 | encoded_size:u64 |
manifest_sha256:32
```

`member_count` is exactly eight. `member_data_size` is the sum of member data
bytes. `encoded_size` includes the magic, every frame, and the global trailer.
The manifest digest input is ASCII
`gfp:application-backup-payload-manifest:v1\n`, then for every member in fixed
order: its name, one NUL byte, `size:u64`, and its 32 raw SHA-256 bytes. The
global trailer must be followed by exact EOF. The complete encoded stream,
including framing and trailers, is limited to 1 TiB and is the value bound by
the policy's `payload_sha256` and `payload_size`.

The minimum 577-byte stream has all eight members empty. Its complete encoded
stream SHA-256 is
`d2dd17519eefe443da50c4565eaa983cb99d89f3dc87252aa8e1690558b529ec`.

Unknown, duplicate, missing, out-of-order, oversized, truncated, trailing, or
noncanonical chunk/member frames are rejected. The framing producer remains an
internal implementation detail; there is no general encode-to-file,
decrypt-to-stdout, or member extraction API. The guarded `Backup.sh
--reference-test` profile regenerates all eight deterministic members twice
through exact private FIFOs. The first pass writes only the closed Policy V2;
the second pass frames directly into encryption and must match the first-pass
digest and size before commit. Both the CLI flag and the process-only
`GFP_ALLOW_REFERENCE_BACKUP_TEST_ONLY=1` gate are mandatory. Generic policy
creation and stdin sealing reject application artifacts so this path cannot be
replaced with a persisted plaintext payload. This profile remains reference-only
and does not become production-capable through canonical framing.
The application-volume helper uses Docker's `none` log driver so its tar stream
is not copied into daemon container logs. Source-closure hashes and the continuous
database lock are revalidated after measurement, after seal, and before lock
release; a known closure mismatch is therefore rejected before reconciliation.
Before stopping the application, `reference validate-backend` performs a
read-only unknown-state probe and a complete backend open under the dedicated
identity; any unknown, busy, damaged, or unsafe backend fails the profile.
The continuous MySQL session disables automatic reconnect, records its exact
connection ID at lock acquisition, and requires every named-lock owner proof to
equal that ID. The app-data container is synchronously created before its
bounded producer session and is then only started/attached, eliminating a late
daemon-side create after producer cancellation.

## Reference Backend Protocol

Create request, ready response, storage receipt, readback request/response,
and claim request/response are closed records:

```text
GFP_BACKUP_REFERENCE_CREATE_REQUEST_V1 = {
  "artifact_id": ID, "backend_id": ID, "policy_sha256": H64,
  "request_id": ID, "schema": "GFP_BACKUP_REFERENCE_CREATE_REQUEST_V1"
}

GFP_BACKUP_REFERENCE_CREATE_READY_V1 = {
  "artifact_id": ID, "backend_id": ID, "production_capable": false,
  "request_sha256": H64, "schema": "GFP_BACKUP_REFERENCE_CREATE_READY_V1",
  "stage_id": ID
}

GFP_BACKUP_REFERENCE_STORAGE_RECEIPT_V1 = {
  "artifact_id": ID, "backend_id": ID,
  "backend_kind": "reference-filesystem", "ciphertext_sha256": H64,
  "ciphertext_size": positive bounded integer,
  "create_request_sha256": H64, "envelope_sha256": H64,
  "policy_sha256": H64, "production_capable": false,
  "schema": "GFP_BACKUP_REFERENCE_STORAGE_RECEIPT_V1",
  "signature_sha256": H64, "storage_revision": H64
}

GFP_BACKUP_REFERENCE_READBACK_REQUEST_V1 = {
  "artifact_id": ID, "backend_id": ID, "policy_sha256": H64,
  "registry_sha256": H64, "request_id": ID,
  "schema": "GFP_BACKUP_REFERENCE_READBACK_REQUEST_V1"
}

GFP_BACKUP_REFERENCE_READBACK_RESPONSE_V1 = {
  "artifact_id": ID, "backend_id": ID, "production_capable": false,
  "receipt_sha256": H64, "request_sha256": H64,
  "schema": "GFP_BACKUP_REFERENCE_READBACK_RESPONSE_V1",
  "storage_revision": H64
}

GFP_BACKUP_REFERENCE_CLAIM_REQUEST_V1 = {
  "artifact_id": ID, "backend_id": ID, "claim_id": ID,
  "identity_key_id": AGE_KEY_ID, "readback_response_sha256": H64,
  "receipt_sha256": H64, "registry_sha256": H64,
  "schema": "GFP_BACKUP_REFERENCE_CLAIM_REQUEST_V1",
  "storage_revision": H64
}

GFP_BACKUP_REFERENCE_CLAIM_RESPONSE_V1 = {
  "artifact_id": ID, "backend_id": ID, "claim_id": ID,
  "production_capable": false, "request_sha256": H64,
  "schema": "GFP_BACKUP_REFERENCE_CLAIM_RESPONSE_V1",
  "storage_revision": H64
}

GFP_BACKUP_REFERENCE_COMMIT_INTENT_V1 = {
  "artifact_device": positive integer, "artifact_id": ID,
  "artifact_inode": positive integer, "create_request_sha256": H64,
  "policy_sha256": H64, "receipt_sha256": H64,
  "schema": "GFP_BACKUP_REFERENCE_COMMIT_INTENT_V1",
  "stage_id": ID, "storage_revision": H64
}

GFP_BACKUP_REFERENCE_CLAIM_RECORD_V1 = {
  "claim": BASE64URL(CLAIM_REQUEST),
  "readback_request": BASE64URL(READBACK_REQUEST),
  "readback_response": BASE64URL(READBACK_RESPONSE),
  "schema": "GFP_BACKUP_REFERENCE_CLAIM_RECORD_V1"
}
```

The backend computes the receipt from the ciphertext and canonical metadata it
actually stored; a caller cannot supply a receipt. `storage_revision` is
SHA-256 over the exact create request, policy, envelope, signature, and ASCII
ciphertext digest, with one NUL byte appended after each part. The claim path
is not a public backend operation. It is exposed only by the exact readback
session and binds that session's response, receipt, registry, storage revision,
selected recipient identity, and claim ID. A durable artifact claim is
create-only. A retry with the same claim ID and durable artifact bindings is
idempotent; a different claim ID returns replay rejection. The durable claim
record retains the exact original claim, readback request, and readback response
as bounded canonical base64url members. An idempotent retry authenticates that
original response binding rather than ignoring its session-specific hash.

## Linux Filesystem Adapter

The `GFP_BACKUP_REFERENCE_BACKEND_V2` adapter pins a verified root directory
handle and performs member access
relative to verified directory handles. It uses `openat2` resolution with
no-symlink/no-magic-link constraints, `O_NOFOLLOW`, create-only files,
`O_TMPFILE`, create-only `linkat`, `renameat2(RENAME_NOREPLACE)`, and directory
`fsync`. It rejects an unavailable required syscall rather than falling back to
weaker path handling. An exclusive `flock` is acquired on the newly created root
before initialization writes any member and covers the returned backend
lifetime; an existing root uses the nonblocking form. A process-local operation
lease covers each complete create or readback/claim session. A second backend
instance or overlapping operation fails instead of crossing a sticky
unknown-state transition.

`flock` is advisory and coordinates only cooperating helper processes. The
reference root MUST be owned and accessed by a dedicated trusted operator UID;
the application, plugins, producer hooks, CI runners, interactive shells, other
workloads, and writable bind mounts MUST NOT share that UID or write access to
the root. A same-UID writer can ignore the lock and rewrite, unlink, or race any
member, including replacing V2 configuration with V1 configuration. Compromise
of that UID or root, same-UID noncooperation, and V2-to-V1 downgrade are outside
the reference threat model and require permanent root quarantine. These limits
do not change `production_capable=false`, `off_host=false`, or production
`NO_GO`.

Existing `GFP_BACKUP_REFERENCE_BACKEND_V1` roots remain readback/claim-only so
previously stored legacy evidence is not stranded. They reject every new seal
and do not gain V2 journal or production properties. Their historical raw claim
record is accepted only on a V1 root; every V2 root requires the bound claim
wrapper above.

Backend directories, including separate artifact, commit-record, and legacy
claim staging directories, must be owned by the effective UID/GID, mode `0700`, and
have no POSIX ACL. Stored members must be regular files owned by the effective
UID/GID, mode `0600`, have one hard link, and have no POSIX ACL. Ancestors must
be root-owned or effective-identity-owned and not group/world writable, except
for a root-owned sticky directory. The adapter rejects extra root or artifact
members and refuses to open a backend with nonempty staging state.

Artifact and commit-record publication are staging-to-final and create-only.
Claim publication links a synchronized anonymous inode create-only into the
final `claims` directory, so a crash before the link leaves no visible partial
claim. The operation-state boundaries are:

- Before the artifact publication rename, ordinary failure is returned only
  after every staged member and directory is removed and the staging parent is
  synchronized. If cleanup cannot be proven, the result is
  `STAGING_UNKNOWN`.
- From the first artifact publication rename attempt onward, or if a successful
  commit returns a receipt that cannot be authenticated, the result is
  `COMMIT_UNKNOWN` unless the complete success result is validated.
- Claim create-only link or post-publication synchronization uncertainty returns
  `CLAIM_UNKNOWN`. A pre-link anonymous claim disappears on close or crash and
  has no published outcome.

Unknown state is sticky for the open backend. The caller must close it and must
not automatically delete staging evidence, retry, roll back, reuse the artifact
ID, or re-seal. A later open synchronizes and revalidates empty staging before
clearing an acknowledged cleanup failure; visible artifact or legacy claim
staging remains unknown. Before publication, artifact abort returns success only
after both the stage path and commit-intent path are proven absent and both
parents are synchronized.

Before artifact publication, a closed canonical commit-intent record is staged
and synchronized in `.commit-staging`, then create-only renamed into the
dedicated `commits` directory. The destination parent is synchronized before
the source parent; both the final bytes and staged-path absence are revalidated.
It binds the stage ID, artifact ID, exact staged directory device/inode, create
request, expected policy, receipt, and storage revision. A crash before a
complete staged intent can be recovered only by `reference reconcile-commit`,
which reconstructs the exact record from the complete pinned artifact stage; a
partial staged record is never accepted as evidence. Receipt validation by the
sealing process does not resolve this intent: the backend remains
`COMMIT_UNKNOWN`, and ordinary open refuses it.

Only `reference reconcile-commit` may open that exact single attempt. It
first performs a read-only unknown-state probe and validates the context,
canonical policy, complete registry policy, signing key, selected recipient
identity, and all CLI input files. Invalid input preserves any probed unknown
classification and cannot publish an artifact, intent, or final proof. With
valid input, reconciliation performs a complete independent signature, recipient decryption, V2 application
canonical framing, payload hash/size, stable-member, exact-policy, receipt,
directory-entry, and device/inode readback without plaintext output or claim. It
then stages an identical final proof in `.commit-staging`, synchronizes it,
publishes it to `commits` with `RENAME_NOREPLACE`, synchronizes the destination
parent before the source parent, and revalidates the final proof and empty
staging path. A partial staged intent or proof may be removed and rebuilt only
by reconciliation for that exact attempt; a published intent or final proof is
never replaced. Published intent and final proof are append-only and are not
deleted automatically. An exact pair is clean restart evidence, and repeating
reconciliation after response loss performs the full readback again and is
idempotent. Malformed, multiple, mismatched, replaced, or unverifiable
journal/artifact evidence remains fail-closed.
V1 transport and legacy V1 application payloads retain their documented opaque
payload semantics; the later guarded application generation profile must require
Policy V2 and cannot treat a generic V1 reconciliation status as canonical
application-framing evidence.

Successful reconciliation emits one canonical JSON object with
`claimed=false`, `production_capable=false`, `production_gate="NO_GO"`, the
verified `artifact_id` and `identity_key_id`, and status
`COMMIT_RECONCILED_CHECKED_NOT_CLAIMED`. A legacy Policy V1 application instead
uses
`LEGACY_APPLICATION_COMMIT_RECONCILED_CHECKED_NOT_CLAIMED_REFERENCE_READBACK_ONLY`.
Failure to deliver the complete success object is `COMMIT_UNKNOWN`; no partial
or failed output delivery is proof that the caller received the durable result.

A claim is fully written and synchronized in an anonymous inode, then published
with a create-only `linkat` into `claims`. The final directory is synchronized
and the final bytes, inode identity, link count, and complete wrapper closure are
revalidated before success. A crash or ordinary failure before the link leaves
no visible staged record; an uncertain link or directory synchronization returns
`CLAIM_UNKNOWN`, and reopen synchronizes and revalidates the final claim before
an idempotent retry. A damaged existing final claim is tamper, not replay.
Readback verifies the exact member set, canonical metadata, all hashes and
sizes, detached signature, recipient decryption, payload hash/size, stable
opened-file metadata, and the same metadata bytes again before a claim can be
consumed.

## Remaining Production Blocks

This implementation does not provide a production-capable immutable off-host
backend, independent production trusted-control deployment, production member
profile, unpublished restore acceptance profile/client, or restore and
publication state-machine integration. The guarded deterministic producer is
only a reference test path with `off_host=false`, `production_capable=false`,
and `production_gate=NO_GO`. The fixed production `NO-GO` messages in the
deployment scripts remain in force.
