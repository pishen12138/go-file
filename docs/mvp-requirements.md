# 历史安全 MVP 需求基线

> [!IMPORTANT]
> 本文件记录 `c8f658e` 前后形成的收缩版安全 MVP 和当时的发布合同，自 V1 产品重置后不再是当前产品权威。当前唯一产品范围权威是 [`product-requirements.md`](product-requirements.md)，当前实施计划是 [`development-plan.md`](development-plan.md)。本文件不得阻止 V1 已明确纳入的公开主页、私密直链、图片预览、计数、SQLite 正式支持或 HTTP 一等支持，也不授权任何发布操作。

## 文档效力

本文件只对历史安全 MVP 的实现和审计具有说明效力。V1 继续保留其中已经实现且未被新权威替代的安全基础，但范围冲突时以 `docs/product-requirements.md` 及其从属文档为准。许可证、第三方通知和凭据保护要求继续有效。

## 当前状态

| 状态 | 内容 |
|---|---|
| 当前生产/公网/发布决定 | **`NO-GO`**：明文 transport publication approval、production-capable immutable off-host backup backend、recipient-encrypted backup、detached authenticity、clean-host unpublished acceptance、rollback、扫描、许可证和凭据处置尚未在同一候选关闭 |
| 已实现于当前代码 | 安全启动、认证与审计、任意字节上传、Resource/Share、嵌入式原生前端、迁移至 v6、迁移前精确 catalog-prefix 校验、无监听恢复 operator、恢复凭据失效、secret-file 输入、健康与就绪检查、单实例数据库租约、Linux 容器镜像、四种 Compose transport，以及仅接入双门禁本地 `NO_GO` profile 的 canonical application-backup streaming framing/reference helper |
| 历史验收结果 | 只能说明对应已冻结候选和环境；任何代码、依赖、部署或文档合同变化后不得替代新候选证据 |
| 发布前待验证 | 当前候选 Linux 构建/测试、固定 Oracle MySQL 8.4 `partial_revokes=OFF/ON` live proof、所选 transport 真实验收、加密备份与 clean-host 恢复、浏览器与安全验收、扫描和 immutable digest 绑定 |

本文记录的是已实现产品边界和 MVP 发布目标，不继承任何历史候选的通过状态。未在最终不可变候选和精确目标环境执行的 Linux、MySQL、Compose、浏览器、恢复和扫描门禁一律为待验证。

## 产品范围

- 发布数据库目标仅为 Oracle MySQL 8.4；SQLite 用于快速单元、集成和端到端测试，不作为本 MVP 的生产发布数据库。
- 发布拓扑为 Docker Compose 中一份应用和 MySQL 8.4，并且必须从 `direct-http`、`direct-https`、`direct-dual`、`trusted-proxy` 中精确选择一种 transport。四种模式均可进入生产发布验收，但只有所选模式的全部合同和风险批准关闭后才具备生产资格；MySQL 不得直接暴露公网。
- 应用副本数固定为 `1`。进程持有排他数据库租约；第二实例必须启动失败。MVP 不提供横向扩展。
- 数据库迁移目录最新版本为 v6 `m1_http_listener_control`。v5 `m2_resource_projection_binding_versions` 是跨越非空 v4 Resource authority 边界的显式 operator transition；v6 增加 durable HTTP listener control。启动在任何 pending migration 写入前验证 ledger、完整 HMAC 审计链和对应 catalog prefix 的精确 table/column/index/foreign-key/check/domain 结构，并在迁移锁内再次验证；dirty、漂移、未知结构或不受支持的空 ledger 失败关闭且不执行 upgrade SQL。
- 上传接受任意字节序列和任意声明 MIME，单次一个文件，默认上限 1 GiB、硬上限 2 GiB。声明 MIME 只作为元数据保存，不决定下载响应。
- 所有 Resource 和 Share 下载固定返回 `application/octet-stream` 与 `Content-Disposition: attachment`，禁止站内预览；`Range` 请求明确拒绝。
- Resource 记录文件名、声明 MIME、大小、SHA-256、所有者、状态和时间。普通用户只能列出、读取元数据、下载、逻辑删除自己的 Resource；管理员可对所有 Resource 执行相同操作。
- 删除 Resource 时同一事务逻辑删除记录并撤销其 Share。物理文件回收不在 MVP 内。
- Share 是同源 bearer capability，路径为 `/s/:shareToken`。token 使用 256 bit CSPRNG secret，格式为 `gfs_v1_<43-char-base64url>`；数据库只存专用密钥 HMAC。创建响应只显示一次 URL，可设置未来过期时间，也可立即撤销。
- Share 不授予列表、元数据或管理能力，只允许下载一个仍有效的 Resource。无效、过期、撤销、已删除和越权对象统一隐藏为 `404`。
- 前端为编译进 Go 二进制的 HTML、CSS 和原生 JavaScript，不依赖 CDN 或第三方运行时。MVP UI 默认使用简体中文，并提供不写入 Cookie、浏览器存储或 URL 的当前页面英文切换；登录、上传、分页列表、下载、删除、创建/查看/撤销 Share 及运行时状态与错误文案均覆盖中英文。
- 正式 Linux 候选构建固定输出 `go-file` 和独立 trusted-control helper `backupartifact` 两个 `linux/amd64`、`GOAMD64=v1`、CGO、PIE 二进制；两者必须由 `cmd/buildartifact` 的 closed artifact selector 从同一 clean commit、版本、Go toolchain 和只读 module graph 生成。`backupartifact` 不进入应用容器镜像，其 reference backend 仍为非生产测试能力；正式构建身份本身不授权备份、恢复或发布。

