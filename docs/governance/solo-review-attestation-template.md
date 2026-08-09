# Solo Maintainer Cooling-Off Review Attestation

- Object schema: `LAYER_B_ATTESTATION_V1`
- Signature usage: `LAYER_B`
- Project/repository immutable identity:
- Candidate ID:

This template is prospective for candidates created under `docs/governance/finding-closure-ledger.md` v1.2 or later. A completed copy is an immutable Layer B record outside the frozen candidate. It binds one exact Layer A proposal/evidence package by hash, never modifies Layer A, and is not an independent audit. A recovery-only Layer A/B record reviews a closed plan and scope; a `FRESH_TARGET_PLAN` is such a plan, not a direct request or effect. Neither form itself issues a Layer D authorization, a direct target-retirement request, a direct fresh-target request, or any infrastructure/target evidence.

## Identity

- Maintainer identity:
- Maintainer role or project authority:
- Verifier-preconfigured MAINT trust-root record path and SHA-256:
- Maintainer signing key matches pinned trust root and `LAYER_B` usage: `YES/NO`
- Implementer identity:
- Reviewer identity:
- Same-person implementation and review disclosed: `YES`
- Review mode: `SOLO_COOLOFF`
- Independent audit claimed: `NO`
- Candidate commit:
- Candidate tree:
- Candidate parent:
- Candidate subject:
- Governance generation:
- Candidate purpose: `ORDINARY/RECOVERY_CONTAINMENT/FRESH_TARGET_PLAN`:
- CAS candidate-reservation ID and monotonic sequence:
- Signed reservation request/service-receipt path and SHA-256:
- Reservation kind and binding: `ORDINARY/RECOVERY_CONTAINMENT/FRESH_TARGET_PLAN`; exact commit/tree, predecessor candidate, action head, and project slot, plus the exact `RECOVERY_BLOCKED` target-register version/hash for reviewed Layer D recovery or the exact current trustworthy `RETIRED_TOMBSTONE` register and complete non-reclassified retirement chain for `FRESH_TARGET_PLAN`: `PASS/FAIL`:
- Recovery-only Layer D action type and artifact/runbook/checksum/current state/expected-safe-state/scope hash, or non-Layer-D `FRESH_TARGET_PLAN` identity, later direct `FRESH_TARGET_REQUEST` identity, old trustworthy tombstone, immutable new-target identity, planned candidate/artifact/config/schema closure, non-serving policy, strictly higher fresh fence, one-hour request-window bounds, and infrastructure-control bindings, or `NOT_APPLICABLE`:
- Layer A payload inventories the exact recovery-only inputs above: `YES/NO/NOT_APPLICABLE`:
- Candidate bundle SHA-256:
- Evidence run ID:
- Layer A manifest SHA-256:
- Layer A sealed package SHA-256:
- Layer A proposal receipt SHA-256:
- Layer A trusted timestamp token path and SHA-256:
- Trusted timestamp mechanism and verifier identity:
- Pinned trusted-time authority record path and SHA-256:
- Timestamp token binds `purpose=LAYER_A_PROPOSAL`, project identity, exact final proposal receipt SHA-256, and nonce `NONE`: `YES/NO`
- Random review-session nonce:
- Trusted review-start token path and SHA-256:
- Review-start token binds `purpose=REVIEW_START`, project identity, exact `proposal receipt SHA-256 + nonce`: `YES/NO`

A `FRESH_TARGET_PLAN` reservation may be created from the exact current trustworthy `RETIRED_TOMBSTONE` named above. Reservation and later Layer B installation preserve that tombstone, its register version/hash, complete retirement chain, fence, and potentially relevant history byte-for-byte and grant no effect, request, target creation, credential release, route, serving state, or Layer D authority. `FRESH_TARGET_PLAN` uses the same proposal token, review-start token, and 24-hour cooling proof as every other Layer B candidate; it has no shortened, inherited, or tombstone-based cooling exception.

