# Gate 注册表、责任模型与发现闭环台账

- 文档版本：v1.3
- 生效状态：Draft（随治理候选提交冻结）
- 关联：`docs/requirements-v1.md`、`docs/development-plan-v1.md`、`docs/audits/m0-baseline-audit.md`

本文件为开发计划提供稳定 Gate ID、角色职责、B-01…B-12 逐条闭环台账，以及统一的许可证与漏洞例外政策。计划中的匿名“门禁”条目一律以此处 Gate ID 为准。每轮 closure 只形成一个仓库内冻结候选；仓库外 Layer A proposal/evidence、Layer B `SOLO_COOLOFF` attestation、Layer C post-push reconciliation 和 Layer D authorization/claim/inert proposal/current-Q proposal checkpoint/final atomic activation+mark+outbox/detached receipt/current-Q activation checkpoint/physical dispatch/attested outcome-readback 是前向引用且互不回写的正式闭环层。唯一例外是 `G-CI-POSTPUSH` 可消费其因果前置的 real `SOURCE_PUSH` authorization/claim/proposal/activation/outbox/completion/newer-observation/outcome/descriptive chain，只用于证明 post-push bytes 的来源与 remote identity；这些 source-push objects 不是 prepush evidence，也不能满足任何后续 product effect。所有真实 tag/Release/deployment/migration/recovery/containment 等 post-source-push Layer D 对象或结果永不作为 M7 Gate/aggregate favorable 输入。

## 1. 单人维护者角色与复核约束

| 角色 | 代号 | 职责 |
|---|---|---|
| 维护者 | MAINT | 编码、写测试、即时自审、冻结候选、冷却期后只读复核、确认 closure，并分别授权 baseline adoption/push/tag/Release/部署/生产迁移/`REMOTE_REMEDIATION`/回滚/forward-fix/`RELEASE_CONTAINMENT`；不控制独立 service/admin/witness root；`MAINT_ROOT` 轮换签名只能形成 inert proposal，不能自行激活新 root |
| 自动化 | AUTOMATION | 执行固定工具、测试、扫描和可复现校验并输出原始证据；不能代替人的 closure 或授权决定 |
| 凭据所有者 | CRED_OWNER | 对历史凭据的有效性、撤销或轮换作出带日期且可验证的处置；仅在维护者可证明自己控制该凭据时才可由同一人兼任 |
| 合格法律判断 | LEGAL | 仅在许可证义务存在不能由机械证据关闭的法律歧义时提供书面处置；不是通用代码审计角色 |

本项目是单人维护项目，不声称同一维护者对自己的实现进行了“独立审计”。补偿控制是时间、工作目录和制品分离：候选和 Layer A 封存后由可信 UTC timestamp 锚定，至少等待 24 小时；维护者从 clean checkout/clean-room 只读复核；记录 `review_mode=SOLO_COOLOFF`、实现者与复核者同一事实、proposal/review 时间、精确 commit/tree、manifest 和证据 hash。候选或 Layer A 变化都会重置冷却期并要求新的 run ID；后置层只能引用前层 hash，不能修改前层。

## 2. 阶段责任

| 阶段 | 执行与最终责任 | 强制外部依赖（仅适用时） |
|---|---|---|
| M0-A 取证 | MAINT + AUTOMATION | CRED_OWNER、LEGAL |
| M0-B 决策 | MAINT | CRED_OWNER、LEGAL |
| M1 安全底座 | MAINT + AUTOMATION | — |
| M2 Resource/Share/迁移 | MAINT + AUTOMATION | — |
| M3A 权限/配额/计数/限频 | MAINT + AUTOMATION | — |
| M3B 公开主页/缓存 | MAINT + AUTOMATION | — |
| M4 API v2 | MAINT + AUTOMATION | — |
| M5 统计/审计/隐私 | MAINT + AUTOMATION | — |
| M6 生产化 | MAINT + AUTOMATION | LEGAL（若发布义务仍有歧义） |
| M7 发布 | MAINT + AUTOMATION | CRED_OWNER、LEGAL（若对应 Gate 尚未关闭） |

### 2.1 冷却期闭环

