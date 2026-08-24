# go-file-platform v1.0 开发与证据复核计划

> [!IMPORTANT]
> **历史材料，非当前 MVP 执行计划。** 当前权威是 [`mvp-requirements.md`](mvp-requirements.md)，从属执行计划是 [`mvp-development-plan.md`](mvp-development-plan.md)。本文件保留用于审计和未来严格治理设计，不阻塞当前 MVP，也不授权任何操作。

- 计划版本：v1.5
- 需求基线：`docs/requirements-v1.md`
- 上游基线：`UPSTREAM.md`
- M0 审计：`docs/audits/m0-baseline-audit.md`
- 分支策略：阶段工作分支；每轮形成一个本地冻结候选，精确 SHA 完成仓库外 manifest、至少 24 小时 `SOLO_COOLOFF` 复核及按操作 authorization/claim、inert proposal、Q proposal validation、CAS 原子 activation + durable outbox、Q final activation checkpoint 后才可由 policy adapter direct dispatch 对应 push/tag/Release，并以 provider/target-attested outcome 收敛

## 1. 治理原则

### 1.1 状态定义

本计划沿用 `docs/audits/m0-baseline-audit.md` 的状态名称，但从本计划 v1.3 形成的新候选起，`PROVEN_PASS` 使用下述单人维护者补偿控制。历史报告中的独立复核措辞和结论保持历史原义，不追溯改写。禁止混用旧的 `PASS`/`GO`/`NO-GO` 口径：

| 状态 | 含义 | 可否放行依赖门禁 |
|---|---|---|
| `PROVEN_PASS` | 固定输入上客观检查通过，有原始记录、退出码、工具/环境身份和 hash，manifest 已封存，且候选不变地完成至少 24 小时 `SOLO_COOLOFF` clean-room 复核；适用的凭据/法律处置也已满足 | 是 |
| `PROVEN_FAIL` | 有源码或运行证据证明不符合 | 否 |
| `NOT_PROVEN` | 有摘要、脚本或口头记录，但原始证据不足 | 否 |
| `IN_PROGRESS` | 取证或复核尚未结束 | 否 |
| `BLOCKED` | 缺环境、授权、输入或决策 | 否 |
| `NOT_EXECUTED` | 尚未运行 | 否 |
| `NO-GO` | 由一个或多个非通过状态推导出的部署/发布决定 | 否 |
| `GO` | 只能由全部前置门禁 `PROVEN_PASS` 推导，不作为单个测试状态 | 视范围而定 |

聚合规则：任一前置项非 `PROVEN_PASS`，其派生的阶段/部署/发布决定即为 `NO-GO` 或阻断。“代码能编译/启动”不得等同于安全、迁移或发布 `PROVEN_PASS`。

候选运行状态另使用 canonical `STATUS_V1`：governance decision 仅 `GO/NO_GO`，product decision 仅 `PROVEN_PASS/NO_GO`，terminal state 仅 `VALID/INVALIDATED`。`INVALIDATED` 不是 decision 值；所有 ordinary action 均要求 `terminal_state=VALID`，只有精确 recovery/containment 可例外。

### 1.2 单冻结候选与单人冷却期闭环

本项目由单一维护者负责，不虚构独立 AUD。每轮候选严格执行：

```text
限定范围实现
-> 相关测试
-> 实施者自审
-> 同类问题扩展检查
-> 形成单一冻结候选 commit/tree SHA
-> 向 verifier-pinned CAS 预留 create-only 单调 candidate reservation/sequence
-> 生成 evidence payload（candidate bundle/proposal/raw evidence）
-> 生成只 inventory payload 且排除自身/archive/receipt/token 的 manifest
-> 生成只包含 payload + manifest 的 sealed archive
-> 生成只记录 candidate/manifest/archive identity 的 final proposal receipt
-> 用可信 UTC timestamp token 锚定 final receipt SHA-256；任何对象不回写前一个对象
-> 冷却期内保持 Layer A 字节不变
-> 到期后取得绑定随机 nonce + Layer A receipt 的可信 review-start token
-> MAINT 从 clean checkout/clean-room 执行嵌入该 nonce/token hash 的只读 SOLO_COOLOFF 复核
-> 生成只依赖既有输入的 Layer B inner body/conclusions，再建 detached envelope + trusted completion receipt
-> 用签名 install request 消费 reservation，CAS non-replay 安装唯一 project-current candidate/structured status
-> 仅对客观条件和适用外部处置全部满足的 clause/Gate 标记 PROVEN_PASS
-> 对适用 Release 候选，由 prepush G-RELEASE-EVIDENCE 验证已生成的 actual proposed closure 和 actual artifacts
-> MAINT 对精确 SHA 签署独立 push authorization 和 claim request
-> CAS 完成 inert proposal、Q proposal validation、原子 activation + durable outbox 和 Q final activation checkpoint，再 direct dispatch 给 sole-credential adapter，并在 provider 原子完成 ref/policy CAS 后线性化
-> 回读远端 ref 与批准 SHA 相等
-> 确认 required CI 在该不可变 SHA 成功、固定 workflow/action 身份、保存 CI run ID / artifact digest / provenance
-> G-CI-POSTPUSH 从实际 CI 输出重建 closure 并验证与 accepted prepush closure 的 bytes/hash/exact set 相等
-> 生成不可变 Layer C post-push manifest 与 signed reconciliation，引用 Layer A/B
-> M7_FINAL 收口后，tag、Release、公开部署和生产迁移分别完成 Layer D authorization/claim/activation/direct dispatch/independent provider-or-target-attested outcome
```

