# go-file-platform

本仓库是基于 `songquanpeng/go-file` MIT 代码和产品理念开发的自托管文件分享、图片托管与公开资源展示平台。V1 的唯一产品范围权威是 [`docs/product-requirements.md`](docs/product-requirements.md)，领域、API、安全、支持矩阵和实施计划均从属于该文件。

> [!WARNING]
> **当前状态：`NO-GO`（不可用于公网、生产数据或发布）。**
> 固定上游基线存在已确认的严重安全缺陷。当前开发源码已有 P1–P7 主要服务端切片和 P8 的部分 Vue 页面、索引设置及站点地图开发验证；P8 余项、完整真实服务端产品 E2E 和安装矩阵仍未完成。
> 在同一 V1 候选上完成 [`docs/development-plan.md`](docs/development-plan.md) 和 [`docs/support-matrix.md`](docs/support-matrix.md) 的必需验收前，不要用于公网、生产数据或正式发布。
> Critical 和可利用 High 不可由文档、测试摘要或人工豁免静默关闭。V1 仍须完成可操作的加密备份与 clean-host 恢复、历史凭据处置以及许可证/源码义务，但此前实验性的 immutable backup artifact 协议不再是基础 V1 的唯一实现路径。

## 产品方向

- 公开主页用于搜索、筛选和下载用户主动发布的资源。
- 私密 Share 同时提供高熵详情页和无需登录的直接下载链接。
- 图片托管优先兼容 PicGo、Typora 和 curl。
- 用户组、单用户覆盖、存储配额、月度流量和三级带宽形成实用的管理边界。
- SQLite 与 Oracle MySQL 8.4、Docker Compose 与 systemd、HTTP 与 HTTPS 都进入 V1 正式支持目标。
- 产品保持单机、本地磁盘和单应用实例，不扩展为多存储企业云盘。

当前运行的是旁建的 constructor-injected 安全核心；旧 `controller`、`model`、`router` 不属于当前安全边界，也不会重新作为授权或文件访问 fallback。见 [`docs/decisions/m0b-platform-decision.md`](docs/decisions/m0b-platform-decision.md)。

完整发布物包含非 MIT 组件（如 Go MySQL driver 的 MPL-2.0 和 Debian runtime 系统包），不能简单声明为“仅 MIT”。上游归属见 [`UPSTREAM.md`](UPSTREAM.md)。

## 当前文档

| 文档 | 用途 |
|---|---|
| [`docs/product-requirements.md`](docs/product-requirements.md) | V1 唯一产品范围和验收权威 |
| [`docs/domain-model.md`](docs/domain-model.md) | V1 实体、状态机、权限、配额和事务语义 |
| [`docs/api-v1.md`](docs/api-v1.md) | V1 页面、直链、API 和 Token 合同 |
| [`docs/security-model.md`](docs/security-model.md) | V1 HTTP、Share、内容和凭据安全边界 |
| [`docs/support-matrix.md`](docs/support-matrix.md) | V1 OS、数据库、部署和 transport 矩阵 |
| [`docs/development-plan.md`](docs/development-plan.md) | 从属于 V1 需求的阶段实施计划 |
| [`docs/mvp-requirements.md`](docs/mvp-requirements.md) | 已实现收缩版安全 MVP 的历史需求基线 |
| [`docs/mvp-development-plan.md`](docs/mvp-development-plan.md) | 已实现收缩版安全 MVP 的历史执行计划 |
| [`docs/requirements-v1.md`](docs/requirements-v1.md) | 历史 v1.0 需求与严格治理设计，非当前 V1 权威 |
| [`docs/development-plan-v1.md`](docs/development-plan-v1.md) | 历史 M0-M7 计划，非当前 V1 权威 |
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
- V1 promotion 必须由候选绑定测试、扫描、备份恢复、支持矩阵和明确人工批准共同关闭；构建成功、测试摘要或本地签名本身不授权 push、tag、Release 或生产部署。
- 审计证据保存在仓库外受控目录，不提交凭据、测试机地址、完整 Token、生产 DSN 或原始敏感日志。

## 上游归属

- 上游：`https://github.com/songquanpeng/go-file`（MIT，版权与许可证文本保留在 [`LICENSE`](LICENSE)）
- 固定基线 commit：`825fd7f404df93f38a7c100841dc9cc43f8b906b`
