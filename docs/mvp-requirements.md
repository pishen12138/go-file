# MVP 需求基线

## 文档效力

本文件与 `docs/mvp-development-plan.md` 是当前 MVP 的范围、验收和发布基线。旧的 M0-M7、Layer A-D 及同类复杂治理材料，包括 `docs/requirements-v1.md`、`docs/development-plan-v1.md` 和 `docs/governance/`，仅作历史参考，对本 MVP 非阻塞；无需修改或补齐它们即可判定 MVP。许可证、第三方通知、凭据保护和本文安全要求仍然有效。

## 当前状态

| 状态 | 内容 |
|---|---|
| 已实现于当前代码 | 安全启动、认证与审计、任意字节上传、Resource/Share、嵌入式原生前端、迁移至 v4、迁移前精确 catalog-prefix 校验、无监听恢复 operator、恢复凭据失效、secret-file 输入、健康与就绪检查、单实例数据库租约、Linux 容器镜像、Docker Compose 与 Caddy |
| 当前工作树已通过 | 2026-08-04 Windows 上 `go test ./... -count=1`、`go test -race ./... -count=1`、`go vet ./...`、tagged host-binding test 和 `git diff --check`（仅换行提示） |
| 发布前待验证 | 当前候选 Linux 构建/测试、固定 Oracle MySQL 8.4 `partial_revokes=OFF/ON` live proof、当前镜像 Compose 恢复演练、浏览器与安全验收、扫描和 immutable digest 绑定 |

本文记录的是已实现产品边界和 MVP 发布目标。上表只把实际执行的本地命令标为已通过；未在当前候选环境执行的 Linux、MySQL、Compose、浏览器和扫描门禁仍为待验证。

## 产品范围

- 发布数据库目标仅为 Oracle MySQL 8.4；SQLite 用于快速单元、集成和端到端测试，不作为本 MVP 的生产发布数据库。
- 发布拓扑为 Docker Compose 中一份应用、MySQL 8.4 和 Caddy。Caddy 提供同源 HTTPS，应用和数据库不直接暴露公网。
- 应用副本数固定为 `1`。进程持有排他数据库租约；第二实例必须启动失败。MVP 不提供横向扩展。
- 数据库迁移目录最新版本为 v4 `m2_resources_and_shares`。启动在任何 pending migration 写入前验证 ledger、完整 HMAC 审计链和对应 v1-v4 catalog prefix 的精确 table/column/index/foreign-key/check/domain 结构，并在迁移锁内再次验证；dirty、漂移、未知结构或不受支持的空 ledger 失败关闭且不执行 upgrade SQL。
- 上传接受任意字节序列和任意声明 MIME，单次一个文件，默认上限 1 GiB、硬上限 2 GiB。声明 MIME 只作为元数据保存，不决定下载响应。
- 所有 Resource 和 Share 下载固定返回 `application/octet-stream` 与 `Content-Disposition: attachment`，禁止站内预览；`Range` 请求明确拒绝。
- Resource 记录文件名、声明 MIME、大小、SHA-256、所有者、状态和时间。普通用户只能列出、读取元数据、下载、逻辑删除自己的 Resource；管理员可对所有 Resource 执行相同操作。
- 删除 Resource 时同一事务逻辑删除记录并撤销其 Share。物理文件回收不在 MVP 内。
- Share 是同源 bearer capability，路径为 `/s/:shareToken`。token 使用 256 bit CSPRNG secret，格式为 `gfs_v1_<43-char-base64url>`；数据库只存专用密钥 HMAC。创建响应只显示一次 URL，可设置未来过期时间，也可立即撤销。
- Share 不授予列表、元数据或管理能力，只允许下载一个仍有效的 Resource。无效、过期、撤销、已删除和越权对象统一隐藏为 `404`。
- 前端为编译进 Go 二进制的 HTML、CSS 和原生 JavaScript，不依赖 CDN 或第三方运行时。MVP UI 覆盖登录、上传、分页列表、下载、删除、创建/查看/撤销 Share。