## Timing

- Canonical trusted proposal uncertainty interval `I(proposal)=[earliest(proposal), latest(proposal)]`:
- Derived review-not-before lower bound `latest(proposal) + 24h`:
- Canonical trusted review-start uncertainty interval `I(review-start)=[earliest(review-start), latest(review-start)]`:
- Review session started under the exact review-start token/nonce:
- Review completed at UTC (informational; not a substitute for trusted interval proof):
- Canonical cooling proof `earliest(review-start) >= latest(proposal) + 24h`: `YES/NO`
- Trusted timestamp token validates against the Layer A proposal receipt hash: `YES/NO`
- Proposal and review-start intervals use one monotonic authority/admin lineage or are provably comparable under the pinned records: `YES/NO`
- Candidate and all Layer A bytes unchanged during cooling-off: `YES/NO`

Both trusted tokens must come from RFC 3161 TSA, a transparency log, or controlled storage with server UTC plus object-lock/version identity. Their signed times are converted to canonical closed uncertainty intervals using each separately pinned maximum uncertainty; local time, midpoint selection, or narrowing an interval is forbidden. Obtain the review-start token only when the verifier can prove `earliest(review-start) >= latest(proposal) + 24h`, then include its nonce and token hash in every clean-room command record and conclusion attachment. A maintainer-entered local time or signature alone is insufficient. If any answer is `NO`, the proposal is invalid, its product decision is `NO-GO`, and it cannot be installed as favorable; a new candidate or evidence run and cooling-off period are required.

## Clean-Room Review

- Clean checkout/clean-room path:
- Every clean-room command record binds review nonce/token hash: `YES/NO`
- Worktree cleanliness result:
- Candidate bundle complete-history verification result:
- Commit/tree/parent/subject verification result:
- Manifest inventory verification result:
- Envelope/archive/payload/script binding result:
- Internal evidence hash result:
- Failed-attempt retention result:
- Selected-attempt cardinality result:
- Gate/clause/finding cardinality result:
- Gate-contract cardinality and all-Gate coverage result:
- Candidate-pinned test-execution profile registry SHA-256; every active clause/contract resolves to a bound runner/fixture/result schema and execution receipt: `PASS/FAIL`:
- Candidate-pinned governance schema catalog/set SHA-256; every required schema is `BOUND`: `PASS/FAIL`:
- Aggregate-map `GATE|AGGREGATE|FINDING` member validation, exact Critical/High finding membership, unknown member/duplicate/cycle/leaf-expansion result:
- Governance generation/applicability filter result:
- Credential boundary result:
- Clean-room removal result:

## Authoritative RELEASE_EVIDENCE_CLOSURE_V1 Schema Reference

The sole authoritative `RELEASE_EVIDENCE_CLOSURE_V1` semantic grammar is `docs/requirements-v1.md` `REQ-SUPPLY-002`. The verifier pins that exact requirement and its conforming executable closed schema; `docs/governance/signing-trust-policy.md` pins and verifies the requirement but does not define another grammar. This template, `action-authorization-template.md`, and `postpush-reconciliation-template.md` define no alternate field list, role list, serialization, manifest, or roll-up.

Every closure use therefore has exactly the top-level and nine role/root bindings required there. Parsing rejects duplicate names and non-I-JSON before closed member/type/cardinality checks and RFC 8785. Every array follows its declared mode: `SET_JCS` collections are duplicate-free and sorted by complete canonical element bytes; `ORDERED` collections retain semantic order and are never sorted, especially every exact `argv`. The scan roots retain immutable database-snapshot identities and bytes/SHA-256. Every `obligation_class=PRODUCT` artifact, and no terminal EVIDENCE artifact, retains one exit-zero known-good public-verification profile and exactly one case for each tamper enum `ARTIFACT|SIGNATURE|ARTIFACT_SIGNATURE_KEY|COMMAND_ARGV|PROVENANCE|PROVENANCE_KEY`; each negative is reconstructed from the profile baseline by one bound byte-range or argv-index change, with all non-target inputs byte-identical and complete rejection transcript. Missing, extra, duplicate, placeholder, mutable, `expected`/`planned`, digest-only, transcript-free, snapshot-free, tamper-incomplete, unrelated-failure, or byte-different data fails closed.

