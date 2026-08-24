# Backup Artifact Wire Contract

This document is a subordinate implementation reference for
`internal/backupartifact` and `cmd/backupartifact`. The product, security,
production-eligibility, and release authority remains
`docs/mvp-requirements.md`. Nothing here makes the reference filesystem
backend production-capable or authorizes backup, restore, publication, or
rollback operations.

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
- The filesystem adapter is not connected to `deploy/scripts/Backup.sh`, any
  restore script, the application runtime, or a production storage service.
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

The implementation rejects any record over 1 MiB. A payload must be in
`1..1099511627776` bytes (1 TiB). Ciphertext must be no larger than the payload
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

`GFP_BACKUP_POLICY_V1`:

```text
{
  "artifact_id": ID,
  "artifact_kind": "application-backup" | "transport-identity",
  "backup_point_id": ID,
  "candidate_sha256": H64,
  "captured_at": UTC,
  "payload_contract_sha256": H64,
  "payload_sha256": H64,
  "payload_size": 1..1099511627776,
  "policy_id": ID,
  "recipient_set_sha256": H64,
  "recipients": [RecipientRecord, ...],
  "schema": "GFP_BACKUP_POLICY_V1",
  "signing_key_id": ED25519_KEY_ID,
  "transport_mode": "direct-http" | "direct-https" | "direct-dual" | "trusted-proxy"
}
```

Each `RecipientRecord` is exactly `{"key_id":AGE_KEY_ID,"recipient":STRING}`.
The array is nonempty, strictly ordered by key ID, and contains no duplicate
recipient. `recipient_set_sha256` is SHA-256 over ASCII
`gfp:backup-recipient-set:v1\n` followed by the canonical recipient-array
bytes.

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
```

The backend computes the receipt from the ciphertext and canonical metadata it
actually stored; a caller cannot supply a receipt. `storage_revision` is
SHA-256 over the exact create request, policy, envelope, signature, and ASCII
ciphertext digest, with one NUL byte appended after each part. The claim path
is not a public backend operation. It is exposed only by the exact readback
session and binds that session's response, receipt, registry, storage revision,
selected recipient identity, and claim ID. A durable artifact claim is
create-only. A retry with the same claim ID and durable artifact bindings is
idempotent; a different claim ID returns replay rejection.

## Linux Filesystem Adapter

The adapter pins a verified root directory handle and performs member access
relative to verified directory handles. It uses `openat2` resolution with
no-symlink/no-magic-link constraints, `O_NOFOLLOW`, create-only files,
`renameat2(RENAME_NOREPLACE)`, and directory `fsync`. It rejects an unavailable
required syscall rather than falling back to weaker path handling.

Backend directories, including separate artifact and claim staging
directories, must be owned by the effective UID/GID, mode `0700`, and
have no POSIX ACL. Stored members must be regular files owned by the effective
UID/GID, mode `0600`, have one hard link, and have no POSIX ACL. Ancestors must
be root-owned or effective-identity-owned and not group/world writable, except
for a root-owned sticky directory. The adapter rejects extra root or artifact
members and refuses to open a backend with nonempty staging state.

Artifact and claim publication are staging-to-final and create-only. A claim
is fully written, synchronized, reread, and then atomically published with
`RENAME_NOREPLACE`; an existing claim observer synchronizes both directories
before returning, and a damaged existing final claim is tamper, not replay.
Any non-success artifact rename result returns an unknown durable outcome,
retains staging evidence, and cannot be removed by abort cleanup. Readback verifies the exact
member set, canonical metadata, all hashes and sizes, detached signature,
recipient decryption, payload hash/size, stable opened-file metadata, and the
same metadata bytes again before a claim can be consumed.

## Remaining Production Blocks

This implementation does not provide a production-capable immutable off-host
backend, independent trusted-control deployment, canonical application payload
producer, unpublished restore acceptance profile/client, or restore and
publication state-machine integration. The fixed production `NO-GO` messages
in the deployment scripts remain in force.