1. MAINT 完成实现、测试、即时自审和同类问题扩展检查。
2. 冻结唯一 candidate commit/tree，并向 verifier-pinned CAS 提交签名 reservation request，绑定 expected current candidate/head、purpose 和精确 commit/tree；CAS 原子分配单调 candidate sequence 和 create-only reservation。随后生成三个边界明确的不可变对象：evidence payload 只含 candidate bundle、closure proposal 和原始证据；manifest 只 inventory evidence payload 且明确排除自身、archive、receipt 和 timestamp token；sealed archive 只含 evidence payload 与 manifest。
3. 生成 final proposal receipt，记录 candidate/reservation/service-receipt identity、manifest SHA-256 和 sealed archive SHA-256；receipt 不属于前三者且不记录自身 hash、timestamp token 或 `review_not_before_utc`。将 final receipt SHA-256 提交给可信 UTC timestamp 服务并保存 detached token。上述对象合称 Layer A，任何对象都不回写前一个对象。
4. 冷却期内不得修改、替换或删除 Layer A。任何 commit、amend、rebase、merge、cherry-pick、依赖锁、生成文件、镜像 digest、candidate evidence、manifest、seal 或 proposal receipt 变化都废弃该 proposal。
5. 到期后，MAINT 生成随机 review nonce，并由可信 timestamp/storage 服务对 `final proposal receipt SHA-256 + nonce` 签发带有界 UTC uncertainty interval 的 review-start token；必须满足 `earliest(review-start) >= latest(proposal) + 24h`，未知、无界或与 24 小时边界重叠的区间一律失败关闭。随后才从 clean checkout/clean-room 执行只读复核；全部命令记录嵌入该 nonce/token hash，验证 candidate identity、全部 hash、失败尝试保留、Gate 真值、可信时间戳和外部依赖。
6. 复核先形成不可变 Layer B body 与结论附件；内部 Gate/aggregate 只评价 finalization 前已存在的 candidate/Layer A/review/external disposition/service-capability evidence，不要求尚未生成的 body envelope/completion/install receipt。随后生成 detached signed envelope，将 final envelope hash 提交可信 timestamp/storage 服务并取得带有界 UTC uncertainty interval 的 completion receipt；completion interval 必须完整位于 review-start interval 之后，即 `earliest(completion) >= latest(review-start)`，未知、无界或重叠区间一律失败关闭。body/envelope 均不记录自身或后置对象。
7. attestation 必须记录 `review_actor=MAINT`、`review_mode=SOLO_COOLOFF`、同人复核披露、UTC 时间和结论。不得标记为 `INDEPENDENT`。只有所有客观条件和适用的 CRED_OWNER/LEGAL 处置均满足时，单项 Gate 才可成为 `PROVEN_PASS`。
8. Layer B completion 后另签 installation request；CAS 核对未消费 reservation/sequence/predecessor/head/slot 和全部 outer signature/time 条件，原子 consume reservation、retire 旧 candidate 并安装唯一新 candidate/structured status。只有 installation 成功后内部 governance `GO` 才可使用。Layer C 或 defect 以 status event 替换当前版本；旧 candidate/Layer B 不可重放。`purpose=FRESH_TARGET_PLAN` 的 recovery-only installation 必须逐字节保留其绑定的 current trustworthy `RETIRED_TOMBSTONE`，且 reservation、Layer A、冷却、Layer B conclusion/completion/installation 均不产生 target effect authority。
9. 每项授权最多一小时，每个 claim 最长 15 分钟。ordinary/recovery claim 占 project slot；`RELEASE_CONTAINMENT` 只占选定 keyed queue entry，并在全部 project-slot 状态下保持其 byte-for-byte 不变。除下述唯一 emergency `FENCE_REQUEST` 外，每个 phase-scoped external effect 先在 separate pending store 创建只绑定 static intent 的 closed inert `EFFECT_TRANSITION_PENDING_V1` proposal；proposal 明确排除 effect object hash 及全部 later commit/receipt/checkpoint/resulting head/root hash，不含 authority，也不能作为 bearer。current `Q` proposal checkpoint 覆盖 unchanged active predecessor、exact finalized effect object、applicable phase 和 acyclic resolved plan，并明确不存在 active result；final compare-and-swap activation 才实例化对应 slot，原子写 active state、durable mark 和 pre-finalized outbox 并形成 logical transfer，其中 active state 排除 outbox/commit/receipt/checkpoint/resulting head/root hash。commit 后才生成 detached activation receipt；随后 distinct current-`Q` activation checkpoint 覆盖 committed result 及 actual resulting head/roots/object/outbox/phase，并作为 sole adapter/recipient 接受 outbox package 的前置条件，caller 不持有 permit/credential。唯一 emergency `FENCE_REQUEST` 是 direct CAS-to-target、strictly monotonic reversible isolation-only 控制，不是 transferable effect object 或 outbox bearer，允许 unwitnessed；它不能 publish/deploy、mutate repo/Release/artifact/config/schema/workload、增加 traffic、降低或清除 fence/isolation、retire/destroy、清除 status/recall，或创建 serving state。baseline adoption 在 CAS 内原子完成；远端由独立 provider-verifier 证明，生产由 target attestation。executor/adapter receipt 不能改变状态。
10. Fresh-target recovery 的唯一端到端创建顺序是 current trustworthy tombstone -> create-only `FRESH_TARGET_PLAN` reservation -> Layer A -> canonical cooling -> Layer B completion/installation preserving that tombstone -> static-intent-only inert `FRESH_TARGET_REQUEST` proposal -> current-`Q` proposal checkpoint covering unchanged predecessor + exact target object + resolved plan and no active result -> final CAS activation instantiating the target slot and atomically writing active state/mark/pre-finalized outbox -> detached post-commit receipt -> current-`Q` activation checkpoint gating the recipient。该 final CAS activation transaction 一旦 commit 即改变 target register/active slot并形成 durable logical transfer；其 detached receipt 与 current-Q activation checkpoint 只 gate recipient 的 physical effect，缺失或无效 checkpoint 不回退 transfer；active state 不含 outbox/commit/receipt/checkpoint/resulting head/root hash，此前任何对象及 proposal bearer 都不得创建、配置或发送 target。后续 sole `FORWARD_FIX` 在同一 authorization/claim/request 下精确包含 ordered `STAGE`、`SERVE` 两个 distinct one-use phase effect；每个 phase 独立执行上述 static-intent/resolved-plan/proposal-Q/atomic-activation/receipt/activation-Q protocol。STAGE 只能在 enforced no-route/no-serve interlock 后安装 exact reviewed closure，outcome 与 distinct newer readback 只可进入 `FRESH_TARGET_NON_SERVING:STAGED_READBACK_VERIFIED` 并保留 slot；SERVE 只有绑定 finalized stage chain 后才可形成 intent，其 final activation 原子提交 checkpoint-gated READY authority 和 serve-only outbox，target/router 验证该 distinct activation checkpoint 前不得打开 route。两个 phase 的每个 admission/effect/commit/outcome/readback 都重验 exact tombstone/plan/identity/fence/phase equality、complete-selector nonintersection **AND** no active `GLOBAL_SELECTOR`；post-serve uncertainty 进入 higher-fence observation，不能回退为未 transfer。
11. 每个计入 `Q` 的 witness 必须使用自身 pinned verifier 对 canonical transition/head/roots/finalized object bytes 独立执行 deterministic validation，并保留 signed `PASS` transcript；只有 `Q` 个相同 checkpoint body 的独立 `PASS` transcript 才能形成 checkpoint。Compromised CAS 的自报结果、伪造、遗漏或重排 transition 不能取得 checkpoint。CAS compromise recovery 只能从 pre-compromise、independently retained、non-equivocating safe anchor 开始，并逐项 replay 和 revalidate suffix transition/object/dependency。任一 suffix item missing、invalid、contradictory、uncertain 或尚未完成逐项重验时，ordinary admission 继续 fail-stop；later quorum、new key 或保守分类本身都不能跳过完整 replay。
12. `MAINT_ROOT` old/new threshold signatures 和 trusted-time receipt 只产生 inert rotation proposal；proposal 不改变 verifier pin、不验证新 root，也不产生 action/effect authority。新 root 仅在 exact current verifier-admin threshold 对同一 finalized proposal 批准、current purpose-correct ADMIN quorum checkpoint 覆盖 proposed head/object hash，并由 final compare-and-swap activation 成功后生效。

治理决策 `DEC-GOV-SOLO-001` 定义本模型。它在新治理候选完成自身 Layer A/B 前保持 `IN_PROGRESS`，不得用“文档已写入”自动升级为 `PROVEN_PASS`。Layer B 分别给出 governance baseline decision 与 product candidate decision：前者可在产品 `NO-GO` 时成为 `GO` 并允许单独采纳治理基线，绝不推导产品 promotion。历史矩阵行明确标为 `HISTORICAL_ONLY/LEGACY_TWO_PERSON`，不要求也不允许按新模型重签。

## 3. Gate 注册表