## 角色与认证

| 主体 | 权限 |
|---|---|
| 未认证访问者 | UI 静态资源、健康/就绪、登录流程；持有效 Share token 时下载对应 Resource |
| 普通用户 Session | 管理自己的 Resource/Share，修改密码，创建和撤销自己的上传 API Token |
| 管理员 Session | 普通用户能力，加用户管理及所有 Resource/Share 管理 |
| API Token | 仅 `upload` scope；可调用 `POST /intakes`，不能管理用户、Token、Resource 或 Share |

首次安装没有默认账号。`POST /bootstrap` 必须在空安装状态下使用一次性 32-byte bootstrap secret 原子创建首个管理员；安装完成后不能重开 bootstrap。

## 精确 HTTP 路由

MVP 没有 `/api` 前缀，也不保留旧路由。路径、大小写、结尾斜杠和方法必须精确匹配；只有 `GET /resources` 和 `GET /resources/:resourceID/shares` 接受 `before_id`、`limit`，其他查询参数全部拒绝。

| 方法 | 路由 | 访问与用途 |
|---|---|---|
| `GET` | `/` | 嵌入式 UI |
| `GET` | `/assets/app.css` | 嵌入式样式 |
| `GET` | `/assets/app.js` | 嵌入式原生前端 |
| `GET` | `/healthz` | 存活检查，成功 `204` |
| `GET` | `/readyz` | 数据库和私有存储就绪检查，成功 `204`，失败 `503` |
| `GET` | `/setup/status` | 返回是否已完成首次安装，不泄露账号或内部配置 |
| `GET` | `/auth/session` | 恢复并校验浏览器 Session 与 CSRF cookie |
| `POST` | `/bootstrap` | 空安装的一次性管理员初始化 |
| `POST` | `/auth/login/begin` | 建立预认证 Session/CSRF |
| `POST` | `/auth/login` | 密码登录并轮换 Session |
| `POST` | `/auth/logout` | Session 登出 |
| `PUT` | `/auth/password` | 当前用户修改密码并撤销旧凭据 |
| `POST` | `/auth/sessions/invalidate-all` | 管理员使全部 Session 失效 |
| `GET` | `/admin/listeners/http` | 仅 `direct-dual` HTTPS 管理面读取 durable HTTP listener 状态 |
| `PUT` | `/admin/listeners/http` | 仅 `direct-dual` HTTPS 管理面经重认证、CSRF、CAS 和精确确认变更 durable HTTP listener 状态 |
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

