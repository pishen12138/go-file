# go-file-platform v1.0 需求基线

> [!IMPORTANT]
> **历史材料，非当前 MVP 权威。** 当前唯一产品范围、安全要求、生产资格和发布验收权威是 [`mvp-requirements.md`](mvp-requirements.md)。本文件保留用于审计和未来严格治理设计，不阻塞当前 MVP，也不授权任何操作。

- 文档版本：v1.6
- 生效状态：Draft（拟形成仓库内单一冻结候选；候选先取得 create-only 单调 reservation，Layer A 经可信 UTC 锚定，至少 24 小时后完成 `SOLO_COOLOFF` Layer B inner review 与 detached envelope/completion，并由 non-replay CAS installation 验证后使 inner governance aggregate `GO` 可用；随后独立 `BASELINE_ADOPTION` authorization/claim/internal-CAS transaction 原子写入精确 requirements/plan/ledger/contracts/aggregates/tree 的 authoritative adopted-baseline register并清除claim slot才生效。产品可同时保持 `NO-GO`，采纳不推导 promotion）
- 原始输入声明：`file-sharing-platform-requirements.md` v1.0；当前 workspace 中该文件不存在且 SHA-256/逐条 locator 未绑定，`source-disposition-ledger.csv` 明确记录 `NOT_BOUND`，因此 `G-GOV-TRACE` 不得通过且 baseline 不得采纳，直至从可信来源恢复精确字节并逐条核验
- 需求优先级：P0 必须、P1 期望、P2 后续
- 状态词汇遵循 `docs/development-plan-v1.md` §1.1 真值表；未明确映射、未测试或非 `PROVEN_PASS` 的 product-scope P0 和安全需求不得发布。唯一不属于 product-scope 的 P0 是 active administrator-pinned `GOVERNANCE_DENOMINATOR_V1` 中 exact `M0A` Gate set；其 `gate-aggregates.csv` projection 必须逐 row typed `FORENSIC_ONLY`，其他 row 必须为 `PRODUCT`。这些 controls 仍须可执行、失败关闭且只有自身全通过才可得出 M0A forensic conclusion，但按设计不进入 `PRODUCT_PREPUSH`，也不能替代、降低或授权产品条件；candidate 不得自行重分类
- 逐条追踪见 `docs/governance/traceability-matrix.csv`；Gate 完整条件和聚合成员见 `docs/governance/gate-contracts.csv`、`docs/governance/gate-aggregates.csv`。当前 `source-disposition-ledger.csv` 仅是缺失原始字节时的 provisional topic inventory，不证明 atomic 穷举；恢复字节后必须从 locator/clause hash 生成 `source-clause-map.csv` 的 many-to-many source-atom→exact requirement-clause 映射，并为每个 active requirement clause 标记 source atom 或 `NEW_REQUIREMENT`
- `test-execution-profiles.csv` 与 `governance-schema-catalog.csv` 当前仅含 `NOT_BOUND_BLOCKING` sentinel，因此任何 clause/Gate 均不得成为 `PROVEN_PASS`；必须先为全部 active Test ID 和 signed schema 建立精确 hash/runner/fixture/result-receipt binding

## 1. 范围决策

### 1.1 v1.0 包含

- 多用户、管理员和普通用户角色。
- 文件及图片上传、管理、软删除和受控物理清理。
- 可选择性发布的公开主页。
- 一个资源可创建多个独立 Share。
- `public`、`unlisted` 和 `protected` Share。
- Share 撤销、开始时间、失效时间、密码和最大下载次数。
- Share、用户和 API Token 的明确所有者。
- SQLite 单机模式和 Oracle MySQL 8.4 LTS 生产模式。
- API Token v2，以及 PicGo 或 ShareX 至少一条稳定兼容路径。
- Share 级浏览、下载和实际响应字节统计。
- Redis 或等效本地后备限频。
- Docker、HTTPS 反向代理、备份恢复、升级和回滚文档。

### 1.2 v1.0 明确不包含

- 文件夹 Share、递归授权和文件夹打包下载。文件夹 Share 调整为 P2，避免在首期静默实现不完整模型。
- 指定登录用户或用户组的 Share ACL。v1.0 的访问范围仅包括匿名公开、持有高熵链接、链接加密码；身份受众 ACL 调整为 P2。
- 视频转码、在线协作、复杂计费、支付、自建 CDN、OAuth/OIDC、LDAP 和 Passkey。
- S3、评论、收藏、高级媒体预览和高级地域统计。

### 1.3 底座定位

go-file 仅作为 MIT 许可代码、轻量 UI/UX 和兼容分析来源，不视为成熟的多用户安全分享核心。M0-B 已决定保留仓库但旁建 constructor-injected 安全核心；旧 controller/model/router 不构成新安全边界，详见 `docs/decisions/m0b-platform-decision.md`。

## 2. 领域不变量

### REQ-DOM-001 Resource 单一事实源 [P0]

Resource 保存内容、所有权、存储位置、校验值和全局生命周期。至少包含不可变 ID、`owner_id`、类型、原始文件名、服务端存储键、MIME、大小、SHA-256、状态和 UTC 时间。

Resource 状态至少为：`active`、`disabled`、`deleting`、`deleted`、`quarantined`。任一非 active 状态默认拒绝对外访问。

### REQ-DOM-002 Share 单一访问策略源 [P0]

Share 保存对外访问策略。至少包含 Resource、创建者、类型、token hash、开始/结束时间、密码 hash、预览/下载权限、最大次数、权威计数、撤销时间和策略版本。

同一 Resource 可以拥有多个并存 Share；每个 Share 的 token、密码、可见性、策略版本、时间、撤销和权威计数均独立，创建、修改或撤销一个 Share 不得隐式修改其他 Share。

Resource 不得通过物理路径直接公开。`/upload`、`/image`、`/explorer`、`/video`、缩略图、原图、下载、HEAD、Range、条件请求和兼容旧 URL 必须进入同一授权服务。

### REQ-DOM-003 可见性正交建模 [P0]

不得同时把 `is_listed` 和 Share type 作为互相矛盾的可见性真相。首页发布必须绑定一个明确、有效且允许公开发现的 Share。密码、时间、撤销、允许预览和允许下载分别建模。

### REQ-DOM-004 默认拒绝 [P0]

未知角色、未知权限、未知 Share 类型、不可解析状态和未覆盖访问入口一律拒绝。前端隐藏、`noindex`、不可猜测 ID 和 feature flag 不能替代服务端授权。

## 3. 身份、会话和 Token

### REQ-AUTH-001 首次管理员初始化 [P0]

- 禁止固定默认密码。
- 首启初始化仅允许 loopback/控制台，或要求至少 256 bit 的一次性 CSPRNG bootstrap secret。
- 初始化状态必须原子持久化，完成后不可通过普通配置重新开启。
- 两个客户端并发初始化时只能有一个成功。

### REQ-AUTH-002 密码安全 [P0]

- 新密码和当前有效密码统一使用 Argon2id 保存，不得保存明文。bcrypt 仅允许识别迁移期历史 hash，验证成功后必须立即重哈希为当前 Argon2id 参数。
- 空用户名、空密码和缺失字段必须在服务器端拒绝。
- 支持参数升级后的登录重哈希。
- 修改密码和管理员重置后撤销该用户全部会话和 API Token。

M1 的 bcrypt 路径只验证安全核心中已存在的受控 hash 兼容能力，不读取或导入旧 `User` 账号；历史账号实际导入统一由 M2 的 REQ-MIG-002 处理。

### REQ-AUTH-003 会话生命周期 [P0]

- Session ID 使用安全随机数。
- Cookie 为 Host-only，并设置 `HttpOnly`、`Secure`、`SameSite=Lax` 或更严格策略。
- 登录、提权、降权和密码修改后轮换 Session。
- 默认和允许的最大空闲超时为 30 分钟，默认和允许的最大绝对超时为 24 小时；两者不得无限期。
- 空闲和绝对超时必须可分别通过启动配置调低；值必须为正且有限，空闲超时不得大于绝对超时，缺失时使用默认值，非法值必须阻止启动。
- 配置收紧必须单向缩短全部既有 Session 的持久化 idle/absolute deadline；后续放宽不得延长既有 deadline 或复活已休眠、到期、撤销的 Session。
- 普通登出立即撤销当前 Session；封禁、降权立即撤销该用户全部旧 Session 和 API Token；全局安全事件按事件范围撤销全部相关 Session 和 API Token。用户删除的凭据失效属于 M2 的 REQ-AUTH-006。
- 浏览器 Cookie 认证的状态变更接口必须校验 CSRF token，并校验 Origin/Sec-Fetch-Site。
- 登录和其他跳转目标只允许本站规范化路径，外部或协议相对目标一律拒绝。

### REQ-AUTH-004 API Token [P0]

- API Token 使用类型前缀、查询 ID 和至少 256 bit secret。
- 服务端只保存不可逆 hash/HMAC，原 Token 仅创建时显示一次。
- Token 绑定用户、名称、严格枚举 scope、有效期、撤销时间和最后使用时间。
- Token 只允许通过 `Authorization: Bearer`，禁止 query、Cookie 和表单降级。
- 未知 scope、错误 Token 类型、过期、撤销或用户被禁用时一律拒绝。
- 旧 `User.Token` 在 M1 安全核心切换时全部强制失效，不迁移为 v2 Token；同一版本删除旧读取路径。

### REQ-AUTH-005 Protected Share Grant [P0]

Share 密码只能通过 POST 提交。验证成功后签发短期、仅绑定该 Share、策略版本和允许动作的 grant。grant 不包含原密码，不能跨 Share、跨用户或跨域复用。改密、撤销、资源停用、到期和次数耗尽后立即失效。

### REQ-AUTH-006 用户删除生命周期 [P0]

- 用户删除在 M2 实施；删除开始时必须在同一事务中禁用账号、撤销全部 Session 和 API Token，并写入失败关闭的审计事件。
- 用户记录在其 Resource、Share、intake、配额和审计引用得到明确处置前不得物理删除；不得自动转移所有权，无法证明处置的对象保持 `quarantined/disabled`。
- 删除最后一个有效管理员必须拒绝；并发删除或降权后仍须至少保留一个有效管理员。

