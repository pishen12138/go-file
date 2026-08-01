# Gate 注册表、RACI 与发现闭环台账

- 文档版本：v1.1
- 生效状态：Draft（随治理候选提交冻结）
- 关联：`docs/requirements-v1.md`、`docs/development-plan-v1.md`、`docs/audits/m0-baseline-audit.md`

本文件为开发计划提供稳定 Gate ID、角色职责（RACI）、B-01…B-12 逐条闭环台账，以及统一的许可证与漏洞例外政策。计划中的匿名“门禁”条目一律以此处 Gate ID 为准。本轮 M1/M0-B 只形成一个仓库内冻结候选，仓库外 closure overlay/manifest/AUD/OWNER 记录是该候选的正式闭环层。

## 1. 角色与独立性

| 角色 | 代号 | 职责 |
|---|---|---|
| 实施者 | IMPL | 编码、写测试、自审、同类扩展检查、本地原子提交 |
| 独立审计人 | AUD | 只读复核实现/证据；不得复核自己实现的工作项 |
| 用户批准人 | OWNER | 确认精确 SHA、授权 push/tag/Release、拍板 M0-B 路径 |

独立性要求：AUD 与 IMPL 不能是同一主体对同一工作项；AUD 只读，不修改产品或证据文件。

## 2. RACI（阶段级）

| 阶段 | R | A | C | I |
|---|---|---|---|---|
| M0-A 取证 | IMPL | OWNER | AUD | — |
| M0-B 决策 | IMPL | OWNER | AUD | — |
| M1 安全底座 | IMPL | OWNER | AUD | — |
| M2 Resource/Share/迁移 | IMPL | OWNER | AUD | — |
| M3A 权限/配额/计数/限频 | IMPL | OWNER | AUD | — |
| M3B 公开主页/缓存 | IMPL | OWNER | AUD | — |
| M4 API v2 | IMPL | OWNER | AUD | — |
| M5 统计/审计/隐私 | IMPL | OWNER | AUD | — |
| M6 生产化 | IMPL | OWNER | AUD | — |
| M7 发布 | IMPL | OWNER | AUD | — |

## 3. Gate 注册表

Gate 通过条件一律要求：绑定精确 commit/tree、有原始命令记录与 SHA-256、由 AUD 独立复核为 `PROVEN_PASS` 并由 OWNER 确认。冻结候选形成前，Gate 只有在追踪矩阵中映射到该 Gate 的全部适用 clause 均为 `PROVEN_PASS` 时才能通过；冻结后仓库内矩阵保持快照，仓库外 closure overlay 按相同规则汇总最终状态。不得用审计后矩阵回填提交关闭 Gate；扫描/复现 Gate 不能替代修复关闭 Gate。

### 治理与流程 Gate

| Gate ID | 名称 | 通过条件 |
|---|---|---|
| G-GOV-AUTH | 授权与范围 | 项目/证据路径、origin/upstream、网络/远程/提交/push/tag/Release 权限与凭据边界均有当前 OWNER 授权记录 |
| G-GOV-STATUS | 治理状态真实 | 所有 M0 结论按真值表标注，无无证据的 PASS/GO |
| G-GOV-IDENTITY | 治理不可变身份 | 单一治理候选提交 + 仓库外 closure overlay/manifest/AUD/OWNER 记录绑定 governance commit/tree 与制品 SHA-256；无审计后回填提交 |
| G-GOV-TRACE | 追踪矩阵 | 每条原子需求映射 work/gate/test/证据/reviewer |
| G-CI-POSTPUSH | push 后复核 | remote ref == 批准 SHA；required CI 在该不可变 SHA 成功；workflow/action 身份固定；CI run ID/artifact digest/attestation 已保存；对 push 后 SHA 二次独立复核 |
| G-RELEASE-PROMOTE | 发布提升 | 候选产物构建与公开 Release 分离；tag 不自动公开产物；OWNER 单独确认 push/tag/Release |
| G-REL-ROLLBACK | 可执行回滚 | 生产级 N-1 → N → 回滚/forward-fix 演练，含升级后写入、schema 兼容、健康阈值、owner、触发条件、RTO 内完成 |

### M0-A 取证 Gate