- `direct-https` 由应用终止 TLS；`trusted-proxy` 由管理员控制的外部 edge 终止 TLS，应用只信任固定 Compose gateway `/32` 和规范化转发信息。`direct-dual` 的 listener 管理面只允许 HTTPS，但启用后的 HTTP endpoint 提供除 listener 管理面外的完整应用 route surface；生产批准必须覆盖密码、Session、Token、上传、下载和探针的全部明文风险。禁止 CORS。
- `direct-http` 的全部流量以及 `direct-dual` 启用后的 HTTP endpoint 都是明文高风险面。普通环境确认短语只能防止误配置，不能授权生产。生产必须使用 `CLEARTEXT_TRANSPORT_APPROVAL_V1` closed record 和 detached `CLEARTEXT_TRANSPORT_SIGNATURE_V1`。approval record 精确且仅含：`schema="CLEARTEXT_TRANSPORT_APPROVAL_V1"`；128-bit CSPRNG、32 lowercase hex 的 `approval_id`；`candidate_sha256`；`transport_mode`（仅 `direct-http|direct-dual`）；`scheme="http"`；`public_authorities`；`listener_addr`；`publish_bind`；JSON integer `publish_port`；`issued_at`；`expires_at`；`key_id`。`candidate_sha256` 是 exact release-candidate manifest RFC 8785 bytes 的 lowercase SHA-256；该 manifest 另行绑定 full Git commit、image digest、deployment-tree digest 和配置 closure。`public_authorities` 是与 HTTP listener 实际接受集合完全相等、按 UTF-8 bytes 升序、无重复的 canonical authority array，至少一项；不得用共享 allowlist 额外开放 HTTPS-only authority。`listener_addr` 是 canonical IP literal 加端口，`publish_bind` 是 canonical IP literal，端口均为 `1..65535`。
- 时间只接受 UTC、秒精度、无小数的 `YYYY-MM-DDTHH:MM:SSZ`；`issued_at <= expires_at` 且有效期最多一小时。所有 JSON object 拒绝 unknown/duplicate field、alias、null、非规范值和 trailing data，canonical bytes 使用 RFC 8785。signature record 精确且仅含 `schema="CLEARTEXT_TRANSPORT_SIGNATURE_V1"`、`approval_sha256`、与 approval 相同的 `key_id`、`algorithm="Ed25519"`、64-byte canonical unpadded base64url `signature`；签名输入为 ASCII domain `gfp:cleartext-transport-approval:v1\n` 后接 approval canonical bytes。
- publication approval key registry 必须固定 `purpose=publication-approval` 和 active/revoked state；`key_id` 是 128-bit key registry identity 的 32 lowercase hex，不得复用 backup signing key 或 age identity。trusted control 使用防回拨可信 UTC，验证 `issued_at <= now < expires_at` 后，在明文 listener bind/publication 前原子 create-only claim `approval_id`，持久拒绝 replay，并产生绑定 exact approval/signature/candidate/endpoint 的 closed publication receipt。进程启动或重启必须先重验 claim、signature、current candidate/endpoint、key state、expiry 和 durable trusted-time high-water mark；任一缺失、时钟回拨、controller/readback/持久化故障均保持 listener closed。controller 必须在 `expires_at` 前完成 listener closure 并独立 readback；无宽限期，无法证明 closure 即 publication failure。该 verifier/claim/expiry controller 尚未实现，因此当前明文生产 publication 为 `NO-GO`。
- HTTPS request 使用 Host-only `__Host-gfs_session`、`Secure`、`HttpOnly`、`Path=/`、`SameSite=Strict` Session cookie 和 Host-only `__Host-gfs_csrf`、`Secure`、`Path=/`、`SameSite=Strict` CSRF cookie。HTTP request 只使用 Host-only `gfs_insecure_http_session` 和 `gfs_insecure_http_csrf`，均为非 `Secure`、`Path=/`、`SameSite=Strict`，Session cookie 为 `HttpOnly`，CSRF cookie 非 `HttpOnly`。服务端按当前 canonical `scheme://authority` 选择唯一 cookie name pair，把 Session/CSRF verifier 绑定该 origin，并对所有需要 Session 的方法（包括安全方法 GET）拒绝另一 scheme 的 cookie 名或 origin。浏览器状态变更始终要求精确 Origin；密码登录和所有使用现有 Session 的状态变更还要求对应 CSRF token。`POST /bootstrap` 由一次性 bootstrap secret 授权，`POST /auth/login/begin` 只签发 origin-bound 预认证凭据，因此这两个入口不要求已有 CSRF token。HTTPS 状态变更必须具有唯一 `Sec-Fetch-Site: same-origin`；浏览器在非可信 HTTP origin 上完全省略 Fetch Metadata 时允许降级继续，但只要 HTTP 请求携带 `Sec-Fetch-Site`，也必须唯一且精确为 `same-origin`。HTTP credential 与 Fetch Metadata 降级属于上述明文风险批准范围。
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

