# Authenticated External Disposition

Use this immutable record when a Gate requires CRED_OWNER or LEGAL authority. A path, hash, maintainer checkbox, or unauthenticated statement is insufficient.

- Object schema: `EXTERNAL_DISPOSITION_V1`
- Signature usage: `CRED_OWNER/LEGAL` (must equal the signed `Role`)
- Project/repository immutable identity:

## Actor And Authority

- Disposition ID:
- Role: `CRED_OWNER/LEGAL`:
- Actor legal or accountable identity:
- Authority basis:
- Authority-verification evidence path and SHA-256:
- Actor signing-key fingerprint:
- Verifier-preconfigured external authority trust-record path and SHA-256:

For `CRED_OWNER`, authority evidence must prove current control of the exact credential/account through a non-secret provider/account-specific random challenge, provider event sequence, and trusted UTC no more than 24 hours before signing; never copy the credential into evidence. The same person may act as MAINT only with a separately provisioned CRED_OWNER key/trust record. `Expiry=NONE` is valid only with a provider-terminal receipt proving the exact credential cannot authenticate or be reactivated. For `LEGAL`, authority evidence must identify the qualified person/provider, jurisdiction, engagement basis, and scope; MAINT self-assertion is not qualified legal disposition.

## Exact Scope And Decision

- Candidate commit/tree:
- Layer A proposal receipt SHA-256:
- Gate/finding/clause IDs:
- Credential provider/account/key ID or component/artifact/license identity:
- Question presented:
- Decision: `REVOKED/ROTATED/CONFIRMED_INACTIVE/APPROVED_WITH_OBLIGATIONS/REJECTED/NEEDS_REMEDIATION`:
- Effective UTC and provider/legal reference:
- Activation mode: `CREATE_ONLY_LAYER_B_INSTALLATION_WHEN_DUE`:
- Required obligations or remediation:
- Expiry/reassessment trusted UTC deadline and canonical selector, or `NONE`:
- Attached provider/legal evidence inventory and SHA-256:

The scope must be exact. One credential disposition cannot close another credential; one component opinion cannot close an entire release inventory unless its signed scope explicitly covers it. The verifier applies a closed role/question acceptance matrix: `REJECTED` and `NEEDS_REMEDIATION` never pass; CRED_OWNER closure accepts only applicable `REVOKED`, `ROTATED`, or an independently provider-terminal `CONFIRMED_INACTIVE`; LEGAL closure accepts only `APPROVED_WITH_OBLIGATIONS` after every obligation is mechanically proven completed or enforceably bound. Other role/decision combinations fail. A non-`NONE` expiry/reassessment trigger must contain an exact trusted UTC deadline plus a canonical selector for any publication/production closure whose safety depends on the disposition; free text is invalid.

Signing or storing this object does not activate it. Every clock observation is the canonical uncertainty interval `[earliest(now), latest(now)]` derived from signed service UTC and the pinned maximum uncertainty. Favorable Layer B installation is the sole create-only activation and is valid only when `earliest(now) >= Effective UTC`; a not-yet-due disposition remains inactive and installation changes nothing until retried at or after that boundary. For non-`NONE` expiry, activation additionally requires `latest(activation) < expiry`, and every Layer D authorization append, claim, applicable inert phase-proposal creation, applicable final phase activation, adapter credential release, provider/target acceptance, effect, mutation, and commit requires the activation receipt plus `latest(now) < expiry`. Equality at Effective UTC is allowed only when the interval's earliest bound equals it; equality at expiry, overlap, rollback, or incomparable time fails closed. Post-transfer outcome recording remains mandatory and conservative even after expiry. `NONE` remains limited to the independently provider-terminal CRED_OWNER case above.

The disposition body ends after the attachment inventory above. It does not contain its own hash, signature path, verification result, or storage receipt.

## Detached Signature Envelope

- Envelope schema: `DETACHED_SIGNATURE_ENVELOPE_V1`
- Signed-object schema/usage/project identity:
- Finalized disposition-body SHA-256:
- Signature algorithm and canonical signer key ID:
- Detached signature path and SHA-256:
- External authority trust-record SHA-256:
- Signature verifies against trust record, role usage, validity, and revocation state: `YES/NO`:
- Verification command/result and verifier binary/configuration/schema-set hash:
- Detached trusted timestamp/storage receipt path and SHA-256, project/time-authority identity, exact finalized envelope subject hash, nonce `NONE`, pinned time-authority record SHA-256, and `purpose=EXTERNAL_DISPOSITION`:

Layer B records the disposition ID/body/envelope hash, role, actor, authority result, exact question/scope, decision, obligation-completion result, signature, Effective UTC, create-only activation rule, and deadline/selector or `NONE`. Favorable installation verifies `earliest(now) >= Effective UTC`, verifies expiry strictly after `latest(activation)`, and atomically binds create-only `EXTERNAL_DEADLINE_SCHEDULE_RECEIPT` with schedule ID, disposition body/envelope hashes, source candidate/complete dependent closure, status applicability, exact scope, selector, deadline, and store version. The Layer B installation receipt binds the generated schedule receipt ID/body/object hashes and transaction/root transition. Layer D re-verifies the exact favorable matrix result, activation receipt, schedule receipt, `earliest(now) >= Effective UTC`, and `latest(now) < expiry`; a merely pending due activation is not authority. Firing is candidate-independent and applies full affected-set recall/fencing.

An unfired external schedule may be superseded only through closed `SCHEDULE_SUPERSESSION_V1` when `latest(now) < old_deadline`, the old schedule is not due, and the replacement scope and complete dependent closure are equal or more conservative. Firing and supersession serialize. If the uncertainty interval overlaps the old deadline, supersession fails closed and firing waits until `earliest(now) >= old_deadline`. At that due boundary or later, original firing has precedence regardless of stored state or arrival order; any scope removed by a proposed replacement first receives the original firing obligations. External renewal requires a new favorable disposition, and supersession atomically changes dependency/status/selector/schedule roots. Fired obligations require normal directive resolution and containment.

The expired publication disposition triggers but never blocks exact safety containment; continued publication requires a new current-candidate disposition. Target retirement is not a Layer D enum exception. `RETIREMENT_REQUIRED` and invalid-retirement-evidence state permit no recovery-containment reservation or Layer A/B installation; they permit only the direct create-only CAS `TARGET_RETIREMENT_REQUEST` path. Its finalized request, resolved plan, proposal checkpoint, and pre-finalized activation commit are inert records, not fresh authorization or transfer. Only the final atomic transaction transfers the exact request under a positive interval no longer than one hour and the bound register/target/fence/infrastructure-control values; the controller still requires the detached receipt and current-Q final checkpoint. Missing bindings/capability is `NOT_AUTHORIZED`; `present=YES` alone never passes, and all blockers and `NO-GO` conclusions remain in force.