| Gate ID | 名称 | 通过条件 |
|---|---|---|
| G-M0A-GIT | Git 基线 | commit/tree/remote 可重复核对；`git fsck --full` 通过；无子模块/LFS/自定义 hooks |
| G-M0A-BUILD-WIN | Windows 构建 | 干净 worktree 逐命令原始记录：mod/verify/test/vet/race/build + `go version -m` |
| G-M0A-BUILD-LNX | Linux 1.19.13 构建 | 内网重跑并保存原始记录 |
| G-M0A-DOCKER | 容器启动与清理 | Docker + Oracle MySQL 8.4 LTS + Redis 7 + `/status`；使用隔离 builder 或记录可安全归属的 cache ID；前后盘点并精确清理本批次容器/镜像/网络/卷/cache/临时目录，不改变既存资源；历史 MySQL 8.0 运行仅作为基线记录 |
| G-M0A-RUNTIME | 运行时负向回归 | harness 复现全部基线缺陷，退出码 0，断言列表空，绑定 binary/harness SHA-256 |
| G-M0A-SCAN | 供应链扫描 | 固定工具版本重跑 govulncheck/gitleaks/许可证；worktree 与全历史分别扫描 |

### M0-B 决策 Gate

| Gate ID | 名称 | 通过条件 |
|---|---|---|
| G-M0B-SPIKE | 架构 spike | 中立评估统一授权/Resource-Share/版本化迁移/双库同语义/UI 兼容的可达性 |
| G-M0B-DECISION | 底座决策 | OWNER 拍板“继续重构”或“新建安全核心”；每条 Critical/High 有 owner+目标阶段+Test ID |
| G-M0B-SUPPLY | 可复现输入 | Go/系统包、Actions、builder 和最小 Debian 动态 runtime 固定不可变身份；验证 ELF interpreter/动态库闭包；Oracle MySQL 8.4 LTS 只信任 operator-supplied 专用 CA 且不回退系统公共 CA；构建上下文排除 `.git`、凭据、审计资料和本地数据 |
| G-M0B-SECRET | 历史秘密处置 | 删除硬编码值；凭据所有者完成有效性/轮换决策；当前树与历史策略扫描通过且输出脱敏 |
| G-M0B-LICENSE | 许可证处置 | QRious、ECharts、图标/artwork 和 notices 均已替换或有批准的法律结论与完整发布义务；当前清单见 `docs/governance/frontend-components.csv` 和 `docs/legal/THIRD_PARTY_NOTICES.md` |
| G-M0B-VERSION | 版本输入失败关闭 | 正式 buildartifact 入口在缺失/空/无效版本时失败并记录固定版本和源码身份；正式入口限于 `cmd/buildartifact` 及受控 Docker/CI wrapper，裸 `go build` 产物不得提升或发布 |

M0-B 决策记录：`docs/decisions/m0b-platform-decision.md`。其中 `LOCAL_IMPLEMENTATION_GO` 是 OWNER 对本地隔离 M1 编码/测试的范围授权，不是 Gate 状态，也不改变上述非通过 Gate 或部署/发布 `NO-GO`。

### M1 安全底座 Gate