Layer A 前先由 CAS 分配不可重放 reservation/sequence；final receipt 绑定它。Layer A 各对象按排除规则依次生成，`review_not_before_utc` 不写入 Layer A。Layer B inner Gate/aggregate 不依赖自身 envelope/completion/install；outer install 成功后结论才可用。发布证据同样无环：prepush `G-RELEASE-EVIDENCE` 只验证 actual proposed closure；postpush `G-CI-POSTPUSH` 只验证实际 CI closure 与它完全相等；`G-RELEASE-PROMOTE` 只做无副作用五边界 sandbox drill；真实 publication 只在 `M7_FINAL` 之后进入 Layer D，任何真实 request/completion/observation/outcome 均不回流为 M7 输入。Layer C 先算 inner reconciliation，再由 status event 外层接受。Layer D 使用 authorization、claim、CAS activation/direct dispatch 和 independent provider/target-attested outcome；caller 不持有 permit 或 mutation credential，adapter 不得 attestate 自身远端结果。CAS 另维护 authoritative adopted-baseline register。任何层不得回写前层；候选改变即废弃 reservation/Layer A/B 并重新开始。

Fresh-target recovery-only plan 是更窄的例外：只有一个精确、current、trustworthy 的旧目标 `RETIRED_TOMBSTONE` 已存在时，CAS 才可为该 plan 分配 reservation，冷却期才可开始/继续，Layer B 才可完成并安装。reservation、Layer A receipt、Layer B body/completion/installation 必须绑定同一 tombstone identity/version/bytes/hash 和完整 retirement chain；每一步都逐字节保留 tombstone，任何缺失、变化、reclassification、revocation 或旧目标 potentially serving 均取消/拒绝 pending plan。安装只保存已复核的 future request plan，不创建新目标，不授予 authorization/claim/dispatch，不修改 serving state，也不产生 effect；必须另由 CAS 创建并在 transfer 前取得 current witnessed-effect validation 的 direct `FRESH_TARGET_REQUEST` 才可执行严格 non-serving replacement creation。

任何新 commit、amend、rebase、merge、cherry-pick、依赖锁、生成文件、镜像 digest、candidate evidence、Layer A manifest/seal/receipt 变化都会使 Layer B attestation 失效并重置 24 小时冷却期。正常新增 Layer C/D 不修改前层。失败、身份不一致或新发现必须提交 typed status event；即使 reservation pending，matching event 也原子取消 reservation。事件由 CAS 对 public map、所有 claimed/executing/unresolved Release/production permit 和 durable installed-production register 线性化求交，持久标记 permit、幂等 ensure recall 并对 production raise fence，因此 event、external acceptance 与 outcome/map/register 任意先后都不能漏 containment。active directive 在 candidate installation 和各 promotion action 边界重检，不能因 queue 清空复用缺陷产物。Release-only recall 使用独立 queue。VEX、external disposition 和 trust expiry 使用 candidate-independent schedule/affected-set transaction；expired publication authority 触发但不阻止 fresh effect-reducing remediation/containment/retirement/recovery。`GLOBAL_SELECTOR` 仅允许 non-serving containment/retirement。所有外部层保存在仓库外；自动化不能授予 `PROVEN_PASS` 或授权。

### 1.3 证据与签署

闭环证据保存在项目仓库外：

```text
C:\Users\Administrator\Documents\opencode\plan\_temp\audit\go-file-platform\<run-id>
```

项目仓库只提交需求、计划、决策、审计摘要和可公开的构建/测试配置，不提交凭据、测试机地址、完整 Token、生产 DSN、签名 URL 或原始敏感日志。

`SOLO_COOLOFF` attestation 使用 `docs/governance/solo-review-attestation-template.md`，操作授权使用 `docs/governance/action-authorization-template.md`，push 后记录使用 `docs/governance/postpush-reconciliation-template.md`，外部处置使用 `docs/governance/external-disposition-template.md`；签名、可信时间、candidate-status、CAS、lease/fencing、轮换/撤销规则见 `docs/governance/signing-trust-policy.md`。可信时间锚必须来自 verifier 仓库外预配置的 RFC 3161 TSA、透明日志或受控存储 authority；其服务身份/验签 key/UTC anti-backdating/object-lock policy 均固定且 MAINT 不可改时钟或版本。维护者本机手填时间、记录自选服务或仅自行签名不能证明冷却期。verifier 也必须预配置 MAINT trust root，不能信任记录自报 fingerprint。历史凭据只有在维护者可证明自己是实际 CRED_OWNER 且处置记录通过认证时才能由同一人处置；不能由机械证据明确关闭的许可证法律歧义仍要求有资质且经认证的书面 LEGAL 处置。

“witnessed effect”不是 append-only signature 数量条件。它严格使用 requirements 的 acyclic chain：static `EFFECT_TRANSITION_INTENT_V1`（不绑定 purported final transition）-> finalized effect object -> witness-derived `EFFECT_RESOLVED_TRANSITION_PLAN_V1`（仅留 `activation_id`/`transfer_mark`/`outbox_entry_id` typed slots）-> current-Q proposal checkpoint -> CAS-lock 下实例化 slots 并 pre-finalize no-later-hash outbox/`EFFECT_ACTIVATION_COMMIT_V1` -> 单一 transaction state/mark/outbox logical transfer -> detached `EFFECT_ACTIVATION_RECEIPT` -> distinct current-Q final activation checkpoint。active state 只保存 object body/raw hashes、proposal ID/hash、activation ID、transfer mark 和 outbox ID，不保存 outbox hash、activation commit/receipt/checkpoint 或 resulting head/root hash。adapter/provider/recipient 必须验证 final checkpoint；pending bearer、proposal checkpoint、重复/共享 custody 或不可复现结果一律不得 accept/execute。

CAS compromise 后普通 admission 立即 fail-stop。恢复只能选择仓库外独立留存且由 recovery administration 接受的最后一个 pre-compromise safe anchor，从该 anchor 之后逐 transition、逐 object、逐 dependency 重放并重验完整 suffix，重建 roots/head，再由 current Q 个独立 witness 对 recovered suffix/head 各自取得 deterministic validation `PASS`；不得以 compromised CAS 自报 head、compromise 后 checkpoint 或仅 append-only signatures 作为恢复起点或跳过 suffix。任一 suffix 缺失、歧义、不可验证或验证失败时 ordinary admission 持续 fail-stop，只允许保守 containment/retirement；safety-only/conservative head 不能被提升为 recovered authoritative head，也不能恢复普通 authorization、claim、dispatch 或 promotion。