## 4. 文件和上传安全

### REQ-UPLOAD-001 统一上传流水线 [P0]

所有浏览器和 API 上传必须先通过已认证账号或有效 scoped API Token 的统一服务端授权；匿名/guest 上传在 v1 中不可通过配置、角色默认值、旧路由或兼容 API 开启。通过授权后必须执行：流式接收、请求与单文件硬限制、配额预留、服务端存储名、规范化相对路径、符号链接拒绝、扩展名/MIME/magic 检查、解析器资源限制、SHA-256、原子落盘、数据库提交和失败补偿。除缩略图专用限制外，每个内容解析器默认内存上限 256 MiB、CPU/墙钟时间上限 5 秒；未配置有限上限的解析器不得启用。

临时目录不可被 Web 服务。上传中断、磁盘满、数据库失败和进程崩溃不得留下不可解释的配额、DB 行或临时文件。

### REQ-UPLOAD-002 主动内容隔离 [P0]

M1 intake 必须主动拒绝 HTML、SVG、JavaScript、可执行脚本、已知主动 MIME 和不允许的 polyglot；拒绝后不得生成 staged blob、配额占用或可访问 URL。M1 不提供任何上传内容的 inline 读取或预览路由。

M2 引入内容读取边界时，不可信内容必须使用独立且不发送、接收或作用域覆盖认证 Cookie 的内容 Origin。Origin/Cookie 隔离未满足时不得 inline 提供主动内容；若策略允许下载，只能强制附件，并同时设置 `X-Content-Type-Options: nosniff`、严格 CSP、CORP 和受控 CORS。不得把这些控制降级为加分项。

### REQ-UPLOAD-003 资源消耗 [P0]

设置单文件、单请求、并发上传、临时目录、磁盘和 inode 水位。缩略图解码必须设置像素、CPU、内存和时间上限。超过限制返回稳定错误，不得损坏已有文件。

### REQ-UPLOAD-004 删除生命周期 [P0]

删除默认为软删除和 Share 立即撤销。物理清理由独立、幂等、可审计任务执行，先 dry-run，再隔离到 quarantine，默认保留 30 天恢复窗口。普通用户只能删除自己的 Resource；管理员操作也必须记录审计。

## 5. 分享、缓存和计数

### REQ-SHARE-001 Token [P0]

Share token 至少 192 bit 安全随机性，URL 中使用 secret，数据库只保存 hash。不得使用递增 ID 或短编码作为访问凭据。分享页设置 `Referrer-Policy: no-referrer`，不加载第三方资源，代理和错误追踪不得记录完整能力 URL。

### REQ-SHARE-002 时间、撤销和次数 [P0]

服务器在每次页面、缩略图、原图、下载、HEAD、Range 和条件请求时检查 `starts_at`、`expires_at`、`revoked_at`、密码 grant 和权威次数。所有时间按 UTC 保存；测试覆盖边界时刻和允许的时钟偏差。

### REQ-SHARE-003 权威计数 [P0]

最大浏览/下载次数使用同步原子计数器，检查与消费处于同一事务或条件更新中。分析统计不得参与授权。`max_downloads=1` 的 100 个并发请求最多一个获得许可。

下载次数在首次成功写出响应字节时消费；HEAD 和 304 不消费；同一受控下载会话的 Range 续传只消费一次；无法关联会话的独立 Range 请求按一次下载处理。首字节前失败或取消不消费；首字节写出后即使客户端取消也已消费。重试默认视为新下载，只有携带同一未过期受控下载会话的 Range 续传按一次处理。

### REQ-CACHE-001 缓存矩阵 [P0]

| 内容 | 默认策略 |
|---|---|
| 管理后台、认证 API | `Cache-Control: no-store` |
| Protected | `private, no-store` |
| Unlisted | `private, no-store` |
| Public 页面 | 短 TTL，授权后验证 |
| Public 不可变内容 | 内容哈希/版本化 URL 后可使用 `public, immutable` |
| 401/403/404/429 | 禁止共享缓存 |

所有 ETag、If-Modified-Since 和 304 处理必须在授权之后。缩略图缓存键包含资源 ID、内容 hash 和转换版本。撤销、改密、删除和替换触发版本变化或代理 purge。

“立即撤销”仅保证后续网络请求不能重新获取内容，不能收回用户已经下载的副本。

## 6. 权限、配额和限流

### REQ-PERM-001 命名权限 [P0]

至少支持 upload、read、update、delete、Share create/manage、homepage publish、API、statistics 和 user/system manage 的 own/any 维度。角色只作为默认权限集合，控制器不得散落角色整数判断。

### REQ-QUOTA-001 配额 [P0]

浏览器和 API 使用同一配额服务。并发上传必须原子预留空间，失败后幂等释放。`active`、`disabled`、软删除、quarantine、缩略图和物理清理前的 Resource 均计入账号配额；上传预留和临时文件在 intake 期间计入，成功后转换为 Resource 占用，失败清理完成后释放。管理员不得通过状态切换绕过配额。

### REQ-RATE-001 限频与带宽 [P0]

- 限频维度至少包括全站、路由、账号、API Token、Share、资源和客户端网络前缀。
- 仅信任显式配置的反向代理，禁止直接相信任意转发头。
- Redis key 使用固定长度标识并设置 TTL 和容量上限，避免攻击者制造高基数 DoS。
- Redis 不可用时，登录、密码和 Token 验证使用有界本地后备或失败关闭；公共下载保留全站最多 64 连接和聚合 128 MiB/s 上限。
- 请求频率、连接并发、上传体积、传输带宽和周期流量分别建模；默认单账号周期流量上限 1 TiB/日，可调小，不得配置为无限。
- 超限返回 429 和 `Retry-After`。

## 7. 统计、隐私和审计

### REQ-STAT-001 统计事件契约 [P0]

正式实现前冻结 GET/HEAD、200/206/304/4xx/5xx、Range、缓存命中、中断和重试的计数真值表。事件使用稳定 ID 幂等聚合，实际字节来自响应 writer 或受控代理日志，不以文件大小代替。

M2 导入的历史权威计数是统计事件聚合的冻结起点。事件写入、重试、乱序处理和后续重聚合必须以稳定事件 ID 幂等地保留该起点，不得重复增加、丢失或重置计数。

M5 经授权管理员的跨用户统计 `VIEW` 和 export 是两条独立正向验收路径，必须预置多个用户、多个 scope、scope 内外行和足以跨页的数据，并以冻结 expected row set 核对 VIEW 返回的完整 scoped rows、全部游标页无缺失/重复/越界以及 export 返回的同 scope 完整全量 rows、聚合值和实际字节。两条路径都只允许 exact `statistics:any`，并必须验证敏感字段脱敏、统计事件/聚合完整性及 exact `actor/permission/query/scope/result-count/export identity/outcome` self-audit；VIEW 的 export identity 为 closed `NONE`。audit write failure 必须使对应 access/export 失败关闭且不得产生 successful 200/download；仅取得 HTTP 200、非空摘要、第一页、empty/truncated/wrong-scope rows 或下载外壳不得通过。

### REQ-PRIV-001 数据最小化 [P0]

默认不记录 IP。确有防滥用需要时使用带轮换密钥的 HMAC 和必要的网段截断，并承认其仍是假名数据。Referer 只保留清洗后的来源类别，不保留 query、fragment 或能力 URL。User-Agent 仅保留粗粒度类别。

### REQ-AUDIT-001 审计日志 [P0]

认证、用户/权限、Token、上传、删除、Share、系统配置、备份、恢复和密钥轮换必须写结构化审计事件。至少包含 actor、认证方式、target、action、result、reason、request ID、来源、UTC 时间和 before/after 摘要。

审计日志采用追加写、独立权限或完整性链。关键破坏性操作在审计写入失败时失败关闭。审计日志自身的查看、导出和清理也写审计。v1.0 必须同时提供经授权管理员的跨用户审计 `VIEW` 和跨用户审计 export 两条独立能力；两者分别执行权限、范围、脱敏、完整性和审计校验，普通用户不得通过任一路径读取或导出其他用户事件。

M5 跨用户审计 `VIEW`/export 正向验收必须使用多个用户、多个 scope、scope 内外行、敏感字段和足以跨页的冻结 seed set。`VIEW` 必须逐页返回且合并后精确等于完整 scoped expected rows，无缺失、重复或越界；export 必须返回同一 scope 的完整全量行而非当前页或摘要。两条路径都必须证明脱敏、完整性链/校验值有效，并在任何 response body/header 或 download commit 前原子提交可核对的自身审计事件；对 UI/API 的 list、detail 和 export 分别注入 self-audit write failure 时必须返回稳定非 2xx、不得提交 response/download，也不得泄露 rows。仅断言 HTTP 200、下载成功或行数非零不得通过。

## 8. 数据库、迁移和恢复

### REQ-MIG-001 版本化迁移 [P0]

生产启动不得依赖无检查的 AutoMigrate。每个迁移包含版本、校验和、显式错误处理、迁移锁、dry-run、重入策略和恢复/forward-fix 说明，并在 SQLite 和 Oracle MySQL 8.4 LTS 执行相同语义的集成测试。

### REQ-MIG-002 历史数据默认隔离 [P0]

无法证明所有者或公开属性的历史资源默认 `quarantined/disabled`。只有有可审计证据并经过审核的 allowlist 才可生成 public/listed Share。未知记录不得默认公开或自动授予某个同名用户。

迁移 dry-run 不写数据库或文件，输出源记录、候选 owner、旧 URL、目标状态、重复、缺文件、孤儿和冲突。

历史账号只在 M2 通过显式账号导入 ledger 处理。旧明文密码、Session 和 `User.Token` 不得导入为有效凭据；导入账号默认 `reset_required`，角色、状态和 owner 映射逐条可审计。用户名冲突不得自动合并、提权或接管既有账号，无法确定的账号保持 disabled/quarantined。