| Gate ID | 名称 | 通过条件 | 关联需求 |
|---|---|---|---|
| G-M1-TESTBED | 测试基础 | 真实单元+路由测试 harness + 双数据库测试 + 迁移 ledger；`[no test files]` 不算通过 | REQ-MIG-001 |
| G-M1-BOOTSTRAP | 首启初始化 | 无固定默认密码；仅 loopback/一次性高熵 secret；原子且不可重开；并发只一成功 | REQ-AUTH-001 |
| G-M1-PWHASH | 密码安全 | 新密码和当前 hash 仅使用 Argon2id；M1 bcrypt 只验证安全核心内受控 hash 兼容且成功后立即重哈希，旧账号实际导入在 M2；无明文；空/缺字段服务端拒绝；参数升级重哈希；改密后撤销会话 | REQ-AUTH-002 |
| G-M1-SESSION | 会话生命周期 | 安全随机 Session ID；Cookie 为 Host-only 且设置 HttpOnly、Secure、SameSite=Lax 或更严格策略；登录/提权/降权/改密轮换；封禁立即失效；idle/absolute 可分别配置调低且非法值阻止启动；CSRF+Origin 校验 | REQ-AUTH-003 |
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
| G-M2-MIGRATE | 历史迁移 | Oracle MySQL 8.4 LTS/SQLite 双库 dry-run/重入/故障恢复通过；未知 owner/resource 默认 quarantine；历史账号不继承旧明文密码/Session/Token且冲突不自动合并或提权 | REQ-MIG-002 |
| G-M3A-COUNT | 权威下载计数 | 并发许可、实际响应字节和 max_downloads 原子性通过 | REQ-SHARE-003 |
| G-M3A-PERM | 命名权限 | own/any 权限矩阵覆盖 UI/API 且无散落角色整数旁路 | REQ-PERM-001 |
| G-M3A-QUOTA | 配额 | 浏览器/API 使用同一原子预留、提交、释放与恢复服务 | REQ-QUOTA-001 |
| G-M3A-RATE | 限频与后备 | 多维限频、可信代理、Redis TTL/基数及故障后备满足固定参数 | REQ-RATE-001 |
| G-M3B-VISIBILITY | 公开可见性 | 只有明确有效且可发现的 Share 出现在首页/搜索/站点地图 | REQ-DOM-003 |
| G-M3B-CACHE | 缓存矩阵 | 授权先于 ETag/304；public/unlisted/protected/error 响应缓存策略符合矩阵 | REQ-CACHE-001 |
| G-M3B-THUMB | 缩略图解码安全 | 解码前像素限制及内存/CPU/墙钟限制通过；缓存键由 G-M3B-CACHE 验收，读取授权由 G-M2-AUTHZ 验收 | REQ-UPLOAD-003 |
| G-M4-API | API v2 与兼容 | OpenAPI、统一错误、幂等、Bearer scope、并发/限频语义与选定兼容客户端通过；旧 API 有明确截止策略 | REQ-API-001 |
| G-M5-STAT | 统计契约 | 统计真值表冻结；writer 实际字节与业务事件区分且可对账 | REQ-STAT-001 |
| G-M5-PRIV | 隐私最小化 | IP/Referer/路径最小化、HMAC 假名化、留存和删除规则通过 | REQ-PRIV-001 |
| G-M5-AUDIT | 审计完整性 | 事件类别/字段完整，追加写或完整性链可验证，查看/导出/清理自身也被审计 | REQ-AUDIT-001 |
| G-M5-OBS | 可观测性 | startup/liveness/readiness 和低基数指标在依赖故障下语义正确 | REQ-OBS-001 |
| G-M6-BACKUP | 备份恢复 | 加密异机备份、隔离恢复、完整性/撤销状态对账满足 RPO/RTO | REQ-BACKUP-001, REQ-AUDIT-001 |
| G-M6-PERF | 性能基线 | SQLite/Oracle MySQL 8.4 LTS 分别满足固定规模、并发、RSS、p95 和错误率预算 | REQ-PERF-001 |
| G-M6-TIER1 | Tier 1 支持矩阵 | 清装、升级、恢复、回滚、HTTPS、依赖故障和安全验收全部完成 | REQ-SUPPLY-003 |
| G-RELEASE-EVIDENCE | Release 供应链证据 | 候选 SHA-256、SBOM、许可证、签名、验证命令、provenance、容器扫描和漏洞/VEX 政策全部通过 | REQ-SUPPLY-002 |

## 4. 发现闭环台账（B-01…B-12）

状态取值：`OPEN`（未修复）/`IN_PROGRESS`/`VERIFIED`（修复且有 AUD 复核证据）。