Gate 通过条件一律要求：绑定精确 commit/tree、有原始命令记录与 SHA-256、Layer A 已封存并由可信 UTC timestamp 锚定、完成至少 24 小时 `SOLO_COOLOFF` 只读复核，并满足所有适用的凭据与法律处置。每个 active clause/contract 的 `test_id` 必须通过 candidate-pinned `test-execution-profiles.csv` 解析到 `BOUND` runner/config/schema/fixture/timeout/exit/result receipt；test profile 或 required signed schema 的 `NOT_BOUND`（包括 `NOT_BOUND_BLOCKING`）是有意保留的 `NO-GO`，与 prose-only、missing/skipped/timeout/malformed evidence、required scenario 缺失或 candidate commit/tree 不匹配一样不得成为 `PROVEN_PASS`。每个 signed schema 必须在 `governance-schema-catalog.csv` 为 `BOUND`。Layer B 内部 Gate/aggregate 只依赖 body finalization 前已存在的输入；outer 验证使结论可用。每个 aggregate 必须至少有一个同代 `ACTIVE` member；每个实际列出的 member 无论 `GATE`、`AGGREGATE` 还是 `FINDING` 都必须通过。`FINDING` member 只允许 B-01…B-12 registry ID，并解析到 candidate-bound closed `FINDING_CLOSURE_V1`：它精确复制 frozen finding ID/severity/full registered Gate/Test sets，并确定性派生 `closure_gate_set`/`closure_test_set`。`closure_gate_set` 仅排除 gate-aggregate map 中 exact `M0A` 的 `FORENSIC_ONLY` Gates；`closure_test_set` 仅排除只映射到这些 excluded M0A Gates 且没有任何 retained closure Gate mapping 的 tests，其他 registered Gate/Test member 不得省略。它绑定 closure sets 中每个 Gate 与 Test 的同代 current finalized conclusion/receipt、全部 registered provenance conclusion、适用 CRED_OWNER/LEGAL disposition、candidate identity 和所有已经 finalized 的 source-layer object hashes，并且仅在 closure sets 全部为 `PROVEN_PASS` 后取 `closure_state=VERIFIED`；M0A exclusion 只避免把 fixed-upstream reproduction 变成 product denominator，不替代 B-09 的 `G-M0B-SECRET`/`T-SECRET-SCAN` 或 B-10 的 `G-M0B-LICENSE`/`T-LICENSE-INV`。该 object 明确排除 containing aggregate、尚未 finalized Layer body/envelope/receipt 及任何 later object/hash，不能由 ledger 中 frozen planning status、自动化或 prose assertion 代替。Aggregate 先评价所有 Gate/child aggregate，再评价仅引用这些已 finalized sibling/descendant conclusions 的 finding members，因此无 hash/decision cycle。`M7_FINAL` 精确列出并要求全部 Critical/High finding members；其 deploy/migration descendants继承该要求。schema/table 中未出现的 member type 不形成失败的空类别，但禁止零成员的 vacuous aggregate。registry reachability completeness 要求所有 active Gate/contract/trace/profile/schema/finding 均被登记和可解析，与某 Gate/aggregate 是否属于 product promotion aggregate 是两个独立维度。不得回填冻结矩阵、用扫描替代修复或由自动化自动授予 `PROVEN_PASS`。

上述 registry、severity、Gate/Test set、M0A classification 和 aggregate membership 的权威 denominator 不是本文件或同一 candidate。verifier 必须加载 `signing-trust-policy.md` 定义、仓库外已激活且 administrator-pinned 的 exact `GOVERNANCE_DENOMINATOR_V1` body/hash，再要求本文件、contracts、matrix 和 `gate-aggregates.csv` 是其完整 projection。`gate-aggregates.csv.scope_class` 是 mandatory typed `PRODUCT|FORENSIC_ONLY`；只有 pin 中 exact M0A Gate rows 可为 `FORENSIC_ONLY`，其他 rows 均为 `PRODUCT`。`FINDING_CLOSURE_V1` 从该 pin 复制 finding/severity/full sets，不从 candidate table 派生。M7 finding set、product aggregates、M0A exclusion 和所有 completeness/count checks 均以 pin 为左侧 denominator。任何 coordinated candidate edit、同代 severity lowering、Gate/Test deletion、member removal 或 `PRODUCT -> FORENSIC_ONLY` 在无先行、独立、已激活 `GOVERNANCE_DENOMINATOR_TRANSITION_V1` 时失败关闭；transition 不追溯修改已安装 candidate 或清除既有义务。

`RELEASE_EVIDENCE_CLOSURE_V1` 只接受 `docs/requirements-v1.md` `REQ-SUPPLY-002` 定义的唯一 closed canonical schema，不在本台账复制完整 role schema。每个 array 必须由 schema 显式声明为 `SET_JCS` 或 `ORDERED`：roles 使用 `SET_JCS` 并额外按 exact role ASCII 值升序，leaf 与 relationship set 使用 duplicate-free `SET_JCS`，argv 使用 `ORDERED`；`PUBLIC_VERIFICATION_MATERIAL_V1` 的 tamper class 使用 exact enum `ARTIFACT | SIGNATURE | ARTIFACT_SIGNATURE_KEY | COMMAND_ARGV | PROVENANCE | PROVENANCE_KEY`，其中两个 key class 分别绑定 distinct artifact-signing/provenance key 的 non-overlapping fixture range，命令参数类别只能写作 `COMMAND_ARGV`。Gate 必须拒绝 unknown field/type/array mode、missing/extra/alias role、role flattening、aggregate substitute、旧 flat 14-field 表示及任何非 canonical ordering。每个 role root/leaf 均 complete 并绑定 exact project/candidate/tag/artifact bytes、SHA-256 及关系，两个 scan roots 分别包含 immutable advisory/vulnerability database snapshot identity/hash。M7 pre-push 只从当时实际存在并封存的 bytes 独立重建 actual closure，并验证 proposed closure 与该 actual closure 逐字节及 hash 完全相等；future `G-CI-POSTPUSH` output 或真实 Layer D evidence 不是其输入。

### 治理与流程 Gate

