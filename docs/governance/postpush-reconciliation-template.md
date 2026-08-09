# Post-Push Reconciliation

- Reconciliation object schema: `LAYER_C_RECONCILIATION_V1`
- Reconciliation signature usage: `LAYER_C`
- Project/repository immutable identity:
- Project-current candidate ID:

This template creates immutable Layer C after an authorized source push. First finalize a post-push evidence payload (remote/CI/artifact raw records), then a manifest that inventories only that payload, then this reconciliation body referencing the manifest. A detached envelope hashes and signs the finalized reconciliation body; none of those later objects is inventoried by or written back into an earlier object. Layer C is not an independent audit and grants no action authorization.

## Bound Inputs

- Reconciliation ID:
- Candidate commit/tree and governance generation:
- Layer A proposal receipt SHA-256:
- Layer B attestation SHA-256:
- Layer B detached envelope and trusted completion-receipt SHA-256:
- Layer B body/envelope/signature/completion time and pinned-time-authority verification: `PASS/FAIL`:
- Accepted Layer B installation request/receipt SHA-256 and installed proposed `RELEASE_EVIDENCE_CLOSURE_V1` canonical-body path/SHA-256 under the sole authoritative semantic grammar in `docs/requirements-v1.md` `REQ-SUPPLY-002`, as referenced by `solo-review-attestation-template.md` section `Authoritative RELEASE_EVIDENCE_CLOSURE_V1 Schema Reference`:
- Expected prior candidate-status version/hash and initialization service-receipt SHA-256:
- Project-current candidate sequence, adopted-baseline register hash, and structured status tuple verification: `PASS/FAIL`:
- `SOURCE_PUSH` authorization ID and SHA-256:
- Authorization decision/action/signature/window/target verification: `PASS/FAIL`:
- Atomic claim ID/SHA-256/store receipt and verification: `PASS/FAIL`:
- Static `EFFECT_TRANSITION_INTENT_V1`, finalized `DISPATCH_PERMIT`, witness-derived `EFFECT_RESOLVED_TRANSITION_PLAN_V1`, current-Q proposal checkpoint, three-slot instantiated exact state, pre-finalized no-later-hash commit/outbox, atomic transfer mark, detached receipt, and current-Q final checkpoint verification; intent -> plan -> instantiated-state equality holds and active state has no outbox/commit/receipt/checkpoint/resulting-head/root hashes: `PASS/FAIL`:
- Source-push provider `SOURCE_REF_COMPLETION` body/signature/raw-object SHA-256 plus distinct newer independent `SOURCE_REF_OBSERVATION` body/signature/raw-object SHA-256, strictly higher native watermark, and pinned provider/provider-verifier trust, custody-disjointness, and exact-ref equality verification result:
- CAS `ACTION_OUTCOME_RECEIPT` path/SHA-256 and verification against the exact earlier final activation plus both source-ref evidence objects:
- MAINT descriptive receipt body/envelope/signature SHA-256 and verification (non-authoritative but mandatory):
- Result is `EXECUTED/EXECUTED_OBSERVED`, action is `SOURCE_PUSH`, and authorization/claim/final activation are uniquely consumed: `PASS/FAIL`:
- Executed baseline-adoption chain from source authorization re-verifies and binds this exact candidate governance file set: `PASS/FAIL`:

## Remote Identity

- Immutable repository ID and exact `refs/heads/...`:
- Authorized expected old OID and new OID:
- Observed ref and commit:
- Remote-ref equality and compare-and-swap result: `PASS/FAIL`:
- Ruleset/workflow-trigger-graph identity remains equal to authorization: `PASS/FAIL`:
- Independent provider evidence proves ref CAS, immutable target-policy revision, idempotency key, and server-side not-after UTC were enforced atomically: `PASS/FAIL`:
- Observation command/API, trusted UTC, output path, and SHA-256:

## Required CI And Artifacts

- Required-check policy/ruleset identity and SHA-256:
- Workflow/action identities fixed to full commit SHA: `PASS/FAIL`:
- CI run and attempt IDs:
- CI source commit equality result: `PASS/FAIL`:
- Required check conclusions: `PASS/FAIL`:
- Artifact names and digests:
- Artifact-to-source binding result: `PASS/FAIL`:
- SBOM paths and SHA-256:
- `ARTIFACT_SIGNATURE_V1` and `PROVENANCE_ATTESTATION_V1` body/signature/trust-record paths and SHA-256:
- Artifact/provenance schema-usage-project-candidate-artifact-source-builder-predicate equality and verifier binary/configuration/schema-profile hashes: `PASS/FAIL`:
- Reciprocal artifact/provenance role-swap, shared-key/disjoint-set, dual-role-record, wrong-key, MAINT-key, cross-project, cross-artifact, wrong-object, and wrong-predicate negative verification set: `PASS/FAIL`:
- CI log and metadata manifest SHA-256:

## Canonical Release Evidence Closure