### Transport 生产合同

| 模式 | 生产资格合同 |
|---|---|
| `direct-http` | 只发布一个精确 HTTP listener/publication mapping；host policy 必须为与 approval `public_authorities` 完全相等的 exact allowlist，必须完成上述 detached 明文风险接受及 durable claim/expiry closure，并通过目标网络、日志脱敏和独立 endpoint readback。 |
| `direct-https` | 只发布一个精确 HTTPS endpoint；TLS certificate/key 由管理员管理，目标 authority、证书链、有效期和独立外部 readback 必须通过。 |
| `direct-dual` | 精确配置 HTTPS 和 HTTP 两个不同 endpoint；必须有 per-listener authority policy，HTTP 实际接受的完整 authority set 与 approval `public_authorities` 完全相等；fresh install 和 restore 后 HTTP durable state 必须为 disabled，启用只能经 HTTPS 管理面并完成 detached 风险接受及 durable claim/expiry closure。 |
| `trusted-proxy` | 应用 backend 只绑定 `127.0.0.1`，外部 edge 不属于本仓库管理范围；必须独立证明外部 HTTPS authority、转发头替换、backend loopback-only、Share path 日志脱敏和目标 edge readback。 |

所有模式的风险接受、TLS 证据和 readback 都必须绑定同一不可变候选和精确 endpoint。候选或 endpoint 变化会使既有批准和证据失效。四种模式的生产资格不解除本文其他发布门禁。

## 运维

### 首次启动

1. 生成并持久保存五个独立 HMAC key，另生成一次性 bootstrap secret；通过 Compose secrets 只读挂载。
2. 启动 MySQL、应用和所选 transport 所需的管理员 edge，按该模式的 readiness 合同等待 `/readyz` 返回 `204`。
3. 通过 `POST /bootstrap` 提交同一个 bootstrap secret，创建首个管理员并确认可登录。
4. 停止应用，移除 `GFP_BOOTSTRAP_SECRET_FILE` 的挂载和配置，再启动；已安装数据库携带 bootstrap secret 时必须失败。

### 备份与恢复