| Gate ID | 名称 | 通过条件 |
|---|---|---|
| G-GOV-AUTH | 授权、签名与范围 | verifier-admin normal threshold 至少两个 offline disjoint principals；dedicated recovery threshold `R≥max(2,normal threshold)` 且 recovery principals 与 normal admin/witness/CAS current-retained history key/custody及彼此 disjoint；witness `N≥3`、`Q=floor(N/2)+1` 且满足明确 quorum-intersection/fault 边界；admin transition 与 witness checkpoint 使用 closed purpose-separated signed domains，canonical custody registry 展开 transitive control/recovery/HSM/CI/cloud/credential graph；每个计入 Q 的 independent witness 必须独立 deterministic validate canonical transition/head/roots/object 并产生 signed PASS transcript，compromised CAS 不能凭自报或伪造 transition 取得 checkpoint；CAS compromise recovery 从 pre-compromise independently retained safe anchor 逐项重验 suffix，任何 incomplete/invalid/uncertain suffix 都保持 ordinary fail-stop；exact thresholds 通过而 threshold-1/R-1/Q-1、重复或包装同 key、shared custody、跨角色、role-swap、stale/equivocal checkpoint 均拒绝；除唯一 emergency `FENCE_REQUEST` 外，每个 phase-scoped external effect 使用排除 object/later hash 且不可作 bearer 的 static-intent inert proposal，current-Q proposal checkpoint 覆盖 unchanged predecessor + exact object + applicable phase + acyclic resolved plan 并证明无 active result，final CAS activation 实例化 slot 并原子写入排除 outbox/commit/receipt/checkpoint/resulting head/root hash 的 active state、mark 和 pre-finalized outbox，commit 后 detached receipt 与 distinct current-Q activation checkpoint 再覆盖 committed result/phase 并 gate recipient；`FENCE_REQUEST` 仅可 direct CAS-to-target 执行 strictly monotonic reversible isolation，不是 transferable object/outbox bearer且可 unwitnessed，不能 publish/deploy、mutate repo/Release/artifact/config/schema/workload、增加 traffic、lower/clear fence/isolation、retire/destroy、clear status/recall 或 create serving state；`MAINT_ROOT` rotation 仅为 inert proposal，须 exact verifier-admin threshold + current ADMIN checkpoint + final activation 才生效；permit/evidence/CAS outcome/descriptive result 分离且 outcome duplicate-first 幂等；NBF/expiry、revocation/reclassification/fence/retirement/self-attestation/credential bypass 失败关闭 |
| G-GOV-BASELINE | 需求基线采纳就绪 | requirements/plan/ledger/source-map/contracts/aggregates/test-profile/schema-catalog/tree 身份一致且 blocking registry 全部 `BOUND`；任一 required schema/test profile 的 `NOT_BOUND` 是 intentional `NO-GO`；CAS 机制可后置原子写 adopted-baseline；inner Gate 不要求已 adoption 且不推导 promotion |
| G-GOV-STATUS | 治理状态真实 | 所有结论按真值表标注；typed defect/recall/VEX/external-deadline/evidence-reclassification 单向恶化并由 CAS 原子派生 map/permit/register affected set、durable mark、幂等 queue transition 和 scope-matched production fence；external supersession 仅在 `latest(now)<old deadline`、fresh favorable evidence 和 equal-or-more-conservative closure 下接受，removed scope 先承受 original firing，due firing 无条件优先；old-target isolation/retirement evidence 失效只重开依赖它的 old tombstone及其 replacements，fresh-target creation evidence 失效只 fence并retire该 replacement，除非 old proof也受影响；active selector 在未来各边界重检，无无证据 PASS/GO |
| G-GOV-IDENTITY | 治理不可变身份 | 单调 create-only reservation 绑定单一候选与 Layer A；Layer A-D 前向不可回写；verifier 可对 final body 执行 non-replay outer envelope/completion/install 验证；该 Gate 不依赖自身尚未生成的 outer objects |
| G-GOV-TRACE | 追踪与聚合 | 原始输入 artifact SHA-256 和由真实字节解析的全部 atomic locator/clause hash 已绑定；`source-clause-map.csv` 双向穷举 source atom 与 exact ACTIVE clause/`NEW_REQUIREMENT`；每条需求映射 work/gate/test/executable profile/receipt/review/generation；closed schema catalog、Gate contract 与 aggregate 成员一致；repository projections 与先行 administrator-pinned `GOVERNANCE_DENOMINATOR_V1` 的 Gate/finding severity/full Gate-Test/M0A scope/product aggregate membership set 双向相等，typed `scope_class` 只允许 exact pinned M0A Gate rows 为 `FORENSIC_ONLY`；任何 narrowing 只接受先行 threshold+R activated transition 且不清旧义务；registry reachability 覆盖所有 active Gate 但与 product aggregate membership 分开验证；动态授权只在 Layer D |
| G-CI-POSTPUSH | push 后复核 | 只验证 `SOURCE_PUSH` authorization/claim/witnessed activation+outbox/independent provider completion+newer observation/CAS outcome/exact descriptive result 链作为 post-push 输出的因果来源；ref OID 与 policy revision 原子匹配且 CI/workflow/artifact/provenance 绑定 remote SHA；从 actual CI outputs 重建 canonical exact-nine-role `RELEASE_EVIDENCE_CLOSURE_V1` 并与 accepted pre-push proposed-actual closure 逐字节及 hash 相等；missing/extra/subset/superset/alias/role flattening 失败；不读取或验证真实 `PUBLIC_RELEASE` authorization/claim/dispatch/completion/observation/outcome，真实 Layer D 结果不贡献 M7 favorable input；确定性产生 aggregate 输入 |
| G-RELEASE-PROMOTE | 发布提升机制就绪 | 作为 Layer B `M7_PREPUSH` member 的无公网副作用 sandbox drill 从 exact four-member `RELEASE_KEY_V1` member names/types/JCS bytes 独立单次 SHA-256，排除 current tenant/owner/namespace/name/URL aliases，并证明 carried arbitrary key/double hash 或 provider 缺少 stable lineage/native ID 时为 `NOT_AUTHORIZED`；synthetic `PUBLIC_RELEASE` 按 authorization、claim、final atomic activation/logical transfer、provider completion、independent observation 五个 effect/proof boundary 重建同一 exact-nine-role closure，且 claim 与 final activation 之间另作 inert proposal creation current admission并在每个相邻边界注入 queue/status/denominator/identity/plan substitution race，再验证 CAS outcome/map convergence；effect 使用 static-intent inert proposal，proposal checkpoint覆盖unchanged predecessor/object/resolved plan且无 active result，final activation原子写排除outbox/commit/receipt/checkpoint/resulting head/root hash的state/mark/outbox，detached receipt和distinct activation checkpoint gate recipient；drill覆盖logical transfer后到receipt、checkpoint、physical delivery之间的crash、selector/revocation和delivery failure；authorization、claim、inert proposal、final activation permit、favorable completion、strictly newer independent observation 和 CAS outcome 均绑定同一 post-closure pre-effect `PUBLICATION_PLAN_V1` 并使用 administrator-pinned exhaustive namespace profile，保留response bytes/page numbers/exact token chain/terminal empty-token exhaustion并逐surface anonymous fetch，验证formal PRODUCT/EVIDENCE artifacts加manifest-raw/canonical-closure controls的logical item-target-surface mapping无missing/unmapped/extra；favorable completion与observation的namespace expected/enumerated ID set各自等于其signed surfaces的surface-ID projection且observation对应set还等于bound completion，二者使用各自internally stable的distinct fenced snapshot且observation snapshot revision严格更新；failure variant只按selected closed branch验证其required bytes和`KNOWN|UNAVAILABLE`事实，不承担favorable-only completeness/freshness/fetch/equality条件且始终non-favorable；completion-only、narrow/caller namespace、broken pagination、stale observation或adapter self-attestation失败；drill覆盖known higher-watermark reopen，以及`CONTAINED_V1` known incarnation same/lower exact body idempotency和contradictory body唯一进入保留tombstone/union/deny-public directives的`CONTAINMENT_BLOCKED`，并覆盖partial/late/orphan/mixed、R1/R2、retry epoch、outcome replay和queue/project-slot独立；该TEST sandbox不授权真实tag/Release，`G-CI-POSTPUSH`的因果SOURCE_PUSH chain是唯一M7 Layer D输入例外，其他post-source-push Layer D全部排除 |
| G-REL-ROLLBACK | 恢复机制就绪 | 在隔离 target/synthetic root 验证 durable register、later-defect fence、one-use/deadline/lost ack、ordered chain/safe-state；`TARGET_RETIREMENT_REQUEST` 与 `FRESH_TARGET_REQUEST` 均使用排除 object/later hash 的 static-intent inert proposal且拒绝 proposal bearer，current-Q proposal checkpoint 覆盖 unchanged predecessor + exact object + resolved plan 并证明无 active result，final CAS activation 实例化对应 slot 并原子写排除 commit/receipt/checkpoint/resulting head/root hash 的 active state、mark 和 pre-finalized outbox，commit 后 detached receipt 与 current-Q activation checkpoint 覆盖 committed result 并 gate recipient；retirement 可从 exact `RETIREMENT_REQUIRED` 或 invalid-retirement state取得 fresh one-hour activation，retire A 只清除属于 A 且已证明不可执行的 slot并逐字节保留 B slot；old retirement proof失效用disjoint infra+higher fence重验，fresh creation proof失效则fence并retire replacement；fresh-target drill 必须完整执行 trustworthy tombstone -> `FRESH_TARGET_PLAN` reservation -> Layer A/cooling -> Layer B installation preserving tombstone -> static-intent `FRESH_TARGET_REQUEST` proposal -> current-Q proposal checkpoint -> final activation/mark/outbox -> detached receipt -> current-Q activation checkpoint，activation 前无 effect authority且结果止于 `FRESH_TARGET_NON_SERVING`；sole later `FORWARD_FIX` 在同一 authorization/claim/request 下精确执行 independently witnessed `STAGE` 和 `SERVE` phase effect，STAGE 只安装 no-route/no-serve reviewed closure并以outcome/newer readback进入 `STAGED_READBACK_VERIFIED`且保留slot，SERVE只在绑定finalized stage chain后独立 activation并由其final checkpoint gate atomic route opening；每个 phase 全边界重验 complete-selector nonintersection **AND** no active `GLOBAL_SELECTOR`、tombstone/plan/identity/fence/trust/deadline/no-expansion，phase substitution、reverse reference、premature traffic、missing/below-Q checkpoint、inter-phase crash/expiry、second replacement和post-serve uncertainty均失败关闭并保持non-serving或进入higher-fence observation；不授权真实 recovery |
| G-PUBLIC-DEPLOY | 公开部署就绪 | 在 synthetic root/隔离 target 验证固定环境/artifact/config/window/recovery、绑定 current target state/nonce/expiry 的 witness-checkpointed one-use effect permit、sole-adapter dispatch、equal-fence/deadline/fence-control/attestation/outcome idempotency/ordered recovery；普通部署不伪装为 `FRESH_TARGET_REQUEST`；不要求 `PUBLIC_DEPLOY_FINAL` 或实际授权 |
| G-PRODUCTION-MIGRATE | 生产迁移就绪 | 在 synthetic root/隔离 target 验证固定环境/artifact/schema/checksum/backup/window/recovery、绑定 current target state/nonce/expiry 的 witness-checkpointed one-use effect permit，以及 deadline/fence/ack/attestation/outcome idempotency/ordered chain；普通迁移不伪装为 `FRESH_TARGET_REQUEST`；不要求 `PRODUCTION_MIGRATION_FINAL` 或实际授权 |