如文档或操作涉及 MAINT key/trust-record rotation，该 rotation 只能先形成 non-effective proposal，并仅能由仓库外 verifier-administrator threshold 对 exact proposal 独立 activation；MAINT、candidate、CAS 和普通 witness 均不得自行激活 MAINT rotation。

## 2. 阶段依赖

```text
G0 授权与计划冻结
  -> M0-A 纯净基线取证
  -> M0-B 底座修复 + M1 安全底座单候选收口
  -> M2 Resource/Share 和历史数据迁移
  -> M3A 权限、配额、权威计数与限频
  -> M3B 公开主页、缩略图与缓存
  -> M4 API v2 与客户端兼容
  -> M5 统计、审计、隐私与可观测性
  -> M6 生产部署、备份恢复、升级回滚与 HTTPS
  -> M7 RC、供应链证明和发布
```

M3B 和 M4 可以在 feature flag 关闭时开发，但不得早于 M3A 对公网启用。所有公开 feature flag 默认关闭，只有 M6/M7 门禁允许后才可启用。

## 3. G0：授权与计划冻结

### 交付

- 固定项目路径、审计路径、origin、upstream、分支和 push 权限。
- 固定需求和计划版本。
- 明确 MAINT、AUTOMATION、CRED_OWNER 和适用时 LEGAL 的职责；记录单人复核和按操作授权边界。
- 凭据仅从外部受控文件读取，不复制到仓库或普通日志。

### 退出标准

- 路径和远端无歧义。
- upstream push 被禁用。
- 所有网络、远程测试和 push 行为有明确授权。
- 需求、计划和 Gate ID 的候选身份唯一；仅完成 outer Layer B installation 后的独立 `BASELINE_ADOPTION` CAS transaction 才成为 adopted execution baseline。

关联 Gate：`G-GOV-AUTH`。

## 4. M0-A：纯净基线取证

以下 M0-A 记录形成于 v1.3 单人模型之前，保留当时的 AUD/OWNER 和独立复核术语，不追溯改写、升级或降级其证据结论。M0-A 分两个证据批次：

- `20260720T152632Z-m0-baseline`：首轮，产出源码审计与运行时负向回归，但构建/远端/扫描类结论缺完整不可变原始记录。
- `20260723T173237Z-m0-closeout`：接手后重跑批次，用固定工具在干净 worktree 与内网重建候选证据；最终 manifest 与仓库外治理审计证明在治理候选提交后生成。
- `20260726T033739Z-m0-signoff`：从 closeout 批次字节级派生的脱敏签署候选包；排除 host-key 标识源、固定凭据 harness 源码和编译缓存，重新建立 Phase 2/4 索引，并由最终 manifest 完成根 payload inventory。它不声称重新执行测试。

### 仓库内证据状态快照（按统一真值表）

下表保守记录治理提交形成时的状态。仓库不能自引用其最终 SHA；签署后的当前证据接受状态必须读取 `20260726T033739Z-m0-signoff` 中绑定精确 governance commit/tree 的最终 manifest 和独立证明，且不得据此升级产品安全或发布结论。

| 项目 | 状态 | 说明 |
|---|---|---|
| 固定 commit/tree、Git 状态、远端 | `NOT_PROVEN` | closeout 原始记录通过；待最终 manifest 和独立复核 |
| `.github/workflows/` 四个 release/docker workflow 存在 | `PROVEN_FAIL`（源码事实） | closeout Phase 0 `git ls-tree` 确认 |
| SQLite 运行时安全负向回归 | `NOT_PROVEN`（执行成功） | 待最终 manifest 和独立复核；产品对应 `PROVEN_FAIL` |
| 现有自动化测试 | `PROVEN_FAIL` | 无 `*_test.go` |
| Windows Go 构建全过程 | `NOT_PROVEN` | closeout 全命令成功；待 manifest/AUD |
| Linux Go 1.19.13 构建 | `NOT_PROVEN` | 固定 payload 重跑成功；待 manifest/AUD |
| Docker + Oracle MySQL 8.4 LTS + Redis 7 启动 | `NOT_PROVEN` | 历史 MySQL 8.0 功能记录不代表当前目标；固定 digest 的最小 Debian 动态 runtime、operator-supplied MySQL 专用 CA、builder cache 和宿主输入尚未形成正式运行证据 |
| govulncheck / 秘密扫描 / 许可证 / SBOM | `NOT_PROVEN`（执行完成） | 固定工具重跑；发现项使产品/发布 `PROVEN_FAIL`；待 manifest/AUD |

### 当前结论

- 构建基线：`NOT_PROVEN`（closeout 原始记录已补齐，待治理 commit、最终 manifest 和独立复核）
- 安全基线：`NO-GO`
- 生产迁移：`NO-GO`
- 公网部署：`NO-GO`
- 发布：`NO-GO`

首轮批次曾把构建基线记为 `GO`，但缺原始证据，已按真值表降级。closeout 重跑结果和残余限定见 `docs/audits/m0-baseline-audit.md`；不得把编译成功推导为安全或发布 `GO`。

## 5. M0-B：底座条件决策

### 决策结果（2026-07-26）

- 采用 `docs/decisions/m0b-platform-decision.md`：保留仓库，旁建 constructor-injected 安全核心，不在旧控制器上增量建立安全边界。
- `LOCAL_IMPLEMENTATION_GO` 只允许本地/授权隔离环境的 M1 开发；M0-B 聚合、部署、生产数据和发布仍为 `NO-GO`。
- 新核心使用显式 allowlist router，M1 不注册任何旧文件路径、旧 API、下载或静态上传目录。
- `G-M0B-SUPPLY`、`G-M0B-SECRET`、`G-M0B-LICENSE`、`G-M0B-VERSION` 保持非通过，不能被架构决策替代。

