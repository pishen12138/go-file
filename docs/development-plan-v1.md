# go-file-platform v1.0 开发与审计计划

- 计划版本：v1.2
- 需求基线：`docs/requirements-v1.md`
- 上游基线：`UPSTREAM.md`
- M0 审计：`docs/audits/m0-baseline-audit.md`
- 分支策略：阶段工作分支；本轮 M1/M0-B 形成一个本地冻结候选，精确 SHA 完成仓库外 AUD/OWNER 闭环后才可另行确认 push

## 1. 治理原则

### 1.1 状态定义

本计划与 `docs/audits/m0-baseline-audit.md` 共用同一状态真值表，禁止混用旧的 `PASS`/`GO`/`NO-GO` 口径：

| 状态 | 含义 | 可否放行依赖门禁 |
|---|---|---|
| `PROVEN_PASS` | 固定输入上检查通过，且有原始记录、退出码、工具版本、哈希和独立复核 | 是 |
| `PROVEN_FAIL` | 有源码或运行证据证明不符合 | 否 |
| `NOT_PROVEN` | 有摘要、脚本或口头记录，但原始证据不足 | 否 |
| `IN_PROGRESS` | 取证或复核尚未结束 | 否 |
| `BLOCKED` | 缺环境、授权、输入或决策 | 否 |
| `NOT_EXECUTED` | 尚未运行 | 否 |
| `NO-GO` | 由一个或多个非通过状态推导出的部署/发布决定 | 否 |
| `GO` | 只能由全部前置门禁 `PROVEN_PASS` 推导，不作为单个测试状态 | 视范围而定 |

聚合规则：任一前置项非 `PROVEN_PASS`，其派生的阶段/部署/发布决定即为 `NO-GO` 或阻断。“代码能编译/启动”不得等同于安全、迁移或发布 `PROVEN_PASS`。

### 1.2 单冻结候选闭环

本轮先收口 M1/M0-B，并对二者采用一个仓库内冻结候选。严格执行：

```text
限定范围实现
-> 相关测试
-> 实施者自审
-> 同类问题扩展检查
-> 形成单一冻结候选 commit/tree SHA
-> 仓库外生成绑定该 SHA 的 closure overlay 与证据 manifest
-> AUD 独立审计并在仓库外签署结论
-> OWNER 在仓库外确认同一精确 SHA 和 closure 结论
-> 仅向 origin push
-> 回读远端 ref 与批准 SHA 相等
-> 确认 required CI 在该不可变 SHA 成功、固定 workflow/action 身份、保存 CI run ID / artifact digest / provenance
-> 对远端不可变 SHA 做第二次独立复核
```

closure overlay 至少逐条记录 clause/Gate/finding、冻结时仓库内状态、证据路径与 SHA-256、AUD 结论和 OWNER 决定。冻结后不创建“矩阵回填”“审计结果回写”或“最终指针”提交；仓库内矩阵是候选冻结时快照，正式 closure 状态由绑定同一 SHA 的仓库外 overlay/manifest/AUD/OWNER 共同给出。若审计要求修改代码或文档，原候选整体失效，修改后冻结新的唯一候选并重建全部外部 closure 制品。

任何新 commit、amend、rebase、merge、cherry-pick、依赖锁、生成文件或镜像 digest 变化都会使原审计失效。governance commit 不能在自身内容中记录自己的 SHA，因此绑定用的 closure overlay、manifest 和审计/批准证明一律保存在仓库外。

### 1.3 证据

审计证据保存在项目仓库外：

```text
C:\Users\Administrator\Documents\opencode\plan\_temp\audit\go-file-platform\<run-id>
```

项目仓库只提交需求、计划、决策、审计摘要和可公开的构建/测试配置，不提交凭据、测试机地址、完整 Token、生产 DSN、签名 URL 或原始敏感日志。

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
- 明确实施者、独立审计人和用户批准人职责。
- 凭据仅从外部受控文件读取，不复制到仓库或普通日志。

### 退出标准

- 路径和远端无歧义。
- upstream push 被禁用。
- 所有网络、远程测试和 push 行为有明确授权。
- 需求、计划和 Gate ID 成为唯一执行基线。

关联 Gate：`G-GOV-AUTH`。

## 4. M0-A：纯净基线取证

M0-A 分两个证据批次：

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

当前工作树已进入这些 M0-B 修复项的 `IN_PROGRESS`：构建输入、秘密扫描、前端许可证处置、版本失败关闭、固定 digest Debian 动态 runtime 和专用 MySQL CA 均已有未提交实现或本地测试。本机从固定 `govulncheck` v1.1.4 module-cache 源码构建的工具曾在 `golang.org/x/sys` v0.18.0 Windows 调用链发现可达 `GO-2026-5024`；当前工作树已将 `x/sys` 升级到 v0.44.0，Windows 目标复扫为零条可达漏洞，Linux `CGO_ENABLED=0` 交叉分析同样为零。正式 Linux 产物要求 `CGO_ENABLED=1`，其漏洞扫描因本机没有可用的 Linux C 交叉工具链而未执行，必须在授权 Linux runner 对候选动态二进制重跑。上述观察未绑定冻结候选、原始 evidence manifest 或 AUD，只能作为修复输入，不能推导 M0-B `GO`；候选 Docker/ELF/SBOM/漏洞扫描、真实 Oracle MySQL 8.4、系统包/runner 身份、历史凭据 owner 决策、单一干净候选、外部 closure overlay/manifest 和独立 AUD/OWNER 尚未完成。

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
- Critical/High 基线问题都有 owner、目标阶段和验证测试。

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