## Proposed Release Evidence Closure

- Proposed canonical `RELEASE_EVIDENCE_CLOSURE_V1` body path and SHA-256 under the exact authoritative schema reference above, or `NOT_APPLICABLE` only for a recovery-only candidate that cannot publish:
- Exact top-level identity, nine-role/root cardinality, per-array `SET_JCS|ORDERED` mode, immutable leaf byte/hash, database-snapshot, verification-transcript, and no-missing/no-extra validation: `PASS/FAIL/NOT_APPLICABLE`:
- Every proposed artifact-signature and provenance object has a distinct purpose-correct pre-expiry existence-anchor subject/token/inclusion/checkpoint/transcript/trust-version tuple: `PASS/FAIL/NOT_APPLICABLE`:

Layer B binds these exact actual proposed pre-push canonical bytes, not a summary digest, replaceable inventory, expected build, or future post-push value. `G-RELEASE-EVIDENCE` validates only the finalized pre-push objects and evidence already present in Layer A and this review package, including the actual artifact/image bytes, exact database snapshots, and complete verification transcripts proposed for publication. It never requires, predicts, imports, or depends on future `G-CI-POSTPUSH`, a Layer C body/status event, a source-push result, or any real `PUBLIC_RELEASE` completion, observation, or outcome. Post-push equality is a later Layer C check, so the phase graph is acyclic.

## Policy Conclusions

- Critical vulnerability count and disposition:
- Exploitable High vulnerability count and disposition:
- Closed `VEX_EXCEPTION_V1` attachment and canonical schedule-proposal ID/body/hash/deadline/selector/dependent-closure equality or `NOT_APPLICABLE` (never a post-installation `VEX_SCHEDULE_RECEIPT`):
- License inventory and source-availability disposition:
- Qualified LEGAL disposition ID/body/envelope hash, actor/authority/question/scope/favorable-decision/obligation/signature/Effective UTC/create-only activation/strictly-later expiry/deadline schedule verification, if required:
- Historical credential CRED_OWNER disposition ID/body/envelope hash, actor/control/question/scope/favorable-decision/provider-terminal-proof/signature/Effective UTC/create-only activation/strictly-later expiry/deadline schedule verification:
- Phase-local `FINDING_CLOSURE_V1` conclusions attachment path and SHA-256; full registered and derived product closure Gate/Test sets, exact M0A-only exclusions, every referenced conclusion/receipt/disposition, and no-containing-aggregate/no-later-object validation result:
- Clause conclusions attachment path and SHA-256:
- Gate conclusions attachment path and SHA-256:
- Candidate-pinned `gate-contracts.csv` SHA-256:
- Candidate-pinned `gate-aggregates.csv` SHA-256:
- Inner governance baseline aggregate conclusion:
- M0-A aggregate conclusion:
- M0-B aggregate conclusion:
- M1 aggregate conclusion:
- M2/M3A/M3B/M4/M5/M6 aggregate conclusions:
- M7 pre-push aggregate conclusion:
- Product pre-push aggregate conclusion:

