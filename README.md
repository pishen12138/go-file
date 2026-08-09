# go-file-platform

本仓库是 `songquanpeng/go-file` 的安全重构开发分支。M0-B 已选择“保留仓库、旁建新安全核心”的本地实施路径。项目采用单人维护者治理：每个新候选必须重建仓库外 Layer A proposal/evidence 并用可信 UTC timestamp 锚定，等待至少 24 小时后完成明确披露同人复核且 detached-signed 的 Layer B `SOLO_COOLOFF` clean-room attestation；每个后续操作再分别完成 Layer D authorization、claim、inert proposal、Q proposal validation、final CAS activation + durable outbox、Q final activation checkpoint、独立 provider/target outcome evidence、CAS `ACTION_OUTCOME_RECEIPT` 和精确引用该结果的 MAINT descriptive receipt。旧候选及其封存包仅保留为历史 `NO-GO` 证据，不能按新模型直接重签。

> [!WARNING]
> **当前状态：`NO-GO`（不可用于公网、生产数据或发布）。**
> 固定上游基线存在已确认的严重安全缺陷：固定默认管理员密码、明文密码和 Token、空密码登录绕过、对象级授权缺失（含图片全表删除）、CSRF 与开放重定向、匿名任意上传、`/upload` `/image` `/explorer` `/video` 裸文件路径旁路、无版本迁移，以及供应链与许可证问题。
> 在 M0-B 与 M1 Gate 全部通过前，不要部署本代码、不要导入真实数据、不要复用下方历史文档中的任何默认凭据或部署命令。
> 单人治理不降低 Gate：Critical 和可利用 High 不可豁免，凭据所有者处置、许可证义务及需要的合格法律判断仍然失败关闭。旧候选及其封存包不因治理模型变化而自动取得 closure。
> 当前还缺少 bound governance schema set、test execution profiles、原始 source-clause map、threshold administrative root、witnessed CAS 和 provider/target/infrastructure verifier 实现；这些均为显式 `NOT_BOUND_BLOCKING`，因此治理文档本身不能授权任何 Layer D 操作。
> 当前也没有绑定 requirements 唯一权威 closed schema 及其 hash 的 machine schema/actual `RELEASE_EVIDENCE_CLOSURE_V1` instance、带不可变数据库 snapshot identity/hash 的 exact-candidate govulncheck 与 exact-released-container scan、可用公开 key/验证命令及 tamper-negative、pairwise-distinct existence anchors，或能够分别完成 proposal 与 final activation deterministic validation 并产生 `PASS` 的 current-Q independent witnesses；这些发布/治理 blocker 保持未关闭，不能由 append-only signatures、摘要或 safety-only head 替代。

## 当前定位

- go-file 仅作为 MIT 许可代码和 UI/UX 的**条件性来源**，不是成熟的多用户安全分享核心。
- M0-B 决定在本仓库旁建 constructor-injected 安全核心；旧 controller/model/router 不作为新核心安全边界。见 [`docs/decisions/m0b-platform-decision.md`](docs/decisions/m0b-platform-decision.md)。
- 完整发布物包含非 MIT 组件（如 DOMPurify 2.3.8 的 Apache-2.0 发布选择、Go MySQL driver 的 MPL-2.0，以及 Debian runtime 系统包），**不能**简单声明为“仅 MIT”。上游归属见 [`UPSTREAM.md`](UPSTREAM.md)。

## 治理与审计文档

