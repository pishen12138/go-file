# V1 HTTP 与 API 合同

## 文档效力

本文从属于 `docs/product-requirements.md`，定义 V1 的路由命名、认证方式和关键响应语义。P1-P4、P5/v12 统计读取和 P6 Resource 回收/恢复的机器可读合同是 `docs/openapi-v1.yaml`。当前仓库尚不存在由该合同生成的 client；未来引入 Vue TypeScript client 时，应从同一合同生成或据此校验，不能声称尚未交付的生成物已经存在。

当前无 `/api` 前缀的安全 MVP 路由是历史实现，不是 V1 的最终 HTTP surface。V1 继续使用显式 route inventory 和严格方法匹配，但不固定路由数量。P1 authority cutover 后，所有无前缀历史路由一律拒绝 Bearer Token；尚未被 `/api/v1/*` 替代的浏览器 Session 路径只能作为过渡 UI adapter 存在，并在对应 V1 slice 上线时删除。P6 接管 Resource 回收后，旧 `DELETE /resources/{resourceID}` 不再提供。

## 路由分区

管理员全站读取增量：`GET /api/v1/admin/resources` 仅管理员 Session，拒绝 Bearer，空正文、JSON/no-store。只接受 `before_id` 和 `limit`（默认20/最大100），Resource ID 严格降序，与 owner 更新时间 cursor 完全独立。返回 `resources: [{owner_user_id, resource, publication_state}]`、`has_more`、`next_before_id`；后者有下一页时绑定末项 ID，否则 null。resource 复用工作台 metadata（无 Blob 路径/secret），publication_state 复用 ResourcePublication 的 resource_id/current head/active block。包括所有 owner 的 active/recycled 行及 disabled owner，允许发现 hidden/unpublished/blocked；不返回历史 revoked 代次，不增加访问计数，不授权内容下载或治理 mutation。purge 生命周期仍保留 metadata 行，不把存在等同于可恢复。此初始读取切片不增加 owner/状态搜索过滤，后续 UI 不得伪造后端过滤或完整站点统计。

| 分区 | 用途 |
|---|---|
| `/api/v1/*` | 浏览器工作台、管理后台和外部上传 API |
| `/`、`/r/*` | 公开站点页面 |
| `/u/*` | 公开 raw 或附件内容 |
| `/s/*` | 私密 Share 详情和直接下载 |
| `/assets/*` | 构建后的 Vue 静态资源 |
| `/healthz`、`/readyz` | 存活和就绪探针 |

旧 `/api/file`、`/api/image`、`/upload`、`/image`、`/explorer` 和 `/video` 保持 `404`，除非未来建立独立、受测试的兼容层。

## 页面和内容路由

```text
GET  /                                      公开主页或 Vue 应用入口
GET  /r/{publicID}                          公开资源详情页
GET  /u/{publicID}/{safeFilename}           公开 raw 或附件
HEAD /u/{publicID}/{safeFilename}           公开附件元数据

GET  /s/{shareToken}                        私密 Share 详情页
GET  /s/{shareToken}/metadata               Share 详情元数据
GET  /s/{shareToken}/entries                文件夹当前层级目录项
GET  /s/{shareToken}/thumbnail              单文件 Share 缩略图
GET  /s/{shareToken}/download               单文件 Share 直接下载
HEAD /s/{shareToken}/download               单文件 Share 元数据
GET  /s/{shareToken}/files/{resourceID}/thumbnail
GET  /s/{shareToken}/files/{resourceID}/download
HEAD /s/{shareToken}/files/{resourceID}/download
```

### 私密直接下载

`GET /s/{shareToken}/download` 不返回 HTML、不重定向到详情页，成功时立即返回文件：

```http
HTTP/1.1 200 OK
Content-Type: application/octet-stream
Content-Disposition: attachment; filename="example.zip"
Content-Length: 12345
X-Content-Type-Options: nosniff
Referrer-Policy: no-referrer
```

直接下载无需 Session、Cookie、CSRF 或 API Token。Share token 是该请求的唯一授权能力。请求携带的环境 Session 或 Authorization 不能扩大 Share 权限。

`HEAD` 返回与 `GET` 一致的文件名、类型和大小，不发送正文、不消耗 Share 下载次数；v12 上线后也不创建正文流量 reservation。

V1 不支持 `Range`。服务端先解析并验证 Share capability 和动态目录成员，确保无效对象仍统一隐藏为 `404`；有效目标的 `GET` 携带 `Range` 时返回：

```json
{
  "error": {
    "code": "invalid_request",
    "message": "range downloads are not supported",
    "request_id": "..."
  }
}
```

有效目标的 `HEAD` 携带 `Range` 时返回相同 `400` 状态和错误码语义，但按 HTTP 规则不返回 JSON 正文。

文件夹 Share 的 `resourceID` 必须在每次请求时重新确认仍属于动态目录。列表结果不是后续下载的授权凭据。

失效、过期、撤销、越权、资源回收、账号禁用和文件已移出分享目录统一返回 `404`。

Share 缩略图路由同样只使用 URL 中的 token 授权。文件夹成员缩略图每次重新验证动态成员关系；缩略图不消耗 Share 下载次数。自 P5/v12 流量账本上线后，其实际发送字节计入资源所有者的月度流量和带宽限制。无缩略图或不支持预览时返回隐藏式 `404`。

`GET /s/{shareToken}` 验证 capability、增加一次详情页访问计数并返回 Vue Share 页面壳。页面随后调用 `GET /s/{shareToken}/metadata` 读取目标、分享者、有效期和计数；metadata 请求不重复增加页面访问数。

Share 页面、metadata 和 entries 与直接下载一样，只依赖 URL 中的 bearer token，不要求 Session、Cookie、CSRF 或 API Token；环境凭据不能扩大可见范围。

文件夹浏览使用：

```text
GET /s/{shareToken}/entries?folder_id={folderID}&cursor={cursor}&limit={limit}
```

根层级省略 `folder_id`。`folder_id` 必须是 Share 根目录本身或当前后代。响应包含当前目录、可选父目录、子文件夹和文件项；目录项返回 `folder_id`、名称，文件项返回 `resource_id`、名称、大小、类型、`thumbnail_url` 和 `download_url`。默认 `limit=50`、最大 `100`，使用绑定当前 Share 和 folder 的不透明 cursor。entries 请求和目录导航不增加详情页访问数。无效目录、移出 Share 树的目录和无效 cursor 统一为隐藏式 `404` 或 `400 invalid_request`，其中只有语法正确但不属于当前树的对象使用 `404`。

所有返回文件正文的 V1 路由都拒绝 `Range`，包括 `/u/*`、Share 直链和登录用户下载。处理顺序一致：先完成认证和对象可见性解析；无效目标保持原本的 `401` 或隐藏式 `404`，有效目标携带 `Range` 才返回 `400 invalid_request`。任何 V1 路由都不得返回 `206`。

### 公开内容

`safeFilename` 不参与对象查找或授权。响应使用当前 Resource 名称生成 `Content-Disposition`。

- P3 的所有公开 raw 响应固定为 `attachment`，包括图片和文本。
- P3 不提供公开 raw CORS、ETag、条件请求或 `304`。
- 经真实格式验证的 inline 栅格图片、无凭据 CORS 和 `304` 缓存行为延后到 P7，不能由 P3 handler 提前提供。
- 私密 Share 下载不开放通用 CORS。
- 取消公开后 `/r` 和 `/u` 都失效。

## API 认证

### 浏览器 Session

浏览器 API 使用 SQL 权威 Session。状态变更要求：

- 当前 scheme 对应的 Session Cookie。
- 当前 scheme 对应的 CSRF Cookie 和 `X-CSRF-Token`。
- 精确同源 Origin。
- HTTPS 保持严格 Fetch Metadata；普通 HTTP 允许浏览器完全省略 `Sec-Fetch-Site`，但存在时必须为 `same-origin`。

HTTP 和 HTTPS 使用不同 Cookie 名，凭据不跨 scheme 复用。

### API Token

API Token 使用：

```http
Authorization: Bearer gfp_v2_...
```

Token secret 只在创建响应中显示一次，数据库保存用途独立 HMAC。Token 包含名称、scope、到期时间、最后使用时间和撤销状态。

V1 scope：

| Scope | 能力 |
|---|---|
| `upload:file` | 上传普通文件或文本资源 |
| `upload:image` | 上传并处理支持的栅格图片 |
| `publish:public` | 允许上传操作请求立即公开；仍需用户当前策略允许 |

Token scope 不能绕过用户状态、用户组策略、配额、单文件上限、并发或流量限制。

P1 的 Token 管理 API 只接受浏览器 Session，不接受任何 Bearer Token。新 Token 的 `expires_at` 必填，必须晚于服务端当前时间且不得晚于创建时间后 90 天；`scopes` 去重后至少一项且只能取上表值。新 secret 使用独立 `gfp_v2_` 前缀，只在成功创建响应中出现一次。列表、错误、审计和日志均不得返回或记录 secret。

`gfp_v1_` 是历史安全 MVP Token 类型，不属于 V1 产品 API。v7/P1 authenticated authority cutover 后，旧 Token 不迁移 scope、不映射为 `upload:file`，并在所有路由统一返回 `401`；旧记录只保留为审计历史。`gfp_v2_` 只允许用于 `/api/v1/*` 明确声明支持 Token 的路由，不能用于无前缀历史 route。

## API 资源

建议 V1 route inventory：

```text
/api/v1/setup/*
/api/v1/auth/*
/api/v1/tokens/*
/api/v1/users/*
/api/v1/groups/*
/api/v1/folders/*
/api/v1/resources/*
/api/v1/tags/*
/api/v1/publications/*
/api/v1/shares/*
/api/v1/uploads/*
/api/v1/me/stats
/api/v1/admin/stats
/api/v1/admin/publication-stats
/api/v1/settings/*
```

具体 method/path 在对应后端切片实现前写入 OpenAPI 并加入显式 route inventory。以下合同是必须保留的外部行为。

### P8 搜索索引设置（已实现）

`GET /api/v1/settings/indexing` 返回 `{ "enabled": false, "version": 1 }` 形状的持久设置；`PUT /api/v1/settings/indexing` 使用严格 JSON `{ "enabled": boolean, "expected_version": 正整数 }`，成功返回新版本，版本冲突 `409`。仅当前 active 管理员 Session 可读写，Bearer 不可用；PUT 需精确同源 Origin、CSRF Cookie/Header，设置与成功审计同事务。fresh/v14→v15 默认关闭，不确定提交只只读复查，不自动重发。

