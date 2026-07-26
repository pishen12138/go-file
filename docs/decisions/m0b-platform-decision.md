# DEC-M0B-PLATFORM-001：安全核心底座决策

- 状态：`APPROVED_FOR_LOCAL_IMPLEMENTATION`
- 决策日期：2026-07-26
- 固定源码 commit：`825fd7f404df93f38a7c100841dc9cc43f8b906b`
- 固定源码 tree：`0c5af270f81403c56f298932a8c1b74b82766b74`
- M0-A signoff run：`20260726T033739Z-m0-signoff`
- M0-A manifest SHA-256：`598406946b9c43bdc750d83ae625a4fbac56b0b3eac36285c504b75920f7c003`
- 决策角色：IMPL 提案，AUD 只读复核，OWNER 已授权本地隔离 M1 实施

## 1. 决策

保留本仓库作为项目、来源追溯和 UI/UX 选择性复用外壳，在仓库内新建 constructor-injected 安全核心和显式 allowlist HTTP 适配层。旧 `model` 全局状态、旧 `controller`、旧 `middleware` 与旧 `router` 不作为新核心的安全边界，也不得作为授权失败后的 fallback。

本决策是范围严格受限的 `LOCAL_IMPLEMENTATION_GO`：允许在本地和明确授权的隔离测试环境实现、测试并提交 M1；它不是 M0-B 聚合 Gate 的 `GO`，不改变公网、生产数据、push、tag、Release 和公开功能启用的 `NO-GO`。`G-M0B-SUPPLY`、`G-M0B-SECRET`、`G-M0B-LICENSE` 与 `G-M0B-VERSION` 在各自修复和独立证据完成前保持非通过。

## 2. 方案比较

| 方案 | 统一授权与迁移可达性 | 风险 | 决定 |
|---|---|---|---|
| 在旧控制器上逐项打补丁 | 旧路由、全局 GORM、Session 角色缓存和直接文件路径持续形成隐式旁路 | 高；难以证明完整入口覆盖和双库语义 | 拒绝 |
| 在本仓库旁建新安全核心 | 可保留来源历史与经审查的 Gin/UI 资产，同时让数据库、时钟、随机源、存储和 HTTP handler 可注入 | 可控；需要 M1-M2 明确切换且禁止 fallback | 采用 |
| 更换整个仓库/底座 | 隔离最彻底，但会丢失已有来源映射、兼容分析和可复用交互 | 成本高；当前无必要 | 作为 hard-stop fallback |

选择方案能在 M1 建立认证、迁移、审计和私有上传 intake，在 M2 增加 Resource/Share 与统一授权。M1 不注册下载、旧 API 或任何物理文件服务路由，因此 M2 完成前不会产生“新认证 + 旧文件旁路”的混合安全边界。

## 3. 绑定架构边界

1. `main` 只负责解析配置、打开依赖、构建应用和管理 `http.Server` 生命周期。
2. 新核心通过 constructor 接收 SQL、clock、CSPRNG、密钥、audit 和 blob intake；业务包不得读取包级数据库或进程环境全局。
3. 新 router 使用 `gin.New()` 和显式 allowlist；不得调用旧 `router.SetRouter`。
4. M1 不注册 `/upload/*`、`/image/*`、`/explorer`、`/video`、旧 `/api/*`、HEAD、Range 或静态上传目录。
5. SQL 是安装状态、账号、Session、Token、上传 intake 和审计事件的权威源。Redis 不作为撤销权威源。
6. 新表使用版本化迁移、校验和与迁移锁；生产启动不得调用未检查的 AutoMigrate。
7. 旧控制器可留作固定基线参考，但新核心及其测试不得 import `controller`、`middleware`、`model`、`router` 或带 `init()` 文件系统副作用的 `common`。
8. M2 的 Resource/Share 和 authorization service 完成前，上传只产生不可公开的 staged/quarantined intake，不返回公开 URL。

## 4. 冻结策略

### 4.1 认证

- 基线数据库中的旧密码是明文，不允许在正常登录中验证或自动转换；对应账号标记 `reset_required`，通过受控 bootstrap/recovery 重置。
- 新密码仅使用固定参数 Argon2id。bcrypt 只接受可严格解析且 cost >= 12 的历史 hash，成功验证后立即以 Argon2id compare-and-swap 更新。
- 旧 `User.Token` 全部失效且不迁移；新核心没有旧 Token 读取路径。
- 新 API Token 语法冻结为 `gfp_v1_<lookup-id>_<base64url-secret>`；secret 为 32-byte CSPRNG，仅以专用服务端密钥 HMAC-SHA-256 保存。
- 浏览器 logout 只撤销当前 Session；改密/重置、禁用、删除、降权和全局安全事件撤销该用户全部 Session。改密/重置、禁用、删除和降权同时撤销全部 API Token；普通 logout 不撤销 API Token。

### 4.2 bootstrap 与会话

