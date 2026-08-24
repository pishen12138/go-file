# go-file-platform

本仓库是 `songquanpeng/go-file` 的安全重构开发分支。当前 MVP 的唯一产品范围、安全要求、生产资格和发布验收权威是 [`docs/mvp-requirements.md`](docs/mvp-requirements.md)。[`docs/mvp-development-plan.md`](docs/mvp-development-plan.md) 只是从属执行计划，不能覆盖或放宽需求。旧 M0-M7、Layer A-D、CAS 和 witness 材料仅作历史审计与未来严格治理设计参考，不阻塞当前 MVP，也不授权任何操作。

> [!WARNING]
> **当前状态：`NO-GO`（不可用于公网、生产数据或发布）。**
> 固定上游基线存在已确认的严重安全缺陷：固定默认管理员密码、明文密码和 Token、空密码登录绕过、对象级授权缺失（含图片全表删除）、CSRF 与开放重定向、匿名任意上传、`/upload` `/image` `/explorer` `/video` 裸文件路径旁路、无版本迁移，以及供应链与许可证问题。
> 在同一不可变候选上完成 MVP 发布清单、所选 transport 合同、recipient-encrypted backup、detached authenticity、clean-host restore、unpublished acceptance、rollback、扫描及许可证/凭据闭环前，不要部署本代码或导入生产数据。
> Critical 和可利用 High 不可由文档、测试摘要或人工豁免静默关闭。具体 immutable off-host backup backend、历史凭据所有者处置和许可证/源码义务仍是显式发布阻断。

## 当前定位

- go-file 仅作为 MIT 许可代码和 UI/UX 的**条件性来源**，不是成熟的多用户安全分享核心。
- M0-B 决定在本仓库旁建 constructor-injected 安全核心；旧 controller/model/router 不作为新核心安全边界。见 [`docs/decisions/m0b-platform-decision.md`](docs/decisions/m0b-platform-decision.md)。
- 完整发布物包含非 MIT 组件（如 DOMPurify 2.3.8 的 Apache-2.0 发布选择、Go MySQL driver 的 MPL-2.0，以及 Debian runtime 系统包），**不能**简单声明为“仅 MIT”。上游归属见 [`UPSTREAM.md`](UPSTREAM.md)。

## 当前权威与历史审计文档

| 文档 | 用途 |
|---|---|
| [`docs/mvp-requirements.md`](docs/mvp-requirements.md) | 当前 MVP 唯一产品、安全、生产资格和发布验收权威 |
| [`docs/mvp-development-plan.md`](docs/mvp-development-plan.md) | 从属于 MVP 需求的执行与证据计划 |
| [`docs/requirements-v1.md`](docs/requirements-v1.md) | 历史 v1.0 需求与严格治理设计，非当前 MVP 权威 |
| [`docs/development-plan-v1.md`](docs/development-plan-v1.md) | 历史 M0-M7 计划，非当前 MVP 权威 |
| [`docs/governance/README.md`](docs/governance/README.md) | 历史治理材料的效力边界与索引说明 |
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
- `docs/requirements-v1.md`、`docs/development-plan-v1.md` 和 `docs/governance/` 中的 Layer A-D/CAS/witness 规则属于历史 SOLO_V1 模型。未来若重新采用，必须通过新的显式基线决议，不能静默恢复效力。
- 当前 MVP promotion 必须由 candidate-bound tests、扫描、加密备份恢复、独立 readback 和明确人工批准共同关闭；构建成功、测试摘要或本地签名本身不授权 push、tag、Release 或生产部署。
- 审计证据保存在仓库外受控目录，不提交凭据、测试机地址、完整 Token、生产 DSN 或原始敏感日志。

## 上游归属

- 上游：`https://github.com/songquanpeng/go-file`（MIT，版权与许可证文本保留在 [`LICENSE`](LICENSE)）
- 固定基线 commit：`825fd7f404df93f38a7c100841dc9cc43f8b906b`