匿名 `GET /robots.txt`：关闭时 `Disallow: /`；开启时禁止 `/s/`、`/api/`、`/auth/`、`/assets/`、`/u/`，并使用经 Host/代理校验的请求 origin 指向 `/sitemap.xml`。`GET /sitemap.xml` 关闭时 `404`；开启时只生成公开主页与经公开列表权威校验的当前 active Publication `/r/{publicID}`，上限 50000 个条目，超限 fail-closed。根路径及 `/r/*` 在关闭/设置不可用时附 `X-Robots-Tag: noindex, nofollow`；私密 Share 始终 noindex，绝不进入 sitemap。响应不缓存；robots 指令不替代页面的 noindex 标头。

## P1 用户组、用户、策略和 Token API

本节与 `docs/openapi-v1.yaml` 共同冻结 P1 surface。所有 P1 endpoint 都只消费和返回 JSON，并对成功与错误响应设置 `Content-Type: application/json`、`Cache-Control: no-store` 和 `X-Content-Type-Options: nosniff`。DELETE 成功也返回 JSON，不使用空 `204`。未知字段、重复 JSON key、错误类型、非规范 ID、非法枚举和多余请求正文统一拒绝为 `400 invalid_request`。

### 认证矩阵

| Endpoint | 认证和授权 |
|---|---|
| Group、User、membership、policy override 全部 endpoint | 仅当前 active 管理员的浏览器 Session；Bearer 一律 `401` |
| `GET /api/v1/me/policy` | 仅当前浏览器 Session；Bearer 一律 `401` |
| `/api/v1/tokens` 和 `/api/v1/tokens/{tokenID}` | 仅当前浏览器 Session，且只能管理自己的 Token；Bearer 一律 `401` |

所有 POST、PUT、DELETE 还必须同时携带当前 scheme 的 CSRF Cookie、完全匹配的 `X-CSRF-Token` 和精确同源 `Origin`。HTTPS 使用 `__Host-gfs_session`/`__Host-gfs_csrf`，HTTP 使用 `gfs_insecure_http_session`/`gfs_insecure_http_csrf`，两套凭据不能混用。缺少或无效 Session 返回 `401 unauthenticated`；Session 有效但不是管理员、策略禁止操作、Group disabled 或 CSRF/Origin 失败返回 `403 permission_denied`。对象不存在或调用者不能观察对象时返回 `404 not_found`。

Group disabled 后，其成员在下一次登录、Session 认证、API Token 认证或以该成员为 actor 的敏感 service authorization 时立即被拒绝；不等待 Session 到期。Group status 或 capability 收紧不批量撤销已经存在的 Publication 或 Share，也不因 owner Group disabled 而让匿名 public/Share bearer 请求失效；这些对象继续按账号状态、对象状态和适用 numeric 限制提供访问。账号 status 被改为 disabled 时仍执行账号禁用事务并撤销这些对象。

### 策略对象

Group 和用户 override 都逐项表达以下字段，任何层都不得用 CSV、JSON 字符串或位掩码替代单项语义：

```text
capabilities:
  can_login
  can_upload_web
  can_upload_api
  can_publish_public
  can_create_private_share
  can_share_folder
  can_create_api_token

numeric limits:
  storage_quota_bytes
  max_file_size_bytes
  max_file_count
  monthly_egress_bytes
  download_bandwidth_bps
  max_share_lifetime_seconds
  max_share_downloads
```

Group capability 是必填 boolean，Group numeric 是必填非负整数，`0` 表示 Group 层不设限。override PUT 是完整替换：七个 capability 和七个 numeric 字段都必须出现，但每项都可为 `null`；capability 的 `null` 表示继承 Group，numeric 的 `null` 表示继承 Group，numeric `0` 表示该用户覆盖为不设限。非 `null` override 替换对应 Group 值，而不是与 Group 值叠加；最终数值再受系统硬上限约束。

系统 `max_file_size_bytes` 硬上限取当前运行配置且不得超过 intake 的 2 GiB 硬上限；未来 Share 的系统 `max_share_lifetime_seconds` 硬上限固定为 365 天（31536000 秒）；其余系统 numeric 的 `0` 表示系统层不设限。API Token 的 90 天 lifetime 是独立硬上限，不由 `max_share_lifetime_seconds` 控制。有效 numeric 先取非 `null` 用户 override，否则取 Group 值，再与非零系统硬上限取更严格值。`GET /api/v1/me/policy` 同时返回来源版本、最终 capability、最终 numeric 和系统硬上限，避免客户端把 Group 原值误当成最终授权。

两个系统 Group 的 `system_key` 分别为 `default_admin` 和 `default_user`。它们不能删除。fresh bootstrap 管理员必须进入 `default_admin`；v6 到 v7 transition 按 transition 时的 role 把 `admin` 放入 `default_admin`、`user` 放入 `default_user`。以后 role 变化不自动变更 Group。每个账号，包括管理员，始终恰好一条 membership。两个默认 Group 初始均为 `active`，七项 capability 全为 `true`，七项 numeric 全为 `0`，以保持当前行为。

### 精确 route inventory

| Method | Path | 请求 | 成功响应 |
|---|---|---|---|
| GET | `/api/v1/groups` | `before_id`、`limit` | `groups`、`has_more`、`next_before_id` |
| POST | `/api/v1/groups` | `name`、`status`、完整 `capabilities`、完整 `numeric_limits` | `201` + `group` |
| GET | `/api/v1/groups/{groupID}` | 无正文 | `group` |
| PUT | `/api/v1/groups/{groupID}` | `expected_policy_version`、`name`、`status`、完整 `capabilities`、完整 `numeric_limits` | 更新后的 `group` |
| DELETE | `/api/v1/groups/{groupID}` | 无正文 | `deleted_group_id` |
| GET | `/api/v1/users` | `before_id`、`limit` | `users`、`has_more`、`next_before_id` |
| POST | `/api/v1/users` | `username`、`password`、必填 `group_id` | `201` + ordinary active `user` |
| PUT | `/api/v1/users/{userID}/status` | 仅 `status` | 更新后的 `user` |
| PUT | `/api/v1/users/{userID}/group` | 仅 `group_id` | 更新后的 `user` |
| GET | `/api/v1/users/{userID}/policy-override` | 无正文 | `policy_override` |
| PUT | `/api/v1/users/{userID}/policy-override` | `expected_policy_version` 和完整 nullable replacement | 更新后的 `policy_override` |
| DELETE | `/api/v1/users/{userID}/policy-override` | 无正文 | 全部字段已清空的 `policy_override` |
| GET | `/api/v1/me/policy` | 无正文 | `policy` |
| GET | `/api/v1/tokens` | `before_id`、`limit` | 不含 secret 的 `tokens`、`has_more`、`next_before_id` |
| POST | `/api/v1/tokens` | `name`、非空 `scopes`、必填 `expires_at` | `201` + `token` 和一次性 `secret` |
| DELETE | `/api/v1/tokens/{tokenID}` | 无正文 | `revoked_token_id` |

Group PUT 是完整替换，遗漏任一策略字段为 `400`。`expected_policy_version` 必须等于当前 Group 版本，成功后版本递增；不匹配返回 `409 conflict`，响应不回显提交的过期对象。系统 Group 可更新名称、status 和策略，但不可改变 `system_key`，API 请求也不接受 `system_key`。自定义 Group 只有 membership 数量为零时才能删除；系统 Group 删除或有成员的自定义 Group 删除返回 `409 conflict`。

POST user 不接受 role 或 status，固定创建 `role=user`、`status=active` 的普通账号，并在同一事务写入必填 `group_id` membership 和全 NULL override 初始状态。目标 Group 必须存在；允许明确创建到 disabled Group，但该账号在 Group 恢复 active 前不能登录。PUT group 只更换 membership，不改变 role；role 在其他权威操作中变化时也不得隐式换组。

override 的 `policy_version` 对每个用户单调递增。新用户和 v7 transition 后的初始版本为 1、全部字段为 `null`。PUT 必须提交当前 `expected_policy_version`，成功后完整替换并递增；版本不匹配返回 `409 conflict`。DELETE 是 clear，不删除版本状态：它把全部字段原子设为 `null` 并递增版本，因此 GET 总能返回明确的全 nullable 对象。

用户 status PUT 只接受 `active` 或 `disabled`。禁用账号必须遵守最后一个可登录管理员保护，并执行 Session/API Token 撤销及 Publication/Share 终态撤销合同；重新启用不恢复旧凭据、Publication 或 Share。Group status/policy、membership、用户 role/status 或 override 的任何变更，都不能使系统不存在至少一个 `role=admin`、账号 active、Group active 且有效 `can_login=true` 的管理员，否则返回 `409 conflict`。Group 变更、Group policy 和 override 变更在下一次认证或敏感授权立即生效，但不因普通策略变化主动撤销 Session。`can_create_api_token` 只限制 POST 创建；active Session 即使该 capability 为 false 仍可列出并撤销自己的既有 Token。DELETE Token 是幂等撤销：属于当前用户的既有 Token 即使已经撤销也返回 `200`，不存在或属于其他用户统一返回 `404`。

### P1 分页

P1 的三个列表 endpoint（Group、User、Token）固定按 `id DESC` 排序，使用整数 cursor `before_id`，不用泛化的不透明 `cursor`。`before_id` 缺省表示从最新 ID 开始，提供时只返回 `id < before_id`；`limit` 默认 20、最大 100。响应必须同时包含 `has_more` 和 `next_before_id`：有下一页时后者是本页最后一个 ID，没有下一页时为 `null`。空页返回空数组、`has_more=false`、`next_before_id=null`。cursor 不得导致重复或升序重排。

### P1 状态码