### M0-A 取证 Gate

| Gate ID | 名称 | 通过条件 |
|---|---|---|
| G-M0A-GIT | Git 基线 | commit/tree/remote 可重复核对；`git fsck --full` 通过；无子模块/LFS/自定义 hooks |
| G-M0A-BUILD-WIN | Windows 构建 | 干净 worktree 逐命令原始记录：mod/verify/test/vet/race/build + `go version -m` |
| G-M0A-BUILD-LNX | Linux 1.19.13 构建 | 内网重跑并保存原始记录 |
| G-M0A-DOCKER | 容器启动与清理 | Docker + Oracle MySQL 8.4 LTS + Redis 7 + `/status`；使用隔离 builder 或记录可安全归属的 cache ID；前后盘点并精确清理本批次容器/镜像/网络/卷/cache/临时目录，不改变既存资源；历史 MySQL 8.0 运行仅作为基线记录 |
| G-M0A-RUNTIME | 运行时负向回归 | harness 复现全部基线缺陷，退出码 0，断言列表空，绑定 binary/harness SHA-256 |
| G-M0A-SCAN | 供应链扫描 | 固定工具版本重跑 govulncheck/gitleaks/许可证；worktree 与全历史分别扫描；每个 advisory/vulnerability scan receipt 必须绑定实际 immutable database snapshot identity 和 SHA-256，floating `latest`、mutable alias 或仅 version label 失败 |

M0A Gate 是 `ACTIVE`、可执行、固定上游基线的 forensic controls，保留完整 registry/contract/trace/profile reachability；其 `FORENSIC_ONLY` 分类必须逐 row 等于先行 administrator pin，不可由 candidate prose 自行声明。它们有意不属于 promotion/product aggregate。`PRODUCT_PREPUSH` 按开发计划从 M0B 开始，M0A 不得因 registry coverage 被推导为 product member。

### M0-B 决策 Gate