必须提供 SQLite 到固定 digest Oracle MySQL 8.4 LTS 的真实跨引擎迁移路径，逐项对账 Resource、Share、owner、可见性、撤销状态、文件 hash、权威下载计数和审计引用。历史 `DownloadCounter` 在 M2 逐记录导入冻结权威计数模型，保留旧值或记录可审计的拒绝/修正处置；导入和跨引擎迁移的重复执行或中断重试必须幂等。任何缺失、重复、冲突或计数差异均失败关闭，不得以分别运行两套空库 schema 迁移替代数据转移证明。

所有依赖数据库原子性、唯一性、幂等性或并发锁的 P0 验收必须分别在 SQLite 和固定 digest Oracle MySQL 8.4 LTS 产生一份选定通过记录，并绑定数据库/容器身份。至少覆盖 bootstrap 唯一成功、密码/账号事件凭据撤销、Session deadline rebasing、关键业务写与审计失败的同事务回滚、完整上传 reserve/commit/interruption/crash/DB-FS 补偿、用户和 Resource/Image 删除/Share 撤销/GC/quarantine/审计/DB-FS 对账、Share 权威计数与历史迁移、API 幂等键唯一性及统计 stable-event 幂等聚合。

### REQ-BACKUP-001 一致备份和恢复 [P0]

- 目标 RPO 不超过 24 小时，目标 RTO 不超过 4 小时；生产部署可配置更严格目标。
- 备份数据库、文件、配置和必要密钥，并生成统一 manifest、schema 版本、文件清单和 SHA-256。
- 备份加密并与恢复密钥分离，至少保留一个异机副本。
- 恢复先进入隔离环境，校验 owner、可见性、撤销状态、历史 URL、文件 hash 和审计记录后才允许切流。
- 恢复旧备份后强制失效旧 Session，并核对备份点之后的 Token/Share 撤销和用户封禁，避免凭据复活。

任何 fresh-target recovery-only plan 只能从一个精确、current、trustworthy 的旧目标 `RETIRED_TOMBSTONE` 取得 reservation、开始/完成冷却并安装；reservation、Layer A、Layer B completion/installation 必须绑定同一 tombstone identity/version/bytes/hash 和完整 retirement chain，各事务逐字节保留该 tombstone。tombstone 缺失、变化、撤销、reclassification 或旧目标可能仍 serving 时，pending reservation/cooling/installation 失败关闭。计划安装本身不创建 target，不授予 authorization/claim/dispatch，也不产生任何外部 effect；只有之后独立的 direct CAS `FRESH_TARGET_REQUEST` 满足 current witnessed-effect 规则后才允许发生其严格 non-serving effect。该 target 只有处于 exact `FRESH_TARGET_NON_SERVING:CREATED_READBACK_VERIFIED` 时，才可由唯一一个 separately authorized/claimed `FORWARD_FIX` 以同一 action 下精确有序的 `STAGE`、`SERVE` 两个 phase-scoped one-use effect 尝试创建 serving state；每个 phase 都独立执行 static intent -> finalized phase permit -> witness-derived resolved plan -> current-Q proposal checkpoint -> atomic activation/state/mark/outbox -> detached receipt -> distinct current-Q activation checkpoint，且任一 phase 不得引用自身 later object。`STAGE` 只能在 target-enforced no-route/no-serve interlock 后安装 reviewed artifact/config/schema closure，其 target acceptance、每个 effect、target commit、phase outcome 和 distinct newer post-outcome readback 必须证明 exact staged bytes、tombstone、cooled plan、immutable identity、higher fence、interlock、active-selector nonintersection 和无 active `GLOBAL_SELECTOR`，并只可进入 `FRESH_TARGET_NON_SERVING:STAGED_READBACK_VERIFIED`，不得释放 claim/slot 或产生 traffic。只有该 exact stage evidence finalized 后，`SERVE` 才可形成绑定它的新 static intent；SERVE proposal creation、final activation、target/router acceptance、route effect/commit、outcome 和 distinct newer post-outcome readback 必须重验同一 chain/closure/fence/trust/selector/no-expansion 条件。SERVE 的 atomic CAS activation 可提交 checkpoint-gated `READY` authority 和 serve-only outbox，但 target/router 只有验证该 phase 的 detached receipt 与 distinct current-Q activation checkpoint 后才可原子 consume exact operation ID 并打开 exact route；post-serve evidence 缺失、stale、mismatch 或观察到 selector/global-selector 时必须记录 actual/unknown state并立即进入 higher-fence/observation，不得把 bare `READY` record、STAGE evidence 或 proposal checkpoint 当作 serving authority。

## 9. 性能、可靠性和可观测性

### REQ-PERF-001 最低验收环境 [P0]

最低 VPS 基线为 2 vCPU、2 GiB RAM 和 SSD。v1.0 候选至少验证：10 万 Resource 元数据、1 万 Share、10 个并发下载、2 个并发上传、1 GiB 单文件流式传输；应用峰值 RSS 不超过 512 MiB，首页 p95 不超过 500 ms，授权后的首字节 p95 不超过 1 s，错误率低于 1%。具体结果必须分别记录 SQLite 和 Oracle MySQL 8.4 LTS。

### REQ-OBS-001 可观测性 [P0]

区分 startup、liveness 和 readiness。提供低基数指标：请求率、错误率、延迟、活跃传输、实际字节、数据库池、Redis 错误、队列积压、磁盘/inode、备份年龄和清理结果。Token、IP、文件名和 Resource ID 不得作为高基数指标标签。

## 10. 供应链和发布

### REQ-API-001 API v2 与客户端兼容 [P0]

提供 `/api/v2` OpenAPI 合约、统一错误模型、游标分页和上传幂等语义。API v2 只接受严格 Bearer Token，并继承相同权限、配额、限频和审计服务。v1.0 至少完成 PicGo 或 ShareX 一条真实客户端兼容路径；旧 API 有明确弃用版本和截止测试，不得旁路 v2 安全边界。

### REQ-SUPPLY-001 可复现输入 [P0]

固定 Go 工具链、GitHub Actions 完整 commit SHA、Docker 基础镜像 digest 和关键系统包。正式 Linux 容器必须使用固定 digest 的最小 Debian 动态 runtime，保留并验证所需 ELF interpreter/动态库，不得使用 `scratch` 或以未验证静态链接替代该运行时边界。Docker 构建上下文排除 `.git`、审计资料、凭据和本地数据；checkout 不持久化发布凭据。

Oracle MySQL 8.4 LTS 连接必须从 operator-supplied 专用 CA 文件建立独立信任池，不得继承或回退到宿主/镜像的系统公共 CA。CA 缺失、不可读、为空、格式错误或服务端证书主机名/链验证失败时必须阻止启动。

专用 CA 由绝对路径环境变量 `GFP_MYSQL_CA_FILE` 指定，不打入镜像。Linux 生产路径必须位于 root/service-owned 且不可被其他用户替换的目录链中；文件必须为 root/service-owned、单链接、只读普通文件，并只包含一个或多个有效 CA `CERTIFICATE` PEM block。正式 Oracle MySQL 8.4 证据还必须用 `GFP_MYSQL_CONTAINER_ID` 将 DSN 地址绑定到固定 digest 的实际运行容器，并从空数据库证明首次迁移，不能只信任期望 digest 字符串。

当前树和全部可达历史执行脱敏 secret scan；硬编码凭据或形似真实凭据不得进入发布源码。对 Go、嵌入前端、图标/artwork、脚本、容器和 CI action 形成组件级 SBOM/许可证清单，任何 `NOASSERTION`、强 copyleft 或缺失 notice 均须替换或有批准的法律处置。所有正式产物构建入口必须要求非空、合法且绑定源码身份的版本输入，缺失时失败关闭。

`cmd/buildartifact` 及调用它的受控 Docker/CI wrapper 是正式 buildartifact 边界。裸 `go build` 只允许用于本地编译、测试和静态分析信号；其输出没有合格的版本/源码绑定，不得打包、提升、签名、发布或作为正式产物门禁证据。

### REQ-SUPPLY-002 发布证据 [P0]

本条是 `RELEASE_EVIDENCE_CLOSURE_V1` 的唯一权威语义 schema；计划、README、policy、Gate、template、provider native encoding 或尚未绑定的 machine schema 只能引用它，不得定义兼容变体。解析器必须先拒绝 duplicate member name 和任何非 strict I-JSON 输入，再按下述 closed grammar 校验，最后且仅最后按 RFC 8785 canonicalize。所有 object 都只允许所列 required member，禁止 null、未知 member、alias 和 implicit default。`Str` 是非空 I-JSON string；`Bytes` 是任意 exact bytes 的 RFC 4648 unpadded base64url string（空 bytes 为 `""`），`NBytes` 是 decode 后至少一 byte 的 `Bytes`；decoder 必须拒绝 padding、nonzero unused pad bits 以及 decode 后按本规则 re-encode 不等于原字符串的表示；`H64` 是 lowercase 64-hex SHA-256；`UInt` 是 `0..9007199254740991` 的 JSON integer；`GitObject` 恰为 `{"algorithm":"sha1|sha256","hex":lowercase-hex}`，其中 `sha1` 必须 40 hex、`sha256` 必须 64 hex。`MediaType` 只接受 ASCII RFC 9110 type/subtype，type 与 subtype 必须是 nonempty lowercase token；parameter、whitespace、uppercase、quoted-string、obs-text、CR/LF 和 parse 后 reserialize 不等于原字符串的表示全部拒绝。identity、path、locator、command argument、raw output、proof 和 key 如需保留任意字节必须使用 `Bytes` 或 `NBytes`，不得经 Unicode、大小写或路径 normalization。

每个 array 在 grammar 中恰声明一种模式：`SET_JCS<T>` 表示 duplicate-free set，按完整 element 的 RFC 8785 bytes 严格升序；`ORDERED<T>` 表示顺序具有语义，producer 顺序由 RFC 8785 原样保留且 verifier 永不排序。`roles` 是 `SET_JCS<RoleEntry>`，并额外要求按 exact `role` ASCII 升序；所有 leaf、relationship、component、material、manifest、layer、environment、key、profile、tamper 和 anchor 集合均为 `SET_JCS`；所有 `argv` 均为 `ORDERED<Bytes>`。没有 universal array sorting 规则。