- 迁移和发布前停止唯一应用副本，形成无写入窗口，同时备份 MySQL、完整 `GFP_INTAKE_ROOT`、全部持久 HMAC key、专用 MySQL CA、部署与所选 transport 配置及镜像 digest。direct TLS 与 external-edge recovery material 不得假定包含在应用备份中，必须形成单独 artifact：`direct-https`/`direct-dual` 精确包含 certificate full chain、private key、存在时的 `GFP_PROBE_CA_FILE` trust material、canonical authorities 和证书 fingerprints；`trusted-proxy` 精确包含 edge 配置、certificate full chain、private key、probe trust material、canonical authority 和配置/certificate fingerprints。该 artifact 使用与生产备份相同的 recipient encryption、detached backup-signing key、closed policy、immutable off-host backend 和 receipt/readback 合同，并绑定同一 candidate、backup point 与 transport mode；轮换后旧 artifact 不得授权当前发布。
- 数据库和文件必须属于同一备份点；只恢复其中一侧不受支持。恢复必须使用原审计、Session、Token、CSRF、Share HMAC key 才能认证快照，但这不保留旧 bearer authority。
- 生产备份必须先形成 closed policy，再把 canonical payload 直接流式输入 `filippo.io/age` X25519 recipient encryption，支持一个或多个不同 recipient。为在 policy 中预先绑定 payload digest/size，允许在同一个 app/database/renewal lock 窗口内执行第一遍 hash-only measurement：每个确定性 member 只能经受控 pipe 和有限瞬态内存进入 canonical framing/hash，不加密、不输出 member byte，且不在任何持久介质写入明文或可重构分片；第二遍必须重新生成同一 payload，直接进入 encryption，并逐字节验证与第一遍 digest/size 一致，任何差异均失败且不得 commit。除既有数据库、intake 和 operator source-of-truth 外，任何持久介质不得新建明文 SQL dump、archive、secret/TLS member、copied payload byte 或可重构分片；失败时不得留下明文 staging。加密 envelope 必须由用途独立的 Ed25519 backup signing key 生成 detached signature。encryption identity、backup signing key 和 publication approval key 必须互不复用。
- policy、envelope、signature、storage receipt 和 backend request/response 必须是 closed、版本化、规范编码的合同，拒绝未知/重复字段、非规范值和 trailing data，并绑定 payload digest/size、candidate digest、backup point、recipient set、signing key ID、policy ID 和唯一 artifact ID。verify 必须拒绝篡改、错误 recipient、未知或 revoked key、用途复用及 replay。
- artifact publication rename 前只有在 staging 与 commit-intent 均已证明不存在且对应 parent 均已同步时才可返回 known failure；否则必须区分 `STAGING_UNKNOWN`。durable commit intent 形成后、artifact publication rename 一旦尝试、commit response 无法认证或独立 readback 尚未完成时均为 `COMMIT_UNKNOWN`；claim create-only link/publication 无法证明即为 `CLAIM_UNKNOWN`。任何 unknown 状态都不得自动删除 evidence、回退为普通失败、重试、复用 artifact ID 或 re-seal，必须先关闭并经独立完整 readback/reconciliation 处理；reopen 只能在同步对应 parent 并重验 current path closure 后解除已确认的 cleanup/link uncertainty。reference commit intent 与 final proof 必须先在专用 commit staging 完整写入并同步，再以 `RENAME_NOREPLACE` create-only 发布，跨目录 publication 必须先 fsync destination parent、成功后才 fsync source parent并重验 final bytes/source absence；partial staged record 只能由 exact reconciliation 从完整 pinned artifact attempt 重建，已发布 intent/final 不得替换或删除。reference reconciliation 必须绑定 exact attempt 的 stage/artifact ID、device/inode、create request、policy、receipt 与 storage revision，只能在 signature、recipient decryption、canonical framing、payload hash/size 及稳定 member 全部验证后追加 final proof，重复 reconciliation 必须重新完成同一 readback且保持幂等。reference claim 必须先写入并 fsync anonymous inode，再 create-only link 到 final claims directory、fsync parent 并重验 bytes/inode/link-count/完整 wrapper closure；pre-link crash 不得留下可见 partial claim。reference filesystem root 从初始化首个 member 前即持有 lifetime flock，且只能由不与 application、plugin、producer hook、CI runner、交互 shell或其他 workload 共享的专用可信 UID 独占；`flock` 仅为 advisory cooperative serialization，same-UID 非合作写入、可写 bind mount、该 UID/root compromise 与 V2→V1 downgrade 均须永久 quarantine，且不改变 reference backend 的 production `NO_GO`。
- encrypted payload、detached signature、policy 和 receipt 必须 create-only 写入经批准的 immutable off-host backend，并由独立 trusted control readback 后才算成功。reference test adapter 必须声明 `production_capable=false`，不能满足此生产门禁；未选择并验收具体 production-capable backend 时保持 `NO-GO`。
- 导入 SQL 和解包文件后保持普通应用和所有 frontend 停止，不提供 bootstrap secret，只运行精确无监听命令 `operator restore-rebind`。该命令 durable begin 后认证并重绑全部文件身份，finalize 时同一事务撤销全部 active Session、API Token、Share，递增 `global_epoch` 并记录/验证 `operator.restore_finalize`。失败或中断只能重跑同一命令；未 finalize 状态禁止普通启动。
- operator 成功后只允许使用 approved unpublished acceptance profile 启动同版本普通应用：app 仅加入精确 database network、无 frontend network member、无 host publication；独立 trusted control 通过 root-owned local Docker socket，向 exact candidate-bound app container 执行固定无 shell acceptance client，并只经标准输入传递秘密，client 在同一 container network namespace 内访问 loopback application endpoint。profile 和 client 必须拒绝任意命令/target/URL，禁止下载敏感输出。验收前后 readback 必须证明精确 project/service/container/image/config、database-only membership、零 published port 和零 frontend member；任一失败立即停止 app 并再次证明 closure。当前 profile/client 尚未实现，因此 restore acceptance 和 publication 保持 `NO-GO`。
- 在 unpublished profile 中确认 v6、`/readyz`、旧 bearer 全部失效、重新登录、Resource 列表、抽样 SHA-256 下载、新 Share 生命周期和新上传均正常，完成明确 publication approval 后才按所选 transport 切换流量。
- 完整且内部一致的历史数据库快照会同时回滚数据库内 audit anchor、密码 hash 和用户状态。没有仓库外 monotonic checkpoint/当前身份 authority 时，应用不能仅凭数据库区分授权恢复与历史快照回滚；恢复前必须独立对账当前账号/密码 authority 或明确接受该恢复点边界。
- schema 回滚不执行 down migration；回滚应用时恢复发布前的数据库、文件和密钥整套备份。