- 当前阶段先形成 M1/M0-B 单一冻结候选及仓库外 closure overlay/manifest/AUD/OWNER；这些制品未完成前不得宣称 M1 或 M0-B `GO`。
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
- Share、Resource、用户和全站视图。
- 实际传输字节、Range 和缓存来源对账。
- 审计后台、导出、保留和完整性验证。
- 数据清单、IP/Referer/UA 最小化和导出安全。
- startup/liveness/readiness、指标、告警和 runbook。

### 门禁

- 权威安全计数与异步分析统计完全分离。
- 重复、乱序、跨日和重聚合结果可核对。
- 普通用户不能查看/导出他人数据。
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
- govulncheck、secret scan、容器扫描、SBOM 和许可证。
- 二进制/镜像校验和、签名和 provenance。
- staging 全新安装和升级恢复验收。
- 正式产物只通过 `cmd/buildartifact` 及受控 Docker/CI wrapper 生成；裸 `go build` 只作开发编译信号，不得提升或发布。

### 发布门禁

- 所有 P0 需求有实现、测试和证据映射。
- Critical 和可利用 High 为零；二者不可豁免。不可达 High/Medium 仅可按有效 VEX 临时例外。
- 所有 Tier 1 组合通过。
- 发布 tag、二进制和镜像指向用户批准的同一精确审计 SHA。
- 用户单独确认 push、tag 和 Release。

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
-> independent reviewer
-> user approval
```

阶段不得以“文件存在”或“清单已勾选”作为完成条件；必须绑定精确 SHA、执行命令、预期结果、证据和独立复核结论。

### 14.1 治理制品

以下仓库内制品是需求、Gate 和冻结时状态的定义源，阶段门禁引用其稳定 ID；冻结后的正式 closure 结论还必须读取绑定同一候选 SHA 的仓库外制品：

| 制品 | 路径 | 内容 |
|---|---|---|
| Gate 与责任登记 | `docs/governance/finding-closure-ledger.md` | Gate ID、RACI、独立性要求、B-01…B-12 finding closure ledger |
| 需求追踪矩阵 | `docs/governance/traceability-matrix.csv` | 原子 clause → stage → gate → test → 证据 → 状态 → reviewer |
| 原始条款处置 | `docs/governance/source-disposition-ledger.csv` | 原始需求逐条 retain/strengthen/defer/reject |
| 冻结候选 closure | 仓库外 `<run-id>/closure-overlay`、manifest、AUD、OWNER 记录 | 绑定候选 commit/tree 的执行结果、证据 hash、独立结论和批准；不回填仓库矩阵 |

冻结候选形成前，任何 clause 状态推进必须同步更新矩阵行，且状态取值遵守 §1.1 真值表。冻结后矩阵保持不可变快照；执行、AUD 或 OWNER 结论只写入绑定候选 SHA 的仓库外 closure overlay/manifest，不创建审计后矩阵回填提交。需要改动候选时按 §1.2 整体废弃并重新冻结。

## 15. 发布、回滚与漏洞例外门禁

### 15.1 G-CI-POSTPUSH（push 后复核）

push 后不得直接认定通过，必须：

- remote ref 与用户批准的精确 SHA 相等。
- required CI 在该不可变 SHA 上成功。
- workflow/action 身份固定为完整 commit SHA。
- 保存 CI run ID、artifact digest、attestation 和 provenance。
- 对 push 后 SHA 和产物做第二次独立复核。

### 15.2 G-RELEASE-PROMOTE（发布提升）

- 候选产物构建与公开 Release 分离；tag 不得自动创建公开 Release。
- 现有 tag 触发式 workflow 必须先改为"构建候选产物 + 显式 promote"两段式。
- tag、Release 分别单独取得用户确认。

### 15.3 G-REL-ROLLBACK（可执行回滚）

在类生产环境用不可变产物和已验证备份演练 N-1 → N → 回滚/forward-fix，覆盖：

- 触发条件、决策人、时间上限（RTO）。
- 兼容的产物/配置/schema 版本与不可逆迁移处理。
- 升级后新增数据、流量切换、凭据撤销重放。
- 审计证据与 hash 对账。

### 15.4 漏洞与许可证例外政策（统一）

- Critical 与可利用 High 不可豁免。仅证明当前不可达的 High/Medium 可临时例外，且必须记录范围、批准人、VEX/可达性证据、补偿措施和到期时间；到期自动转 `PROVEN_FAIL`。
- 完整发布物不得声明"仅 MIT"。QRious 等 GPLv3 组件优先替换为许可证兼容且来源明确的组件；若走法律审查，必须记录批准结论、发布义务和归属。