候选 `2ffd27d8067a4763d336fa5cb8a6d09d1d0e2ae9` 已完成绑定自身的 Linux、Docker、Oracle MySQL 8.4 双模式、扫描、许可证派生证据、closure overlay、manifest 和 clean-room seal，但按当时双人规则保持 `AUD/OWNER=PENDING`，且因 Critical 漏洞、govulncheck reachability、许可证和历史凭据处置保持 M1/M0-B `NO-GO`。本次治理修改一经提交将产生新的 candidate tree，旧 manifest/seal 不得继承或重签；新候选必须使用新的 run ID 重建证据并完成 v1.3 `SOLO_COOLOFF` 流程。治理迁移不关闭任何漏洞、许可证或凭据 blocker。

### 工作项

1. 修复或隔离历史秘密：删除示例硬编码 Token，确认是否需要轮换，建立 secret scanning 门禁。
2. 完成 Go 依赖、前端资产、图标、脚本和容器的 SBOM/许可证清单。
3. 对 QRious GPLv3、未知 ECharts 版本和图标来源做替换或法律审查。
4. 固定 Go 工具链、Actions SHA、builder 与最小 Debian 动态 runtime digest、动态链接依赖和关键系统包；MySQL 只加载 operator-supplied 专用 CA；增加 `.dockerignore`。
5. 建立最小单元和路由测试 harness，禁止把 `[no test files]` 当作测试通过。
6. 在合成 SQLite/Oracle MySQL 8.4 LTS 上实证 GORM v1 DDL、无主键 Image 删除、Option 主键和 AutoMigrate 失败行为。
7. 冻结历史所有权、旧 URL、Explorer/Video 和用户/Resource 删除策略。
8. 完成“继续重构 go-file”与“更换底座”的架构/成本比较。

### Go/No-Go 条件

- 继续使用 go-file 必须证明 M1-M2 的迁移和统一授权可以增量完成，且不保留旧路径旁路。
- 若无法在一个受控阶段内移除明文认证、默认凭据、裸文件路径和无版本迁移，应停止在旧控制器上堆叠功能，改为提取可复用前端/上传代码或更换底座。
- Critical/High 基线问题都有 responsible actor、目标阶段和验证测试。

## 6. M1：安全底座与迁移框架

### 工作项

1. 首启 bootstrap 流程，删除固定管理员密码。
2. 密码 hash、Argon2id 参数升级和受控 bcrypt hash 即时升级能力；正常登录不验证旧明文值，历史账号实际导入延期到 M2。
3. Session/Cookie/CSRF/Origin 校验、会话轮换和撤销；idle/absolute 超时可分别配置且非法值阻止启动。
4. 新 API Token 表、hash、scope、有效期和撤销；M1 切换时旧 `User.Token` 全量截止且不存在旧读取路径。
5. 安全响应头、可信代理、TLS 感知和日志脱敏。
6. 统一上传接收、临时文件、配额预留、主动内容主动拒绝和原子落盘基础；M1 不提供上传内容读取/预览路由。
7. 版本化迁移 ledger、迁移锁、双数据库 harness。
8. 最小追加式审计事件管道。

### 门禁

- 无固定默认密码、空密码登录和明文认证凭据。
- 普通登出撤销当前 Session；封禁/降权/改密撤销全部 Session 和 API Token；全局安全事件按事件范围撤销全部相关 Session。用户删除及其凭据/对象处置在 M2 验收。
- CSRF、Cookie、会话固定、CORS、日志泄漏负向测试通过。
- idle/absolute 超时默认值、可配置调低、边界与非法配置失败关闭测试通过。
- `GFP_SESSION_IDLE_TIMEOUT_SECONDS` / `GFP_SESSION_ABSOLUTE_TIMEOUT_SECONDS` 使用规范十进制秒；收紧后持久化缩短既有 Session deadline，后续放宽不复活休眠 Session。
- 上传路径穿越、符号链接、大小、MIME、主动内容拒绝和失败补偿测试通过。
- SQLite/Oracle MySQL 8.4 LTS 迁移错误阻止启动，并可重复执行；MySQL 仅信任 operator-supplied 专用 CA，不回退系统公共 CA。
- MySQL CA 通过绝对路径 `GFP_MYSQL_CA_FILE` 只读加载；正式 live proof 使用 `GFP_MYSQL_CONTAINER_ID` 绑定 DSN 与固定 digest 实际容器，并要求空数据库首次迁移。

### 收口边界

- 当前阶段先形成 M1/M0-B 单一冻结候选及仓库外 Layer A proposal/evidence 和 Layer B `SOLO_COOLOFF` attestation；这些制品及适用外部处置未完成前不得宣称 M1 或 M0-B `GO`。
- 用户删除、独立内容 Origin/Cookie 隔离和历史账号导入不是 M1 closure 前置项，统一进入 M2，当前状态保持 `NOT_EXECUTED`。

## 7. M2：Resource、Share 和历史迁移

### 前置决策

- v1.0 不实现文件夹 Share。
- 历史 owner 不按 uploader 字符串静默授予。
- 未知资源默认 quarantined/disabled。
- 旧 URL 进入显式 LegacyRoute/legacy Share，不直接读取文件。
- Explorer/Video 内容必须导入 Resource 或明确停用，不能保留旁路。

### 工作项

1. Resource、Share、Protected Share Grant 和导入 ledger。
2. 统一 authorization service 和完整访问入口清单。
3. 旧 File/Image/User/Option dry-run、历史账号导入 ledger、冲突和文件系统对账；旧明文密码/Session/Token 不导入为有效凭据。
4. Share token hash、密码 hash、时间、撤销和策略版本。
5. 用户删除与 Resource/Share 删除状态机、凭据撤销和物理 GC。
6. 独立内容 Origin/Cookie 隔离，以及未满足隔离时的非 inline/强制附件边界。
7. SQLite/Oracle MySQL 8.4 LTS 双库迁移和故障注入。