| 状态 | 语义 |
|---|---|
| `200` | GET、PUT、DELETE 成功 |
| `201` | Group、User 或 Token 创建成功 |
| `400` | JSON、字段、枚举、cursor、scope、未来时间或 90 天上限校验失败 |
| `401` | Session 缺失/失效，或向 session-only P1 endpoint 提交 Bearer |
| `403` | 非管理员访问 admin endpoint、CSRF/Origin 失败、Group disabled 或有效策略拒绝 |
| `404` | Group/User/Token 不存在或不可见 |
| `409` | policy version 冲突、名称冲突、系统 Group 删除、有成员 Group 删除或最后管理员保护 |
| `429` | 请求速率限制 |
| `500` | 未预期内部错误；响应仍须脱敏且符合标准 JSON envelope |
| `503` | 权威存储暂不可用或 cutover 尚未完成 |

错误始终使用本文“标准错误”的 envelope。OpenAPI 对每个 operation 列出适用的关键状态，不能用 `default` 响应掩盖未定义行为。

## P2 Folder、Resource、Tag 和文件上传 API

本节与 `docs/openapi-v1.yaml` 共同冻结最小 P2 surface；P1 的 method、path、分页、认证和 schema 均保持不变。P2 不增加 Folder 或 Resource DELETE，不增加回收、恢复或物理删除动作；这些状态转换属于 P6。P2 文件上传也不接受 `publish` query、multipart part、JSON 字段或 Header；后续 P7 只能通过独立图片 route 扩展，不能修改 P2 上传合同。

P1 和 P2 的 JSON ID 都是正的 JSON `int64` number，不是字符串。path、query 和 Header 中的 ID 使用无正号、无前导零的规范正十进制，并且必须落在 `1..9223372036854775807`。JSON 请求继续拒绝未知字段、重复 key、错误类型和尾随内容；P2 还拒绝未知或重复 query 参数。GET 和无请求 schema 的 DELETE 不接受请求正文。

P2 的全部 JSON 成功和错误响应继续设置 `Content-Type: application/json`、`Cache-Control: no-store` 和 `X-Content-Type-Options: nosniff`。所有对象都限定为当前用户所有；语法正确但不存在、属于其他用户或调用者不可观察的 Folder、Resource、Tag 统一返回 `404 not_found`。

### P2 认证矩阵

| Endpoint | 认证和授权 |
|---|---|
| Folder、Resource 和 Tag 的全部 endpoint | 仅 active 用户的浏览器 Session；Bearer 一律 `401` |
| `POST /api/v1/uploads/files` | 浏览器 Session 或 `gfp_v2_` Bearer 二选一 |

P2 的 Session GET 只要求当前 scheme 的有效 Session。所有 Session POST、PUT、DELETE，包括 Session 文件上传，还要求当前 scheme 的 CSRF Cookie、完全匹配的 `X-CSRF-Token` 和精确同源 `Origin`；CSRF 或 Origin 失败返回 `403 permission_denied`。Group disabled 或有效 `can_login=false` 在认证时立即拒绝。

Session 上传要求有效 `can_upload_web=true`。Bearer 只允许出现在 `POST /api/v1/uploads/files`，必须是未过期、未撤销且绑定当前 auth version 的 `gfp_v2_` Token，同时包含 `upload:file` scope，并且用户当前有效策略必须有 `can_upload_api=true`。缺少或无效凭据返回 `401 unauthenticated`；有效凭据缺 scope、capability 或被 Group 状态拒绝返回 `403 permission_denied`。Bearer 上传不要求 Cookie、CSRF 或 Origin；请求即使同时携带环境 Cookie，也只按 Bearer actor 授权，Session 不能补足缺失 scope 或 capability。

所有成功的 P2 POST、PUT、DELETE 都必须在修改 `m4_*` 权威状态的同一数据库事务中追加 actor、认证方式、target、before/after 和 request ID 完整的认证审计事件；审计写入失败使业务事务失败。

### P2 精确 route inventory

| Method | Path | 请求 | 成功响应 |
|---|---|---|---|
| GET | `/api/v1/folders` | 可选 `parent_id`；省略表示根目录的直接子目录 | `folders` |
| POST | `/api/v1/folders` | `name`，可选 `parent_id`；省略表示根目录 | `201` + `folder` |
| GET | `/api/v1/folders/root` | 无正文 | 当前用户的 `folder` 根对象 |
| GET | `/api/v1/folders/{folderID}` | 无正文 | `folder` |
| PUT | `/api/v1/folders/{folderID}` | 完整 `name` + `parent_id` | 更新后的 `folder` |
| GET | `/api/v1/resources` | `cursor`、`limit`、`folder_id`、`q`、`tag_id`、`type`、`state` | `resources`、`has_more`、`next_cursor` |
| GET | `/api/v1/resources/{resourceID}` | 无正文 | `resource` |
| PUT | `/api/v1/resources/{resourceID}` | 完整 `folder_id`、`name`、`title`、`description`、`tag_ids` | 更新后的 `resource` |
| PATCH | `/api/v1/resources/{resourceID}` | `action=move` + `folder_id`，或 `action=add_tags/remove_tags` + 非空 `tag_ids` | 更新后的 active `resource` |
| GET | `/api/v1/tags` | 无 query 或正文 | `tags` |
| POST | `/api/v1/tags` | 仅 `name` | `201` + `tag` |
| GET | `/api/v1/tags/{tagID}` | 无正文 | `tag` |
| PUT | `/api/v1/tags/{tagID}` | 仅 `name` | 更新后的 `tag` |
| DELETE | `/api/v1/tags/{tagID}` | 无正文 | `deleted_tag_id` |
| POST | `/api/v1/uploads/files` | 一个 multipart `file` part 和冻结 Header metadata | `201` + `resource` |

### Folder

每个用户恰好一个根对象。`GET /api/v1/folders/root` 返回它；根对象使用真实正 `id`，但固定 `parent_id=null`、`name=null`。普通 Folder 固定正 `parent_id` 和非空 `name`。`GET /api/v1/folders/{folderID}` 可以按真实 ID 读取根对象或普通 Folder。

`GET /api/v1/folders` 只返回一层 active 普通子目录，不递归，也绝不把根对象放入 `folders` 数组。省略 `parent_id` 时服务端使用当前用户根目录；显式提交根 ID 得到同一结果。结果按 binary `name ASC, id ASC` 排序，不分页。P2 的 Folder GET 只暴露 active Folder；recycled Folder 在 P6 定义管理语义前按不可观察对象返回 `404`。