| 文档 | 用途 |
|---|---|
| [`docs/requirements-v1.md`](docs/requirements-v1.md) | 安全重构后的 v1.0 需求基线（Draft） |
| [`docs/development-plan-v1.md`](docs/development-plan-v1.md) | M0–M7 阶段开发与证据复核计划 |
| [`docs/audits/m0-baseline-audit.md`](docs/audits/m0-baseline-audit.md) | 固定源码基线审计报告 |
| [`docs/governance/finding-closure-ledger.md`](docs/governance/finding-closure-ledger.md) | B-01…B-12 阻断问题闭环台账与 Gate 注册表 |
| [`docs/governance/solo-review-attestation-template.md`](docs/governance/solo-review-attestation-template.md) | 单人维护者冷却期复核模板 |
| [`docs/governance/action-authorization-template.md`](docs/governance/action-authorization-template.md) | 一次性、按 phase 的 authorization/claim/witnessed activation/attested-outcome 模板 |
| [`docs/governance/postpush-reconciliation-template.md`](docs/governance/postpush-reconciliation-template.md) | push 后 remote/CI/产物 reconciliation 模板 |
| [`docs/governance/traceability-matrix.csv`](docs/governance/traceability-matrix.csv) | 需求→工作项→Gate→测试 追踪矩阵 |
| [`docs/governance/gate-contracts.csv`](docs/governance/gate-contracts.csv) | 每个 Gate 的完整不可省略验收契约 |
| [`docs/governance/gate-aggregates.csv`](docs/governance/gate-aggregates.csv) | 阶段、发布、部署和迁移聚合的穷举成员 |
| [`docs/governance/signing-trust-policy.md`](docs/governance/signing-trust-policy.md) | 预配置签名 trust root、轮换/撤销和原子 store 策略 |
| [`docs/governance/external-disposition-template.md`](docs/governance/external-disposition-template.md) | CRED_OWNER/LEGAL 认证处置模板 |
| [`docs/governance/source-disposition-ledger.csv`](docs/governance/source-disposition-ledger.csv) | 原始条款保留/强化/延期/拒绝处置台账 |
| [`docs/governance/source-clause-map.csv`](docs/governance/source-clause-map.csv) | 原始字节恢复后生成的 atomic source-clause 双向映射；当前 `NOT_BOUND_BLOCKING` |
| [`docs/governance/test-execution-profiles.csv`](docs/governance/test-execution-profiles.csv) | active Test ID 的 runner/fixture/result-receipt 注册表；当前 `NOT_BOUND_BLOCKING` |
| [`docs/governance/governance-schema-catalog.csv`](docs/governance/governance-schema-catalog.csv) | closed governance schema-set 注册表；当前 `NOT_BOUND_BLOCKING` |
| [`docs/governance/frontend-components.csv`](docs/governance/frontend-components.csv) | 浏览器、Go、容器和 CI 组件处置清单 |
| [`docs/governance/debian-runtime-packages.lock`](docs/governance/debian-runtime-packages.lock) | 固定 Linux amd64 Debian runtime 包闭包与取证状态 |
| [`docs/legal/THIRD_PARTY_NOTICES.md`](docs/legal/THIRD_PARTY_NOTICES.md) | 第三方组件、归属、发布义务和开放项总表 |
| [`docs/legal/LICENSES-DEBIAN-RUNTIME.md`](docs/legal/LICENSES-DEBIAN-RUNTIME.md) | Debian runtime 源码包、许可证标签和随镜像法律材料索引 |
| [`docs/decisions/m0b-platform-decision.md`](docs/decisions/m0b-platform-decision.md) | M0-B 新安全核心与本地实施范围决策 |
| [`docs/HANDOFF.md`](docs/HANDOFF.md) | 交接说明与接手顺序 |
| [`docs/upstream-readme-historical.md`](docs/upstream-readme-historical.md) | 上游原始 README 存档（历史参考，非当前承诺） |

## Linux 容器运行时边界

- 最终阶段固定为 `debian:bookworm-slim@sha256:63a496b5d3b99214b39f5ed70eb71a61e590a77979c79cbee4faf991f8c0783e` 的 `linux/amd64` manifest；应用为动态 CGO/PIE，并在构建中检查 ELF interpreter 与 `libc.so.6` 依赖。
- 固定 Debian 基础闭包为 88 个二进制包；包版本、源码包和许可证索引见上述 lock 与法律材料。候选镜像构建、ELF/SBOM 复验、源码可用性处置及需要时经认证的合格 `LEGAL` 处置仍未完成，不得据此关闭发布 Gate。
- 该运行时闭包不含 Debian `ca-certificates` 包，Dockerfile 也不安装或复制系统公共 CA。Oracle MySQL 只加载运行时由 operator 提供、通过 `GFP_MYSQL_CA_FILE` 指定的专用 CA 文件，不继承或回退系统公共 CA；该 CA 不是镜像内分发组件。

## 本地开发约束