### 门禁

- 所有旧/新页面、静态路由、缩略图、原图、下载、HEAD、Range 和 API 使用同一授权决策。
- 迁移前后没有非公开资源扩大可见性。
- 未知 owner 不自动归属于同名账号。
- 历史账号默认要求重置且不继承旧明文密码、Session 或 Token；用户名冲突不自动合并或提权。
- 用户删除先撤销凭据且不自动转移对象；最后一个有效管理员不能删除。
- 内容 Origin 不发送、接收或作用域覆盖认证 Cookie，未隔离的主动内容不得 inline。
- 迁移幂等、可续跑，所有 source row/blob 都有明确分类。
- 无全表删除、越权删除和 DB/FS 静默漂移。

## 8. M3A：权限、配额、计数和限频

### 工作项

- 命名权限与 own/any 对象级授权。
- 配额预留、释放和生命周期口径。
- Share 浏览/下载权威原子计数。
- Redis 限频算法、可信代理和高基数保护。
- Redis 故障时每个端点的后备或失败关闭策略。
- 应用层传输带宽和并发控制基础。

### 门禁

- 所有角色和资源状态访问矩阵通过。
- 浏览器和 API 不能绕过权限和配额。
- `max_downloads=1` 并发测试最多一个许可。
- Redis 正常、超时、断连、重启和多实例测试通过。
- 限频、配额和带宽控制不将大文件读入内存。

## 9. M3B：公开主页、缩略图和缓存

### 工作项

- 首页 publication 绑定明确 Share。
- 图片网格、列表、分类、分页、精选和响应式界面。
- 安全缩略图队列和内容 hash 缓存键。
- 可见性缓存矩阵、ETag/304 授权顺序和撤销 purge。
- noindex、Referrer-Policy 和第三方资源隔离。

### 门禁

- 未列出、受保护、过期、撤销、禁用和删除资源不会出现在任何发现接口。
- 热缓存下撤销、改密和到期测试通过。
- 首页不加载大原图，满足最低 VPS 性能预算。
- 手机和桌面关键流程通过。

## 10. M4：API v2 和客户端兼容

### 决策

先选择 PicGo 或 ShareX 一条主兼容路径，不同时承诺所有客户端。

### 工作项

- `/api/v2` 和 OpenAPI 合约。
- Token CRUD、scope、一次性显示和撤销。
- 上传幂等、错误码和删除语义。
- 旧 API 的弃用、兼容截止和禁止旁路策略。
- 客户端配置和合成 Token 示例，禁止硬编码真实/形似真实 Token。

### 门禁

- 客户端上传、响应和错误处理稳定。
- Token 撤销和用户禁用后立即失败。
- API 继承 M3A 权限、配额、限频和审计。
- query/Cookie/body Token 降级测试失败关闭。

关联 Gate：`G-M4-API`。

## 11. M5：统计、审计、隐私和可观测性

### 工作项

- 统计事件真值表、event ID 和幂等聚合。
- Share、Resource、用户和全站视图，包括经授权管理员 exact `statistics:any` 的跨用户统计 `VIEW` 与 full export 两条独立路径。
- 实际传输字节、Range 和缓存来源对账。
- 审计后台中经授权管理员的跨用户 `VIEW` 与跨用户 export 两条独立必做路径，以及保留和完整性验证；不得用单用户视图、后台数据库读取或其中一条路径替代另一条。
- 数据清单、IP/Referer/UA 最小化和导出安全。
- startup/liveness/readiness、指标、告警和 runbook。

### 门禁

- 权威安全计数与异步分析统计完全分离。
- 重复、乱序、跨日和重聚合结果可核对。
- 经授权管理员的跨用户统计 `VIEW`/export 以及跨用户审计 `VIEW`/export 必须用包含多用户、scope 内外行、敏感字段和多页数据的冻结 seed set 做正向验收；各 `VIEW` 合并全部游标页后必须精确返回完整 scoped expected rows，无缺失、重复或越界，两类 export 必须返回各自 scope 的完整全量行而非当前页/摘要。
- 上述每条成功路径必须同时证明 exact any-permission、脱敏、统计或审计完整性及 exact self-audit；audit write failure 必须阻止 successful 200/download。只检查 HTTP 200、非空响应、下载成功或第一页不得通过，缺少任一路径即 M5 `NO-GO`。
- 普通用户对跨用户统计/审计 `VIEW` 和审计 export 均失败关闭，不能查看或导出他人数据。
- 日志、trace、metrics 和导出无 Token、能力 URL、密码或 DSN。

## 12. M6：生产化

### Tier 1 目标

Linux amd64 Docker + Oracle MySQL 8.4 LTS + Redis 7 + Caddy HTTPS。

### 工作项

- 固定 digest 的 builder、最小 Debian 动态 runtime、Docker/Compose/Caddy 配置，并核对 ELF interpreter 和运行库闭包。
- Oracle MySQL 8.4 LTS 字符集、时区、连接池、operator-supplied 专用 CA 和迁移说明；不得依赖系统公共 CA。
- HTTPS、HSTS、Secure Cookie 和可信代理。
- 一致备份、加密、manifest、异机副本和恢复工具。
- N-1 到 N 升级、forward-fix/恢复和切流 runbook。
- 孤儿清理 dry-run、quarantine 和恢复窗口。
- 性能、压力、长稳和故障注入。

### 门禁

- 清洁安装、升级、恢复和回滚全部在空环境复验。
- RPO/RTO 实测满足需求。
- 恢复旧备份不会无条件复活会话、Token、Share 和封禁用户。
- HTTPS 和代理后的授权、缓存、Range 和真实客户端 IP 行为正确。