下列 pseudo-schema 是 closed grammar；`+` 表示至少一个，`exactly(n)` 表示精确基数。所有直接或嵌套定义的 `leaf_id` 在九个 root 全局唯一；每个 relationship endpoint 必须存在且 role/id 相等。每条 relationship 只可出现在等于其 `from_role` 的 root 的 `relationships` set 中且全 closure 精确出现一次。每个 `ByteSource` 必须等于 verifier administrator 对该 namespace 已预先 pin 的 immutable resolver profile；verifier 使用该 exact profile、namespace、object identity 和 locator 独立取得唯一 bytes，且必须重算 size/SHA-256。`Blob` 和 `Artifact` 不接受 working-directory-relative、mutable、candidate-selected、digest-only 或不可重放 locator；`ARTIFACT_BYTES` 精确定义为按其 `byte_source` 解析并通过 size/hash 校验的 bytes。不存在仅有摘要而不可取得 bytes 的 leaf。

```text
RELEASE_EVIDENCE_CLOSURE_V1 = {
  schema: "RELEASE_EVIDENCE_CLOSURE_V1",
  project: { immutable_id: Bytes },
  candidate: { id: Bytes, commit: GitObject, tree: GitObject },
  tag: { bytes: Bytes },
  roles: SET_JCS<RoleEntry> exactly(9)
}

Role = "CHECKSUMS_V1" | "DISTINCT_EXISTENCE_ANCHORS_V1" |
       "EXACT_CANDIDATE_GOVULNCHECK_V1" | "EXACT_RELEASED_CONTAINER_SCAN_V1" |
       "LICENSES_NOTICES_SOURCE_AVAILABILITY_V1" | "PROVENANCE_V1" |
       "PUBLIC_VERIFICATION_MATERIAL_V1" | "SBOM_V1" | "SIGNATURES_V1"
RoleEntry = { role: Role, root: RootForExactlyThatRole }

ByteSource = { resolver_profile_id: NBytes, resolver_profile_sha256: H64,
  namespace_id: NBytes, immutable_object_id: NBytes, locator_bytes: NBytes }
Blob = { leaf_id: Bytes, byte_source: ByteSource, media_type: MediaType,
         size: UInt, sha256: H64 }
Artifact = { leaf_id: Bytes,
  obligation_class: "PRODUCT"|"EVIDENCE",
  kind: "BINARY"|"OCI_INDEX"|"OCI_MANIFEST"|"OCI_LAYER"|"PRODUCT_ATTACHMENT"|"EVIDENCE_FILE",
  subject_bytes: Bytes, byte_source: ByteSource, media_type: MediaType, size: UInt, sha256: H64 }
Executable = { name: Str, version: Str, binary: Blob }
Env = { name_bytes: Bytes, value_bytes: Bytes }
ComponentIdentity = { component_id: Bytes,
  kind: "GO_MODULE"|"EMBEDDED_FRONTEND"|"ARTWORK"|"SCRIPT"|"CONTAINER"|"BASE_SYSTEM_PACKAGE"|"CI_ACTION",
  identity_bytes: Bytes, version_bytes: Bytes }
ManifestArtifact = { artifact_leaf_id: Bytes, obligation_class: "PRODUCT"|"EVIDENCE",
  kind: "BINARY"|"OCI_INDEX"|"OCI_MANIFEST"|"OCI_LAYER"|"PRODUCT_ATTACHMENT"|"EVIDENCE_FILE",
  subject_bytes: Bytes, byte_source: ByteSource, media_type: MediaType, size: UInt, sha256: H64 }
ReleaseOutputManifestPayload = { schema: "RELEASE_OUTPUT_MANIFEST_PAYLOAD_V1",
  candidate_id: Bytes, commit: GitObject, tree: GitObject,
  build_wrapper: Executable, argv: ORDERED<Bytes> +, environment: SET_JCS<Env>,
  artifacts: SET_JCS<ManifestArtifact> +, components: SET_JCS<ComponentIdentity> +,
  exit_code: 0, result: "COMPLETE" }
ReleaseOutputManifest = { leaf_id: Bytes, candidate_id: Bytes, commit: GitObject, tree: GitObject,
  build_wrapper: Executable, argv: ORDERED<Bytes> +, environment: SET_JCS<Env>,
  raw_output: Blob, artifacts: SET_JCS<ManifestArtifact> +,
  components: SET_JCS<ComponentIdentity> +, exit_code: 0, result: "COMPLETE" }
Relation =
  { kind: "SBOM_FOR", from_role: "SBOM_V1", from_leaf_id: Bytes,
    to_role: "CHECKSUMS_V1", to_leaf_id: Bytes }
  | { kind: "LEGAL_FOR", from_role: "LICENSES_NOTICES_SOURCE_AVAILABILITY_V1",
      from_leaf_id: Bytes, to_role: "CHECKSUMS_V1", to_leaf_id: Bytes }
  | { kind: "SIGNATURE_OF", from_role: "SIGNATURES_V1", from_leaf_id: Bytes,
      to_role: "CHECKSUMS_V1", to_leaf_id: Bytes }
  | { kind: "PROVENANCE_FOR", from_role: "PROVENANCE_V1", from_leaf_id: Bytes,
      to_role: "CHECKSUMS_V1", to_leaf_id: Bytes }
  | { kind: "ANCHOR_FOR_SIGNATURE", from_role: "DISTINCT_EXISTENCE_ANCHORS_V1",
      from_leaf_id: Bytes, to_role: "SIGNATURES_V1", to_leaf_id: Bytes }
  | { kind: "ANCHOR_FOR_PROVENANCE", from_role: "DISTINCT_EXISTENCE_ANCHORS_V1",
      from_leaf_id: Bytes, to_role: "PROVENANCE_V1", to_leaf_id: Bytes }
  | { kind: "KEY_VERIFIES", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "SIGNATURES_V1"|"PROVENANCE_V1", to_leaf_id: Bytes }
  | { kind: "PROFILE_VERIFIES", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "CHECKSUMS_V1", to_leaf_id: Bytes }
  | { kind: "PROFILE_USES_SIGNATURE", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "SIGNATURES_V1", to_leaf_id: Bytes }
  | { kind: "PROFILE_USES_PROVENANCE", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "PROVENANCE_V1", to_leaf_id: Bytes }
  | { kind: "PROFILE_USES_KEY", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "PUBLIC_VERIFICATION_MATERIAL_V1", to_leaf_id: Bytes }
  | { kind: "PROFILE_USES_VERIFIER", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "PUBLIC_VERIFICATION_MATERIAL_V1", to_leaf_id: Bytes }
  | { kind: "PROFILE_USES_ANCHOR", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "DISTINCT_EXISTENCE_ANCHORS_V1", to_leaf_id: Bytes }
  | { kind: "TAMPER_CASE_FOR_PROFILE", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "PUBLIC_VERIFICATION_MATERIAL_V1", to_leaf_id: Bytes }
  | { kind: "TAMPER_MUTATES_ARTIFACT", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "CHECKSUMS_V1", to_leaf_id: Bytes }
  | { kind: "TAMPER_MUTATES_SIGNATURE", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "SIGNATURES_V1", to_leaf_id: Bytes }
  | { kind: "TAMPER_MUTATES_KEY", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "PUBLIC_VERIFICATION_MATERIAL_V1", to_leaf_id: Bytes }
  | { kind: "TAMPER_MUTATES_PROVENANCE", from_role: "PUBLIC_VERIFICATION_MATERIAL_V1",
      from_leaf_id: Bytes, to_role: "PROVENANCE_V1", to_leaf_id: Bytes }
  | { kind: "MATERIAL_OF", from_role: "PROVENANCE_V1", from_leaf_id: Bytes,
      to_role: "PROVENANCE_V1", to_leaf_id: Bytes }
  | { kind: "SCAN_OF", from_role: "EXACT_RELEASED_CONTAINER_SCAN_V1",
      from_leaf_id: Bytes, to_role: "CHECKSUMS_V1", to_leaf_id: Bytes }
  | { kind: "PLATFORM_MEMBER_OF", from_role: "EXACT_RELEASED_CONTAINER_SCAN_V1",
      from_leaf_id: Bytes, to_role: "EXACT_RELEASED_CONTAINER_SCAN_V1", to_leaf_id: Bytes }
  | { kind: "MANIFEST_MEMBER_OF", from_role: "CHECKSUMS_V1", from_leaf_id: Bytes,
      to_role: "EXACT_RELEASED_CONTAINER_SCAN_V1", to_leaf_id: Bytes }
  | { kind: "LAYER_MEMBER_OF", from_role: "CHECKSUMS_V1", from_leaf_id: Bytes,
      to_role: "EXACT_RELEASED_CONTAINER_SCAN_V1", to_leaf_id: Bytes }

EvidenceFileBinding = { artifact_leaf_id: Bytes, blob_leaf_id: Bytes }
CHECKSUMS_V1.root = { release_output_manifest: ReleaseOutputManifest, artifacts: SET_JCS<Artifact> +,
  evidence_files: SET_JCS<EvidenceFileBinding> +,
  relationships: SET_JCS<Relation> }

ComponentExtraction = { source_sha256: H64, decoder_profile_sha256: H64,
  decoder: Executable, argv: ORDERED<Bytes> +, environment: SET_JCS<Env>,
  raw_output: Blob, exit_code: 0, result: "EXACT",
  components: SET_JCS<ComponentIdentity> + }
SbomLeaf = { leaf_id: Bytes,
  coverage: "GO"|"EMBEDDED_FRONTEND"|"ARTWORK"|"SCRIPT"|"CONTAINER"|"BASE_SYSTEM_PACKAGE"|"CI_BUILD",
  format: "SPDX_JSON"|"CYCLONEDX_JSON", document: Blob, subject_artifact_id: Bytes,
  extraction: ComponentExtraction }
SBOM_V1.root = { documents: SET_JCS<SbomLeaf> +, relationships: SET_JCS<Relation> + }

Component = { leaf_id: Bytes, identity: ComponentIdentity }
LegalLeaf = { leaf_id: Bytes,
  kind: "LICENSE_TEXT"|"THIRD_PARTY_NOTICE"|"ATTRIBUTION"|"SOURCE_ARCHIVE"|"SOURCE_OFFER"|"SOURCE_LOCATION",
  component_id: Bytes, subject_artifact_id: Bytes, license_expression: Str, document: Blob }
LICENSES_NOTICES_SOURCE_AVAILABILITY_V1.root = {
  component_inventory: SET_JCS<Component> +, records: SET_JCS<LegalLeaf> +,
  relationships: SET_JCS<Relation> + }

SignatureLeaf = { leaf_id: Bytes, subject_artifact_id: Bytes, subject_sha256: H64,
  object_type: Str, purpose: Str, domain: Str, signer_identity: Bytes,
  key_id: Str, trust_record_sha256: H64, finalized_body: Blob,
  signature_bytes: Blob, canonical_preimage: Blob }
SIGNATURES_V1.root = { signatures: SET_JCS<SignatureLeaf> +, relationships: SET_JCS<Relation> + }

Material = { leaf_id: Bytes, material_id: Bytes, kind: "SOURCE"|"BUILD_INPUT"|"TOOL"|"BASE_IMAGE"|"CI_ACTION",
  identity_bytes: Bytes, content: Blob, sha256: H64 }
ProvenanceLeaf = { leaf_id: Bytes, subject_artifact_id: Bytes, subject_sha256: H64,
  predicate_type: Str, purpose: Str, domain: Str, builder_identity: Bytes,
  issuer_identity: Bytes, key_id: Str, trust_record_sha256: H64,
  source_commit: GitObject, source_tree: GitObject, materials: SET_JCS<Material> +,
  component_extraction: ComponentExtraction,
  finalized_body: Blob, signature_bytes: Blob, canonical_preimage: Blob }
PROVENANCE_V1.root = { attestations: SET_JCS<ProvenanceLeaf> +,
  relationships: SET_JCS<Relation> + }

AnchorLeaf = { leaf_id: Bytes, anchor_kind: "RFC3161"|"TRANSPARENCY_LOG"|"CONTROLLED_STORAGE",
  subject_kind: "ARTIFACT_SIGNATURE"|"PROVENANCE_ATTESTATION", subject_leaf_id: Bytes,
  subject_bytes: Blob, subject_sha256: H64, trust_record_sha256: H64,
  authority_identity: Bytes, authority_expiry_utc_ms: UInt, existence_earliest_utc_ms: UInt,
  existence_latest_utc_ms: UInt, token_or_entry: Blob, inclusion_proof: Blob, checkpoint: Blob,
  verification_transcript: Blob }
DISTINCT_EXISTENCE_ANCHORS_V1.root = { anchors: SET_JCS<AnchorLeaf> +,
  relationships: SET_JCS<Relation> + }

PublicKeyLeaf = { leaf_id: Bytes, key_id: Str, format: Str, key_bytes: Blob }
VerifierLeaf = { leaf_id: Bytes, executable: Executable }
FixtureBinding =
  { binding_id: Bytes, source_role: "CHECKSUMS_V1", source_leaf_id: Bytes,
    source_field: "ARTIFACT_BYTES", fixture_offset: UInt, length: UInt, source_sha256: H64 }
  | { binding_id: Bytes, source_role: "SIGNATURES_V1", source_leaf_id: Bytes,
      source_field: "SIGNATURE_BYTES", fixture_offset: UInt, length: UInt, source_sha256: H64 }
  | { binding_id: Bytes, source_role: "PUBLIC_VERIFICATION_MATERIAL_V1", source_leaf_id: Bytes,
      source_field: "ARTIFACT_SIGNATURE_KEY_BYTES", fixture_offset: UInt, length: UInt, source_sha256: H64 }
  | { binding_id: Bytes, source_role: "PROVENANCE_V1", source_leaf_id: Bytes,
      source_field: "FINALIZED_BODY", fixture_offset: UInt, length: UInt, source_sha256: H64 }
  | { binding_id: Bytes, source_role: "PUBLIC_VERIFICATION_MATERIAL_V1", source_leaf_id: Bytes,
      source_field: "PROVENANCE_KEY_BYTES", fixture_offset: UInt, length: UInt, source_sha256: H64 }
VerificationFixture = { blob: Blob, bindings: SET_JCS<FixtureBinding> exactly(5) }
VerificationProfile = { leaf_id: Bytes, subject_artifact_id: Bytes, signature_leaf_id: Bytes,
  provenance_leaf_id: Bytes, signature_key_leaf_id: Bytes, provenance_key_leaf_id: Bytes,
  verifier_leaf_id: Bytes,
  anchor_leaf_ids: SET_JCS<Bytes> +, argv: ORDERED<Bytes> +, environment: SET_JCS<Env>,
  fixture: VerificationFixture, transcript: Blob, exit_code: 0, result: "ACCEPTED" }
Mutation =
  { tamper: "ARTIFACT", fixture_binding_id: Bytes, source_role: "CHECKSUMS_V1", source_leaf_id: Bytes,
    source_field: "ARTIFACT_BYTES", binding_offset: UInt,
    removed_bytes: Bytes, inserted_bytes: Bytes }
  | { tamper: "SIGNATURE", fixture_binding_id: Bytes, source_role: "SIGNATURES_V1", source_leaf_id: Bytes,
      source_field: "SIGNATURE_BYTES", binding_offset: UInt,
      removed_bytes: Bytes, inserted_bytes: Bytes }
  | { tamper: "ARTIFACT_SIGNATURE_KEY", fixture_binding_id: Bytes,
      source_role: "PUBLIC_VERIFICATION_MATERIAL_V1", source_leaf_id: Bytes,
      source_field: "ARTIFACT_SIGNATURE_KEY_BYTES", binding_offset: UInt,
      removed_bytes: Bytes, inserted_bytes: Bytes }
  | { tamper: "PROVENANCE", fixture_binding_id: Bytes, source_role: "PROVENANCE_V1", source_leaf_id: Bytes,
      source_field: "FINALIZED_BODY", binding_offset: UInt,
      removed_bytes: Bytes, inserted_bytes: Bytes }
  | { tamper: "PROVENANCE_KEY", fixture_binding_id: Bytes,
      source_role: "PUBLIC_VERIFICATION_MATERIAL_V1", source_leaf_id: Bytes,
      source_field: "PROVENANCE_KEY_BYTES", binding_offset: UInt,
      removed_bytes: Bytes, inserted_bytes: Bytes }
  | { tamper: "COMMAND_ARGV", argv_index: UInt,
      original_argument: Bytes, replacement_argument: Bytes }
TamperCase = { leaf_id: Bytes, profile_leaf_id: Bytes, baseline_fixture_sha256: H64,
  mutation: Mutation, fixture: Blob, argv: ORDERED<Bytes> +, environment: SET_JCS<Env>,
  transcript: Blob, exit_code: UInt, result: "REJECTED" }
PUBLIC_VERIFICATION_MATERIAL_V1.root = { keys: SET_JCS<PublicKeyLeaf> +,
  verifiers: SET_JCS<VerifierLeaf> +, profiles: SET_JCS<VerificationProfile> +,
  tamper_cases: SET_JCS<TamperCase> +, relationships: SET_JCS<Relation> + }

Module = { module_id: Bytes, path_bytes: Bytes, version_bytes: Bytes, sum_bytes: Bytes }
ModuleEdge = { from_module_id: Bytes, to_module_id: Bytes }
Package = { package_id: Bytes, import_path_bytes: Bytes, module_id: Bytes }
PackageEdge = { from_package_id: Bytes, to_package_id: Bytes }
ScanResult = { argv: ORDERED<Bytes> +, environment: SET_JCS<Env>, raw_output: Blob,
  exit_code: 0, policy_result: "PASS", critical_count: 0, exploitable_high_count: 0 }
EXACT_CANDIDATE_GOVULNCHECK_V1.root = { leaf_id: Bytes, candidate_id: Bytes,
  commit: GitObject, tree: GitObject, go_mod: Blob, go_sum: Blob,
  modules: SET_JCS<Module> +, root_module_ids: SET_JCS<Bytes> +,
  module_graph: SET_JCS<ModuleEdge>, packages: SET_JCS<Package> +,
  root_package_ids: SET_JCS<Bytes> +, package_graph: SET_JCS<PackageEdge>, go_toolchain: Executable,
  scanner: Executable, advisory_snapshot_identity: Bytes, advisory_snapshot: Blob,
  result: ScanResult, relationships: SET_JCS<Relation> }

ArtifactRef = { artifact_leaf_id: Bytes, sha256: H64 }
Platform = { os_bytes: Bytes, architecture_bytes: Bytes, variant_bytes: Bytes,
  os_version_bytes: Bytes, features: SET_JCS<Bytes> }
PlatformManifestScan = { leaf_id: Bytes, platform: Platform, manifest: ArtifactRef,
  layers: SET_JCS<ArtifactRef> +, result: ScanResult }
IndexScan = { leaf_id: Bytes, index: ArtifactRef,
  platform_manifests: SET_JCS<PlatformManifestScan> +, result: ScanResult }
EXACT_RELEASED_CONTAINER_SCAN_V1.root = { indexes: SET_JCS<IndexScan> +, scanner: Executable,
  vulnerability_snapshot_identity: Bytes, vulnerability_snapshot: Blob,
  relationships: SET_JCS<Relation> + }
```