| Gate ID | 名称 | 通过条件 |
|---|---|---|
| G-M0B-SPIKE | 架构 spike | 中立评估统一授权/Resource-Share/版本化迁移/双库同语义/UI 兼容的可达性 |
| G-M0B-DECISION | 底座决策 | MAINT 记录“继续重构”或“新建安全核心”决定；每条 Critical/High 有 responsible actor、目标阶段和 Test ID |
| G-M0B-SUPPLY | 可复现输入 | 固定 Go/系统包/Actions/builder/最小 Debian runtime 并验证动态闭包；MySQL CA 绝对路径目录链和文件防替换/owner/mode/link/type/strict PEM 全部通过；DSN/container ID/固定 digest 与空库首次迁移 live proof 相等；无系统 CA fallback；build context 排除敏感输入 |
| G-M0B-SECRET | 历史秘密处置 | 删除硬编码值；凭据所有者完成有效性/轮换决策；当前树与历史策略扫描通过且输出脱敏 |
| G-M0B-LICENSE | 当前源码与构建输入许可证处置 | 当前 source、go.mod、build workflow、Dockerfile 派生的浏览器、Go/module graph、builder/runtime、CI 输入均有分离的 source/artifact identity 和已关闭义务；Tier 1 deployment-only closure 由 G-M6-TIER1 处理 |
| G-M0B-VERSION | 版本输入失败关闭 | 正式 buildartifact 入口在缺失/空/无效版本时失败并记录固定版本和源码身份；正式入口限于 `cmd/buildartifact` 及受控 Docker/CI wrapper，裸 `go build` 产物不得提升或发布 |

M0-B 决策记录：`docs/decisions/m0b-platform-decision.md`。其中 `LOCAL_IMPLEMENTATION_GO` 是历史 OWNER 对本地隔离 M1 编码/测试的范围授权，不是 Gate 状态，也不改变上述非通过 Gate 或部署/发布 `NO-GO`。该决策 §7 的 AUD/OWNER prospective closure 流程仅对旧候选保留历史意义；新治理候选由本文件 v1.3 的单人闭环规则取代，不追溯改写旧决定或旧证据。

### M1 安全底座 Gate

| Gate ID | 名称 | 通过条件 | 关联需求 |
|---|---|---|---|
| G-M1-TESTBED | 测试基础 | 真实单元+路由测试 harness + 双数据库测试 + 迁移 ledger；`[no test files]` 不算通过 | REQ-MIG-001 |
| G-M1-BOOTSTRAP | 首启初始化 | 无固定默认密码；仅 loopback/一次性高熵 secret；原子且不可重开；并发只一成功 | REQ-AUTH-001 |
| G-M1-PWHASH | 密码安全 | 新密码和当前 hash 仅使用 Argon2id；M1 bcrypt 只验证安全核心内受控 hash 兼容且成功后立即重哈希，旧账号实际导入在 M2；无明文；空/缺字段服务端拒绝；参数升级重哈希；改密后撤销会话 | REQ-AUTH-002 |
| G-M1-SESSION | 会话生命周期 | 安全随机 Session ID；安全 Cookie；登录/提权/降权/改密轮换；封禁立即失效；idle/absolute 可调低且非法值阻止启动；收紧单向缩短全部既有持久化 deadline，放宽不延长或复活；CSRF+Origin 校验 | REQ-AUTH-003 |
| G-M1-TOKEN | API Token | 类型前缀+查询ID+≥256bit；只存 hash；仅 Bearer；scope/有效期/撤销/最后使用；用户禁用即拒；旧 `User.Token` 在 M1 cutoff 且无旧读取路径；修复 `NoTokenAuth` | REQ-AUTH-004 |
| G-M1-HEADERS | 安全响应头与主动拒绝 | nosniff/CSP/CORP/受控 CORS/Referrer-Policy；可信代理；日志脱敏；M1 intake 主动拒绝 HTML/SVG/JS/主动 MIME/不允许 polyglot 且不提供内容读取路由 | REQ-UPLOAD-002 |
| G-M1-UPLOAD-SKEL | 上传接收骨架 | 流式接收、临时目录不可 Web 服务、配额预留、原子落盘、失败补偿基础 | REQ-UPLOAD-001 |
| G-M1-MIGRATE | 版本化迁移框架 | 版本+校验和+迁移锁+dry-run+重入；SQLite/Oracle MySQL 8.4 LTS 同语义集成测试；失败阻止启动 | REQ-MIG-001 |
| G-M1-AUDIT | 审计事件管道 | M1 认证、用户/权限、Token 和上传操作写追加式结构化事件；关键操作写入失败即失败关闭 | REQ-AUDIT-001 |

### M2-M6 交付 Gate