## 13. M7：发布

### 工作项

- 固定 RC commit/tree 和所有依赖/镜像 digest。
- 单元、集成、race、fuzz、DAST、负载、迁移和恢复门禁。
- 按 requirements 中唯一权威 closed grammar 生成 canonical `RELEASE_EVIDENCE_CLOSURE_V1`：先拒绝 duplicate-name/non-I-JSON/unknown member/type，再按 RFC 8785 canonicalize；`roles`、leaves、relationships 和其他声明为 `SET_JCS` 的集合按完整 element bytes 排序去重，exact `argv` 等声明为 `ORDERED` 的 array 保留语义顺序且永不排序。九个 root、全部 role-specific leaf/cardinality/encoding 必须精确满足 grammar，不允许 alternate field、optional/expected/planned member或 schema 变体。
- exact-candidate govulncheck 固定 candidate/tree、module graph、Go/tool identity、不可变 advisory database snapshot identity/hash、命令、原始输出/hash、退出码；exact-released-container scan 固定将实际发布的 OCI index/platform digest/layer closure、scanner identity、不可变漏洞数据库 snapshot identity/hash、命令、原始输出/hash、退出码。
- artifact-signing 与 provenance 的 distinct 发布公钥必须分别提供实际 key bytes/格式/hash 而非仅 fingerprint；固定 verifier 和 exact noninteractive `ORDERED argv` 必须在 clean environment 成功，并分别保留 tamper enum `ARTIFACT|SIGNATURE|ARTIFACT_SIGNATURE_KEY|COMMAND_ARGV|PROVENANCE|PROVENANCE_KEY` 使同一 PRODUCT verification profile 非零拒绝的六类原始记录；terminal EVIDENCE artifact 不递归产生 profile。
- 每个 artifact signature 与每个 provenance attestation 分别绑定一个两两 distinct、purpose-correct、pre-expiry existence anchor，公开材料能够逐个验证；二进制/镜像/attachment 的 checksum、signature 和 provenance subject 必须逐项一致。
- staging 全新安装和升级恢复验收。
- 正式产物只通过 `cmd/buildartifact` 及受控 Docker/CI wrapper 生成；裸 `go build` 只作开发编译信号，不得提升或发布。

### 发布门禁

- 所有 product-scope P0 需求有实现、测试和证据映射；product/finding/M0A denominator 必须等于先行 active administrator pin；exact pinned `M0A` fixed-upstream `FORENSIC_ONLY` controls 独立保持 active/executable/fail-closed，但按 §14.1 不属于 product promotion denominator，candidate 不能通过改 severity、Gate/Test/member set 或 scope class 缩窄 denominator。
- Critical 和可利用 High 为零；二者不可豁免。不可达 High/Medium 仅可按有效 VEX 临时例外。
- 所有 Tier 1 组合通过。
- 发布 tag、二进制和镜像指向 MAINT 完成 closure 并明确授权的同一精确 SHA。
- MAINT 分别记录 push、tag 和 Release 的按操作授权；任一授权不能推导其他授权。
- prepush `G-RELEASE-EVIDENCE` 已验证实际生成的 proposed `RELEASE_EVIDENCE_CLOSURE_V1` bytes/hash/exact root/leaf set 和 actual artifacts；任何计划值、subset/superset 或 digest 漂移均失败。
- postpush `G-CI-POSTPUSH` 已从实际 CI output 重建 closure，并证明它与 accepted prepush closure 的 RFC 8785 bytes/hash/exact set 完全相等；Layer C 只接受该 actual equality。
- `M7_FINAL` 不读取真实 `PUBLIC_RELEASE` request、completion、observation、readback 或 outcome。它们只能在 M7 收口后的 Layer D 中验证，不能回流建立或补强 M7；因此真实 publication 不构成 M7 的循环前置。

## 14. 需求追踪格式

每个阶段维护以下机器可读关系：

```text
Requirement ID
-> priority
-> stage/work item
-> implementation commit
-> test ID and environment
-> evidence path and SHA-256
-> finding status
-> review actor and review mode
-> governance generation and applicability
```

仓库内矩阵保存静态定义、治理代际和冻结时状态；`proposed_at_utc`、`review_not_before_utc`、`reviewed_at_utc`、同人披露、attestation hash/signature 以及按操作授权 ID/target/expiry/status 只写入仓库外 Layer A-D 机器可读记录。阶段不得以“文件存在”或“清单已勾选”作为完成条件；必须绑定精确 SHA、执行命令、预期结果、证据和到期后的 `SOLO_COOLOFF` 结论。自动化结果本身不是人的 closure 决定。

### 14.1 治理制品

以下仓库内制品是需求、Gate 和冻结时状态的定义源，阶段门禁引用其稳定 ID；冻结后的正式 closure 结论还必须读取绑定同一候选 SHA 的仓库外制品：

| 制品 | 路径 | 内容 |
|---|---|---|
| Gate 与责任登记 | `docs/governance/finding-closure-ledger.md` | Gate ID、单人冷却期责任模型、B-01…B-12 finding closure ledger |
| 需求追踪矩阵 | `docs/governance/traceability-matrix.csv` | 原子 clause → stage → gate → test → 证据 → 状态 → review mode → governance generation/applicability |
| Gate 完整契约 | `docs/governance/gate-contracts.csv` | 每个注册 Gate 的不可省略完整条件、测试、状态和治理代际 |
| 聚合成员 | `docs/governance/gate-aggregates.csv` | governance/stage/product/M7/deploy/migration 的穷举 Gate 或子聚合成员 |
| 原始条款处置 | `docs/governance/source-disposition-ledger.csv` | 绑定原始输入 SHA-256、逐条 locator/clause hash 和 retain/strengthen/defer/reject；当前原始文件缺失时保持 `NOT_BOUND` 并阻止 baseline |
| 单人复核模板 | `docs/governance/solo-review-attestation-template.md` | 冷却期、同人复核披露、clean-room 结果、外部处置和 closure 结论 |
| 操作授权模板 | `docs/governance/action-authorization-template.md` | 一次性 authorization/claim/direct dispatch、精确 target、前置 Gate、attested outcome 和 CAS ledger |
| push 后复核模板 | `docs/governance/postpush-reconciliation-template.md` | remote ref、CI、artifact、attestation 与 provenance 的 Layer C reconciliation |
| 签名信任策略 | `docs/governance/signing-trust-policy.md` | verifier 预配置 trust root、key usage、轮换/撤销和原子 store |
| 外部处置模板 | `docs/governance/external-disposition-template.md` | CRED_OWNER/LEGAL actor authority、精确 scope、决定和签名验证 |
| 冻结候选 closure | 仓库外 `<run-id>/layer-a` 至 `layer-d` | 前向引用的不可变 proposal/evidence、review、post-push 和授权/receipt；不回填或修改前层 |