- Actual canonical `RELEASE_EVIDENCE_CLOSURE_V1` body path and SHA-256:
- Sole authoritative `REQ-SUPPLY-002` equality, including exactly the top-level `schema`, `project`, `candidate`, `tag`, and `roles`, and exactly one root for each role in required ASCII sort order: `CHECKSUMS_V1`, `DISTINCT_EXISTENCE_ANCHORS_V1`, `EXACT_CANDIDATE_GOVULNCHECK_V1`, `EXACT_RELEASED_CONTAINER_SCAN_V1`, `LICENSES_NOTICES_SOURCE_AVAILABILITY_V1`, `PROVENANCE_V1`, `PUBLIC_VERIFICATION_MATERIAL_V1`, `SBOM_V1`, and `SIGNATURES_V1`: `PASS/FAIL`:
- Actual root/leaf set is derived exclusively and completely from finalized post-push payload bytes and the manifest; every array obeys its declared `SET_JCS` or `ORDERED` mode, and exact `argv` is never sorted. It includes both immutable scan-database snapshot bytes/identities/hashes, every required transcript, and for every `obligation_class=PRODUCT` artifact, but no terminal EVIDENCE artifact, exactly one exit-zero known-good profile plus exactly one reproducible one-variable tamper case for each enum `ARTIFACT|SIGNATURE|ARTIFACT_SIGNATURE_KEY|COMMAND_ARGV|PROVENANCE|PROVENANCE_KEY`: `PASS/FAIL`:
- Actual artifact-signature and provenance set, including every exact pairwise-distinct existence-anchor subject/token/inclusion/checkpoint/verification-transcript/trust-version tuple, has no missing, extra, shared, wrong-purpose, post-expiry, or post-hoc member: `PASS/FAIL`:
- Actual canonical closure bytes are byte-for-byte equal to the exact proposed canonical closure bytes bound by the accepted installed Layer B: `PASS/FAIL`:

This template does not restate or alter that schema. It validates `REQ-SUPPLY-002` closure first, applies the requirement-defined array ordering, serializes the object with RFC 8785 property ordering, and compares the resulting bytes. Missing, extra, duplicate, placeholder, `expected`/`planned`, mutable, reordered-array, roll-up-substituted, or semantically equivalent but byte-different data is unequal and fails closed.

`G-CI-POSTPUSH` independently validates only the executed source-push chain and the actual post-push closure just derived from raw payload bytes. It validates every exact role/root/leaf, database snapshot, verification transcript, pairwise-distinct anchor, and pinned trust version, canonicalizes the complete object, and compares its bytes to the actual proposed pre-push closure accepted with Layer B. Hash equality alone is insufficient. It never requires or consumes a real `PUBLIC_RELEASE` authorization, claim, effect proposal, final activation, provider `RELEASE_COMPLETION`, independent `RELEASE_OBSERVATION`, or Release `ACTION_OUTCOME_RECEIPT`; those events are later and outside Layer C. Any source-push-chain, set, anchor, trust-version, canonicalization, or byte mismatch makes `G-CI-POSTPUSH=PROVEN_FAIL`, overall Layer C `FAIL`, and the candidate defective. Repair requires a new candidate and the full unchanged 24-hour Layer B cooling process; a replacement closure, Layer B record, Layer C candidate, status event, or post-push reconciliation cannot shortcut that requirement.

The real `PUBLIC_RELEASE` exact-equality protocol is a later acyclic five-effect/proof-boundary sequence outside `G-CI-POSTPUSH`: authorization, claim, the final atomic activation/logical-transfer transaction that inserts the pre-finalized `EFFECT_ACTIVATION_COMMIT_V1`, provider `RELEASE_COMPLETION`, and a distinct newer independent provider-verifier `RELEASE_OBSERVATION`. Between claim and final activation, inert proposal creation is a separate fourth CAS current-state admission, but no effect/proof boundary or active result. The later CAS outcome normalization rechecks all admissions and five effect/proof boundaries and may be favorable only from both completion and observation; outcome/map convergence is not a sixth effect/proof boundary. Physical dispatch occurs only after the detached receipt and distinct current-Q activation checkpoint and is not fused with logical transfer; checkpoint delay, crash, selector/revocation arrival, and delivery failure in that interval are mandatory conservative-convergence cases. The prepush `G-RELEASE-PROMOTE` exercises the same protocol only in a provider-emulator/isolated `TEST` sandbox and additionally verifies adjacent-boundary races plus later CAS outcome/map convergence. `G-CI-POSTPUSH` consumes the preceding real `SOURCE_PUSH` chain only as its causal source/remote-identity proof. Every real tag/Release/deployment/migration/recovery/containment or other post-source-push Layer D object and condition is excluded from M7 membership and inputs; none is a Layer C input or prerequisite of post-push closure equality.

## Gate And Final Aggregates