| Gate ID | 名称 | 通过条件 | 关联需求 |
|---|---|---|---|
| G-M2-MODEL | Resource/Share 模型 | Resource/Share 字段、状态和默认拒绝不变量在 SQLite/Oracle MySQL 8.4 LTS 同语义 | REQ-DOM-001, REQ-DOM-002 |
| G-M2-AUTHZ | 统一对象授权 | 所有文件、图片、缩略图、HEAD/Range、旧 URL 和 API 入口使用同一授权决策 | REQ-DOM-002, REQ-DOM-004 |
| G-M2-SHARE | Share 生命周期 | token、密码 grant、时间、撤销和策略版本在全部入口一致生效 | REQ-AUTH-005, REQ-SHARE-001, REQ-SHARE-002, REQ-AUDIT-001 |
| G-M2-USER | 用户删除生命周期 | 删除先禁用账号并原子撤销全部 Session/Token；对象不自动转移；最后一个有效管理员不可删除；审计失败关闭 | REQ-AUTH-006 |
| G-M2-CONTENT | 内容 Origin/Cookie 隔离 | 独立内容 Origin 不发送、接收或作用域覆盖认证 Cookie；未隔离时主动内容不得 inline，允许下载时强制附件及安全响应头 | REQ-UPLOAD-002 |
| G-M2-DELETE | 删除生命周期 | 默认软删除、Share 撤销、幂等 GC、quarantine 和 DB/FS 对账通过 | REQ-UPLOAD-004, REQ-AUDIT-001 |
| G-M2-MIGRATE | 历史迁移 | Oracle MySQL 8.4 LTS/SQLite 双库 dry-run/重入/故障恢复通过；未知 owner/resource 默认 quarantine；历史账号不继承旧明文密码/Session/Token且冲突不自动合并或提权；历史 DownloadCounter 逐记录导入和跨引擎计数对账失败关闭 | REQ-MIG-002 |
| G-M3A-COUNT | 权威下载计数 | 并发许可、实际响应字节和 max_downloads 原子性通过；不承担历史导入 | REQ-SHARE-003 |
| G-M3A-PERM | 命名权限 | own/any 权限矩阵覆盖 UI/API 且无散落角色整数旁路 | REQ-PERM-001 |
| G-M3A-QUOTA | 配额 | 浏览器/API 使用同一原子预留、提交、释放与恢复服务 | REQ-QUOTA-001 |
| G-M3A-RATE | 限频与后备 | normal/timeout/disconnect/restart-recovery/three-app-instance Redis 场景分别执行；每个故障模式认证失败关闭且恢复不放大许可，公共下载跨部署全局 `≤64` 连接/`≤128MiB/s`，每进程 fallback `≤10k` 且 TTL 等于窗口，频率超限为 `429` 并有有效 `Retry-After` | REQ-RATE-001 |
| G-M3B-VISIBILITY | 公开可见性 | 只有明确有效且可发现的 Share 出现在首页/搜索/站点地图 | REQ-DOM-003 |
| G-M3B-CACHE | 缓存矩阵 | 授权先于 ETag/304；public/unlisted/protected/error 响应缓存策略符合矩阵 | REQ-CACHE-001 |
| G-M3B-THUMB | 缩略图解码安全 | 解码前像素限制及内存/CPU/墙钟限制通过；缓存键由 G-M3B-CACHE 验收，读取授权由 G-M2-AUTHZ 验收 | REQ-UPLOAD-003 |
| G-M4-API | API v2 与兼容 | OpenAPI、统一错误、幂等、Bearer scope、并发/限频语义与选定兼容客户端通过；旧 API 有明确截止策略 | REQ-API-001 |
| G-M5-STAT | 统计契约 | 统计真值表冻结；writer 实际字节与业务事件区分且可对账；UI/API 均拒绝普通用户及 `statistics:own` 主体通过 ID/selector substitution 查看或导出他人统计，只允许 exact `statistics:any`；每个 successful `statistics:any` UI/API view 和 export 都必须返回 seeded expected other-user rows、正确 scope、complete pagination/full export、redaction 与 integrity result，并强制写入 exact `actor/permission/query/scope/result-count/export identity/outcome` self-audit record，其中 view 的 `export identity` 为 closed `NONE`；audit write failure 必须使 access/export 失败关闭且不得出现 successful 200 或 download，empty/truncated/wrong-scope 200 同样失败 | REQ-STAT-001 |
| G-M5-PRIV | 隐私最小化 | IP/Referer/路径最小化、HMAC 假名化、留存和删除规则通过；nonce-bound Token/capability URL/password/DSN sentinels 及可逆表示不出现在 statistics/audit exports、application/access/audit/error logs 或 traces | REQ-PRIV-001 |
| G-M5-AUDIT | 审计完整性 | 事件类别/字段完整，追加写或完整性链可验证，查看/导出/清理自身也被审计；audit VIEW/export UI/API 均拒绝 ordinary/own-only 主体的 cross-user ID/selector substitution，只允许对应 exact `audit:read:any` 或 `audit:export:any`；每个 successful any-permission 200 必须返回 seeded expected other-user events、正确 scope、view complete pagination/exact detail 或 full export、redaction、integrity-chain result 和 committed self-audit；self-audit write fault 必须在 response/download commit 前使操作失败关闭且不得产生 successful 200/download，empty/truncated/wrong-scope 200 失败 | REQ-AUDIT-001 |
| G-M5-OBS | 可观测性 | startup/liveness/readiness 和低基数指标在依赖故障下语义正确；同一 Token/capability URL/password/DSN sentinel set 及可逆表示不出现在 metric names/help/labels/exemplars/text samples | REQ-OBS-001 |
| G-M6-BACKUP | 备份恢复 | 加密异机备份、隔离恢复、完整性/撤销状态对账满足 RPO/RTO | REQ-BACKUP-001, REQ-AUDIT-001 |
| G-M6-PERF | 性能基线 | SQLite/Oracle MySQL 8.4 LTS 分别满足固定规模、并发、RSS、p95 和错误率预算 | REQ-PERF-001 |
| G-M6-TIER1 | Tier 1 支持矩阵与部署许可证 | 清装、升级、恢复、回滚、HTTPS、依赖故障和安全验收全部完成；从实际 deployment closure 派生 app/MySQL/Redis/Caddy/config 身份并关闭许可证、义务和源码可用性 | REQ-SUPPLY-003 |
| G-RELEASE-EVIDENCE | Release 供应链证据 | 只验证 body finalization 前实际存在的 pre-push proposed-actual closed canonical exact-nine-role `RELEASE_EVIDENCE_CLOSURE_V1`，不要求或比较 future `G-CI-POSTPUSH` output；完整 role schema 以 `REQ-SUPPLY-002` 为唯一规范，所有 array 显式为 `SET_JCS` 或 `ORDERED`，roles 为 `SET_JCS` 并额外按 ASCII 升序、leaves/relationships 为 `SET_JCS`、argv 为 `ORDERED`，unknown field/type/mode 均拒绝；requirements-defined 九个 role 均 complete 且 exact-bound，每一个 signature 与 provenance attestation 分别有 distinct purpose-correct pre-expiry anchor；`PUBLIC_VERIFICATION_MATERIAL_V1` 仅为 PRODUCT artifacts 提供 distinct artifact-signing/provenance public keys、pinned verifier/ordered literal argv、known-good PASS 和 exact `ARTIFACT | SIGNATURE | ARTIFACT_SIGNATURE_KEY | COMMAND_ARGV | PROVENANCE | PROVENANCE_KEY` tamper negatives，terminal EVIDENCE artifacts 不递归产生 profile；两个 key mutation 分别使用对应 non-overlapping fixture binding；`EXACT_CANDIDATE_GOVULNCHECK_V1`、`EXACT_RELEASED_CONTAINER_SCAN_V1` 及 `DAST_RELEASE_V1` 的每个 advisory/vulnerability scan receipt 绑定实际 immutable database snapshot identity 和 SHA-256，container scanner 仅扫描拟发布 exact immutable OCI index/platform digests；同一 exact candidate 完成 pinned Go 全包 race、冻结四目标/corpus/每目标 10 分钟 fuzz 与 isolated allowlisted DAST 固定阈值；任一 execution/bundle/receipt/scenario/anchor/snapshot missing、skipped、timeout、malformed、not-run、expired-at-anchor 或 candidate/artifact/container digest mismatch 均不通过；该 Gate 已是 `M7_PREPUSH` 成员 | REQ-SUPPLY-002 |

## 4. 发现闭环台账（B-01…B-12）

状态取值：`OPEN`（未修复）/`IN_PROGRESS`/`VERIFIED`（修复已绑定精确候选和封存证据，完成 `SOLO_COOLOFF` 复核，并满足所有适用外部处置）。