Critical and exploitable High findings cannot be waived. A missing credential-owner disposition or required legal disposition remains non-passing. `REJECTED`, `NEEDS_REMEDIATION`, wrong-role decisions, unmet obligations, unbound test profiles/schemas, missing execution receipts, or missing/conflicting schedules are non-passing. A favorable external disposition is not active until a canonical CAS uncertainty interval proves `earliest(now) >= Effective UTC` in its create-only Layer B installation; if that boundary is not yet due, installation changes nothing and may be retried when due. A non-`NONE` expiry must satisfy `latest(activation) < expiry`, so expiry is strictly after actual activation, and Layer D must recheck both activation and `latest(now) < expiry`. The canonical VEX schedule proposal remains a pre-finalization input and its generated post-installation receipt remains excluded from Layer B conclusions; neither the proposal nor eventual receipt creates a hash cycle or changes any otherwise required `NO-GO` to `PROVEN_PASS`. Automation success alone cannot produce `PROVEN_PASS`.

The M0-A field above is a current executable forensic-control conclusion and must be produced under its current test profile; it is intentionally excluded from repaired-product `PRODUCT_PREPUSH` and promotion aggregates. That exclusion neither makes M0-A historical/optional nor implies promotion, and it cannot relax any `NO-GO` result.

## Attestation

- Inner governance baseline decision: `GO/NO_GO`
- Product pre-push candidate decision: `PROVEN_PASS/NO_GO`
- Initial terminal state (`VALID` only; a defective proposal is not installed):
- Limitations and residual blockers:
- Maintainer signing key identity and fingerprint:
- Pinned trust-root record SHA-256:

The attestation body ends above and does not contain or depend on its own SHA-256, envelope, signature, completion receipt, installation request, or installation receipt. Gate conclusions and inner aggregates evaluate only the candidate, Layer A, review records, external dispositions, and policy/service capability evidence already available before body finalization. In particular, `G-GOV-IDENTITY` proves reservation freshness, Layer A forward identity, and the verifier's ability to validate/install Layer B; it does not assert that this not-yet-created body is already signed or installed. `G-RELEASE-EVIDENCE` validates the actual proposed pre-push closure only and has no edge to future `G-CI-POSTPUSH`; a conclusion attachment that requires future Layer C or real publication evidence is cyclic and invalid.

After the body is final, create `DETACHED_SIGNATURE_ENVELOPE_V1` containing every policy-required field: signed-object schema/usage/project identity, attestation-body SHA-256, conclusion-attachment hashes, exact proposed `RELEASE_EVIDENCE_CLOSURE_V1` body SHA-256 or `NOT_APPLICABLE`, signature algorithm, canonical signer key ID, signature path/hash, pinned MAINT trust-root hash, verifier binary/configuration/schema-set hash, and result. Submit the finalized envelope hash to the verifier-pinned trusted-time authority; a second `TRUSTED_TIME_RECEIPT_V1`/`TRUSTED_TIME` completion receipt records `purpose=LAYER_B_COMPLETION`, project/time-authority identity, exact envelope subject hash, nonce `NONE`, pinned time-authority record SHA-256, service UTC, canonical completion uncertainty interval `I(completion)=[earliest(completion), latest(completion)]`, and immutable object identity. Layer B is invalid unless `earliest(completion) >= latest(review-start)` under comparable pinned authority/admin lineage and every review artifact carries the same nonce/token hash. The body does not contain the envelope or completion receipt, so this ordering introduces no hash cycle.