额外 cardinality/integrity 规则也是 grammar 的一部分：`roles` 的 role set 必须精确等于九值全集。构造顺序只能是 product bytes -> 所有有限 evidence `Blob` bytes -> `ReleaseOutputManifestPayload` -> 其 `raw_output` descriptor -> canonical closure。payload 可列出已经 finalized 的 signature、provenance、anchor、key、verifier、fixture、tamper、transcript、scan 和 legal evidence file；它禁止的仅是自己的 bytes/descriptor/hash、enclosing `ReleaseOutputManifest` 和 canonical closure bytes/hash。任何先行 product/evidence bytes 均不得依赖或包含 manifest payload 或 canonical-closure bytes/hash。verifier 必须从 raw bytes 严格 decode并要求 decoded candidate/commit/tree/wrapper/argv/environment/artifact/component/result fields 与 `ReleaseOutputManifest` typed projection byte-equal；`ReleaseOutputManifest.candidate_id/commit/tree` 又必须分别 byte-equal 于顶层 `candidate.id/commit/tree`，且顶层 commit 必须真实解析到该 exact tree；producer/candidate 提供的 projection 不构成 denominator。decoded artifact set 必须覆盖全部拟发布 binary、OCI index/manifest/layer、product attachment 和将随 Release 公开的 evidence file，并与 `CHECKSUMS_V1.artifacts` 双向相等；每个 `ManifestArtifact.artifact_leaf_id` 精确解析到一个 `Artifact.leaf_id` 且其余字段 byte-equal。`obligation_class=PRODUCT` 只允许前五种 product kind，`EVIDENCE` 只允许 `EVIDENCE_FILE`；这两个集合不重叠。formal product universe 精确等于全部 `PRODUCT` entries；formal evidence universe 精确等于全部 `EVIDENCE` entries。除 `release_output_manifest.raw_output` 外，九 roots 中每个直接或嵌套 `Blob` 精确由一个 `EvidenceFileBinding.blob_leaf_id` 引用；每个 binding 精确解析到一个 `EVIDENCE/EVIDENCE_FILE` Artifact，该 Artifact 的 `subject_bytes` 必须 byte-equal 于 Blob `leaf_id`，且 `byte_source`/media-type/size/hash 与 Blob byte-equal；每个 evidence Artifact 也精确被一个 binding 引用。evidence entries 是有限 terminal publication files，不因其内容引用 checksum、signature、provenance、key、verifier、fixture、transcript 或 manifest 而递归产生新 artifact。manifest raw payload 与 canonical closure bytes 是仅有的两个 non-recursive control surfaces：前者由 `release_output_manifest.raw_output` 精确固定，后者由顶层 canonical bytes 固定，二者均不得自列或被要求签自己。Layer D provider publication plan 必须将 formal product artifacts、formal evidence artifacts、manifest raw payload 和 canonical closure 逐项映射到 provider physical surfaces，禁止其他 attachment/object/package/registry/CDN/cache surface；该 post-closure plan 不属于 closure 且不能反向写入它。七个 SBOM coverage 枚举值各至少一 leaf；每个 product artifact 精确关联至少一个 SBOM（适用 coverage）、signature 和 provenance，并精确有一个 successful `VerificationProfile`；evidence artifacts 由 closure 自身 hash/binding 和 provider-surface equality 验证，不要求再签自己或产生递归 profile。