- fresh install 没有默认账号。loopback 可执行 bootstrap；非 loopback 必须提供一次性 32-byte CSPRNG secret。
- bootstrap 完成状态由数据库原子持久化，普通配置不能重开。
- Session 为 SQL 权威的 opaque credential，Cookie 只保存 lookup ID + secret；Host-only、`HttpOnly`、`Secure`、`SameSite=Lax`、`Path=/`。
- 默认 idle 30 分钟、absolute 24 小时。所有时间为 UTC；边界测试容忍 +/-60 秒。
- Cookie 状态变更必须同时通过 CSRF、Origin 和 `Sec-Fetch-Site` 校验。跳转目标只允许规范化站内绝对路径。

### 4.3 上传和内容

- v1 禁止匿名上传，不保留可配置匿名旁路。
- browser 与 Bearer API 进入同一 intake service；M1 只允许已认证账号上传。
- intake 目录和最终 staged blob 目录均不可 Web 服务；原始文件名只作元数据，物理 key 全由服务端生成。
- 单文件上限 2 GiB、请求体上限 2 GiB + 1 MiB、单账号并发 4，配置只能调低。
- M1 实现通用流式接收、SHA-256、路径/符号链接拒绝、磁盘水位、原子 rename、quota reservation skeleton 和失败补偿。缩略图实际解码延期至 M3B，但 decoder 上线前必须满足 40MP、256MiB、5 秒 oracle。
- HTML、SVG、JavaScript 和不允许的 polyglot 在 M1 intake 中拒绝；没有独立 content origin 前不提供 inline 预览。

### 4.4 历史与删除

- uploader 字符串不能静默授予 owner；未知 owner/resource 默认 `quarantined`/`disabled`。
- 旧 URL 只能在 M2 转为显式 LegacyRoute/legacy Share，否则禁用；禁止直接读取物理路径。
- Explorer/Video 内容必须导入 Resource 或停用。P2P 从 v1 删除。
- 用户删除、Resource 软删除、30 天 quarantine 和幂等 GC 在 M2 完成；M1 不暴露相关旧入口。

### 4.5 审计与 HTTP

- M1 audit event 固定包含 actor、auth method、target、action、result、reason、request ID、source channel、UTC time、before/after summary；不得包含密码、Session/Token secret、bootstrap secret 或完整 capability URL。
- bootstrap、密码/权限变更、Token 创建/撤销、Session 全局撤销和上传提交为 fail-closed critical 操作，业务写与 audit event 使用同一 SQL 事务。
- 默认响应头：`X-Content-Type-Options: nosniff`、`Content-Security-Policy: default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`、`Cross-Origin-Resource-Policy: same-origin`、`Referrer-Policy: no-referrer`。CORS 默认关闭。
- 默认不信任 forwarded headers；只有显式 CIDR allowlist 内的代理可提供客户端地址和 scheme。

## 5. Gate 与残余状态

| Gate | 当前决定 | 说明 |
|---|---|---|
| `G-M0B-SPIKE` | `IN_PROGRESS` | 架构比较已冻结；双库实现证据在 M1 形成后才能独立验收 |
| `G-M0B-DECISION` | `APPROVED_FOR_LOCAL_IMPLEMENTATION` | OWNER 允许新核心的本地隔离实施；不等于阶段聚合 GO |
| `G-M0B-SUPPLY` | `PROVEN_FAIL` | 工具链、Actions、镜像和 build context 固定尚未修复 |
| `G-M0B-SECRET` | `PROVEN_FAIL` | 源码/历史命中值移除与凭据 owner 处置尚未完成 |
| `G-M0B-LICENSE` | `PROVEN_FAIL` | QRious、ECharts、artwork 和 notices 尚未闭环 |
| `G-M0B-VERSION` | `PROVEN_FAIL` | 缺失 VERSION 仍构建的问题尚未修复 |

M1 可以开始本地实现，因为旧应用不作为新核心运行边界且用户已明确授权源码修改；M1 不得宣称完成正式阶段 Gate。M0-B 未通过项必须在任何部署候选、生产数据迁移或 Release 之前全部关闭。

## 6. Hard stop

任一情况发生时停止集成并重新评估更换底座：

- 新 router 需要回退到旧 controller/model/global state 才能工作。
- 发现任一未纳入 allowlist 的文件读取、上传、HEAD、Range 或旧 API 旁路。
- 无法让迁移失败阻止启动，或 SQLite/MySQL 产生不可接受的语义差异。
- 无法在切换版本彻底停止明文密码和旧 Token 读取。
- 历史 row/blob 无法分类且实现选择扩大可见性。
- 新增未处置秘密、Critical/High、许可证组件或可变发布输入。

## 7. 后续证明

本决策提交后在仓库外绑定精确 decision commit/tree，执行独立只读复核。M1 每个 Gate 仍按“实现 -> 测试 -> 原子提交 -> 外部证据 -> AUD -> OWNER”单独闭环。任何新 commit 都不继承之前实现审计结论。