冻结候选形成前，任何 clause 状态推进必须同步更新矩阵行，且状态取值遵守 §1.1 真值表。冻结后矩阵保持不可变快照；执行、复核或授权结论只追加到绑定候选 SHA 的仓库外对应层，不创建复核后矩阵回填提交，也不修改已封存前层。需要改动候选时按 §1.2 整体废弃并重新冻结。

`M0A` Gate/aggregate 仍是当前必须可执行、可复现且失败关闭的 forensic controls，用于持续证明固定上游基线及取证链完整性；其 `FORENSIC_ONLY` scope 只来自先行 active administrator-pinned denominator，并在 aggregate CSV 中 machine-readable 投影。它们被有意排除在已修复产品的 `PRODUCT_PREPUSH` 及其 promotion aggregates 之外。该排除不废止、降级或历史化 M0A control，也绝不蕴含 promotion；当前产品 promotion 必须独立通过 M0-B 和 M1-M7 的当前安全条件，不能通过重新复现旧漏洞取得 GO。

## 15. 发布、回滚与漏洞例外门禁

### 15.1 G-CI-POSTPUSH（push 后复核）

push 后不得直接认定通过，必须：

- push authorization、claim、execution permit、MAINT descriptive receipt 和独立 typed provider signed observation 均验证有效且 target 相等；descriptive receipt 不替代 authoritative provider evidence，remote `refs/heads/...` 与授权精确 SHA 相等。
- required CI 在该不可变 SHA 上成功。
- workflow/action 身份固定为完整 commit SHA。
- 保存 CI run ID、artifact digest、attestation 和 provenance。
- Layer C 的 actual-artifact evidence 必须包含 requirements 定义的完整 canonical `RELEASE_EVIDENCE_CLOSURE_V1` bytes/hash/exact member and leaf set，并实证 exact candidate govulncheck、将被发布且随后必须 byte-identical 的 exact OCI digest container scan、可用公开 key/验证命令、tamper-negative 和每签名/每 provenance 两两 distinct existence anchor；不得以构建计划、预期 digest、不同镜像或摘要清单代替实际对象。
- `G-CI-POSTPUSH` 从实际 CI outputs canonicalize 并重建 closure，只接受其 RFC 8785 bytes、SHA-256、九个 roots 和全部 leaf 与 accepted prepush actual proposed closure 完全相等；它不读取真实 `PUBLIC_RELEASE` 的 request/completion/observation/outcome。
- 先仅按 push action chain、remote/CI/artifact/provenance 和 conclusion attachments 计算 `G-CI-POSTPUSH` 与 aggregates；该 Gate 不依赖尚未生成的 Layer C envelope/signature/status receipt。
- 再生成新的 Layer C manifest、reconciliation body 和 detached signature，引用 Layer A/B hash，并以 status event 发布；这些是接受 Layer C status 的外层条件，不回填 Gate 输入、不修改 Layer A/B，也不得描述为独立复核。
- Layer C 失败或缺失时不得授权 tag、Release、公开部署或生产迁移。

### 15.2 G-RELEASE-PROMOTE（发布提升）

- 候选产物构建与公开 Release 分离；tag 不得自动创建公开 Release。
- 现有 tag 触发式 workflow 必须先改为"构建候选产物 + 显式 promote"两段式。
- tag、Release 分别取得新的 MAINT 按操作授权；push 授权不包含二者。
- `G-RELEASE-PROMOTE` 只在 provider emulator/隔离 sandbox 无副作用验证完整协议，在 `authorization`、`claim`、final atomic activation/logical transfer、provider completion、independent observation 五个模拟 effect/proof boundary分别注入并重验 status/selector/closure/`PUBLICATION_PLAN_V1` equality；claim 与 final activation 之间另作 inert proposal creation current-state admission，并在每个相邻 boundary 注入 queue/status/denominator/identity/plan substitution race，并覆盖 logical transfer 后到 detached receipt、activation checkpoint、physical delivery 之间的 crash、checkpoint delay、selector/revocation arrival 和 delivery failure，再验证 CAS outcome/map convergence。不创建真实 tag/Release，不使用真实 provider mutation credential，也不依赖真实 `M7_FINAL` 或实际 Layer D outcome。演练还覆盖重复 event/已有 queue key、partial→deadline wait、orphan/mixed emergency hide、known-incarnation higher-watermark reopen、R1/R2、blocked retry epoch、per-surface inaccessible readback、tombstone 防 stale replay，以及每种 closed project slot（包括 `CLAIMED_RECOVERY`/`EXECUTING_RECOVERY`）、candidate purpose `RECOVERY_CONTAINMENT|FRESH_TARGET_PLAN` 和 pending reservation 下 queue-local claim/dispatch 全程 byte-equal 不变。
- Gate 和 `M7_FINAL` 通过后，真实 tag/Release 才进入独立 Layer D。真实 `PUBLIC_RELEASE` request 必须逐字节绑定 accepted Layer C canonical closure 和 post-closure pre-effect `PUBLICATION_PLAN_V1`；plan logical items 精确覆盖 formal PRODUCT/EVIDENCE artifacts、manifest raw payload 和 canonical closure，并把每项映射到至少一个 typed physical target。provider 必须先签署 `RELEASE_COMPLETION` 证明 expected-absent plan 被原子 complete-create，再由与 mutation adapter/completion custody 分离的 read-only observer 签署 distinct、provider monotonic revision/可信时间严格更新的 `RELEASE_OBSERVATION`。该 independent readback 必须枚举完整 provider-controlled surface universe并逐一匿名 fetch，证明 target/surface/item mapping 完整、无未映射或 extras，且 release key、closure、plan 和 bytes/hash 全部相同。CAS 仅在两份 attestation 均有效并独立重算 equality 后才可签发 favorable `ACTION_OUTCOME_RECEIPT`；任一缺失、不可读、非更新、非独立或 mismatch 必须记录真实 non-favorable outcome并 ensure recall。
- 除 `G-CI-POSTPUSH` 精确消费其因果前置 real `SOURCE_PUSH` chain 以证明 source/remote identity 外，真实 tag/Release/deployment/migration/recovery/containment 等 post-source-push Layer D request/completion/observation/outcome 只收敛外部 effect，不得成为 `G-RELEASE-PROMOTE`、`G-CI-POSTPUSH` 或 `M7_FINAL` 输入。每个真实 effect 还必须遵循 inert proposal、Q proposal validation、CAS 原子 activation + durable outbox/logical transfer、Q final activation checkpoint；recipient 未验证 activation checkpoint 时 pending bearer 完全 inert。`NO-GO` 不得取得真实 tag/Release 授权。

