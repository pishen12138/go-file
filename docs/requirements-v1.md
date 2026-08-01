# go-file-platform v1.0 需求基线

- 文档版本：v1.2
- 生效状态：Draft（拟形成仓库内单一冻结候选；由仓库外 closure overlay、manifest、AUD 与 OWNER 记录绑定精确治理 SHA，且 OWNER 正式批准前不构成已生效基线）
- 原始输入：`file-sharing-platform-requirements.md` v1.0
- 需求优先级：P0 必须、P1 期望、P2 后续
- 状态词汇遵循 `docs/development-plan-v1.md` §1.1 真值表；未明确映射、未测试或非 `PROVEN_PASS` 的 P0 和安全需求不得发布
- 逐条追踪见 `docs/governance/traceability-matrix.csv`；原始条款处置见 `docs/governance/source-disposition-ledger.csv`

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
- 修改密码和管理员重置后撤销该用户全部会话。

M1 的 bcrypt 路径只验证安全核心中已存在的受控 hash 兼容能力，不读取或导入旧 `User` 账号；历史账号实际导入统一由 M2 的 REQ-MIG-002 处理。

### REQ-AUTH-003 会话生命周期 [P0]

- Session ID 使用安全随机数。
- Cookie 为 Host-only，并设置 `HttpOnly`、`Secure`、`SameSite=Lax` 或更严格策略。
- 登录、提权、降权和密码修改后轮换 Session。
- 默认和允许的最大空闲超时为 30 分钟，默认和允许的最大绝对超时为 24 小时；两者不得无限期。
- 空闲和绝对超时必须可分别通过启动配置调低；值必须为正且有限，空闲超时不得大于绝对超时，缺失时使用默认值，非法值必须阻止启动。
- 普通登出立即撤销当前 Session；封禁、降权和全局安全事件立即撤销该用户全部旧 Session。用户删除的凭据失效属于 M2 的 REQ-AUTH-006。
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

所有浏览器和 API 上传必须执行：流式接收、请求与单文件硬限制、配额预留、服务端存储名、规范化相对路径、符号链接拒绝、扩展名/MIME/magic 检查、解析器资源限制、SHA-256、原子落盘、数据库提交和失败补偿。除缩略图专用限制外，每个内容解析器默认内存上限 256 MiB、CPU/墙钟时间上限 5 秒；未配置有限上限的解析器不得启用。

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

### REQ-PRIV-001 数据最小化 [P0]

默认不记录 IP。确有防滥用需要时使用带轮换密钥的 HMAC 和必要的网段截断，并承认其仍是假名数据。Referer 只保留清洗后的来源类别，不保留 query、fragment 或能力 URL。User-Agent 仅保留粗粒度类别。

### REQ-AUDIT-001 审计日志 [P0]

认证、用户/权限、Token、上传、删除、Share、系统配置、备份、恢复和密钥轮换必须写结构化审计事件。至少包含 actor、认证方式、target、action、result、reason、request ID、来源、UTC 时间和 before/after 摘要。

审计日志采用追加写、独立权限或完整性链。关键破坏性操作在审计写入失败时失败关闭。审计日志自身的查看、导出和清理也写审计。

## 8. 数据库、迁移和恢复

### REQ-MIG-001 版本化迁移 [P0]

生产启动不得依赖无检查的 AutoMigrate。每个迁移包含版本、校验和、显式错误处理、迁移锁、dry-run、重入策略和恢复/forward-fix 说明，并在 SQLite 和 Oracle MySQL 8.4 LTS 执行相同语义的集成测试。

### REQ-MIG-002 历史数据默认隔离 [P0]

无法证明所有者或公开属性的历史资源默认 `quarantined/disabled`。只有有可审计证据并经过审核的 allowlist 才可生成 public/listed Share。未知记录不得默认公开或自动授予某个同名用户。

迁移 dry-run 不写数据库或文件，输出源记录、候选 owner、旧 URL、目标状态、重复、缺文件、孤儿和冲突。

历史账号只在 M2 通过显式账号导入 ledger 处理。旧明文密码、Session 和 `User.Token` 不得导入为有效凭据；导入账号默认 `reset_required`，角色、状态和 owner 映射逐条可审计。用户名冲突不得自动合并、提权或接管既有账号，无法确定的账号保持 disabled/quarantined。

### REQ-BACKUP-001 一致备份和恢复 [P0]

- 目标 RPO 不超过 24 小时，目标 RTO 不超过 4 小时；生产部署可配置更严格目标。
- 备份数据库、文件、配置和必要密钥，并生成统一 manifest、schema 版本、文件清单和 SHA-256。
- 备份加密并与恢复密钥分离，至少保留一个异机副本。
- 恢复先进入隔离环境，校验 owner、可见性、撤销状态、历史 URL、文件 hash 和审计记录后才允许切流。
- 恢复旧备份后强制失效旧 Session，并核对备份点之后的 Token/Share 撤销和用户封禁，避免凭据复活。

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

每个 Release 提供 SHA-256、SBOM、第三方许可证、签名、公钥/验证命令和构建来源证明。Critical 和可利用 High 漏洞为零且不可豁免；仅证明当前不可达的 High/Medium 可按治理台账的 VEX、负责人、补偿措施和到期日规则临时例外。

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

以下为强制验收和门禁使用的固定数值与测试 oracle。数值可在实现阶段经独立复核调整，但不得留空或以“短/合理/审计过”等模糊词代替。参数变更必须更新对应 REQ 与追踪矩阵行。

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
| 回滚决策人 | 发布负责人（见 gate 登记 RACI） |
| 升级后新增数据 | N→rollback 演练必须覆盖升级后写入的数据处理与对账 |
| 不可逆迁移 | 必须提供 forward-fix 路径，禁止无回退的破坏性迁移进入 Tier 1 |
| 演练环境 | 生产等价隔离环境，使用不可变产物和已验证备份 |