`ReleaseOutputManifest.components`、每个 `SbomLeaf.extraction.components` 和每个 `ProvenanceLeaf.component_extraction.components` 使用同一个 closed `ComponentIdentity`。verifier administrator 按 exact SBOM `format` 或 provenance `predicate_type` 预先 pin 唯一 decoder profile/hash；每个 `ComponentExtraction` 必须使用该 profile，`source_sha256` 分别等于 document 或 finalized-body SHA-256，并保存 decoder binary、ordered argv、environment、raw output 和 exit-zero `EXACT` result。verifier 从 source bytes 重跑并要求 byte-identical extraction；candidate-selected decoder、free-text/native ID assertion 或 typed projection alone 不成立。所有 SBOM components 的 union、所有 provenance components 的 union 和 manifest components 三者必须 nonempty 且双向相等；`LICENSES_NOTICES_SOURCE_AVAILABILITY_V1.component_inventory[*].identity` 必须与该 set 双向 byte-equal。每个 component 精确解析到完整 legal/source obligations。`component_id` 是 build wrapper 对 RFC 8785 canonical `ComponentIdentity` 中除 `component_id` 外三字段加 administrator-pinned domain separator 单次 SHA-256 的 raw 32-byte `Bytes`；verifier 独立重算，任意 carried ID、double hash、native package ID 或同 ID 不同 body 均失败。

每个 typed relationship 的 role pair、方向和 endpoint type 必须匹配其 discriminated variant。每个 `subject_artifact_id`、`subject_leaf_id`、`signature_leaf_id`、`provenance_leaf_id`、`signature_key_leaf_id`、`provenance_key_leaf_id`、`verifier_leaf_id`、`anchor_leaf_ids`、`TamperCase.profile_leaf_id`、非 argv mutation `source_leaf_id`、material `leaf_id`、`ArtifactRef` 和 scan membership scalar 都必须解析到唯一 exact object，并与精确一条对应 relationship 的 endpoints 相等；`component_id` 和 `material_id` 分别必须解析到唯一 exact component/material body且与引用 body 的 scalar byte-equal。profile 的两个 key leaf 必须 distinct，artifact-signature key/provenance key 分别与 selected signature/provenance 的 exact `key_id` 相等且各自具有对应 `KEY_VERIFIES` relation。`ArtifactRef` 对 index 使用 `SCAN_OF`，对 manifest 使用 `MANIFEST_MEMBER_OF`，对 layer 使用 `LAYER_MEMBER_OF`；platform scan 使用 `PLATFORM_MEMBER_OF`。不存在仅靠 endpoint 存在而接受任意关联的规则。`EXACT_CANDIDATE_GOVULNCHECK_V1` 没有合法 outgoing cross-role relation variant，所以其 required `relationships` 必须是精确空 `SET_JCS`；这不是 optional field，任何 member 均失败。每个 signature/provenance finalized body 与 canonical preimage 必须按 administrator-pinned purpose schema 严格 decode，并要求其 candidate/source、subject、digest、type/predicate、purpose、identity、key 和 trust-record typed projection 与 leaf byte-equal；`SignatureLeaf.subject_sha256` 和 `ProvenanceLeaf.subject_sha256` 必须分别等于其 referenced product Artifact `sha256`。每个 signature 和每个 provenance leaf 精确关联一个不同的 anchor；`AnchorLeaf.subject_bytes` 必须 byte-equal 于 policy-defined exact existence-subject canonical bytes且 `subject_sha256=subject_bytes.sha256`。所有 `AnchorLeaf.leaf_id`、`token_or_entry.sha256` 和 subject tuple 两两 distinct，且 `existence_earliest_utc_ms <= existence_latest_utc_ms < authority_expiry_utc_ms` 并满足全部适用 signer/certificate/trust-record/time-authority validity bounds。

每个 product artifact 的唯一 known-good profile 必须对该 artifact、selected signature/provenance、各自 anchor、两个 distinct public keys、pinned verifier、fixture、environment 和 exact ordered argv 完整验证并以 `exit_code=0/result=ACCEPTED` 结束。`VerificationFixture.bindings` 必须精确覆盖 ARTIFACT、SIGNATURE、ARTIFACT_SIGNATURE_KEY、PROVENANCE 和 PROVENANCE_KEY 五个 source tuple 各一次，每个 binding 的 `source_sha256` 等于所指 source field bytes，`fixture_offset+length` 不溢出，且 baseline fixture 对应 range 与 source bytes byte-equal；五个 fixture ranges 不重叠。每个 profile 恰有六个 `TamperCase`，其 `Mutation.tamper` 精确覆盖 `ARTIFACT|SIGNATURE|ARTIFACT_SIGNATURE_KEY|COMMAND_ARGV|PROVENANCE|PROVENANCE_KEY` 各一次。非 argv mutation 的 source role/leaf/field/`fixture_binding_id` 必须解析到该 profile 对应 binding，`binding_offset+len(removed_bytes)` 在 binding 内，baseline fixture 的绝对 offset 为 `binding.fixture_offset+binding_offset` 且该处 bytes 等于 `removed_bytes`。每个 case 的 `baseline_fixture_sha256` 必须等于 `profile.fixture.blob.sha256`，tampered fixture/argv 必须能由 baseline 输入只应用所记录的一个 byte-range 或一个 argv-index mutation 确定性重建，所有非目标 bytes、environment、verifier、anchors 和输入 identities 必须逐字节不变，且 `original_argument` 必须等于 baseline 对应值、replacement 必须不同、`exit_code>0/result=REJECTED`。六个 mutation/fixture/case 互不复用；在目标验证之前因 malformed archive、missing file、启动失败或无关输入变化而失败不能满足 tamper case。known-good 与 tampered `argv` 均按 `ORDERED` 保留，绝不排序。

每个 `SET_JCS` 除完整 element bytes 不重复外，还必须拒绝 logical-key collision：`Env.name_bytes`、所有 `leaf_id`、`component_id`、`material_id`、`PublicKeyLeaf.key_id`、module/package ID、module path/version、package import path、完整 platform tuple、artifact key `(obligation_class,kind,subject_bytes)` 和同类 schema-defined identity key 均不得以不同 body 重复；冲突不是两个合法 set member。

`EXACT_CANDIDATE_GOVULNCHECK_V1` 的 candidate/commit/tree 必须等于顶层值，`go.mod`、`go.sum`、完整 module/package set 与 graph、Go/scanner binary、不可变 advisory snapshot object 的 identity/bytes/hash、exact `argv`/environment/raw output/exit/result 均不可省略。`module_id`/`package_id` 分别由 administrator-pinned domain separator 加对应 identity fields 的 RFC 8785 bytes 单次 SHA-256 派生为 raw 32-byte `Bytes`；每个 provenance `material_id` 同样由独立 pinned domain separator 加 `(kind,identity_bytes,content.sha256)` 的 RFC 8785 bytes单次派生，且 `Material.sha256=Material.content.sha256`；verifier 独立重算。每个 root ID 和 edge endpoint 必须解析到唯一 node；每个 node 必须从至少一个 root 可达，禁止 dangling edge、重复 edge、不可达 node 或用 raw output 文本替代 graph。`Package.module_id` 必须解析到 module set。`Platform` 五字段是唯一 platform identity，空 variant/version/features 仍须显式保留；Tier 1 expected platform set 来自 administrator-pinned release policy，不由 candidate 或 index 自报。`EXACT_RELEASED_CONTAINER_SCAN_V1.indexes` 必须与 `CHECKSUMS_V1` 中实际拟发布的全部 exact OCI index set 双向相等；每个 index scan 必须绑定其 policy-pinned 全部 Tier 1 platform manifest 和完整 layer set，并为 index 及每个 platform manifest 保存独立 exact `ScanResult`，所有 `ArtifactRef` 必须与 central artifact bytes/hash 一致。scanner、不可变 vulnerability snapshot identity/bytes/hash 和每次 exact execution result 均不可省略；只扫描 Dockerfile、tag、不同 digest、重建/预期镜像、mutable channel、`latest`、抓取时间或没有 snapshot bytes hash 的数据库均失败。Critical 和可利用 High 必须为零且不可豁免；仅证明当前不可达的 High/Medium 可按治理台账的 VEX、负责人、补偿措施和到期日规则临时例外。任何缺失、额外、重复、占位、`expected/planned`、不可取得、hash/size/subject/relationship 不一致或 schema catalog 尚为 `NOT_BOUND_BLOCKING` 均使 closure 非 `PROVEN_PASS`；本段不是 machine-schema binding，catalog 在另行绑定前继续阻断。