- Active `G-CI-POSTPUSH` traceability clause conclusions attachment SHA-256:
- `GC-CI-POSTPUSH` contract conclusion and evidence SHA-256:
- Every same-generation active clause and contract mapped to `G-CI-POSTPUSH` is `PROVEN_PASS`: `YES/NO`:
- `G-CI-POSTPUSH` conclusion: `PROVEN_PASS/PROVEN_FAIL`:
- `G-CI-POSTPUSH` actual-set/anchor validation and byte-exact accepted-Layer-B closure-equality proof attachment SHA-256:
- Candidate-pinned `gate-aggregates.csv` SHA-256:
- Aggregate Gate/child/FINDING expansion, exact Critical/High finding membership, M0A-only closure-set exclusion, cycle/unknown-member validation: `PASS/FAIL`:
- Phase-local `FINDING_CLOSURE_V1` attachment path/SHA-256 and exact B-01 through B-11 `VERIFIED` result from finalized Gate/Test/disposition inputs, with no containing-aggregate or later-object reference:
- M7 final aggregate conclusion:
- Public deployment final aggregate conclusion:
- Production migration final aggregate conclusion:
- Machine-readable aggregate conclusions attachment SHA-256:

## Reconciliation Conclusion

- Post-push manifest SHA-256:
- Source-push authorization/claim/final-activation package/independent provider evidence/CAS `ACTION_OUTCOME_RECEIPT`/exact descriptive-result binding conclusion: `PASS/FAIL`:
- Remote identity conclusion: `PASS/FAIL`:
- CI conclusion: `PASS/FAIL`:
- Artifact/provenance conclusion: `PASS/FAIL`:
- Canonical release-evidence actual-set/anchor/accepted-Layer-B byte-equality conclusion: `PASS/FAIL`:
- Candidate defect discovered: `YES/NO`:
- Overall Layer C conclusion: `PASS/FAIL`:
- Requested terminal-state transition: `VALID/INVALIDATED`:
- Limitations:
- Maintainer identity and signing key fingerprint:
- Pinned trust-root record SHA-256:

The reconciliation body ends above. `G-CI-POSTPUSH` and its deterministic aggregates evaluate only the finalized evidence payload, manifest, executed source-push chain, remote/CI/artifact facts, actual post-push closure, accepted Layer B actual proposed closure, and conclusion attachments available at this point. They do not require this body's not-yet-created envelope, signature, status event, or service receipt, and they do not require any future real `PUBLIC_RELEASE` event or result. A separate `DETACHED_SIGNATURE_ENVELOPE_V1` records every policy-required field including signed-object schema/usage/project identity, body SHA-256, signature algorithm, canonical signer key ID, detached signature path/hash, pinned trust-root hash, verifier binary/configuration/schema-set hash, and result. Publish that finalized envelope through a MAINT-signed `STATUS_EVENT_V1`/`STATUS_EVENT` candidate-status event submitted to CAS; CAS checks the unique project-current candidate and exact prior version/hash, advances the project action-ledger, and returns a typed `CANDIDATE_STATUS_RECEIPT`. Valid envelope/status-event/service-receipt verification is an outer acceptance condition for the new Layer C status, not an input to `G-CI-POSTPUSH`. These detached objects are never written back into Layer C.

Layer C acceptance records the exact actual `RELEASE_EVIDENCE_CLOSURE_V1` canonical bytes/SHA-256, the accepted Layer B proposed bytes/SHA-256, and the `G-CI-POSTPUSH` actual-set, anchor, trust-version, and byte-equality `PASS` proof. CAS must reject favorable Layer C acceptance unless all are present and byte-for-byte equal; it cannot accept a replacement or merely hash-equivalent closure.

`G-CI-POSTPUSH` may be `PROVEN_PASS` only when every active mapped clause/contract has a bound executable profile and successful receipt. Overall `PASS` requires Layer B/current status, the source-push authorization/claim/final activation package, independent source-ref provider evidence, exact source-push CAS outcome, mandatory descriptive-result binding, remote, CI, artifact, provenance, database-snapshot, verification-transcript, existence-anchor, trust-version, byte-exact accepted-Layer-B closure equality, aggregate validation, and conclusions attachments to pass. Real Release completion, observation, and outcome evidence is forbidden as an input. A candidate defect requires invalidation; aggregate or closure mismatch blocks. Later monotonic defect intent can rebase across unrelated head changes and cancels only an intersecting reservation. Layer C binds immutable Layer A/B hashes and the exact accepted Layer B proposed closure bytes; it never rewrites Layer A or Layer B.

## Typed Defect Or Recall Event

A later event body is canonical `STATUS_EVENT_V1` with `usage=STATUS_EVENT`, immutable project identity, and signed `event_type=LAYER_C_PUBLICATION|DEFECT|RECALL`; unknown event types and missing/forbidden fields fail closed. `LAYER_C_PUBLICATION` binds exact prior candidate/status/head and Layer C hashes and forbids selector/containment fields. Monotonic `DEFECT/RECALL` instead bind event ID, observed candidate/status/head for audit, evidence hash, one selector/reason, and trust root; they never supply affected lists. CAS maps event ID create-only to body hash, returns identical receipt first, rejects conflict, and under serialization rebases the monotonic intent onto the then-current head/status while recomputing the complete affected set. Unrelated outcome/candidate appends cannot starve urgent intake. One transaction emits applicable reservation termination, directive, permit marks, queue entries, fences, status and all prior/new versions. VEX/external schedules use the same candidate-independent affected-set semantics.
