# go-file-platform

把文件保存在自己的 Linux 服务器上，按需分享给指定的人，或发布到可搜索的公开目录。支持文件夹、批量操作、图片托管、文本上传、回收站和访问统计。适合在一台机器上运行一个实例，文件存放在本地磁盘。

**[从零安装](docs/deployment.md) · [第一次使用](docs/usage.md) · [文档导航](docs/README.md) · [开发与贡献](CONTRIBUTING.md) · [安全反馈](SECURITY.md)**

> [!WARNING]
> **当前状态：`NO-GO`（不可用于公网、生产数据或发布）。**
> 固定上游基线存在已确认的严重安全缺陷。当前开发版已在 Debian 13.6 验证公开下载、私密分享、图片上传及四种固定目录部署的备份恢复。详见[开发验证记录](docs/development-plan.md#2026-12-13-恢复后重新发布与图片直链)。
> 在同一 V1 候选上完成 [`docs/development-plan.md`](docs/development-plan.md) 和 [`docs/support-matrix.md`](docs/support-matrix.md) 的必需验收前，不要用于公网、生产数据或正式发布。
> Critical 和可利用 High 不可由文档、测试摘要或人工豁免静默关闭。V1 仍须完成可操作的加密备份与 clean-host 恢复、历史凭据处置以及许可证/源码义务，但此前实验性的 immutable backup artifact 协议不再是基础 V1 的唯一实现路径。

## 在隔离环境试用

单人首次试用可从 **systemd + SQLite** 开始，只需管理一个应用服务。使用测试数据，按应用启动方式和数据库选择一份手册：

| 应用 | SQLite | Oracle MySQL 8.4（数据库始终运行在 Compose 中） |
|---|---|---|
| systemd | [原生安装](deploy/systemd/README.md#新安装) | [MySQL 准备与运行](deploy/systemd/MYSQL.md) |
| Compose | [SQLite 容器安装](deploy/systemd/SQLITE-COMPOSE.md) | [MySQL 准备与运行](deploy/systemd/MYSQL.md) |

安装后用配置允许的地址访问 `/readyz`，预期 HTTP 204。打开 `/` 登录，上传一个测试文件，创建分享，用无痕窗口下载并核对内容，再撤销分享并确认旧链接失效。图床接入见[图片上传与图床合同](docs/api-v1.md#p7-b-图片上传与图床合同)。

固定目录部署使用 `deploy/systemd/snapshot.py`。备份和恢复请按所选手册操作；历史 quickstart 的卷备份不能与固定目录快照混用。

## 产品方向

- 公开主页用于搜索、筛选和下载用户主动发布的资源。
- 私密分享提供详情页和直接下载链接。拿到链接的人即可访问，请把链接当作密码保管。
- 图片上传后可复制原图地址、Markdown、HTML 或 BBCode。第三方客户端兼容性以实际测试为准。
- 管理员可以查看最近 7 天或 30 天的公开浏览、下载开始次数和热门资源。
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
| [`docs/legal/THIRD_PARTY_NOTICES.md`](docs/legal/THIRD_PARTY_NOTICES.md) | 第三方组件、归属、发布义务和开放项总表 |
| [`docs/legal/LICENSES-DEBIAN-RUNTIME.md`](docs/legal/LICENSES-DEBIAN-RUNTIME.md) | Debian runtime 源码包、许可证标签和随镜像法律材料索引 |

<details>
<summary>历史基线、治理资料与上游归属（非 V1 前置流程）</summary>

| 文档 | 用途 |
|---|---|
| [`docs/HANDOFF.md`](docs/HANDOFF.md) | 历史交接快照，不能用作当前部署步骤 |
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
| [`docs/decisions/m0b-platform-decision.md`](docs/decisions/m0b-platform-decision.md) | M0-B 新安全核心与本地实施范围决策 |
| [`docs/upstream-readme-historical.md`](docs/upstream-readme-historical.md) | 上游原始 README 存档（历史参考，非当前承诺） |

</details>

## Linux 容器运行时边界

- 最终阶段固定为 `debian:bookworm-slim@sha256:a3bba7dc7dbcc1f37c2856c51fc9a7fac96608f50cb87b1b4e4d8b8c85ae988e` 的 `linux/amd64` manifest；应用为动态 CGO/PIE，并在构建中检查 ELF interpreter 与 `libc.so.6` 依赖。
- 自行构建应用镜像需要支持 `ADD --checksum` 的 Docker BuildKit，并能访问 `snapshot.debian.org`。构建时校验 19 个 Debian 安全更新包，再断网安装；最终 88 个包的版本以运行时 lock 为准。使用预构建镜像部署无需下载这些补丁。正式候选的 ELF、SBOM、源码可用性和许可义务仍需复核。
- 该运行时闭包不含 Debian `ca-certificates` 包，Dockerfile 也不安装或复制系统公共 CA。Oracle MySQL 连接只信任运维者提供的专用 CA。固定目录部署在[配置文件](deploy/systemd/config.https-mysql.example.yaml)中设置 `database.mysql_ca_file`，环境变量配置使用 `GFP_MYSQL_CA_FILE`。该 CA 不随镜像分发。

## 本地开发约束

- 仅在本机或用户明确授权的隔离测试环境构建和测试。
- 请向本项目提交变更；自行克隆后请核对远端地址，不要向上游项目误推。
- `docs/requirements-v1.md`、`docs/development-plan-v1.md` 和 `docs/governance/` 中的 Layer A-D/CAS/witness 规则属于历史 SOLO_V1 模型。未来若重新采用，必须通过新的显式基线决议，不能静默恢复效力。
- V1 promotion 必须由候选绑定测试、扫描、备份恢复、支持矩阵和明确人工批准共同关闭；构建成功、测试摘要或本地签名本身不授权 push、tag、Release 或生产部署。
- 审计证据保存在仓库外受控目录，不提交凭据、测试机地址、完整 Token、生产 DSN 或原始敏感日志。

## 上游归属

- 上游：`https://github.com/songquanpeng/go-file`（MIT，版权与许可证文本保留在 [`LICENSE`](LICENSE)）
- 固定基线 commit：`825fd7f404df93f38a7c100841dc9cc43f8b906b`