发布证据阶段必须无环。Prepush `G-RELEASE-EVIDENCE` 只验证已经生成且逐字节可读的 actual proposed `RELEASE_EVIDENCE_CLOSURE_V1`、其 actual artifact/image/attachment 和全部 root/leaf，不得依赖 postpush 或真实 publication 结果；postpush `G-CI-POSTPUSH` 从实际 CI 输出重建 closure，并要求与已接受 prepush closure 的 RFC 8785 bytes、SHA-256 和 exact root/leaf set 完全相等。`G-RELEASE-PROMOTE` 只在 provider emulator/隔离 sandbox 中无副作用演练 `authorization`、`claim`、final atomic activation/logical transfer、provider completion、independent observation 五个 effect/proof boundary及后续 CAS outcome/map convergence；claim 与 final activation 之间还必须独立演练 inert proposal creation 的 current-state admission 和相邻边界 substitution/race，不创建真实 tag/Release。真实 `PUBLIC_RELEASE` 的 request/completion/observation/outcome 全部是 `M7_FINAL=GO` 之后的 Layer D 条件，既不是 M7 成员，也不得回流、补强或建立 M7 结论。

Layer D 的 `PUBLIC_RELEASE` authorization、claim、inert proposal、final activation permit、provider completion、independent observation 和 CAS outcome/`ACTION_OUTCOME_RECEIPT` 必须逐字节绑定 accepted Layer C 的同一 canonical `RELEASE_EVIDENCE_CLOSURE_V1` bytes/SHA-256，以及在 closure finalized 后、authorization 前形成的同一 closed `PUBLICATION_PLAN_V1` body bytes/SHA-256；任意两个边界的 plan body 或 hash 不相等都不得 favorable。该 plan 的 logical item set 精确等于 formal PRODUCT/EVIDENCE artifacts、manifest raw payload 和 canonical closure；每个 item 至少有一个 typed physical target，每个 target 的 ID 由 pinned domain separator 和 release-key/item/kind/locator 单次 SHA-256 重算。任何真实 `PUBLIC_RELEASE` 只有同时取得 provider-signed `RELEASE_COMPLETION` 与 `RELEASE_OBSERVATION` 才可被认定 complete 或取得 favorable outcome：completion 证明 publication plan 按 expected-absent atomic complete-create 一次完成；observation 必须与 completion 分离、签署时间/provider monotonic revision/snapshot revision 严格更新且不与 mutation adapter/completion custody 共用，构成 provider-signed independent readback。completion 和 observation 各自使用内部 open-live/snapshot/close-live revision 相等的 mutation-fenced snapshot，且 observation 的 `snapshot_id` 与 `mutation_fence_id` 必须分别 byte-different 于 completion 的对应 ID；只提高 revision/time 而复用任一 ID 不构成 distinct snapshot。两者各自的 signed `surfaces` surface-ID projection 必须等于自身 `NamespaceProof.expected_surface_ids` 和 `enumerated_surface_ids`，observation 的这三者还必须等于 bound completion 的对应三者。该 observation 必须枚举 provider 控制的完整 surface universe，逐一匿名 fetch 每个 physical surface 的实际 bytes/hash，证明每个 plan target 精确对应一个 surface、每个 surface 精确映射一个 logical item，且无缺失、替换、未映射或额外 surface。缺少任一 attestation、observation 不更新/不独立、无法 fetch、subset、superset、重建、mapping/target/attachment/surface 额外或 digest/key/closure/plan 漂移时，CAS 必须记录真实 non-favorable outcome并进入相应 observation/containment，不得将 HTTP 200、completion 自报或单次列表当作 readback。provider 在失败前尚未产生的 release/snapshot/watermark 值只能使用 signing policy 的 closed explicit `UNAVAILABLE` variant，禁止空 bytes、zero、placeholder 或 omitted field 冒充；well-formed failure union 只按其 selected branch 验证且始终 non-favorable，不得因未满足 success-only completeness/freshness/fetch/equality predicate 而丢弃其保守 outcome convergence。

凡被描述为 witnessed 的 effect 必须使用以下精确、无反向引用的 acyclic model。CAS 先在 separate pending store 创建无 authority、不可 transfer 的 `EFFECT_TRANSITION_PENDING_V1`；它只绑定 static `EFFECT_TRANSITION_INTENT_V1`：exact active predecessor bytes/head/roots/sequence、transition function name/version/executable hash、destination state variant、全部 static field values，以及稍后字段的 exact typed names。intent 必须排除 effect-object hash、activation ID、transfer mark、outbox ID/hash、commit/receipt/checkpoint/resulting-head/resulting-root hash，也不得绑定或声称 purported final transition bytes/hash。finalized effect object 只向前绑定 proposal ID/hash 和 transition-intent hash。

current epoch 的每个 proposal witness 独立验证 exact proposal + finalized object body/raw hashes，并从 intent 加 finalized object body/raw hashes 确定性派生 byte-identical `EFFECT_RESOLVED_TRANSITION_PLAN_V1`。resolved plan 包含 exact destination active-state bytes template，唯一未实例化值是 typed slots `activation_id`、`transfer_mark`、`outbox_entry_id`；它排除所有后来 commit/receipt/checkpoint/resulting-head/resulting-root hashes。current `Q=floor(N/2)+1` 的 purpose-separated proposal checkpoint 覆盖 unchanged predecessor、proposal/object、intent 和 resolved-plan hash，不覆盖 active resulting head/roots/sequence。

仅在 final CAS lock 下选择 exact fresh activation ID、transfer mark 和 outbox ID，并实例化上述三个 typed slots。CAS 在事务前 pre-finalize immutable outbox entry，内容精确绑定 proposal/object/proposal checkpoint/resolved plan/instantiated transition/destination，但不含 commit、receipt、activation checkpoint、resulting head/root hash；再 pre-finalize `EFFECT_ACTIVATION_COMMIT_V1`，其 body 绑定 exact predecessor、proposal/object/proposal checkpoint、resolved plan、instantiated exact active-state bytes、transfer mark、exact outbox body/hash，且排除 own hash、receipt、activation checkpoint、resulting head/root。一个 transaction 插入该 exact commit body、执行 exact state transition、持久化 durable mark，并插入该 exact outbox entry；logical transfer 只线性化于此 transaction。

active project slot、recall queue 或 production register 的 destination state 按需保存 exact effect-object body/raw hashes、proposal ID/hash、activation ID、transfer mark 和 outbox ID；它们永不保存 outbox hash、activation commit hash、activation receipt hash、activation checkpoint hash 或 resulting head/root。transaction 完成后，CAS 才 detached-finalize `EFFECT_ACTIVATION_RECEIPT`，绑定 commit body/hash、actual resulting head/roots/sequence、outbox hash 和 exact transition；若在 receipt 前 crash，必须从已 committed commit/state/outbox 确定性重建同一 receipt。distinct final current-Q activation checkpoint 再绑定 receipt、commit、actual resulting head/roots、object 和 outbox；recipient 必须验证它后才能接受或执行。任何 reverse reference、仅有 append/non-equivocation、仅有 proposal checkpoint、未执行任一阶段 validation 或低于 Q 个独立 deterministic `PASS` 均失败关闭。

CAS compromise recovery 必须从仓库外独立保留且经 recovery administration 接受的最后一个 pre-compromise safe anchor 开始，不得把受损 CAS 自报 head 或 compromise 后 checkpoint 当作起点；恢复过程逐 transition、逐 object、逐 dependency 重放并重新验证从该 anchor 之后的完整 suffix，重建 roots/head，并对 recovered suffix/head 取得 current `Q` 个独立 deterministic validation `PASS`。任一 suffix 缺失、歧义、hash/precondition/dependency/outcome 不可验证或验证失败时，ordinary admission 必须持续 fail-stop，只允许保守 containment/retirement；为安全处置构造或签署的 safety-only/conservative head 不是 recovered authoritative head，永远不得用于恢复普通 authorization、claim、activation/effect、promotion 或 publication。

如需 MAINT key/trust-record rotation，MAINT 只能提交不生效的 rotation proposal；只有仓库外 verifier-administrator threshold 对 exact proposal 执行独立 activation 后才能生效。MAINT、candidate、CAS 或普通 witness signature 均不得自行激活、替换或选择 MAINT trust record。