| ID | 摘要 | 严重性 | Owner | 目标阶段 | 关联 Gate | Test ID（规划） | 当前状态 |
|---|---|---|---|---|---|---|---|
| B-01 | 空密码绕过登录 | Critical | IMPL | M1 | G-M1-PWHASH | T-AUTH-EMPTYPW | IN_PROGRESS |
| B-02 | 固定管理员 + 明文密码/Token | Critical | IMPL | M1 | G-M1-BOOTSTRAP, G-M1-PWHASH, G-M1-TOKEN | T-AUTH-BOOTSTRAP, T-AUTH-PWHASH, T-TOKEN-HASH | IN_PROGRESS |
| B-03 | 对象级授权缺失 + Image 全表删除 | Critical | IMPL | M2 | G-M2-AUTHZ, G-M2-DELETE | T-AUTHZ-OBJECT, T-IMG-DELETE | OPEN |
| B-04 | 文件路径旁路（4 条） | Critical | IMPL | M2 | G-M2-AUTHZ | T-ROUTE-BYPASS | IN_PROGRESS |
| B-05 | Token/会话生命周期失效 | Critical | IMPL | M1/M2 | G-M1-SESSION, G-M1-TOKEN, G-M2-USER | T-TOKEN-STATE, T-TOKEN-LEGACY-CUTOFF, T-SESSION-REVOKE, T-SESSION-TIMEOUT-CONFIG, T-USER-DELETE-CREDENTIALS | IN_PROGRESS |
| B-06 | CSRF/Cookie/开放重定向 | High | IMPL | M1 | G-M1-SESSION | T-CSRF, T-OPENREDIRECT | IN_PROGRESS |
| B-07 | 上传与主动内容安全 | High | IMPL | M1/M2 | G-M1-UPLOAD-SKEL, G-M1-HEADERS, G-M2-CONTENT | T-UPLOAD-FILE-LIMIT, T-UPLOAD-PATH-SYMLINK, T-ACTIVE-CONTENT-REJECT, T-CONTENT-ORIGIN-COOKIE-ISOLATION | IN_PROGRESS |
| B-08 | 迁移与删除不可审计 | High | IMPL | M1/M2 | G-M1-MIGRATE, G-M1-AUDIT, G-M2-DELETE | T-MIGRATE-VERSION, T-AUDIT-EVENTS, T-DELETE-LIFECYCLE | IN_PROGRESS |
| B-09 | 历史秘密命中 | High | IMPL | M0-B | G-M0A-SCAN, G-M0B-SECRET | T-SECRET-SCAN-DETECT, T-SECRET-SCAN | IN_PROGRESS |
| B-10 | 许可证边界与纯 MIT 冲突 | High | IMPL | M0-B | G-M0A-SCAN, G-M0B-LICENSE | T-LICENSE-INVENTORY, T-LICENSE-INV | IN_PROGRESS |
| B-11 | 供应链/发布不可复现 | High | IMPL | M0-B/M7 | G-M0B-SUPPLY, G-RELEASE-EVIDENCE, G-RELEASE-PROMOTE, G-CI-POSTPUSH | T-SUPPLY-PIN, T-SUPPLY-DEBIAN-DYNAMIC-RUNTIME, T-MYSQL-DEDICATED-CA, T-SUPPLY-EVIDENCE, T-RELEASE-PROMOTE, T-CI-POSTPUSH | IN_PROGRESS |
| B-12 | 缺 VERSION 不阻止构建 | Medium | IMPL | M0-B | G-M0A-DOCKER, G-M0B-VERSION | T-DOCKER-VERSION-BASELINE, T-DOCKER-VERSION, T-BUILDARTIFACT-BOUNDARY | IN_PROGRESS |

### 4.1 当前状态限定

`IN_PROGRESS` 表示当前新核心或本地修复存在实现/测试进展，不表示原始发现已关闭。`VERIFIED` 仍要求 M1/M0-B 单一冻结候选的精确 commit/tree、脱敏原始证据、仓库外 closure overlay/manifest、不同于 IMPL 的 AUD 独立复核和 OWNER 确认。B-03 保持 `OPEN`，因为 Resource/Share 对象授权和 Image 删除生命周期属于 M2；B-05 的用户删除部分、B-07 的独立内容 Origin/Cookie 隔离及 B-08 的删除/GC 部分同样属于 M2，均保持 `NOT_EXECUTED` clause，不阻塞 M1 closure 但继续阻塞后续发布。B-09 还需要凭据所有者确认历史 Token 的有效性和轮换；B-10 至 B-12 还需要单一干净候选、外部证据和独立复核。

## 5. 许可证政策（统一）

- 完整发布物不得声明“仅 MIT”。
- QRious（GPLv3）已从当前工作树移除；若重新引入，必须记录法律审查批准结论、许可证文本、归属与对应源代码义务，并据此确定聚合发布许可证。
- 发布前产出组件级清单：source、version、file hash、SPDX、copyright、是否打入二进制/镜像、义务、处置。

## 6. 漏洞例外政策（统一，消解需求内部冲突）

- 基线：无未关闭 Critical，且无可利用 High。
- Critical 与可利用 High **不可豁免**。
- 仅“证明当前不可达”的 High/Medium 可临时例外，且必须：
  - 负责人签署 + OWNER 批准；
  - 附 VEX 或等价可达性证据（hash 记录）；
  - 设到期时间，到期自动转 `PROVEN_FAIL`；
  - 依赖或代码变更后重跑并重新评估。
- 任何为通过门禁而隐藏、降级或删除发现的行为均禁止。