## 角色与认证

| 主体 | 权限 |
|---|---|
| 未认证访问者 | UI 静态资源、健康/就绪、登录流程；持有效 Share token 时下载对应 Resource |
| 普通用户 Session | 管理自己的 Resource/Share，修改密码，创建和撤销自己的上传 API Token |
| 管理员 Session | 普通用户能力，加用户管理及所有 Resource/Share 管理 |
| API Token | 仅 `upload` scope；可调用 `POST /intakes`，不能管理用户、Token、Resource 或 Share |

首次安装没有默认账号。`POST /bootstrap` 必须在空安装状态下使用一次性 32-byte bootstrap secret 原子创建首个管理员；安装完成后不能重开 bootstrap。

## 精确 HTTP 路由

MVP 没有 `/api` 前缀，也不保留旧路由。路径、大小写、结尾斜杠和方法必须精确匹配；除 `GET /resources` 的 `before_id`、`limit` 外拒绝查询参数。

| 方法 | 路由 | 访问与用途 |
|---|---|---|
| `GET` | `/` | 嵌入式 UI |
| `GET` | `/assets/app.css` | 嵌入式样式 |
| `GET` | `/assets/app.js` | 嵌入式原生前端 |
| `GET` | `/healthz` | 存活检查，成功 `204` |
| `GET` | `/readyz` | 数据库和私有存储就绪检查，成功 `204`，失败 `503` |
| `GET` | `/auth/session` | 恢复并校验浏览器 Session 与 CSRF cookie |
| `POST` | `/bootstrap` | 空安装的一次性管理员初始化 |
| `POST` | `/auth/login/begin` | 建立预认证 Session/CSRF |
| `POST` | `/auth/login` | 密码登录并轮换 Session |
| `POST` | `/auth/logout` | Session 登出 |
| `PUT` | `/auth/password` | 当前用户修改密码并撤销旧凭据 |
| `POST` | `/auth/sessions/invalidate-all` | 管理员使全部 Session 失效 |
| `POST` | `/auth/tokens` | Session 创建有过期时间的 `upload` Token |
| `DELETE` | `/auth/tokens/:tokenID` | Session 撤销自己的 Token |
| `POST` | `/users` | 管理员创建普通用户 |
| `PUT` | `/users/:userID/password` | 管理员重置密码 |
| `PUT` | `/users/:userID/role` | 管理员设置角色 |
| `PUT` | `/users/:userID/status` | 管理员启用或禁用用户 |
| `PUT` | `/users/:userID/reset-required` | 管理员强制密码重置 |
| `POST` | `/users/:userID/credentials/revoke` | 本人或管理员撤销该用户凭据 |
| `POST` | `/intakes` | Session+CSRF 或 `upload` bearer Token 上传 |
| `GET` | `/resources` | Session 分页列表；普通用户仅自己，管理员全部 |
| `GET` | `/resources/:resourceID` | 所有者/管理员读取元数据 |
| `GET` | `/resources/:resourceID/download` | 所有者/管理员附件下载 |
| `DELETE` | `/resources/:resourceID` | 所有者/管理员逻辑删除并撤销 Share |
| `GET` | `/resources/:resourceID/shares` | 所有者/管理员列出 Share 非敏感元数据 |
| `POST` | `/resources/:resourceID/shares` | 所有者/管理员创建 Share，可选 `expires_at` |
| `DELETE` | `/shares/:shareID` | 所有者/管理员撤销 Share |
| `GET` | `/s/:shareToken` | 匿名同源附件下载 |

旧 `/api/file`、`/api/image`、`/upload`、`/image`、`/explorer`、`/video` 等路径必须保持 `404`，不得重定向或旁路私有存储。

## 安全要点