Folder POST 的 `parent_id` 省略时使用根目录；出现时必须是当前用户的 active 根或普通 Folder。PUT 是完整重命名加移动，`name` 和 `parent_id` 都必须出现；移到根目录时提交从 root endpoint 取得的根 ID，不使用 `null`。根对象不能 POST 创建、PUT 移动/重命名或 DELETE。普通 Folder 名称是去除首尾 Unicode whitespace 后仍与原值相同、无 control character、无 `/`、`\` 或 NUL 的 1 到 255 个 Unicode scalar value；同一 parent 下按 binary 精确值唯一。重名、移动到自身或后代、尝试修改根对象返回 `409 conflict`，且不得部分更新。

P2 没有 `DELETE /api/v1/folders/{folderID}`。Folder recycle 和其包含对象的处置必须等待 P6 合同，不能用 PUT、特殊名称或移动到隐藏目录模拟删除。

### Resource

P8 批量增量：PATCH 仅 owner 浏览器 Session（管理员同样仅操作自己的资源），要求 CSRF/Origin；无 query，规范 Resource ID，严格 JSON、32KiB 上限，拒绝未知/重复字段、null、非正数 ID 和空/重复/乱序标签集合（最多100个）。move 请求仅 action/folder_id，标签请求仅 action/tag_ids；在既有写事务中锁定并读取当前 metadata，移动保留名称、标题、描述和全部标签，添加/移除保留其余标签及全部非目标字段。目标 Folder/Tag 必须属于当前用户。复用 resource_v2.replace 审计和提交校验；无变化返回200及当前资源，不新增审计。回收仍复用 DELETE 并撤销 Publication/直接 Share。

三视图批量 UI 每批最多100个已选资源，按顺序独立请求/事务，没有整批原子性。仅全选已加载项；翻页保留，提交筛选/目录/会话切换清空；回收先展示数量及目标确认。按项展示成功、失败、未执行、结果不确定；500/网络/异常合同等写结果只对原ID GET复查，确认目标字段/回收状态才算已完成，404不能证明回收成功。未确认写入保持Session内目标锁，停止剩余项，不自动重发；401/限流/忙也停止后续项，已成功结果保留。

P8 图片读取增量：`GET /api/v1/resources/{resourceID}/preview` 仅当前 active 浏览器 Session，复用所有者/管理员原始下载权限；拒绝 Bearer（包括同时带 Cookie），无 query/body/Range，canonical Resource ID。仅可信已检测 JPEG/PNG/GIF/静态 WebP 或既有受限历史 PNG 证明返回 `200`、可信 image Content-Type 与 inline disposition；非图片、非所属资源或已回收对象隐藏式404。完整 Blob hash 校验后、首字节前重新验证 Session、资源状态/identity/MIME，复用原始下载流量预留、实际字节结算和带宽限制，记入 Resource owner，无 Share/Publication计数或创建。响应 no-store/nosniff/no-referrer，不提供 ETag/304；错误和容量/流量拒绝沿用下载合同。

网页公开/私有均提供列表、卡片、图片画廊。画廊切换到服务端图片筛选后从首页读取，不把客户端当前页筛选当完整结果；切出保留图片条件，重置恢复全部类型。图片懒加载，失败有明确占位，切换会话清除私有图片节点。公开画廊使用已有 raw 路径，按 raw 合同增加原图下载/流量计数与处理缓存。

Resource JSON 精确固定返回：`id`、`folder_id`、`name`、`title`、`description`、升序唯一的 `tag_ids`、`type=file|text`、`state=active|recycled`、`size_bytes`、`created_at` 和 `updated_at`。P2 不通过 PUT 改 Blob、大小、type 或 state。

`GET /api/v1/resources` 的过滤规则：

- `folder_id` 只匹配该 Folder 的直接 Resource，不递归；省略表示所有 Folder。
- `q` 是 1 到 255 个 Unicode scalar value、无首尾 Unicode whitespace 和 control character 的 literal、binary、case-sensitive substring，同时匹配 `name`、`title` 或 `description`；`%` 和 `_` 没有通配含义。
- `tag_id` 只匹配绑定该 Tag 的 Resource。
- `type` 可为 `file`、`text` 或 `image`；file 仍包含所有文件（包括图片），image 是按已有可信 detected MIME/受限历史 PNG 证明筛选的文件子集，筛选在 keyset 分页前执行且绑定 cursor。Resource JSON 的 type 仍为 file|text；省略表示全部。
- `state` 只能是 `active` 或 `recycled`；省略固定等于 `active`。P6 上线后，`recycled` 仅表示仍可恢复的回收站对象，不包含正在清理或已物理清理的历史墓碑。
- `created_from` 与 `created_to` 分别是 UTC 创建日期的含首日与含末日界限，严格 `YYYY-MM-DD`（1970–9998 年）；结束日期不得早于开始日期。按 `[开始日 UTC 00:00, 结束日次日 UTC 00:00)` 筛选，不改变按更新时间排序。
- `publication=public|private` 仅用于 `active` Resource；public 是当前 Publication head 状态为 active，private 包括尚未发布、已取消公开或被管理员隐藏的 Resource。`state=recycled` 与 publication 组合返回 400。
- 多个过滤器使用 AND。Folder 或 Tag filter 语法正确但不存在或不属于当前用户时返回 `404`，不返回伪装的空页。

列表固定按 `updated_at DESC, id DESC` 排序，并使用不透明 cursor：

```text
?cursor={opaqueCursor}&limit=50
```

- 默认 `limit=20`，最大 `limit=100`。
- cursor 绑定当前用户、精确过滤器值、固定排序和上一页末尾位置，不能跨用户或跨过滤条件复用；`limit` 可以在下一页改变。
- cursor 是客户端不得解析、构造或持久依赖其编码的不透明翻页能力，从签发时刻起有效 15 分钟；每个 `next_cursor` 有自己的 15 分钟窗口。格式错误、篡改、过期或 binding 不匹配统一返回 `400 invalid_request`。
- `has_more=true` 时 `next_cursor` 必须是非空字符串；`has_more=false` 时必须是 JSON `null`。空页返回空数组、`false`、`null`。
- cursor 使用 keyset 位置而不是暴露数据库 ID 排序接口。一次翻页序列不是快照；并发 Resource 更新可以改变后续页成员，但服务端不得把 cursor 解释为 offset。

Resource PUT 是五个字段的原子完整替换，字段缺失或额外字段均为 `400`。`folder_id` 必须是当前用户的 active Folder（允许根）；`tag_ids` 最多 100 个、必须按数值严格升序且每项都是当前用户 Tag，因此重复或乱序都是 `400`。`name` 遵循上传文件名规则：有效 UTF-8、去除首尾 Unicode whitespace 后不变、无 control character、无 `/`、`\` 或 NUL，且为 1 到 1024 UTF-8 bytes。`title` 为 0 到 255 个 Unicode scalar value，`description` 为 0 到 4096 个 Unicode scalar value，二者都必须是有效 UTF-8 且不能包含 control character。recycled Resource 在 P6 restore 前不能替换，返回 `409 conflict`。

### Tag

Tag 名称是去除首尾 Unicode whitespace 后不变、无 control character 的 1 到 255 个 Unicode scalar value，在 owner 范围内按 binary 精确值唯一。`GET /api/v1/tags` 返回当前用户全部 Tag，按 `name ASC, id ASC` 排序，不分页。POST 创建和 PUT 完整重命名遇到名称冲突返回 `409 conflict`。

DELETE Tag 是原子关联清理而不是 Resource 删除：成功时在同一事务删除该 Tag 的全部 Resource 关联和 Tag 本身，并返回 `deleted_tag_id`；Resource 的其他字段和状态不变。不存在或不属于当前用户仍返回 `404`，因此对同一 ID 的第二次 DELETE 返回 `404`。

### 单文件 multipart 上传

```text
POST /api/v1/uploads/files
Content-Type: multipart/form-data; boundary=...
X-File-Size: 12345
X-Folder-ID: 12
X-Resource-Title: quarterly report
X-Resource-Description: source archive
X-Tag-IDs: 3,8,21
```

每次请求严格上传一个文件。multipart body 必须恰好有一个名为 `file` 的 `form-data` part，使用普通 `filename` 参数提供符合 Resource `name` 规则的名称；不接受 `filename*`、文本 metadata part、第二个 file part 或未知 part。file part 必须恰好有一个 `Content-Disposition`，并且只可再有至多一个合法 `Content-Type`；省略 part `Content-Type` 时服务端把 declared MIME 固定为 `application/octet-stream`。网页多文件上传通过有界并发重复调用，以保留每个文件独立的进度、重试和事务边界。

Header 合同：

- 下列每个 Header 最多出现一次；重复字段行或可解析为多个值的合并形式统一为 `400 invalid_request`。
- `X-File-Size` 必填，是 `0` 或无前导零的规范非负十进制 `int64`，必须与实际 file part 字节数完全相等。
- `X-Folder-ID` 可选；省略表示当前用户根目录，出现时是规范正十进制 `int64`，并且目标必须是当前用户 active Folder。
- `X-Resource-Title` 和 `X-Resource-Description` 可选；省略分别写入空字符串，出现时遵循 Resource PUT 的 title/description 规则。
- `X-Tag-IDs` 可选；省略表示空集合，出现时是最多 100 个规范正十进制 `int64` 按数值严格升序、以单个逗号连接的 canonical 字符串，不允许空项、空白、前导零、重复或乱序，例如 `3,8,21`。
- 不接受任何 `publish` Header、query、part 或由 metadata 暗示的自动 Publication。P2 上传始终创建 private Resource。

filename、Folder、Tag、声明大小、类型和 metadata 在创建 Resource 前完成校验。声明的 `X-File-Size` 超过当前有效单文件限制或 intake 2 GiB 硬上限时返回 `413 invalid_request`；完成读取后实际 file part 字节数与声明值不完全相等时返回 `400 invalid_request`。P2 不承诺把未声明的额外字节另行按较低策略上限识别为 `413`，这类已完成请求只适用精确大小不匹配合同。

`storage_quota_bytes` 和 `max_file_count` 的权威配额 ledger、reservation 和 enforcement 从 P5/v11 开始，并应用于此上传 route；配额不足返回 `403 quota_exceeded`。上传仍执行当前有效单文件限制，并检查宿主存储可用字节、inode 和配置的 watermark；这些宿主容量保护拒绝上传时返回 `507 insufficient_storage`。成功响应是 `201` 和标准 `ResourceResponse`，其中 `type=file`、`state=active`，且不包含 Publication、public URL、markdown、HTML 或 BBCode 字段。

如果文件系统提交和数据库响应之间出现 commit-unknown，上传返回 `500 commit_unknown`。响应可在顶层携带 JSON `int64` `resource_id`；客户端必须先用 `GET /api/v1/resources/{resourceID}` 查询，再决定是否重试。不得把未知结果伪装成普通失败、返回虚假 `201` 或指示客户端自动重传。

### P2 状态码

| 状态 | 语义 |
|---|---|
| `200` | P2 GET、PUT 或 Tag DELETE 成功 |
| `201` | Folder、Tag 或文件 Resource 创建成功 |
| `400` | JSON、multipart、Header、query、ID、cursor、字段或完整替换校验失败 |
| `401` | Session/Token 缺失或失效，或向 upload 之外的 P2 endpoint 提交 Bearer |
| `403` | CSRF/Origin、Group、scope、capability 或上传存储配额拒绝 |
| `404` | 当前用户不可观察的 Folder、Resource 或 Tag |
| `409` | 名称唯一性、Folder cycle/root mutation 或 recycled Resource mutation 冲突 |
| `413` | 声明的 `X-File-Size` 超过有效单文件大小或 intake 硬上限 |
| `429` | 请求或上传并发/速率限制；可能返回 `Retry-After` |
| `500` | 脱敏内部错误，或上传 `commit_unknown` |
| `503` | 权威存储不可用或 v8 authority cutover 尚未完成 |
| `507` | 上传触发宿主可用字节、inode 或 watermark 容量保护 |

对应错误码固定为：`400/413 -> invalid_request`、`401 -> unauthenticated`、普通 `403 -> permission_denied`、上传配额 `403 -> quota_exceeded`、`404 -> not_found`、`409 -> conflict`、`429 -> rate_limited`、普通 `500 -> internal_error`、不确定上传 `500 -> commit_unknown`、`503 -> service_unavailable`、`507 -> insufficient_storage`。

OpenAPI 对每个 P2 operation 显式列出适用状态，不使用 `default`。不适用的状态不能作为业务分支随意返回。

## P3 Publication 和公开读取 API

本节与 `docs/openapi-v1.yaml` 共同冻结 P3/v9 Publication surface；P1 和 P2 的 method、path、认证、分页、请求和响应 schema 均保持不变。合同不构成前端、生成 client 或正式宿主验收已完成的证明。P7-B1/B2 已新增独立图片上传和原子 `publish=true`；PicGo/Typora/curl 真实客户端上传验收可跳过，不属于 V1 发布必过项，未执行不得标为通过；不能向冻结的 P2 `POST /api/v1/uploads/files` 增加字段、Header、query 或 multipart part。

P3 的 JSON ID 继续使用正 JSON `int64` number。`publicationID` path 参数是 `1..9223372036854775807` 内无正号、无前导零的规范正十进制。`publicID` 精确为 43 个无 padding base64url 字符，字符集固定为 `[A-Za-z0-9_-]`。所有 P3 query 都拒绝未知参数、重复参数、无效 UTF-8 和错误编码；JSON 继续拒绝未知字段、重复 key、错误类型和尾随内容。未定义请求字段的 action POST 必须是零字节正文；`{}`、`null`、空白和任意其他正文均返回 `400 invalid_request`。

所有 P3 JSON 成功和错误响应设置 `Content-Type: application/json`、`Cache-Control: no-store` 和 `X-Content-Type-Options: nosniff`。错误使用标准 envelope，不使用 `default` 响应。

### P3 精确 route inventory

| Method | Path | 认证 | 请求 | 成功响应 |
|---|---|---|---|---|
| GET | `/` | 匿名 | 无 query 或正文 | 公开主页 shell |
| GET | `/api/v1/publications` | 匿名 | 严格 `q`、`type`、`tag`、`publisher`、`sort`、`cursor`、`limit` | `publications`、`has_more`、`next_cursor` |
| GET | `/api/v1/publications/{publicID}` | 匿名 | 无 query 或正文 | `publication`；成功记录一次 view |
| GET | `/r/{publicID}` | 匿名 | 无 query 或正文 | 公开详情页 shell |
| GET | `/u/{publicID}/{safeFilename}` | 匿名 | 可选 `Range`，但有效目标提交它时拒绝 | `200` attachment 正文 |
| HEAD | `/u/{publicID}/{safeFilename}` | 匿名 | 可选 `Range`，但有效目标提交它时拒绝 | 与成功 GET 相同的 metadata headers，无正文/事件 |
| GET | `/api/v1/resources/{resourceID}/publication` | Resource owner 浏览器 Session | 无 query 或正文 | `resource_id`、nullable `publication` head、nullable `active_block` |
| POST | `/api/v1/resources/{resourceID}/publication` | Resource owner 浏览器 Session | 真正空正文 | `201` + 新 active generation 的 management state |
| POST | `/api/v1/publications/{publicationID}/unpublish` | Resource owner 浏览器 Session | 真正空正文 | `200` + management state |
| POST | `/api/v1/publications/{publicationID}/republish` | Resource owner 浏览器 Session | 真正空正文 | `200` + management state |
| POST | `/api/v1/publications/{publicationID}/rotate` | Resource owner 浏览器 Session | 真正空正文 | `200` + management state |
| POST | `/api/v1/admin/resources/{resourceID}/publication` | 管理员浏览器 Session | 真正空正文 | `201` + 新 active generation 的 management state |
| POST | `/api/v1/admin/publications/{publicationID}/hide` | 管理员浏览器 Session | 真正空正文 | `200` + management state |
| POST | `/api/v1/admin/publications/{publicationID}/unhide` | 管理员浏览器 Session | 真正空正文 | `200` + management state |
| POST | `/api/v1/admin/publications/{publicationID}/revoke` | 管理员浏览器 Session | 仅 `reason` | `200` + head 已清除且 block active 的 management state |
| POST | `/api/v1/admin/publications/{publicationID}/rotate` | 管理员浏览器 Session | 真正空正文 | `200` + management state |
| POST | `/api/v1/admin/resources/{resourceID}/publication-block/clear` | 管理员浏览器 Session | 仅 `publish` boolean | `200` + management state |

`GET /` 保持无需登录的公开主页 shell。`GET /r/{publicID}` 只返回页面 shell，不自身增加 view；页面读取成功的 JSON detail 才形成一次 view，避免 shell 和 JSON 各计一次。环境 Cookie 或 Authorization 不改变匿名读取的准入结果。

管理员单对象读取增量：`GET /api/v1/admin/resources/{resourceID}` 仅管理员浏览器 Session，拒绝 Bearer（包括同时携带 Cookie），不接受 query 或正文；成功为 `200` JSON/no-store，精确返回列表单项 `{owner_user_id, resource, publication_state}`，两个嵌套 Resource ID 均绑定路径目标。普通用户 `403`、未知 ID `404`、非规范 ID/query/body `400`。包括 recycled、disabled owner 和 purge 生命周期保留 metadata，读取不增加访问计数，也不赋予下载权限；用于管理员治理写结果的精确只读复查。

管理员网页治理不自动重发不确定 POST。hide/unhide/rotate/revoke/仅 clear 的 GET 复查绑定原 Resource、owner、Publication ID、原/新 public ID、creator、创建时间和期望 block/reason；不匹配或读取失败保持写锁。代发布或 clear+publish 若未收到可信的新代次身份，GET 可展示当前观察结果，但不凭“存在 active head”认定本次请求成功，继续写锁并要求人工核对后重新建立会话。`409` 可只读刷新目标供重新编辑，不自动再次 mutation。

### P3 认证和授权

Publication management 只接受当前 scheme 的浏览器 Session。任何 Bearer `Authorization` 都返回 `401 unauthenticated`，即使请求同时携带有效 Cookie。所有 mutation 还要求当前 scheme 的 CSRF Cookie、完全匹配的 `X-CSRF-Token` 和精确同源 `Origin`；失败返回 `403 permission_denied`。

management GET 只对 Resource owner 可见；不存在或非自己 Resource 使用隐藏式 `404 not_found`。响应精确包含：

- `resource_id`：Resource 的 JSON `int64` ID。
- `publication`：当前 head 指向的 management Publication，或没有 head 时为 `null`。
- `active_block`：当前 Resource-wide admin block 的 `reason` 和 `blocked_at`，或没有 active block 时为 `null`。

block reason 只出现在 owner management GET、管理员 Resource 列表/单对象读取、admin management mutation 响应和审计中，绝不进入匿名列表、detail、页面、raw header 或错误消息。

owner create 只在 Resource 没有 head 且没有 active block 时创建第一代或新一代 active Publication；要求当前 `can_publish_public=true`。owner unpublish 要求 owner 身份和当前 `active`，但不检查 `can_publish_public`。owner republish 要求当前 `unpublished` 和当前 `can_publish_public=true`；它恢复同一 generation 和 public ID。owner rotate 要求当前 `active|unpublished` 和当前 `can_publish_public=true`。owner 面对自己的 hidden 或其他不适用状态时只能通过 management GET 观察，action 返回 `409 conflict`；不能操作 revoked terminal row。非 owner 对 owner action target 一律得到隐藏式 `404`。

admin publish 只能使用显式 `/api/v1/admin/resources/{resourceID}/publication`，是对 owner `can_publish_public` 的明确 override；它仍要求 Resource owner 账号 active 且 Resource active。该 endpoint 只在没有 head 和 active block 时创建新 generation，不能把 owner-unpublished generation 重新激活；存在任何 head 或 active block 均返回 `409 conflict`。generation creator 是执行该请求的管理员，因此公开 `publisher` 是该管理员用户名。

admin hide 只允许 `active -> hidden`，admin unhide 只允许 `hidden -> active`。admin revoke 接受 `active|unpublished|hidden` 任一非终态，原子改为 `revoked`、清除 head 并写入 active Resource-wide block；`revoked` 是终态，重复或其他不适用状态返回 `409`。admin rotate 只允许 `active|unpublished`，不允许 hidden。管理员不存在的 Resource 或 Publication 返回 `404`。

revoke body 精确为 `{ "reason": string }`。`reason` 必须是有效 UTF-8 的 1 到 1024 个 Unicode scalar value，不能包含 control character，且去除首尾 Unicode whitespace 后必须与原值相同。clear body 精确为 `{ "publish": boolean }`：`false` 只清除 active block；`true` 在一个事务中清除 block 并创建新 active generation/new public ID，且要求 owner 账号和 Resource 当前 active。admin clear/publish 不检查 owner `can_publish_public`。没有 active block、请求状态冲突或 block/state 竞争失败返回 `409`。

### 状态、generation 和 public ID

状态机精确为：

```text
absent -> active                         owner/admin create new generation
active -> unpublished                   owner unpublish
unpublished -> active                   owner republish, same generation/public ID
active|unpublished -> same state        owner/admin rotate, same generation/new public ID
active -> hidden                        admin hide
hidden -> active                        admin unhide
active|unpublished|hidden -> revoked    system/admin revoke; terminal; clear head
revoked generation -> no transition     later publish creates another row/generation
```

每个 Resource 最多一个 head。head 可以指向 `active|unpublished|hidden`，绝不能指向 `revoked`。public ID 每次签发都全局唯一；rotate 永久 supersede 旧 ID，旧/superseded ID 立即 `404`、绝不恢复或复用。rotate 不改变 Publication row、generation、state、counter 或 `published_at`。terminal revoke 后的新发布建立新 row、新 generation、新 public ID，view/download counter 从零开始。`published_at` 是 generation 创建时间，通过 unpublish/republish、hide/unhide 和 rotate 均不改变。`publisher` 是 generation creator，后续状态变化和 rotate 不改变 creator。

owner `can_publish_public` 只控制 owner create、republish 和 rotate，不控制 owner unpublish，也不参与匿名读取。Group disabled 或 capability 收紧不会撤销或隐藏既有 active Publication。账号 disabled 或 Resource recycle 必须在权威事务中把当前非终态 Publication 改为 revoked 并清除 head；这种 system revoke 不写 admin block。账号重新启用或 Resource restore 不恢复旧 generation，之后只能显式创建新 generation。

### 匿名查询和响应

`GET /api/v1/publications` 只接受以下 query；省略的 filter 不参与筛选，所有提供的 filter 使用 AND：

- `q` 与 P2 严格形式相同：有效 UTF-8、1 到 255 个 Unicode scalar value、无 control character、无首尾 Unicode whitespace。它是 binary、case-sensitive literal substring，同时匹配当前 Resource `name`、`title`、`description`、任一当前 Tag binary name 或 generation creator 的 username；`%` 和 `_` 没有通配含义。
- `type` 为公开展示分类 `file|text|image`。`image` 对应已有 raw inline 规则允许的已验证 JPEG/PNG/GIF/静态 WebP 或有受限生成器证明的历史 PNG；`file` 排除这些图片，`text` 保持文本 Resource。省略时包含全部分类。筛选在数据库分页前执行，不从文件名/扩展名或客户端当前页推断；私有 Resource 的 kind/type 合同仍为 `file|text`。
- `tag` 是 Tag 名称的 binary 精确匹配，使用 1 到 255 Unicode scalar、无 control、无首尾 Unicode whitespace 的严格形式。
- `publisher` 是 generation creator username 的 binary 精确匹配，使用有效 UTF-8、无 control、无首尾 Unicode whitespace 的严格形式。
- `sort` 只能为 `latest|views|downloads`，默认 `latest`。
- `cursor` 是客户端不得解析的不透明 keyset cursor；`limit` 默认 20、最小 1、最大 100。

排序键固定为：

```text
latest:    published_at DESC, publication id DESC
views:     view_count DESC, published_at DESC, publication id DESC
downloads: download_count DESC, published_at DESC, publication id DESC
```

内部 publication ID 只作稳定 tie-breaker，绝不进入公开响应。cursor 从签发时起有效 15 分钟，绑定所有 filter 的精确 presence/value、精确 sort 和上一页位置；它不能跨 filter/sort 复用，也不是 offset。与 P2 相同，`limit` 可在后续页改变，每个 `next_cursor` 有自己的 15 分钟窗口。格式错误、篡改、过期或 binding 不匹配返回 `400 invalid_request`。`has_more=true` 时 `next_cursor` 是非空字符串；`has_more=false` 时为 JSON `null`。空页返回空数组、`false`、`null`。翻页序列不是快照；并发可见性或 counter 变化可以改变后续页成员，但服务端不得退化为 offset。

每个公开 Publication 对象精确且只返回以下字段，不返回内部 User、Resource 或 Publication ID，也不返回 block reason：

```text
public_id
name
title
description
tags              string array, binary ascending
type              file|text|image (public display classification)
publisher         generation creator username string
size_bytes
view_count
download_count
published_at
detail_path       /r/{publicID}
raw_path          /u/{publicID}/{safeFilename}
```

成功的 `GET /api/v1/publications/{publicID}` 持久记录一个 stable view event；list、`/r` shell、失败 detail、raw 和 HEAD 不增加 view。只有满足全部公开可见性条件才返回 list/detail/page/raw：请求 ID 是已签发且当前 unsuperseded 的 ID；它对应当前 head；Publication 为 active；Resource 和 Resource owner 账号 active；原始 Blob 为 accounted。匿名准入不读取 Group status 或 `can_publish_public`。任一无效、未知、superseded、非 head、unpublished、hidden、revoked、recycled、账号 disabled 或 Blob 非 accounted 情况都统一 `404` 并设置 `Cache-Control: no-store`。

公开列表与 detail 的 `type` 使用同一服务端图片分类；声明 image MIME 而未验证的普通上传仍为 file。图片候选仍执行既有 Blob/intake 审计绑定校验，篡改 detected MIME 不能得到合法图片响应。网页提交筛选后保存当次全部条件，load-more 不读取未提交草稿；新提交/reset 从无 cursor 首页开始，append 失败保留已显示页并提供重试。

### 公开 attachment

`GET /u/{publicID}/{safeFilename}` 对普通文件保持 attachment：响应包含 `Content-Disposition: attachment`、当前 Resource 的安全文件名、`Content-Type: application/octet-stream`、`Content-Length`、`Cache-Control: no-store`、`X-Content-Type-Options: nosniff` 和 `Referrer-Policy: no-referrer`。只有 `detected_mime` 与不可变 intake 审计一致的 JPEG、PNG、GIF 或静态 WebP，或由当前受限生成器证明的历史 PNG，才使用对应图片类型 inline，并返回 `Cache-Control: public, max-age=60, must-revalidate`、强 ETag、`Access-Control-Allow-Origin: *` 和 `Cross-Origin-Resource-Policy: cross-origin`。动画 WebP 和其他不支持的内容保持 attachment-only。URL 中的 `safeFilename` 不是查找、授权或 disposition authority。

raw GET 在所有 visibility 和 prewrite 检查成功后，于 `200` write intent 提交时持久记录一个 stable download event 并增加 generation counter；Blob 打开等 prewrite 失败不计数。write intent 后即使客户端断开或正文写失败也保守计一次。有效 inline 图片的 `If-None-Match` 精确命中必须先重新确认当前可见性和 Blob，再返回无正文 `304`；该路径不创建流量 reservation、不增加下载次数。HEAD 执行相同 visibility/prewrite metadata 检查并返回成功 GET 的 metadata，但没有正文、view/download event 或 counter 变化。

P3 不支持 `Range`。服务端先完成 public visibility 解析：无效 target 即使携带 `Range` 仍为隐藏式 `404`；有效 target 的 GET/HEAD 携带任意 `Range` 返回 `400 invalid_request`，且 HEAD 不返回错误正文。P3 永不返回 `206`。

### P3 状态码

| 状态 | 语义 |
|---|---|
| `200` | 匿名 list/detail/page/raw/HEAD、management GET 或 Publication action 成功 |
| `201` | owner/admin 创建第一代或新 generation 成功 |
| `400` | query、cursor、ID、JSON、reason、Range 或非空 empty-body action 校验失败 |
| `401` | Session 缺失/失效，或向任一 management endpoint 提交 Bearer |
| `403` | 非管理员、CSRF/Origin、Group/session policy 拒绝 |
| `404` | public target 统一隐藏；owner 对象不存在/非 owner；admin 对象不存在 |
| `409` | state、head、active block 或并发状态冲突；revoked terminal row action |
| `429` | 请求速率限制 |
| `500` | 脱敏内部错误 |
| `503` | 权威存储不可用或 v9 authority 尚未可服务 |

对应错误码固定为：`400 -> invalid_request`、`401 -> unauthenticated`、`403 -> permission_denied`、`404 -> not_found`、`409 -> conflict`、`429 -> rate_limited`、`500 -> internal_error`、`503 -> service_unavailable`。

## P4 Share v2 API

本节与 `docs/openapi-v1.yaml` 共同冻结 P4/v10 surface。P1-P3 的 method、path、认证和 schema 保持不变。P4 不保留历史无前缀 Share 管理 adapter 或历史 `GET /s/{gfs_v1_token}` 直接下载兼容语义。只有 v10 authority cutover 后创建的规范 `gfs_v2_` Share token 可以进入本节匿名路由。

P4 JSON 中的 Share、Resource 和 Folder ID 都是正 JSON `int64` number，不是字符串。path 和 query ID 是无正号、无前导零的规范正十进制。`shareToken` 精确为 `gfs_v2_` 加 43 个无 padding base64url 字符；格式错误、历史 `gfs_v1_`、未知或失效 token 在匿名路由统一隐藏为 `404`。JSON 和 query 继续拒绝未知字段或参数、重复项、错误类型、无效 UTF-8 和尾随内容。

### 精确 route inventory

| Method | Path | 认证 | 请求 | 成功响应 |
|---|---|---|---|---|
| GET | `/api/v1/shares` | owner 浏览器 Session | `before_id`、`limit` | 不含 capability 的 `shares`、`has_more`、`next_before_id` |
| POST | `/api/v1/shares` | owner 浏览器 Session | `target_type`、`target_id`、`expires_at`、`max_downloads` | `201` + `share`、一次性 `detail_url`、nullable `download_url` |
| DELETE | `/api/v1/shares/{shareID}` | owner 浏览器 Session | 真正空正文 | `revoked_share_id` |
| GET | `/s/{shareToken}` | 匿名 capability | 无 query 或正文 | Share 页面 shell；成功记一次 page view |
| GET | `/s/{shareToken}/metadata` | 匿名 capability | 无 query 或正文 | 当前 Share metadata；不记 page view |
| GET | `/s/{shareToken}/entries` | 匿名 capability | `folder_id`、`cursor`、`limit` | 文件夹当前层级 entries |
| GET | `/s/{shareToken}/thumbnail` | 匿名 capability | 可选 `Range`，有效 thumbnail 提交时拒绝 | 单文件 Share 的安全 thumbnail |
| GET | `/s/{shareToken}/download` | 匿名 capability | 可选 `Range`，有效目标提交时拒绝 | 单文件 Share attachment |
| HEAD | `/s/{shareToken}/download` | 匿名 capability | 可选 `Range`，有效目标提交时拒绝 | 单文件 metadata，无正文/计数 |
| GET | `/s/{shareToken}/files/{resourceID}/thumbnail` | 匿名 capability | 可选 `Range`，有效 thumbnail 提交时拒绝 | 动态文件夹成员的安全 thumbnail |
| GET | `/s/{shareToken}/files/{resourceID}/download` | 匿名 capability | 可选 `Range`，有效成员提交时拒绝 | 动态文件夹成员 attachment |
| HEAD | `/s/{shareToken}/files/{resourceID}/download` | 匿名 capability | 可选 `Range`，有效成员提交时拒绝 | 动态成员 metadata，无正文/计数 |

P4 不增加单 Share management GET/PUT/PATCH、管理员 Share override route、密码、开始时间、ZIP、thumbnail HEAD、条件请求、通用 CORS、Range 或隐式 OPTIONS。账号禁用和 Resource recycle 的系统撤销仍在对应权威事务内执行，不通过新增匿名或管理员 HTTP route 模拟。

### 管理认证和授权

三个 management endpoint 都只接受当前 scheme 的浏览器 Session；任何 Bearer `Authorization` 都返回 `401 unauthenticated`。POST 和 DELETE 还要求当前 scheme 的 CSRF Cookie、完全匹配的 `X-CSRF-Token` 和精确同源 `Origin`。Group disabled 或 Session 当前不可认证返回 `403`。

GET 只列出当前用户所拥有 target 上的当前和历史 Share，按 `id DESC` 排序；`before_id` exclusive，`limit` 默认 20、最大 100，分页响应规则与 P1 相同。P4 没有管理员代建或跨 owner 列表；管理员账号只能按普通 owner 身份管理自己拥有 target 的 Share。POST 要求当前 `can_create_private_share=true`；folder target 还要求 `can_share_folder=true`。取消这些 capability 只阻止后续创建，不撤销既有 Share，也不阻止 owner 撤销自己的 Share。

target 必须是当前 owner 的 active Resource 或 active Folder。一个 target 可以有多个独立 Share。DELETE 可以把 owner 的任一尚未撤销 Share 终态撤销，包括已经过期的历史行；重复撤销、非 owner 或不存在对象统一 `404`。撤销不恢复、轮换或重新显示原 token。

### 创建和管理响应

创建请求精确为：

```json
{
  "target_type": "resource",
  "target_id": 456,
  "expires_at": "2026-09-30T12:00:00Z",
  "max_downloads": 10
}
```

`expires_at` 必填，必须是严格未来的 UTC RFC 3339 时间，且不能超过创建时当前有效 `max_share_lifetime_seconds`；系统硬上限始终为 31536000 秒。`max_downloads` 字段也必填：`null` 表示不限次数，正整数表示有限次数，`0` 非法。当前有效 `max_share_downloads` 非零时，请求必须提交不超过该上限的正整数；只有有效上限为 `0` 时才允许 `null`，此时用户仍可主动选择任意正的有限值。

创建响应示例：

```json
{
  "share": {
    "id": 123,
    "target_type": "resource",
    "target_id": 456,
    "sharer_display_name": "alice",
    "status": "active",
    "expires_at": "2026-09-30T12:00:00Z",
    "revoked_at": null,
    "max_downloads": 10,
    "consumed_downloads": 0,
    "remaining_downloads": 10,
    "page_views": 0,
    "created_at": "2026-09-01T12:00:00Z"
  },
  "detail_url": "http://host/s/gfs_v2_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  "download_url": "http://host/s/gfs_v2_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA/download"
}
```

resource target 的 `download_url` 非空；folder target 固定为 `null`，因为 V1 不提供 ZIP。URL 只能从已经验证的 request authority 构造，不能直接信任未经验证的 Host 或 forwarding header。完整 capability 只在创建成功响应，以及已经由同一 token 授权的匿名 metadata/entries 响应中出现；管理列表及后续 mutation 响应不得返回 token、HMAC、key ID、详情 URL 或下载 URL。用户丢失创建响应后只能创建新 Share。

management `status` 是服务端当前时间导出的 `active|expired|revoked`，其中 `revoked` 优先于 `expired`；它不是第二个持久状态源。active 有限策略的 `remaining_downloads` 等于 `max(0, max_downloads-consumed_downloads-reserved_downloads)`；expired 或 revoked 的有限策略固定返回 `0`，因为不能再准入；无限策略在任何状态都返回 `null`。内部 `reserved_downloads` 不直接返回。`consumed_downloads` 是同步下载授权计数；页面不得用展示 counter 反向决定 admission。

### 匿名 metadata 和动态 entries

`GET /s/{shareToken}` 只在 Share、owner 账号和根 target 当前有效时返回本地 Share 页面 shell，并在同一确定结果中以 stable event 增加一次 `page_views`。metadata、entries、thumbnail、HEAD、直接下载、静态资源和任何失败请求不增加 page view。环境 Cookie 或 Authorization 被忽略，不能扩大或缩小 bearer capability 的范围。

metadata 对 resource target 返回名称、大小、类型、nullable thumbnail URL 和非空直接下载 URL；对 folder target 返回目录名，并把大小、类型、thumbnail URL 和 download URL 固定为 `null`。根目录的名称可以是 `null`。两种响应都返回分享者显示名快照、创建/过期时间、页面访问次数、已消耗/最大/剩余下载次数。下载次数耗尽只使新的 GET download admission 返回隐藏式 `404`；详情页、metadata 和 entries 仍可读取并显示剩余次数为零。到期、撤销、owner 账号 disabled 或根 target recycled 则使全部匿名 Share route `404`。

文件夹浏览固定为：

```text
GET /s/{shareToken}/entries?folder_id={folderID}&cursor={cursor}&limit={limit}
```

省略 `folder_id` 表示 Share 根；显式根 ID 也允许。目标必须是根本身或请求时仍在根下的 active 后代。响应含 `current_folder`、nullable `parent_folder`、`folders`、`files`、`has_more` 和 `next_cursor`。分页序列先按 entry kind（folder 在 file 前），再按 binary `name ASC, id ASC`；默认 `limit=50`、最大 100。cursor 是 15 分钟不透明 keyset cursor，绑定当前 Share、当前 folder、固定排序和上一页位置；`limit` 可改变。语法错误、篡改、过期或 binding 不匹配为 `400`，语法正确但不在当前动态树中的 folder 为 `404`。

每个 file entry 使用 JSON number `resource_id`，并返回当前名称、大小、类型、nullable `thumbnail_url` 和由同一 token 构成的 `download_url`。列表不是授权快照；每次 thumbnail/download/HEAD 都重新执行动态成员 admission。新增到树中的文件立即可见；移出、回收或删除后，保留的旧 URL 立即 `404`。V1 不递归下载目录，也不返回 ZIP URL。

### Thumbnail

P4 冻结 capability-bearing thumbnail route，但不提前实现 P7 的图片上传、解码或 derivative 生成。只有已经存在、原图格式被服务端识别为 JPEG、PNG、GIF 或静态 WebP 且通过安全 derivative 校验的 thumbnail 才返回 `200`；不存在、不支持或校验失败统一 `404`，绝不回退到原始动画 WebP、SVG、HTML、XML 或其他不可信正文。

thumbnail 不消耗 Share 下载次数、不增加 page view、`Cache-Control: no-store`、无 CORS、ETag 或 `304`。有效 thumbnail 上任意 `Range` 返回 `400`；无效 capability、成员或 derivative 即使携带 Range 仍先返回 `404`。P5 上线后实际发送字节才接入资源 owner 的月度流量账本。

### 严格直接下载

成功 GET/HEAD 固定使用当前 Resource name 生成 attachment `Content-Disposition`，并返回 `application/octet-stream`、完整 `Content-Length`、`Cache-Control: no-store`、`nosniff`、`Referrer-Policy: no-referrer`、内容专用严格 CSP 和 `X-Robots-Tag: noindex, nofollow`。Share 页面壳使用允许同源本地 assets、metadata、entries 和 thumbnail 的独立页面 CSP；两种 CSP 都禁止第三方 origin、object、frame ancestor 和不受控 base。所有匿名 Share 成功或错误响应都携带 `no-store`、`no-referrer` 和 `noindex,nofollow`。不返回 ETag、CORS、`Accept-Ranges`、`Content-Range`、`206`、`304` 或 redirect。

GET 顺序和线性化点固定为：

1. 先解析 capability、Share、owner、target 和动态成员；无效 target 即使带 Range 仍为 `404`。
2. 有效 target 携带任意 Range 时返回 `400 invalid_request`，且不创建 reservation。
3. 在数据库事务中重新验证可见性；无限策略直接准入，有限策略以避免加法溢出的条件 `reserved_downloads < max_downloads-consumed_downloads` 检查许可。随后增加 `reserved_downloads`，并创建绑定当前 runtime fence、Share version 和不可变 Blob identity 的 `admitted` TransferAttempt。
4. 打开并完整验证不可变 Blob；任一 prewrite 失败把 attempt 置为 `released_prewrite` 并释放 reservation。
5. 所有 headers 可确定后，在第一次写响应前提交 write-intent 事务：重新验证 expiry、owner active、Resource active、动态成员关系、attempt Blob binding 和 runtime fence。任一即时失效条件出现时执行 `admitted -> released_prewrite`、释放 reservation 并返回隐藏式 `404`。唯一例外是 admission 后发生的显式 owner Share revoke；它不推翻已取得的许可。
6. write-intent 事务把 reservation 转为 `consumed_downloads`、写 stable download event 和 counter，并把 attempt 置为 `write_intent`。只有该事务已确定提交的请求才能写 `200`。
7. stream 完成进入 `completed`；客户端中断或短写进入 `interrupted`。write intent 后进程故障或结算结果不确定进入 P4 保守终态 `unknown`，下载次数均不返还。P4 不持久声明实际传输字节；P5/v12 的 traffic 关联负责该结算。

admission 是显式 owner Share revoke 的授权线性化点：revoke 与 admission 按同一锁序竞争，先提交的结果决定请求是否已经取得该唯一例外。到期、账号禁用、restore finalization、Resource recycle 和动态成员移出不享受该例外，必须在 write intent 前立即阻止。attempt 保存 admission 时的 Share version；write intent 只允许 Share 仍为该版本且未撤销，或恰好是随后一次 `revocation_cause=owner` 的终态版本，同时仍须通过所有其他即时状态检查。空文件同样先提交 write intent，再尝试写成功 headers，因此消耗一次。

HEAD 执行相同的初始 visibility/member 解析、visibility-before-Range、Blob 验证和发送前 visibility revalidation，但不创建 TransferAttempt、不预留或消耗次数、不写 event，也不返回正文。所有 HEAD 错误同样无正文。

### P4 状态码

| 状态 | 语义 |
|---|---|
| `200` | management list/revoke，或匿名 page/metadata/entries/thumbnail/download/HEAD 成功 |
| `201` | Share 创建成功并一次性返回 capability URL |
| `400` | JSON、query、cursor、ID、time、limit、max downloads、Range 或多余正文校验失败 |
| `401` | management Session 缺失/失效，或向 management endpoint 提交 Bearer |
| `403` | management CSRF/Origin、Group 或 capability 拒绝 |
| `404` | management target/Share 不存在或非 owner；匿名 capability/target/member/thumbnail 隐藏；download 次数耗尽 |
| `429` | 请求速率限制 |
| `500` | 脱敏内部错误；尚未写响应时的 attempt/commit 结果不能证明成功 |
| `503` | 权威存储、runtime fence 不可用或 v10 authority cutoff 未完成 |

匿名 route 不返回 `401` 或 `403`。对应错误码固定为：`400 -> invalid_request`、`401 -> unauthenticated`、`403 -> permission_denied`、`404 -> not_found`、`429 -> rate_limited`、`500 -> internal_error`、`503 -> service_unavailable`。OpenAPI 对每个 operation 显式列出适用状态，不使用 `default`。

## P5/v12 空间和月度流量统计

本节及 OpenAPI 定义接口合同；v11/v12 已完成 Debian 13 开发环境的 SQLite 与 Oracle MySQL 8.4 双库验证，但不能当作 Debian 12 正式宿主验收或发布证明。v12 只新增两个只读、无 query 或正文的 JSON endpoint；均使用当前 scheme 的 active 浏览器 Session，Bearer 一律 `401 unauthenticated`，管理员 endpoint 还要求当前管理员身份（否则 `403 permission_denied`）。响应和错误均为 `application/json`、`Cache-Control: no-store`、`X-Content-Type-Options: nosniff`；无 CSRF mutation。

| Method | Path | 成功响应 |
|---|---|---|
| GET | `/api/v1/me/stats` | 当前用户的 `storage`、`monthly_egress`、`effective_download_bandwidth_bps` |
| GET | `/api/v1/admin/stats` | 全站的 `storage` 和 `monthly_egress` 合计，不返回单用户清单 |

`storage` 返回 `committed_bytes`、`reserved_bytes`、`limit_bytes`、`committed_count`、`reserved_count`、`limit_count`；管理员全站合计仅返回 committed/reserved 四项，不把各用户独立限额相加为全站上限。回收站对象在物理清理前仍计入 committed；未结束上传/derivative reservation 计入 reserved。`0` 的单用户 limit 表示不设限；`effective_download_bandwidth_bps` 是全局、Group 和 User 当前有效非零限速中的最小值（都不设限时为 0）。下载发送时三个聚合桶同时生效，User 显式 `0` 不关闭 Group 或全局限速；本字段不保证请求在其他并发下载下持续独占该速率。单位分别为 bytes、文件数和 bytes/second。统计是权威账本的只读快照，不能用响应中的剩余额代替事务内 admission。

`monthly_egress` 返回 `period_start_utc`、`period_end_utc`（UTC 自然月起点和下一月起点，左闭右开）、`committed_bytes`（已结算的实际发送字节）、`reserved_bytes`（未释放的预留，包含 unknown 保守占用）；当前用户还返回有效 `limit_bytes`，管理员只返回全站合计，不虚构全站 quota。没有当月传输时返回零，不能省略月份。所有流量归属 Resource owner：登录下载（包括管理员读取他人文件）、公开附件/图片、Share 原始 GET 和对外 thumbnail 的正文均计入；上传、应用静态资源、健康检查和失败鉴权不计。GET 发送前按完整响应大小预留；不足时在写正文前按 `traffic_quota_exceeded` 拒绝，结算按实际发送字节，unknown 不静默释放。`HEAD` 无正文、无流量 reservation 或下载计数；P3 公开附件和 Share 均不提供 `304`。只有 P7 有效公开 inline 图片在鉴权及 ETag 命中后可返回 `304`，不增加下载次数或正文流量。

统计 GET 的适用状态为 `200`、`400 invalid_request`（query/正文等）、`401 unauthenticated`、`403 permission_denied`、`429 rate_limited`、`500 internal_error` 和 `503 service_unavailable`。

#### 管理员公开访问分析（独立只读增量）

`GET /api/v1/admin/publication-stats?days=7` 仅限有效管理员浏览器 Session，拒绝 Bearer；必须恰好一个 `days=7` 或 `days=30`，无正文。沿用上述统计响应头和错误码。旧统计接口仍不接受查询参数。

- `as_of_utc` 是 UTC 采样时刻，`daily` 从包含当天的第一个 UTC 日零时起算至采样时刻（含），按日升序恰好 7 或 30 项 `{date,views,downloads}`。缺失日补零；`has_history` 表示截至采样时刻是否存在任一公开事件，包括窗口以前。失败不补零。
- 只计公开发布的 `view`、`download` 事件；后者为开始发送的计数，非成功传输数或字节。历史合计包含后来撤下的发布。私密分享、登录下载及独立访客不在统计内。
- `top` 为当前有效、未阻断的发布代次按两种指标各取正值前 10 的并集（并列按发布编号升序），去重后按 `publication_id` 升序。每行 `{publication_id,name,views,downloads}` 使用当前文件名。前端按所选指标排序取前 10。无匹配返回 `[]`。不返回 URL、IP 或账户信息。

## P6 Resource 回收、恢复与永久删除 API

本切片提供原始 Blob Resource 的逻辑回收、恢复和异步永久删除请求，不提供 Folder 回收或 Derivative 清理。下列操作只接受当前用户的有效浏览器 Session，要求 CSRF Cookie、匹配的 `X-CSRF-Token` 和同源 `Origin`；Bearer 返回 `401`。ID 使用规范正十进制，query 和请求正文必须为空。回收和恢复成功为无正文 `204`；永久删除请求成功为无正文 `202`；失败沿用标准 JSON 错误 envelope。

| Method | Path | 作用 |
|---|---|---|
| DELETE | `/api/v1/resources/{resourceID}` | 将当前用户的 active Resource 逻辑回收，立即终态撤销关联 Publication 和直接 Share；不立即释放存储配额 |
| POST | `/api/v1/resources/{resourceID}/restore` | 在 purge job 尚未被领取时恢复当前用户的 Resource；旧 Publication 和直接 Share 不复活 |
| POST | `/api/v1/resources/{resourceID}/purge` | 请求永久删除当前用户回收站中的 Resource；提交后立即不可恢复，由后台 worker 异步清理 |

普通 Resource 路由对管理员也只操作自己所有的 Resource；跨用户治理须使用后续独立 admin 路由。重复回收、重复恢复或状态不适用返回 `409 conflict`；他人及不存在的 Resource、已进入 purge 流程或已 purged 的对象返回隐藏式 `404 not_found`。若预检可恢复后恰好与 worker claim 竞争，恢复或永久删除请求返回 `409 conflict`，不伪装成功。永久删除请求只把认证的 `recycled + pending/unclaimed` 状态原子改为 `purge_pending + pending` 并写审计，不同步访问文件或释放配额；worker 可立即领取，不再等待原 30 天 `purge_after`。`GET /api/v1/resources?state=recycled` 和 Resource 单项 GET 只显示仍可恢复的对象：RecycleEntry 为 `recycled`，原始 purge job 为无 claim 的 `pending`。已请求永久删除、清理中的对象和 purged 历史墓碑不显示为可恢复 Resource。错误 `400/401/403/404/409/429/500/503` 分别沿用 `invalid_request/unauthenticated/permission_denied/not_found/conflict/rate_limited/internal_error/service_unavailable`；回收、恢复或永久删除请求事务结果未知时返回 `503 service_unavailable`，客户端应查询当前状态，不得把未知结果当成成功或自动重试。未主动请求永久删除的对象仅由后台 worker 在默认 30 天保留期到期后清理。

## 标准错误

JSON API 使用稳定 envelope：

```json
{
  "error": {
    "code": "insufficient_storage",
    "message": "host storage capacity is insufficient",
    "request_id": "request-id"
  }
}
```

唯一的 P2 扩展是 `POST /api/v1/uploads/files` 的 `500 commit_unknown`：标准 `error` 成员保持不变，在服务端已经得到可靠正 Resource ID 时，响应可以额外返回顶层 JSON `int64` `resource_id`；无法可靠确定 ID 时不得猜测或返回该成员。

至少定义：

```text
invalid_request
unauthenticated
permission_denied
not_found
conflict
quota_exceeded
traffic_quota_exceeded
rate_limited
service_unavailable
insufficient_storage
commit_unknown
internal_error
```

`quota_exceeded` 用于从 P5/v11 开始、应用在文件上传 route 上的存储字节/文件数配额 ledger enforcement。

对象级越权和不存在对普通用户统一为 `404`。错误不能包含磁盘路径、DSN、secret、完整 Share URL 或内部 SQL。

## 缓存和索引

- 浏览器认证 API：`Cache-Control: no-store`。
- Share 页面和下载：`no-store`、`noindex,nofollow`、`Referrer-Policy: no-referrer`。
- 公开详情 `/r/*`：`Cache-Control: no-store`，并根据站点索引设置输出 robots metadata。
- P3 公开附件 `/u/*`：固定 `Cache-Control: no-store` 和 attachment-only，不提供 ETag、CORS 或 `304`。
- P7 inline 公开图片：经真实格式验证后才可增加 `Cache-Control: public, max-age=60, must-revalidate`、ETag、无凭据 CORS 和鉴权后 `304`；这不是 P3 行为，P7 上线前不得启用。
- Share 内容和缩略图：`no-store`，不提供 ETag 条件下载。
- API、Share 和管理页不加载第三方运行时资源。

## P7-B 图片上传与图床合同

`POST /api/v1/uploads/images` 仅接受具有 `upload:image` 且当前 `can_upload_api=true` 的 `gfp_v2_` Bearer Token；精确 `publish=true` 还要求同一 Token 具有 `publish:public` 且当前 `can_publish_public=true`。它复用 P2 的单个 multipart `file` part 和 metadata Header，不修改 `POST /api/v1/uploads/files`。`X-File-Size` 可省略；提供时必须与实际 part 大小一致。扩展名、具体 part media type 和完整解码所得 JPEG/PNG/GIF/静态 WebP 类型必须一致，`application/octet-stream` 可作为未知类型提示；当前图片缓冲上限为 32 MiB、处理时限为 10 秒，并继续受有效单文件上限约束。无 query 时成功返回私有 active `resource`，`public_id`/`url` 为 `null`；`publish=true` 在同一 intake SQL 事务中创建 Resource、Publication、head、counter 和审计，成功返回可信请求 authority 构造的公开 `url`。其他 query（包括 `publish=false`）均拒绝。缩略图生成是原始提交后的 best-effort。commit outcome 不确定时返回 `503 commit_unknown`，并仅在可靠时携带 `resource_id`。

网页入口 `POST /api/v1/uploads/images/session` 使用当前浏览器 Session、同源 Origin 和 CSRF Cookie/Header，不接受 Bearer 或混合凭据；它使用相同的真实字节校验、metadata Header、响应合同和 `publish=true` 语义。网页上传始终使用该入口，普通文件仍使用 `/api/v1/uploads/files`。Session 图片成功后网页显示原图 URL，并支持复制 URL、Markdown、HTML 和 BBCode，及原图链接二维码。

## P8 安全文本资源创建

`POST /api/v1/uploads/text` 只接受浏览器 Session、同源 Origin 与 CSRF Cookie/Header；Bearer 或混合凭据均拒绝。沿用文件上传的单个 multipart `file` part、`X-File-Size` 和 Folder/Title/Description/Tag Header，不接受 query；文件名须以 `.txt` 结尾、part 类型须为 `text/plain`、内容至多 1 MiB，且字节须为不含 NUL 的合法 UTF-8。按现有 web 上传权限、单文件限制及配额在 intake 事务中创建 `type=text` Resource 和不可变 Blob；成功为 `201 {"resource":...}`，不自动公开。已知 ID 的 `500 commit_unknown` 带 `resource_id` 供只读复查，结果不确定时不得自动重发。公开及私密 Share 的正文沿用附件下载、`application/octet-stream`、`nosniff` 与 `no-store`，即使内容包含 HTML/脚本也不以活动内容执行。

PicGo 的自定义 Web Uploader 使用：

```text
URL: https://files.example/api/v1/uploads/images?publish=true
POST 参数名: file
JSON 路径: url
自定义 Header: Authorization: Bearer gfp_v2_...
```

不要配置 `X-File-Size`，也不要手工设置 multipart `Content-Type`。Token 必须同时具有 `upload:image` 和 `publish:public`。Typora 选择该 PicGo 实例即可复用同一合同。

curl：

```sh
curl --fail-with-body \
  -H "Authorization: Bearer $GFP_TOKEN" \
  -F "file=@photo.webp" \
  "$GFP_ORIGIN/api/v1/uploads/images?publish=true"
```

Typora 自定义命令可对每个传入文件执行上述请求，并按输入顺序只把响应的 `.url` 输出到 stdout；诊断输出到 stderr。Token 从环境变量读取，不写入脚本或 Typora 配置。