## 同源 Share 剩余风险

Share URL 与管理 UI 共用 origin，MVP 不提供独立无 cookie 下载域。任何持有 URL 的人都可在过期或撤销前下载；URL 仍可能经地址栏历史、剪贴板、截图、聊天系统、代理访问日志或终端监控泄露。固定附件下载、禁预览、严格 CSP、`no-referrer`、无第三方资源和日志脱敏降低风险，但不能消除 bearer capability 泄露，也不能隔离未来同源漏洞或 Service Worker。发布验收必须确认所选 transport 及任何外部 edge 不记录完整 Share 路径；不能接受该剩余风险的部署应等待独立下载域方案。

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

- 固定 MySQL 8.4 和单应用副本的 Compose 在全新 Linux 主机按所选四 transport 之一启动；仅合同声明的 frontend endpoint 暴露，MySQL 不暴露，`/healthz` 与 `/readyz` 行为正确。
- `direct-http` 或启用的 `direct-dual` HTTP endpoint 具有有效 `CLEARTEXT_TRANSPORT_APPROVAL_V1`、detached signature、purpose-specific active key、原子 durable one-time claim、到期自动 closure 和独立 readback；环境确认短语不被接受为生产授权。
- 空数据库顺序迁移至 v6；v3 到 v4 升级保留已提交上传并生成 Resource，非空 v4 到 v5 必须经显式 Resource authority transition，随后应用 v6 listener control；校验和、dirty 或 schema 漂移使启动失败且不监听。
- 无默认账号；bootstrap 只能成功一次。secret 文件权限、符号链接、重复 key、直接值与 `_FILE` 冲突均失败关闭。
- 任意二进制和含主动内容字节可上传、列出、读取元数据并按原 SHA-256 下载；响应始终为附件且无预览，`Range` 被拒绝。
- 两个普通用户互不可见、不可下载或删除对方 Resource；管理员可管理全部对象；越权响应不泄露对象存在性。
- Share secret 不进入列表、数据库明文字段、审计和日志；有效 Share 可下载，过期、撤销或 Resource 删除后立即 `404`。
- Session/CSRF/Origin、API Token scope、TLS/代理边界、速率/并发限制、安全响应头和旧路由拒绝通过测试。
- 备份恢复演练从 production-capable immutable off-host backend 独立 readback 并验证 closed policy、recipient encryption、detached signature 和 receipt，恢复同一点数据库、文件和 key，并恢复/验证独立 escrow 的 transport identity；offline `operator restore-rebind` 完成，旧 Session/API Token/Share 全部失效，v6 schema、审计链、无 host publication/frontend member 的未发布验收、新登录及抽样下载通过。
- 默认 Go/SQLite 测试、MySQL 8.4 live proof、Compose E2E 和人工桌面/移动端检查均绑定候选 commit 实际运行并通过；未运行、跳过或环境不匹配不得标记通过。