- 除 `/healthz`、`/readyz` 外强制 HTTPS；代理模式只信任显式 Caddy CIDR 和规范化转发信息，禁止 CORS。
- Session cookie 为 Host-only、`Secure`、`HttpOnly`、`SameSite=Strict`；浏览器状态变更要求精确 HTTPS `Origin`、`Sec-Fetch-Site: same-origin` 和 CSRF token。
- 密码使用 Argon2id；Session、API Token、Share 和 bootstrap secret 使用高熵随机值，持久层只保存密码 hash 或 keyed HMAC。密码/角色/状态变化立即撤销相关凭据。
- 所有对象操作在事务中重新校验主体、角色、所有权和凭据状态；越权与不存在对象使用一致错误，避免枚举。
- 上传要求确定长度和大小边界，限制请求/上传并发与读取时间；私有目录/文件使用 `0700`/`0600`、拒绝符号链接，并在下载前按大小、身份和 SHA-256 验证完整文件。
- 下载固定 `attachment`、`application/octet-stream`、`nosniff`、`no-store`、CSP 和 `Referrer-Policy: no-referrer`；不按用户 MIME 渲染，不支持 `Range`。
- 关键认证、上传、Resource、Share 变更写入 HMAC 链式审计；业务写和审计失败必须同事务回滚，启动先验证审计链。
- 启动必须完成配置、TLS/代理、数据库安全设置、排他租约、迁移前 schema 与审计认证、锁内迁移复核、最终 schema、审计和存储对账后才监听。MySQL 必须禁用 event scheduler，并通过每次 MySQL 启动重建的独立 root-definer guard 验证当前 schema 不含 trigger、event、procedure 或 function；应用账号的 schema/global/object/role/grant-option authority 必须精确匹配部署合同。错误 audit key、损坏链、可执行对象或历史 schema drift 不得先触发 pending migration。`/readyz` 同时检查数据库和私有存储，响应不得泄露内部路径或 DSN。
- 日志、代理和错误监控不得记录密码、HMAC key、bootstrap secret、Session/API Token 或完整 `/s/` capability URL。

## 部署与秘密

生产 Compose 必须使用只读 secret 文件，不能把秘密写入镜像、Compose 明文环境或命令行。已实现的文件输入为：

- `GFP_MYSQL_DSN_FILE`
- `GFP_SESSION_HMAC_KEY_FILE`
- `GFP_TOKEN_HMAC_KEY_FILE`
- `GFP_AUDIT_HMAC_KEY_FILE`
- `GFP_CSRF_HMAC_KEY_FILE`
- `GFP_SHARE_HMAC_KEY_FILE`
- `GFP_BOOTSTRAP_SECRET_FILE`

直接值与对应 `_FILE` 互斥。除 DSN 外，各 secret 文件保存一个规范的 43 字符无填充 base64url 值，解码为非零 32 bytes，且各 HMAC key 必须不同。Linux 文件必须为绝对路径、普通单链接文件、无符号链接、由 root 或服务 UID 拥有，权限为 `0400` 或 `0440`。MySQL 另通过只读绝对路径 `GFP_MYSQL_CA_FILE` 使用专用 CA 并校验证书。

## 运维

### 首次启动

1. 生成并持久保存五个独立 HMAC key，另生成一次性 bootstrap secret；通过 Compose secrets 只读挂载。
2. 启动 MySQL、应用和 Caddy，等待 HTTPS `/readyz` 返回 `204`。
3. 通过 `POST /bootstrap` 提交同一个 bootstrap secret，创建首个管理员并确认可登录。
4. 停止应用，移除 `GFP_BOOTSTRAP_SECRET_FILE` 的挂载和配置，再启动；已安装数据库携带 bootstrap secret 时必须失败。

### 备份与恢复