公开 Release 必须由 provider 原子 complete-create，并以仅且严格由 `transfer-stable immutable project ID + provider-instance ID + globally stable repository lineage/native ID + exact tag bytes` 四项组成的 release key 和完整 publication closure 进入 CAS keyed public map；release-key 的 project/tag bytes 必须分别 byte-equal 于 closure 顶层 `project.immutable_id`/`tag.bytes`，closure 顶层 candidate 必须等于 current accepted candidate，且 successful prerequisite `TAG_CREATE` 的 exact tag bytes/commit 必须分别等于 closure tag/candidate commit。current tenant、owner、namespace、name、URL 及其 aliases 均不得进入或替代该 key，provider 无法提供并验证 globally stable repository lineage/native ID 时结果必须为 `NOT_AUTHORIZED`。每次 Layer D `PUBLIC_RELEASE` 都必须在 authorization、claim、inert proposal creation 和 final atomic activation 四个 admission boundary 独立重新读取并通过 current accepted Layer C `M7_FINAL` aggregate 和 current selector/recall 状态，历史或缓存的 M7 结论不得授权 effect，真实 completion/observation/outcome 也不得成为 M7 输入。typed recall event 必须与 map、claimed/executing/unresolved Release permit、durable outcome mark、幂等 per-key recall queue 线性化，确保 event/completion/observation/outcome 任意顺序、重复 event、partial/uncertain/orphan publication均不能漏召回。containment 使用独立 queue-local one-use dispatch，不修改 production/ordinary slot；仅在独立回读证明全部 provider-controlled closure surface 已不可匿名访问后清除单一 active key并保留防重放 tombstone。active recall 非空时不得新 authorization、claim、inert proposal creation 或 final atomic activation tag、公开 Release、部署或生产迁移；已经 logical transfer 的操作即使 detached receipt、activation checkpoint 或 physical dispatch 尚未完成也仅受其冻结 deadline/fence 和后续 exact selector-matched mark/fence 约束，不得把该 admission rule 描述为可撤销无关 provider permit 的全局 barrier。

### REQ-SUPPLY-003 支持矩阵 [P0]

只有实际完成清洁安装、升级、恢复、回滚和安全验收的组合可标为 Tier 1。v1.0 目标 Tier 1 为 Linux amd64 Docker + Oracle MySQL 8.4 LTS + Redis 7 + Caddy HTTPS；SQLite 单可执行文件先作为 Tier 2，完成同等恢复验证后才能升级。

## 11. v1.0 强制验收

1. 首启不存在固定密码，并发初始化只有一个管理员成功。
2. 空密码、错误密码、暴力尝试、CSRF 和会话固定测试通过。
3. 管理员创建普通用户并限制其配额、公开 Share 和主页发布权限。
4. 普通用户无法读取、修改、分享或删除他人 Resource。
5. public/listed 资源可在首页显示缩略图并打开受控原图。
6. unlisted/protected 资源不出现在首页、搜索、站点地图和公开统计接口。
7. 密码、开始/结束时间、撤销和最大下载次数在页面、原图、缩略图、HEAD、Range、304 和热缓存下都生效。
8. `max_downloads=1` 的并发测试最多一个请求获得许可。
9. API Token scope、过期、撤销、用户禁用和浏览器/API 配额一致性通过。
10. 上传路径穿越、符号链接、主动内容、MIME polyglot、像素炸弹、磁盘满、中断和并发超配额测试通过。
11. SQLite/Oracle MySQL 8.4 LTS 迁移可重复，历史未知资源不扩大可见性。
12. 空环境恢复后文件 hash、所有权、Share、Token 撤销、统计和审计数据一致。
13. Tier 1 环境完成 HTTPS、可信代理、Redis 故障、升级、回滚和负载验收。
14. 无未关闭 Critical 或可利用 High；其他 High/Medium 均有未过期 VEX 或已关闭；SBOM、许可证、校验和、签名和 provenance 齐全。

## 12. 量化参数附录

以下为强制验收和门禁使用的固定数值与测试 oracle。数值可在实现阶段经记录化 `SOLO_COOLOFF` 复核调整；若主题需要合格外部判断则还必须取得该处置。数值不得留空或以“短/合理/审计过”等模糊词代替。参数变更必须更新对应 REQ 与追踪矩阵行，并使旧候选的 closure 失效。

### 12.1 密码与凭据（REQ-AUTH-002 / REQ-AUTH-004 / REQ-AUTH-005）

| 参数 | 值 | 说明 |
|---|---|---|
| 密码算法 | Argon2id | 首选；bcrypt 仅作兼容迁移路径 |
| Argon2id memory | 64 MiB | 单次哈希内存成本 |
| Argon2id iterations | 3 | 时间成本 |
| Argon2id parallelism | 1 | 线程数 |
| Argon2id salt | 16 bytes 随机 | 每凭据独立 |
| Argon2id key length | 32 bytes | 输出长度 |
| bcrypt cost（兼容路径） | ≥ 12 | 仅用于迁移期旧密码重哈希 |
| 参数升级策略 | 登录时若参数低于当前基线则重哈希 | REQ-AUTH-002 |
| API Token 熵 | ≥ 256 bit | secret 部分 |
| API Token 存储 | HMAC-SHA-256（服务端密钥） | 不可逆，明文仅创建时显示一次 |
| Protected Share grant TTL | 15 分钟 | 绑定单 Share + 策略版本 |
| Protected Share grant 续期 | 不自动续期，过期需重新验证 | REQ-AUTH-005 |
| Bootstrap secret 熵 | ≥ 256 bit CSPRNG | 一次性；初始化完成后不可复用 |
| 旧 `User.Token` 截止 | M1 安全核心切换版本 | 全部失效，不迁移为 v2 Token |

### 12.2 会话（REQ-AUTH-003）

| 参数 | 值 |
|---|---|
| Session ID 熵 | ≥ 128 bit CSPRNG |
| Cookie 属性 | `HttpOnly`、`Secure`、`SameSite=Lax`、Host-only |
| 空闲超时 | 默认及硬上限 30 分钟；启动配置可调低 |
| 绝对超时 | 默认及硬上限 24 小时；启动配置可调低 |
| 超时配置约束 | 两者必须为正且有限，空闲 ≤ 绝对；非法值阻止启动 |
| 轮换时机 | 登录、提权、降权、改密后 |
| 时钟偏差容忍 | ±60 秒（时间敏感校验统一使用） |

### 12.3 上传与资源限制（REQ-UPLOAD-001/003）

| 参数 | 值 |
|---|---|
| 单文件硬上限 | 2 GiB（配置只能调低，不得提高或无限） |
| 单请求体上限 | 2 GiB + 1 MiB 元数据余量（配置只能调低） |
| 并发上传数（单账号） | 4 |
| 临时目录总占用水位 | 文件系统容量的 10%；同时必须满足磁盘剩余水位 |
| 缩略图源图最大解码像素 | 40 megapixels |
| 缩略图解码内存上限 | 256 MiB |
| 缩略图解码 CPU 时间上限 | 5 秒 |
| 磁盘水位（拒绝新上传） | 剩余 < 10% 或 < 2 GiB |
| inode 水位 | 剩余 < 5% |
| 临时文件保留 | 请求结束或崩溃恢复时清理，不被 Web 服务 |
| 主动内容处理 | M1 intake 主动拒绝；M2 内容服务要求独立无认证 Cookie Origin，未隔离时不得 inline，允许下载时强制附件 + `nosniff`/CSP/CORP |
| 通用内容解析器 | 内存 ≤ 256 MiB；CPU/墙钟 ≤ 5 秒 | 无有限上限则禁用 |
| 删除 quarantine 恢复窗口 | 30 天 | 到期后才允许物理清理 |

### 12.4 缓存（REQ-CACHE-001）

| 内容 | 策略 | TTL |
|---|---|---|
| 管理后台 / 认证 API | `no-store` | 0 |
| protected / unlisted | `private, no-store` | 0 |
| public 页面 | 授权后验证 | 60 秒 |
| public 不可变内容（内容哈希 URL） | `public, immutable` | 1 年 |
| 401/403/404/429 | 禁止共享缓存 | 0 |

### 12.5 限频与后备（REQ-RATE-001）

| 参数 | 值 |
|---|---|
| 登录/密码/Token 验证 | 每 IP 5 次 / 分钟，超限 429 + `Retry-After` |
| 全站默认 | 每 IP 120 请求 / 分钟 |
| 下载并发（全站） | 由带宽预算推导，默认 64 连接 |
| Redis key TTL | ≤ 窗口长度 + 60 秒 |
| Redis key 基数上限 | 单前缀 100k，超限拒绝新键并告警 |
| Redis 不可用时 | 登录/密码/Token 失败关闭；公共下载 ≤ 64 连接且聚合 ≤ 128 MiB/s |
| 本地后备容量 | 单进程 LRU 10k 条目，TTL 同窗口 |
| 单账号周期流量 | 1 TiB/日 | 可调小，不得无限 |

### 12.6 性能验收（REQ-PERF-001）

| 参数 | 值 |
|---|---|
| 环境 | 2 vCPU / 2 GiB RAM / SSD |
| 数据规模 | 10 万 Resource 元数据、1 万 Share |
| 负载分布 | 70% 首页/列表读、20% 下载、10% 上传 |
| 并发 | 10 并发下载 + 2 并发上传 |
| 单文件流式 | 1 GiB |
| 预热 | 60 秒（不计入统计） |
| 持续时间 | 每场景 ≥ 10 分钟 |
| 重复次数 | ≥ 3 次取中位 |
| 百分位算法 | HdrHistogram 或等价，报告 p50/p95/p99 |
| 通过阈值 | 峰值 RSS ≤ 512 MiB；首页 p95 ≤ 500 ms；授权后首字节 p95 ≤ 1 s；错误率 < 1% |
| 错误分母 | 全部已发起请求（含超时和连接失败） |
| 记录 | SQLite 与 Oracle MySQL 8.4 LTS 分别记录 |

### 12.7 备份与回滚（REQ-BACKUP-001 / G-REL-ROLLBACK）

| 参数 | 值 |
|---|---|
| RPO | ≤ 24 小时 |
| RTO | ≤ 4 小时 |
| 回滚触发 | 健康检查失败率 > 5% 持续 5 分钟，或数据完整性校验失败 |
| 回滚决策人 | MAINT（见 Gate 责任登记；rollback/forward-fix 各需独立 Layer D authorization、claim、CAS direct dispatch 和 target-attested outcome） |
| 升级后新增数据 | N→rollback 演练必须覆盖升级后写入的数据处理与对账 |
| 不可逆迁移 | 必须提供 forward-fix 路径，禁止无回退的破坏性迁移进入 Tier 1 |
| 演练环境 | 生产等价隔离环境，使用不可变产物和已验证备份 |