| ID | 摘要 | 严重性 | Responsible actor | 目标阶段 | 关联 Gate | Test ID（规划） | 当前状态 |
|---|---|---|---|---|---|---|---|
| B-01 | 空密码绕过登录 | Critical | MAINT | M1 | G-M1-PWHASH | T-AUTH-EMPTYPW | IN_PROGRESS |
| B-02 | 固定管理员 + 明文密码/Token | Critical | MAINT | M1 | G-M1-BOOTSTRAP, G-M1-PWHASH, G-M1-TOKEN | T-AUTH-BOOTSTRAP, T-AUTH-PWHASH, T-TOKEN-HASH | IN_PROGRESS |
| B-03 | 对象级授权缺失 + Image 全表删除 | Critical | MAINT | M2 | G-M2-AUTHZ, G-M2-DELETE | T-AUTHZ-OBJECT, T-IMG-DELETE | OPEN |
| B-04 | 文件路径旁路（4 条） | Critical | MAINT | M2 | G-M2-AUTHZ | T-ROUTE-BYPASS | IN_PROGRESS |
| B-05 | Token/会话生命周期失效 | Critical | MAINT | M1/M2 | G-M1-PWHASH, G-M1-SESSION, G-M1-TOKEN, G-M2-USER | T-TOKEN-STATE, T-TOKEN-LEGACY-CUTOFF, T-AUTH-PASSWORD-RESET-CREDENTIAL-REVOKE, T-ACCOUNT-EVENT-CREDENTIAL-REVOKE, T-SESSION-TIMEOUT-CONFIG, T-SESSION-TIMEOUT-REBASING, T-USER-DELETE-CREDENTIALS | IN_PROGRESS |
| B-06 | CSRF/Cookie/开放重定向 | High | MAINT | M1 | G-M1-SESSION | T-CSRF, T-OPENREDIRECT | IN_PROGRESS |
| B-07 | 上传与主动内容安全 | High | MAINT | M1/M2 | G-M1-UPLOAD-SKEL, G-M1-HEADERS, G-M2-CONTENT | T-UPLOAD-FILE-LIMIT, T-UPLOAD-PATH-SYMLINK, T-ACTIVE-CONTENT-REJECT, T-CONTENT-ORIGIN-COOKIE-ISOLATION | IN_PROGRESS |
| B-08 | 迁移、上传落盘与删除不可审计 | High | MAINT | M1/M2 | G-M1-MIGRATE, G-M1-UPLOAD-SKEL, G-M1-AUDIT, G-M2-MIGRATE, G-M2-DELETE | T-MIGRATE-VERSION, T-MIGRATE-DB-IDENTITY-RETRY, T-UPLOAD-FAILURE-MATRIX, T-UPLOAD-ATOMIC-RENAME, T-UPLOAD-DB-COMPENSATION, T-UPLOAD-ATOMIC-DB-COUNTERPART, T-UPLOAD-FAILURE-DB-COUNTERPART, T-AUDIT-EVENTS, T-AUDIT-BUSINESS-WRITE-DB-COUNTERPART, T-MIGRATE-SQLITE-MYSQL-DATA, T-DELETE-LIFECYCLE, T-DELETE-GC-CONTROLS, T-AUDIT-DELETE-CATEGORY, T-IMG-DELETE, T-DELETE-DB-COUNTERPART | IN_PROGRESS |
| B-09 | 历史秘密命中 | High | MAINT + CRED_OWNER | M0-B | G-M0A-SCAN, G-M0B-SECRET | T-SECRET-SCAN-DETECT-SOLO, T-SECRET-SCAN | IN_PROGRESS |
| B-10 | 许可证边界与纯 MIT 冲突 | High | MAINT + LEGAL（若需） | M0-B | G-M0A-SCAN, G-M0B-LICENSE | T-LICENSE-INVENTORY-SOLO, T-LICENSE-INV | IN_PROGRESS |
| B-11 | 供应链/发布不可复现 | High | MAINT | M0-B/M7 | G-M0B-SUPPLY, G-RELEASE-EVIDENCE, G-RELEASE-PROMOTE, G-CI-POSTPUSH | T-SUPPLY-PIN, T-SUPPLY-DEBIAN-DYNAMIC-RUNTIME, T-MYSQL-DEDICATED-CA, T-MYSQL-CA-PATH-DIR, T-MYSQL-CA-FILE, T-MYSQL-CA-PEM, T-MYSQL-CONTAINER-BINDING, T-MYSQL-FIRST-MIGRATION, T-SUPPLY-EVIDENCE, T-RELEASE-EVIDENCE-CLOSURE-CANONICAL, T-CI-RELEASE-EVIDENCE-CLOSURE-EQUALITY, T-RELEASE-GOVULNCHECK-EXACT-CANDIDATE, T-RELEASE-CONTAINER-SCAN-EXACT-DIGEST, T-RELEASE-PUBLIC-VERIFICATION-BUNDLE, T-RELEASE-PROMOTE, T-CI-POSTPUSH | IN_PROGRESS |
| B-12 | 缺 VERSION 不阻止构建 | Medium | MAINT | M0-B | G-M0A-DOCKER, G-M0B-VERSION | T-DOCKER-VERSION-BASELINE-SOLO, T-DOCKER-VERSION, T-BUILDARTIFACT-BOUNDARY | IN_PROGRESS |

### 4.1 当前状态限定

`IN_PROGRESS` 表示当前新核心或本地修复存在实现/测试进展，不表示原始发现已关闭。`VERIFIED` 仍要求单一冻结候选的精确 commit/tree、脱敏原始证据、Layer A、至少 24 小时后的 Layer B `SOLO_COOLOFF` attestation 和所有适用外部处置；治理迁移本身不升级任何 finding。B-03 保持 `OPEN`，因为 Resource/Share 对象授权和 Image 删除生命周期属于 M2；B-05 的用户删除部分、B-07 的独立内容 Origin/Cookie 隔离及 B-08 的删除/GC 部分同样属于 M2，均保持 `NOT_EXECUTED` clause，不阻塞 M1 closure 但继续阻塞后续发布。B-09 还需要 CRED_OWNER 确认历史 Token 的有效性和撤销/轮换；B-10 至 B-12 还需要单一干净候选、外部证据和适用的法律/冷却期复核。

## 5. 许可证政策（统一）

- 完整发布物不得声明“仅 MIT”。
- QRious（GPLv3）已从当前工作树移除；若重新引入，必须记录法律审查批准结论、许可证文本、归属与对应源代码义务，并据此确定聚合发布许可证。
- 发布前产出组件级清单：source、version、file hash、SPDX、copyright、是否打入二进制/镜像、义务、处置。

## 6. 漏洞例外政策（统一，消解需求内部冲突）

- 基线：无未关闭 Critical，且无可利用 High。
- Critical 与可利用 High **不可豁免**。
- 仅“证明当前不可达”的 High/Medium 可临时例外，且必须：
  - 负责人记录 + MAINT 在冷却期复核后按例外单独批准；
  - 附 VEX 或等价可达性证据（hash 记录）；
  - 设到期时间和 canonical recall selector；CAS 到期自动原子转 product `NO_GO`/terminal `INVALIDATED`、仅取消能够证明不存在 final atomic activation transaction、transfer mark 或 committed outbox 的 pre-activation 普通操作并 recall matching public Release/permit；
  - 依赖或代码变更后重跑并重新评估。
- 任何为通过门禁而隐藏、降级或删除发现的行为均禁止。