- 迁移和发布前停止唯一应用副本，形成无写入窗口，同时备份 MySQL、完整 `GFP_INTAKE_ROOT`、全部持久 HMAC key、专用 CA、Compose/Caddy 配置及镜像 digest。
- 数据库和文件必须属于同一备份点；只恢复其中一侧不受支持。恢复必须使用原审计、Session、Token、CSRF、Share HMAC key 才能认证快照，但这不保留旧 bearer authority。
- 导入 SQL 和解包文件后保持普通应用与 Caddy 停止，不提供 bootstrap secret，只运行精确无监听命令 `operator restore-rebind`。该命令 durable begin 后认证并重绑全部文件身份，finalize 时同一事务撤销全部 active Session、API Token、Share，递增 `global_epoch` 并记录/验证 `operator.restore_finalize`。失败或中断只能重跑同一命令；未 finalize 状态禁止普通启动。
- operator 成功后再启动同版本普通应用，确认 v4、`/readyz`、旧 bearer 全部失效、重新登录、Resource 列表、抽样 SHA-256 下载、新 Share 生命周期和新上传均正常，再切换流量。
- 完整且内部一致的历史数据库快照会同时回滚数据库内 audit anchor、密码 hash 和用户状态。没有仓库外 monotonic checkpoint/当前身份 authority 时，应用不能仅凭数据库区分授权恢复与历史快照回滚；恢复前必须独立对账当前账号/密码 authority 或明确接受该恢复点边界。
- schema 回滚不执行 down migration；回滚应用时恢复发布前的数据库、文件和密钥整套备份。

## 同源 Share 剩余风险

Share URL 与管理 UI 共用 origin，MVP 不提供独立无 cookie 下载域。任何持有 URL 的人都可在过期或撤销前下载；URL 仍可能经地址栏历史、剪贴板、截图、聊天系统、代理访问日志或终端监控泄露。固定附件下载、禁预览、严格 CSP、`no-referrer`、无第三方资源和日志脱敏降低风险，但不能消除 bearer capability 泄露，也不能隔离未来同源漏洞或 Service Worker。发布验收必须确认 Caddy 不记录完整 Share 路径；不能接受该剩余风险的部署应等待独立下载域方案。

## 明确延期

- Share 密码保护。
- HTTP `Range`、断点续传和分片下载。
- 下载次数、访问次数、Share 命中次数和总量等权威计数。
- 任意文件预览、媒体播放、缩略图和内容执行。
- 已逻辑删除 Resource、失败 intake 和孤儿文件的自动 GC。
- API v2、兼容层和旧 API 路由。
- Redis、分布式 rate limit、队列和缓存。
- 多应用副本、横向扩展和跨实例协调。
- 旧 go-file 数据、明文凭据、路径或数据库的 legacy import。

## 验收标准

- 固定 MySQL 8.4、单应用副本和 Caddy 的 Compose 在全新 Linux 主机以 HTTPS 启动；仅 Caddy 暴露外部端口，`/healthz` 与 `/readyz` 行为正确。
- 空数据库从 v1 顺序迁移至 v4，v3 到 v4 升级保留已提交上传并生成 Resource；校验和、dirty 或 schema 漂移使启动失败且不监听。
- 无默认账号；bootstrap 只能成功一次。secret 文件权限、符号链接、重复 key、直接值与 `_FILE` 冲突均失败关闭。
- 任意二进制和含主动内容字节可上传、列出、读取元数据并按原 SHA-256 下载；响应始终为附件且无预览，`Range` 被拒绝。
- 两个普通用户互不可见、不可下载或删除对方 Resource；管理员可管理全部对象；越权响应不泄露对象存在性。
- Share secret 不进入列表、数据库明文字段、审计和日志；有效 Share 可下载，过期、撤销或 Resource 删除后立即 `404`。
- Session/CSRF/Origin、API Token scope、TLS/代理边界、速率/并发限制、安全响应头和旧路由拒绝通过测试。
- 备份恢复演练恢复同一点数据库、文件和 key，offline `operator restore-rebind` 完成，旧 Session/API Token/Share 全部失效，v4 schema、审计链、就绪检查、新登录及抽样下载通过。
- 默认 Go/SQLite 测试、MySQL 8.4 live proof、Compose E2E 和人工桌面/移动端检查均绑定候选 commit 实际运行并通过；未运行、跳过或环境不匹配不得标记通过。