### 15.3 G-PUBLIC-DEPLOY / G-PRODUCTION-MIGRATE

- 公开部署仅在 Layer C 的 `PUBLIC_DEPLOY_FINAL=GO` 时可授权；该聚合包含 M0-B、M1-M6、release、CI 和回滚前置。
- 生产迁移仅在 Layer C 的 `PRODUCTION_MIGRATION_FINAL=GO` 时可授权，并固定备份、schema 前置和 migration checksum。
- `G-REL-ROLLBACK` 先在生产等价隔离 target/synthetic root 完成恢复状态机 conformance drill，不要求 `RECOVERY_READY` 已为 GO，不触及真实生产，也不产生 Layer D recovery 授权。Gate 通过后，真实部署/迁移/回滚/forward-fix 才各使用独立 Layer D authorization/claim、完整 witnessed activation、detached receipt/current-Q checkpoint 后的 physical dispatch 和 target-attested outcome；sole fresh-target `FORWARD_FIX` 在同一 authorization/claim/request 下精确有序执行分别完整 witnessed 的 `STAGE`、`SERVE` phase effect，STAGE outcome/readback 保持 no-route/no-serve 且 retained slot，SERVE final activation checkpoint 才 gate route opening。root 授权预绑定 recovery artifact/runbook 与 exact safe-state。失败后按 ordered chain/post-state 另发 recovery；root VEX 到期不阻止精确 recovery。`RECOVERY_BLOCKED` 仅由重新冷却的 recovery-only Layer A/B 引入精确 scope。Release recall 在 per-key queue claim/dispatch 中执行，不借用或恢复 project slot；即使 production fence/readback 卡住也可继续 containment，且 Release-only selector 不得 fence 无关 production closure。`NO-GO/INVALIDATED` 不得授权新部署或迁移。

### 15.4 G-REL-ROLLBACK（可执行回滚）

在类生产环境用不可变产物和已验证备份演练 N-1 → N → 回滚/forward-fix，覆盖：

- 触发条件、决策人、时间上限（RTO）。
- 兼容的产物/配置/schema 版本与不可逆迁移处理。
- 升级后新增数据、流量切换、凭据撤销重放。
- 审计证据与 hash 对账。
- fresh-target plan 的 reservation/cooling/Layer B installation 只能从同一个 exact current trustworthy `RETIRED_TOMBSTONE` 产生且逐字节保留它；安装不产生 effect，后续 direct `FRESH_TARGET_REQUEST` 只有取得 current Q 个独立 deterministic validation `PASS` 才可 transfer。fresh-target `FORWARD_FIX` drill 必须执行 `CREATED_READBACK_VERIFIED` -> independently witnessed `STAGE` -> target commit/outcome -> distinct newer no-route/no-serve readback -> `STAGED_READBACK_VERIFIED` -> independently witnessed `SERVE` -> checkpoint-gated atomic route opening -> outcome/newer post-serve readback，并在两个 phase 的每个相邻边界注入 selector/global-selector/tombstone/plan/identity/fence/trust/deadline/phase substitution、crash、ack-loss 和 second-replacement race；SERVE checkpoint 前不得出现 traffic，post-serve uncertainty 必须 higher-fence convergence。

### 15.5 漏洞与许可证例外政策（统一）

- Critical 与可利用 High 不可豁免。仅证明当前不可达的 High/Medium 可临时例外，且必须记录范围、MAINT 冷却期后按例外批准、VEX/可达性证据、补偿措施、canonical recall selector 和到期时间；CAS 以 create-only schedule 在 trusted server UTC 到期时执行与 defect 相同的 affected-set transaction：仅当 current closure matching 时设置 product `NO_GO`/terminal `INVALIDATED`，仅取消能够证明不存在 final atomic activation transaction、transfer mark 或 committed outbox 的 matching pre-activation 操作，标记 matching unresolved Release/production permit，召回 matching historical/current public incarnation，并将 matching installed/unresolved production target 置为 `INVALIDATION_FENCE_PENDING` 后独立 readback 收敛。
- 完整发布物不得声明"仅 MIT"。QRious 等 GPLv3 组件优先替换为许可证兼容且来源明确的组件；若走法律审查，必须记录批准结论、发布义务和归属。