- 仅在本机或用户明确授权的隔离测试环境构建和测试。
- 不向 `upstream` push；`upstream` push URL 已设为 `DISABLED`。
- 每项操作都需 MAINT 逐次、最多一小时授权并原子 claim。`BASELINE_ADOPTION` 由内部 CAS transaction 完成并清 slot；push/tag/Release/部署/迁移/回滚/forward-fix/`RELEASE_CONTAINMENT` 的每个 phase-scoped effect 必须完成 proposal/activation 两阶段 witnessed protocol，recipient 验证 final activation checkpoint 后才由 CAS outbox direct dispatch，并以独立 provider/target evidence 收敛。mutation credential 仅由 sole adapter 持有且 adapter 不能证明自己的结果。`NO-GO` 普通操作至多是无 promotion work-branch push；若 CAS 将已向外部 transfer 的 exact effect 保守分类为 `changed`、`partial`、`uncertain`、`ambiguous` 或 `unknown`，唯一例外是绑定该 exact operation/effect/root/ordered chain/post-state 且严格减少 effect 的 recovery/containment；只有经 CAS 证明为 `no-transfer` 的 work 不得援引该例外。
- `RELEASE_EVIDENCE_CLOSURE_V1` 只采用 requirements 的唯一权威 closed grammar：strict I-JSON、duplicate-name rejection、closed members/types/cardinality/encodings；`roles`/leaves/relationships 等 `SET_JCS` array 去重并按完整 RFC 8785 element bytes 排序，exact `argv` 等 `ORDERED` array 保留语义顺序且永不排序。Prepush release Gate 验证 actual proposed closure，postpush `G-CI-POSTPUSH` 验证 actual CI closure 与其 bytes/hash/exact set 相等；`G-RELEASE-PROMOTE` 仅在无副作用 sandbox 演练 authorization、claim、final atomic activation/logical transfer、provider completion、independent observation 五个 effect/proof boundary、claim 与 final activation 之间的独立 inert-proposal current admission、activation 后 detached receipt/current-Q checkpoint 才允许 physical dispatch，以及后续 CAS outcome convergence。真实 `PUBLIC_RELEASE` 是 M7 收口后的 Layer D effect，其 request/completion/observation/outcome 不得回流为 M7 输入。
- 真实或 favorable `PUBLIC_RELEASE` 除同一 release key/closure 外，还必须同时有 provider-signed atomic `RELEASE_COMPLETION` 和 distinct、严格更新、custody-independent 的 provider-signed `RELEASE_OBSERVATION` readback；后者须枚举并 fetch 每个 provider-controlled artifact/evidence/object/package/registry/CDN/cache surface，证明无缺失、无替换、无 extras。缺少任一 attestation 或 equality 时只记录 non-favorable outcome并召回。
- 每个 witnessed effect 严格按 static intent -> finalized object -> witness-derived resolved plan -> proposal checkpoint -> CAS-lock slot instantiation + pre-finalized no-later-hash outbox/commit -> atomic state/mark/outbox transfer -> detached receipt -> distinct final checkpoint 前向构造；active state 仅存 object body/raw hashes、proposal ID/hash、activation ID、transfer mark、outbox ID，永不存 outbox hash、activation commit/receipt/checkpoint 或 resulting head/root hash。recipient 未验证 final checkpoint 时任何 bearer 均 inert。Fresh-target plan 只能从同一个 exact current trustworthy `RETIRED_TOMBSTONE` reserved/cooled/installed 并逐字节保留它，plan 安装不授权任何 effect；其 sole serving `FORWARD_FIX` 在一个 authorization/claim 下精确执行 independently witnessed `STAGE`、`SERVE` 两个 one-use phase effect，STAGE readback 只证明 no-route/no-serve staged closure，只有 SERVE final checkpoint 可 gate atomic route opening。CAS compromise recovery 只能从 independently retained pre-compromise safe anchor 重验完整 suffix；任一 suffix 缺失、歧义或不可验证时 ordinary admission 持续 fail-stop，safety-only head 不得恢复普通操作。
- `M0A` forensic Gate/aggregate 仍是当前可执行、失败关闭的取证控制；它们仅被有意排除在修复后产品的 `PRODUCT_PREPUSH`/promotion aggregates 之外。该排除不降低 M0A，也不推导任何 promotion，产品仍须独立通过 M0-B 与 M1-M7。
- MAINT key/trust-record rotation 如被提出，仅是 non-effective proposal，必须由仓库外 verifier-administrator threshold 独立 activation；MAINT、candidate、CAS 或普通 witness 不能自行激活。
- M5 跨用户统计 `VIEW` 和审计 `VIEW`/export 的成功证据必须用多用户、多 scope、多页冻结 seed set 返回完整 scoped rows、无缺失/重复的全部分页和完整 export，并证明脱敏、完整性与自身审计；HTTP 200、非空响应或下载成功本身不通过。
- 审计证据保存在仓库外受控目录，不提交凭据、测试机地址、完整 Token、生产 DSN 或原始敏感日志。

## 上游归属

- 上游：`https://github.com/songquanpeng/go-file`（MIT，版权与许可证文本保留在 [`LICENSE`](LICENSE)）
- 固定基线 commit：`825fd7f404df93f38a7c100841dc9cc43f8b906b`