Then finalize and sign canonical `LAYER_B_INSTALLATION_V1` with `usage=LAYER_B_INSTALLATION`, binding immutable project identity, the unconsumed reservation ID/sequence, expected predecessor candidate, expected action head/project slot/target-register tuple, exact body/envelope/completion/test-profile/schema-set hashes, reviewed resolution objects, every required VEX canonical schedule-proposal body/hash, and every external/trust-expiry schedule proposal body/hash. Each resolution binds the exact current directive-store root/version and complete directive IDs. CAS atomically verifies outer conditions, including `earliest(completion) >= latest(review-start)`, favorable external-decision matrix, one-to-one exception/status/proposal equality, and for each favorable external disposition `earliest(now) >= Effective UTC` plus `latest(now) < expiry` when expiry is non-`NONE`; the same transaction is its create-only activation, so each expiry must also be strictly after `latest(activation)`. CAS then consumes the reservation, installs status, and creates schedules in the same transaction. Ordinary installation requires `EMPTY` plus all non-retired registers `READY`. Recovery-only installation may preserve one exact `RECOVERY_BLOCKED` register for its reviewed Layer D recovery, or one exact current trustworthy `RETIRED_TOMBSTONE` for its reviewed direct `FRESH_TARGET_REQUEST` plan; it cannot issue retirement, create a target, or install `READY`. CAS finalizes each generated `VEX_SCHEDULE_RECEIPT` and external/trust-expiry schedule receipt from the bound proposal, and the `LAYER_B_INSTALLATION_RECEIPT` binds every generated receipt ID, finalized body SHA-256, service-object SHA-256, transaction ID, and prior/new schedule root. These generated receipts are post-installation service evidence and never Layer B conclusion inputs. The installation receipt also records all prior/new candidate/status/directive/slot/register roots. Failure, a cooling/completion interval violation, a not-yet-due Effective UTC, or an expiry not strictly after activation changes nothing and cannot override `NO-GO`.

For every publishable candidate, `LAYER_B_INSTALLATION_V1` binds the exact proposed `RELEASE_EVIDENCE_CLOSURE_V1` canonical bytes/SHA-256 already bound by the attestation and envelope, and `LAYER_B_INSTALLATION_RECEIPT` records those as the accepted Layer B proposed closure. Installation cannot replace or recanonicalize those bytes.

For `FRESH_TARGET_PLAN`, `LAYER_B_INSTALLATION_V1` additionally binds that exact reservation kind and proposed plan plus the current trustworthy `RETIRED_TOMBSTONE` version/hash and full retirement chain. CAS permits this installation directly from that tombstone, consumes only the `FRESH_TARGET_PLAN` reservation, preserves the tombstone and every target-register byte and root exactly, and grants no external effect or direct-request authority. The installation receipt proves this byte-for-byte preservation. The ordinary cooling and completion predicates above remain unchanged.

## Forward-Layer Eligibility

- `terminal_state=INVALIDATED`: no adoption, source push, tag, Release, deployment, or new migration authorization is permitted. Exact `REMOTE_REMEDIATION/ROLLBACK/FORWARD_FIX/RELEASE_CONTAINMENT` may still be considered solely from preserved conservative state. Infrastructure target isolation/retirement and fresh-target creation are separate direct CAS controls, not Layer D authority.
- Installed ordinary inner governance baseline `GO` permits consideration of `BASELINE_ADOPTION` even while the product is `NO-GO`; its internal CAS transaction atomically installs the exact adopted-baseline register and clears the claim slot without adapter/provider/target involvement. A recovery-only candidate cannot replace that general baseline.
- Product `NO-GO`: only `SOURCE_PUSH` may additionally be considered for ordinary work, and only for an exact `refs/heads/...` work branch whose bound remote policy proves no promotion or production effect. Tag, Release, deployment, and new migration remain `NOT_AUTHORIZED`; rollback/forward-fix are permitted only by the recovery exception below.
- Product `PROVEN_PASS`: does not itself authorize any operation. Every ordinary action still requires authorization/claim, then static intent, finalized object, witness-derived resolved plan, current-Q proposal checkpoint, CAS-lock typed-slot instantiation and atomic state/mark/pre-finalized-outbox commit, detached receipt, current-Q final checkpoint, and independently attested outcome. Active state stores only object body/raw hashes, proposal ID/hash, activation ID, transfer mark, and outbox ID, never the outbox hash or commit/receipt/checkpoint/resulting head/root hashes. `PUBLIC_RELEASE` additionally requires intent -> resolved plan -> instantiated-state equality for the exact current accepted closures and successful tag chain at all admission boundaries.
- Recovery exception: effect-reducing rollback/forward-fix may use the exact preserved recovery path despite `NO-GO/INVALIDATED`, but only `RECOVERY_BLOCKED` permits a cooled recovery-containment reservation/Layer A/B installation. `RETIREMENT_REQUIRED` and `RETIREMENT_EVIDENCE_INVALID_OBSERVATION_REQUIRED` categorically permit no reservation or installation and use only direct CAS `TARGET_RETIREMENT_REQUEST`. Proposal, finalized request, resolved plan, and proposal checkpoint are all inert and are not fresh authorization; only the final atomic transaction transfers the request and installs request body/raw hashes, proposal ID/hash, activation ID, transfer mark, and outbox ID in `RETIREMENT_REQUEST_DISPATCHED`, with no outbox or later hash. Infrastructure control requires the detached receipt/current-Q final checkpoint and complete package. Invalid-evidence repair still requires the complete chain, fresh disjoint trust, and strictly higher fence; all one-hour window, stage-ordering, and tombstone proofs remain fail closed.
- Fresh-target recovery remains directly reachable only as exact current trustworthy `RETIRED_TOMBSTONE` -> tombstone-bound `FRESH_TARGET_PLAN` reservation -> Layer A -> 24-hour cooling -> Layer B installation preserving the tombstone -> direct static-intent `FRESH_TARGET_REQUEST` object -> witness-derived resolved plan/proposal checkpoint -> final typed-slot-instantiating atomic commit -> detached receipt -> current-Q final checkpoint. Every earlier step is inert. The fresh register stores only request body/raw hashes, proposal ID/hash, activation ID, transfer mark, outbox ID, and plan, never the outbox hash or later hashes. Creation/readback stops at non-serving. The only later serving path is one separately authorized/claimed `FORWARD_FIX` with exact ordered `STAGE|SERVE` phase effects: each independently runs the full witnessed protocol; STAGE outcome plus newer readback proves the reviewed closure behind no-route/no-serve and retains the slot; SERVE binds that finalized stage chain, and only its final activation checkpoint may gate atomic route opening. Missing, wrong-phase, stale, selector-matched, or reclassified evidence remains non-serving or higher-fenced, and all `NO-GO` blockers remain.
- A Gate may be `PROVEN_PASS` only when all same-generation `ACTIVE` traceability clauses and Gate contracts pass. Gate/finding severity/full Gate-Test/M0A scope/aggregate denominators come only from the already-active administrator-pinned `GOVERNANCE_DENOMINATOR_V1`; all candidate repository files are projections that must equal it. `gate-aggregates.csv.scope_class` is required, only exact pinned M0A Gate rows may be `FORENSIC_ONLY`, and all other rows are `PRODUCT`. Each listed `FINDING` member resolves to an exact phase-local `FINDING_CLOSURE_V1` with `closure_state=VERIFIED`, and frozen planning status cannot satisfy it. A coordinated candidate edit or unactivated narrowing transition fails closed. `HISTORICAL_ONLY` rows are provenance.

After source push, MAINT must create Layer C using `postpush-reconciliation-template.md`. Layer C computes `G-CI-POSTPUSH`, M7 final, public-deployment final, and production-migration final aggregates; it is not an independent audit and authorizes nothing. `G-CI-POSTPUSH` may consume only its exact causal real `SOURCE_PUSH` chain for source/remote identity. Every real tag/Release/deployment/migration/recovery/containment or other post-source-push Layer D authorization, claim, proposal, final atomic activation/logical transfer, physical dispatch, completion, observation, outcome, map, recall, deployment, and production evidence is excluded from M7 membership and inputs.

Any requested or observed change to product code, governance documents, dependency locks, generated files, build inputs, candidate evidence, or Layer A invalidates this candidate and resets the 24-hour cooling-off period. Properly appended Layer C/D records do not mutate Layer A/B, but a mismatch or newly discovered candidate defect blocks promotion and may invalidate the candidate.
