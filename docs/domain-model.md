# V1 领域模型与事务语义

## 文档效力

本文从属于 `docs/product-requirements.md`，定义 V1 的领域实体、状态机、权限解析和并发语义。v1-v9 既有 migration 保持冻结；P4 在实现前于本文冻结 v10 migration 的 `m6_*` 物理合同。文档冻结不等于 service、handler 或前端已经实现。

## 建模原则

- Resource 与物理 Blob 分离。
- 公开 Publication 与私密 Share 分离。
- 业务权限和配额以数据库当前状态为权威，不永久缓存到 Session 或 Token。
- 需要严格限制的计数使用数据库事务和 reservation，不用异步统计代替授权。
- 数据库与文件系统无法原子提交的操作使用 durable intent 和 reconciliation。
- 当前 v1-v6 迁移不可修改，新模型只能追加迁移。
- V1 固定单应用实例，但持久业务正确性不能只依赖进程内 mutex。

## 核心实体

| 实体 | 职责 |
|---|---|
| User | 身份、角色、状态和所属用户组 |
| Group | 默认能力、空间配额、流量配额和带宽策略 |
| UserPolicyOverride | 单用户能力或数值覆盖 |
| Folder | 单一用户拥有的轻量目录树 |
| Blob | 不可变物理文件及其完整性身份 |
| Resource | 用户管理的逻辑文件或文本资源 |
| Derivative | 缩略图等由 Resource 派生的 Blob |
| Tag | 资源分类标签 |
| Publication | Resource 的公开发布记录和稳定 public ID |
| Share | 文件或动态文件夹的私密 bearer capability |
| StorageQuotaAccount | 用户 committed 和 reserved 空间总账 |
| TransferBucket | 用户 UTC 自然月下载流量总账 |
| TransferAttempt | P4 Share 下载许可 attempt；P5 另建通用流量 attempt 和结算记录 |
| AccessEvent | 页面访问、下载和传输统计事件 |
| RecycleEntry | 资源回收站状态和保留期 |
| PurgeJob | 物理清理 intent、claim 和 reconciliation |
| SystemSetting | 站点名称、公告、索引和默认策略 |
| AuditEvent | 权限、配置和关键业务变更的审计链 |

## 用户和用户组

P1 物理表统一使用 `m3_*` 前缀。每个账号，包括管理员，必须恰好属于一个用户组；role 与 Group 是两个独立维度。使用 `user_id` 为主键的一对一 membership 表，不把多个组编码到用户行，也不因 role 变化自动改 Group。

```text
m3_groups
  id
  name
  system_key NULL|default_admin|default_user UNIQUE
  status active|disabled
  policy_version
  can_login
  can_upload_web
  can_upload_api
  can_publish_public
  can_create_private_share
  can_share_folder
  can_create_api_token
  storage_quota_bytes
  max_file_size_bytes
  max_file_count
  monthly_egress_bytes
  download_bandwidth_bps
  max_share_lifetime_seconds
  max_share_downloads
  created_at
  updated_at

m3_user_group_memberships
  user_id PK
  group_id
  created_at
  updated_at

m3_user_policy_overrides
  user_id PK
  policy_version
  can_login NULL|boolean
  can_upload_web NULL|boolean
  can_upload_api NULL|boolean
  can_publish_public NULL|boolean
  can_create_private_share NULL|boolean
  can_share_folder NULL|boolean
  can_create_api_token NULL|boolean
  storage_quota_bytes NULL|nonnegative integer
  max_file_size_bytes NULL|nonnegative integer
  max_file_count NULL|nonnegative integer
  monthly_egress_bytes NULL|nonnegative integer
  download_bandwidth_bps NULL|nonnegative integer
  max_share_lifetime_seconds NULL|nonnegative integer
  max_share_downloads NULL|nonnegative integer
  created_at
  updated_at

m3_api_tokens
  id
  lookup_id UNIQUE
  secret_hmac
  key_id
  user_id
  auth_version
  name
  expires_at NOT NULL
  last_used_at NULL
  revoked_at NULL
  created_at

m3_api_token_scopes
  token_id
  scope upload:file|upload:image|publish:public
  PRIMARY KEY(token_id, scope)

m3_api_token_authority
  id PK singleton=1
  contract_version 1
  legacy_v1_state disabled
  v2_state enabled
  cutover_event_id FK(m1_audit_events.event_id) UNIQUE
  legacy_inventory_digest
  projection_binding
  updated_at
```

Group 和 override 的七项 capability、七项 numeric 都是独立物理列；禁止用 CSV、JSON、位集合或单个 `capabilities` 列保存。数据库约束必须验证 Group status、boolean domain、numeric 非负、两个 `system_key` 的唯一性和 Token scope。Group `policy_version` 与每用户 override `policy_version` 都是正整数并在成功替换时递增。

`m3_user_policy_overrides` 是每用户一条的版本状态，不是可丢失的稀疏配置。v7 transition 和新用户事务都建立初始 `policy_version=1`、全部 override 列为 `NULL` 的行。API DELETE 只把所有 override 列清为 `NULL` 并递增版本，不删除该行。这样 GET 始终有确定结果，且 clear 后仍保留并发版本。

两个系统 Group 固定使用 `system_key=default_admin` 和 `system_key=default_user`，均不可删除。fresh bootstrap 创建的首个管理员进入 `default_admin`。v6 到 v7 transition 在一个权威迁移中按 transition 时的 `m1_users.role` 回填：`admin` 进入 `default_admin`，`user` 进入 `default_user`。current-v7 legacy seal 仅在已认证 legacy authority 且六张 `m3_*` authority 表全空、从未出现 P1 事件时，在同一 seal 事务内执行相同的默认 Group、membership、override 和 Token authority cutover；partial 或曾建立过 P1 的缺失状态一律拒绝。transition 后 role 变化不触发 membership 变化；需要换组时必须使用独立的显式 Group 变更操作。创建、回填和 Group 变更事务必须保持每个账号恰好一条 membership，不能留下零条或多条的可服务状态。

两个默认 Group 初始值完全相同：`status=active`，七项 capability 全为 true，七项 numeric 全为 0。这保持当前行为，不把 v7 部署意外变成配额收紧。自定义 Group 只有在没有 membership 时可删除；两个系统 Group 无论是否有成员都不可删除。Group 只允许 `active`、`disabled`，不增加软删除或其他隐式状态。

### 有效策略

有效能力逐项解析，不允许把策略整体覆盖：

```text
selected capability = override 非 NULL ? override : Group capability
effective capability = selected capability AND applicable system hard permission

selected numeric = override 非 NULL ? override : Group numeric
effective numeric = min_nonzero(selected numeric, system hard cap)
```

Group numeric `0` 表示 Group 层不设限。override numeric `NULL` 表示继承 Group，`0` 表示该用户覆盖为不设限；因此非 NULL override 替换对应 Group 值。capability override 是 nullable boolean，`NULL` 继承，`true` 或 `false` 明确替换 Group 值。最终结果仍受系统硬上限约束。

系统 numeric hard cap 冻结为：

| 字段 | 系统层 |
|---|---|
| `max_file_size_bytes` | 当前运行配置，且必须为 1 到 intake `HardMaxFileSize` 2 GiB |
| `max_share_lifetime_seconds` | 31536000（365 天，供未来 Share 使用） |
| `download_bandwidth_bps` | 进程配置的全局聚合下载限速；未配置时 128 MiB/s |
| 其余四项 numeric | 0，表示系统层不设限 |

API Token lifetime 不是 Group numeric 字段。V1 Token 始终要求有限未来 expiry，且创建时最多 90 天；任何 Group 或 override 都不能放宽该硬上限。带宽是上述 override 替换规则的例外：Group 聚合桶和非 NULL 的 User 聚合桶分别限速，再与进程全局聚合桶取非零限制的最小值；User 的显式 `0` 不关闭 Group 或全局桶。

每次登录、Session 认证、API Token 认证，以及以用户为 actor 的上传、发布、创建 Share、创建 Token 和私有下载准入，都重新读取用户状态、唯一 membership、Group status 和有效策略。用户组或 override 调整不主动撤销现有 Session，但下一次认证或敏感请求立即使用新策略。

Group disabled 时，成员的下一次登录、Session 认证、API Token 认证和以该成员为 actor 的敏感授权立即拒绝。Group status 或 capability 收紧不撤销已有 Publication/Share，匿名 public/Share bearer admission 也不因 owner Group disabled 或 create capability 收紧而拒绝；它们继续按 owner 账号状态、对象状态以及适用的流量、带宽等 numeric 限制工作。账号自身 disabled 仍使用下节更强的撤销事务。把成员迁移到 active Group 后只恢复后续认证资格，不恢复此前因账号禁用终态撤销的对象。

所有可能收紧管理员登录资格的 Group status/policy、membership、账号 role/status 和 override 事务，都必须在同一事务验证变更后至少仍有一个 `role=admin`、账号 active、Group active 且有效 `can_login=true` 的管理员。不能只在账号 status API 上做最后管理员保护。

### 账号禁用

账号禁用是一个权威事务，固定锁定用户及其有效发布和 Share：

1. 将用户状态改为 disabled 并递增 auth version。
2. 撤销全部 Session 和 API Token。
3. 将该用户当前的 active、unpublished 或 hidden Publication 全部终态撤销。
4. 撤销全部 active Share。
5. 写入同一业务事务的审计事件。

重新启用只恢复登录资格，不恢复 Publication 或 Share。

取消用户组的发布或分享能力只影响后续创建。既有对象继续按自身状态工作，管理员可另行批量撤销。

## Folder

P2 使用 v8 已建立的 `m4_*` 内容表，不另建平行 Folder 模型：

```text
m4_folders
  id
  owner_user_id
  parent_folder_id NULL for root
  root_owner_user_id owner for root, otherwise NULL
  name
  active_name name for active ordinary folder, otherwise NULL
  status active|recycled
  created_at
  updated_at
  recycled_at
```

约束：

- 每个用户恰好一个根目录。
- 根目录具有真实正整数 ID，但 `parent_folder_id=NULL`、`name=NULL`；不能移动、重命名、回收或删除。
- parent 和 child 必须属于同一 owner。
- 同一父目录下 active 文件夹名称唯一。
- 移动前必须验证目标不是自身或后代。
- 不把用户输入的目录路径映射为磁盘路径。
- P2 只允许创建、读取、重命名和移动 active Folder；不提供 DELETE 或回收状态转换，Folder recycle 属于 P6。

文件夹 Share 在每个请求时从当前 Folder 树解析成员。Share 不保存成员快照。目录移动到 Share 根目录之外后立即失去访问权。

## Blob、Resource 和 Derivative

### Blob

Blob 是不可变物理对象。P2 使用 v8 的 `m4_blobs`：

```text
m4_blobs
  id
  owner_user_id
  source_intake_id
  storage_key
  artifact_id
  artifact_identity
  size_bytes
  sha256
  declared_mime
  detected_mime
  state accounted|quarantined|purged
  created_at
```

V1 不做跨用户内容去重。相同 SHA-256 的两个上传仍建立独立 Blob，以避免内容存在性泄漏和配额归属复杂化。

### Resource

```text
m4_resources
  id
  legacy_m2_resource_id
  owner_user_id
  folder_id
  blob_id
  name
  title
  description
  kind file|text
  state active|recycled
  created_at
  updated_at
  recycled_at
```

Resource 是用户可重命名、移动、打标签和发布的逻辑对象。所有 Resource 都绑定 Blob；`text/plain` 文本内容编码为 UTF-8 并作为普通不可变 Blob 存储，因此使用同一完整性、配额、备份和清理路径。重命名和移动不改变 Blob，也不改变已存在的 public ID 或 Share token。

P2 的 Resource PUT 只完整替换 `folder_id`、`name`、`title`、`description` 和 Resource-Tag 关系；五项必须在一个事务中验证并写入。`owner_user_id`、`blob_id`、`kind`、`state`、大小和时间状态不能借此修改。目标 Folder 和全部 Tag 必须与 Resource 同 owner。P2 可以读取 `active|recycled`，但 recycled Resource 只能等 P6 的显式 restore 后再修改；P2 没有 Resource DELETE、recycle 或 restore API。

### Derivative

```text
resource_derivatives
  id
  resource_id
  blob_id
  kind thumbnail
  generator_version
  width
  height
  created_at
```

Derivative 计入 Resource 所有者的存储配额。生成失败不删除原始 Resource；该资源退化为普通附件下载。

## Tag

P2 使用 `m4_tags` 和 `m4_resource_tags`。标签属于用户，名称在该用户范围内按 binary 精确值唯一。Resource 和 Tag 使用多对多关系，关联行冗余 `owner_user_id` 并通过复合外键确保 Resource、Tag 和关联 owner 相同。删除 Tag 在同一事务删除全部关联，不删除或回收 Resource。公开筛选只返回 active Publication 关联 Resource 的公开标签，不暴露用户私有标签清单。

## v8 后内容权威与审计

v8 cutover 成功后，`m4_folders`、`m4_blobs`、`m4_resources`、`m4_tags` 和 `m4_resource_tags` 是可变内容权威；`m2_resources` 只保留为 `legacy_m2_state=projection_only` 的非权威兼容投影。由于冻结 v8 仍有 `m4_resources.legacy_m2_resource_id` 外键和 identity 约束，后续 Resource 创建必须在同一事务维护必需的 `m2_resources` companion row，但该行不能覆盖、修复、授权或重新解释 cutover 后的 `m4_*` 业务状态。普通启动和 P2 handler 必须先验证 `m4_content_authority` singleton、其 HMAC binding、唯一 authenticated cutover event 和完整审计链；authority 缺失、未完成或验证失败时失败关闭，不提供 P2 服务。

“可变”不表示未经认证的直接 DML。v8 后每个 `m4_*` 业务变更都必须由当前有效的 Session actor 或明确允许的 `gfp_v2_` Token actor 授权，并在同一数据库事务追加经过现有审计服务认证的事件。事件至少绑定 actor user ID、认证方式、target type/ID、action、result、reason、request ID、source channel、规范 before/after 和前一事件 hash；审计追加失败则整个业务变更回滚。文件上传还必须把 intake/Blob/Resource/Tag 关联提交与其成功审计置于同一确定性事务边界；结果不确定时进入 `commit_unknown`/reconciliation，而不是补写未认证状态。

审计 replay 必须把 v8 cutover event 及其此前绑定的 legacy inventory 当作历史起点，再按顺序验证 cutover 后的 root provision、Folder 创建/移动/重命名、Resource 创建/metadata replacement、Tag 创建/重命名/删除和关联替换。它不能继续要求可变 `m4_*` 永远逐行等于 v8 时的 `m2_resources` 快照。恢复流程也只能重放或验证已认证的后续事件，不得通过修改 v8 migration checksum、cutover event、inventory digest、`projection_binding` 或 `m4_content_authority.updated_at` 来吸收业务变化。

该规则不修改 v8 迁移：v8 的表、索引、约束、checksum、legacy inventory inspection、默认根目录、现有 Resource/Blob 回填、`content_authority.transition` event 和 singleton 字节均保持冻结。P2 只定义 clean-v8 cutover 之后如何认证并审计可变权威；若实现还把 clean v8 验证器当成“m4 永远等于初始回填”的运行期不变量，应在 P2 service 上线前通过后续代码切片调整运行期 verifier，而不是改写 v8 migration。

## Publication

P3/v9 migration 已冻结以下六张 `m5_*` 表和列；该物理合同已经存在，但不表示 Publication service、handler 或前端已经实现。

```text
m5_publications
  id
  resource_id
  owner_user_id
  publisher_user_id
  public_id
  state active|unpublished|hidden|revoked
  published_at
  unpublished_at NULL
  hidden_at NULL
  revoked_at NULL
  updated_at
  UNIQUE(public_id)
  UNIQUE(id, resource_id)

m5_publication_public_ids
  public_id PK
  publication_id
  issued_at
  superseded_at NULL

m5_publication_heads
  resource_id PK
  publication_id UNIQUE
  updated_at

m5_publication_blocks
  resource_id PK
  blocked_by_user_id
  reason
  blocked_at
  cleared_by_user_id NULL
  cleared_at NULL
  updated_at

m5_publication_counters
  publication_id PK
  view_count
  download_count
  updated_at

m5_publication_access_events
  event_id PK
  publication_id
  kind view|download
  occurred_at
```

`m5_publications` 一行在语义上就是一代 Publication，不存在独立的 `generation` 整数列；同一 Resource 的 generation 由新建 row 表达，并以 `id` 顺序排序。`publisher_user_id` 是不可变的 generation creator，匿名 API 将其解析为 `publisher` username；后续 rotate、republish、hide/unhide 不改变它。`owner_user_id` 必须与 Resource owner 一致，用于锁定和一致性验证。`public_id` 是该 row 当前 public ID，并受唯一约束；`UNIQUE(id, resource_id)` 支持 head 等关系同时绑定 Publication 和所属 Resource。`published_at` 是 generation 创建时间，不是最后一次重新可见时间；republish、rotate 和 unhide 均不得重写它。

`m5_publication_public_ids` 保存每次签发过的 43 字符无 padding base64url public ID。每个 ID 全局唯一且永久保留，不能删除后重发给任何 generation。每个非 revoked Publication 恰好一个 `superseded_at IS NULL` 的当前 ID；rotate 在同一事务把旧 ID 标记为 superseded、插入新 ID，并把 `m5_publications.public_id` 更新为该新 ID。旧 ID 永久不可解析，不能因为 republish、unhide、restore、账号重新启用或新 generation 而复活。该表与下述 head 校验共同防止历史 ID 成为公开 authority。

`m5_publication_heads` 只指向每个 Resource 的当前 generation row，最多一行，且 `publication_id` 全局唯一。head 可以指向 `active|unpublished|hidden`，绝不能指向 `revoked`；从任一非终态进入 revoked 时必须在同一事务清除 head。没有 head 不表示从未发布，历史 generation row 仍保留。

`m5_publication_blocks` 以 `resource_id` 为主键，每个 Resource 最多一行，不保存历史 block row。`cleared_by_user_id` 和 `cleared_at` 均为 `NULL` 表示 active block；clear 填写两项 clear 字段。之后再次 block 时覆盖同一行的 blocker、reason、blocked time，重新把 clear 字段设为 `NULL` 并更新 `updated_at`；经过认证的审计链保存治理历史。reason 是 1 到 1024 Unicode scalar、无 control、无首尾 Unicode whitespace 的原值；它只在 Resource owner management GET、admin management mutation 响应和审计中可见，绝不进入匿名响应或错误。admin revoke 原子写入或替换 active Resource-wide block，system revoke 不创建 block。

`m5_publication_counters` 以 `publication_id` 与 generation row 一对一，并在创建 generation row 时以 view/download 均为零建立；rotate、republish 和 unhide 保留同一 counter。`m5_publication_access_events` 只保存主键 `event_id`、`publication_id`、`kind` 和 `occurred_at`。stable `event_id` 主键提供幂等性；event insert 与 counter increment 必须幂等绑定，重试同一 event 不能重复增加。事件和 counter 都归属 generation row，new generation row 不继承旧 counter。P3 排序读取 counter，不依赖 v12 流量 ledger。

状态语义精确为：

```text
首次或终态后的显式发布: absent head -> new row/new generation active
所有者取消: active -> unpublished
所有者重新发布: unpublished -> active, same generation/public ID
所有者或管理员轮换: active|unpublished -> same state/generation/counters/published_at, new public ID
管理员隐藏: active -> hidden
管理员解除隐藏: hidden -> active
系统或管理员永久撤销: active|unpublished|hidden -> revoked, clear head
revoked: terminal; no transition
```

owner create 只在 Resource 没有 head 且没有 active block 时创建第一代或 new generation，并检查当前 `can_publish_public=true`。owner unpublish 只要求 ownership 和 active state，不检查 `can_publish_public`；owner republish 和 rotate 检查当前 `can_publish_public=true`。所有者对 hidden generation 只能通过 management read 观察 head/block 状态，不能 unpublish、republish 或 rotate；revoked row 是终态，任何 actor 都不能对其执行状态动作。

admin publish 必须走独立 override operation；它绕过 owner `can_publish_public`，但要求 Resource owner 账号 active、Resource active、没有 head 且没有 active block。它不能用 publish endpoint 把 owner-unpublished generation 重新激活。admin hide 仅允许 `active -> hidden`，unhide 仅允许 `hidden -> active`；admin rotate 只允许 active 或 unpublished，不允许 hidden。admin revoke 接受任一非终态，在同一事务进入 revoked、清除 head、写 active block 和审计。clear block 的 `publish=false` 只 clear；`publish=true` 原子 clear 并由管理员创建 new active generation/new ID/new zero counters，也要求 owner 账号和 Resource active。

账号 disabled 或 Resource recycle 会系统性 terminal revoke 当前 `active|unpublished|hidden` generation 并清除 head，但不建立 admin block。账号重新启用或 Resource restore 不恢复旧 generation；显式 publish 只能创建新 row、新 ID 和清零 counter。Group disabled 或 `can_publish_public` 收紧不改变现有 Publication，也不参与匿名 public admission。

匿名 public resolver 必须同时验证：请求 ID 已签发且当前未 supersede、其 Publication 是 Resource 当前 head、Publication active、Resource active、owner account active、Blob accounted。Group status 和 capability 不参与匿名读取。任一条件失败统一为 no-store `404`。成功匿名 JSON detail 写一个 view event；listing 和失败 detail 不写。raw GET 只在 `200` write intent 写 download event，prewrite 失败、HEAD 和有效 inline 图片的 `304` 不写。普通内容固定 attachment-only；只有与不可变 intake 审计一致的受支持栅格图片或当前生成器证明的历史 PNG 才可 inline。有效 target 的 Range 返回 `400`，无效 target 仍先隐藏为 `404`，绝不返回 `206`。

“取消公开”专指 owner 的可恢复 `active -> unpublished`；“隐藏”是 admin 的临时治理动作；“永久撤销”进入 revoked，其中 admin revoke 另建 block。API、UI 和审计必须使用不同动作名，不能用同一个“取消”映射不同状态。public ID 是高熵、不透明 URL-safe identifier，但 Publication 本身可发现，不以 public ID 提供保密性。

## Share

```text
m6_shares
  id
  owner_user_id
  creator_user_id
  target_type resource|folder
  resource_id NULL
  folder_id NULL
  token_hmac UNIQUE
  key_id
  sharer_display_name_snapshot
  expires_at NOT NULL
  revoked_at NULL
  revocation_cause NULL|owner|account_disable|resource_recycle|restore
  version
  created_at
  updated_at

m6_share_download_policies
  share_id PK
  max_downloads NULL or positive
  consumed_downloads
  reserved_downloads
  version
  updated_at

m6_share_counters
  share_id PK
  page_view_count
  download_count
  updated_at

m6_share_access_events
  event_id PK
  share_id
  transfer_attempt_id NULL
  kind page_view|download
  occurred_at
```

v10 migration 精确命名为 `m6_share_v2_and_transfer_authority`。API 使用统一 `target_type + target_id`，物理层使用 nullable `resource_id` 和 `folder_id` 建立强 FK。SQLite ID/time/counter 使用带 `typeof(...)=integer` CHECK 的 signed INTEGER；MySQL 使用 signed BIGINT。HMAC/hash 使用 32-byte BLOB/BINARY，stable ID 和 artifact identity 使用 binary-collated ASCII，显示名使用 binary-collated UTF-8。全部外键固定 `ON UPDATE NO ACTION`、`ON DELETE RESTRICT`，MySQL 全表固定 InnoDB、DYNAMIC、`utf8mb4_bin`。

`m6_shares` 的约束和索引精确为：`id` 使用数据库 identity；`token_hmac` 唯一；`(id,owner_user_id)` 唯一；索引 `(owner_user_id,id)`、`(resource_id,id)`、`(folder_id,id)` 和 `(expires_at,revoked_at,id)`。owner/creator 分别 FK 到 User，`(resource_id,owner_user_id)` 和 `(folder_id,owner_user_id)` 分别 FK 到 m4 的同 owner 复合键。CHECK 固定 `owner_user_id=creator_user_id`、resource/folder target XOR、32-byte token HMAC、1 到 64 printable ASCII key ID、1 到 191 scalar display snapshot、`expires_at>created_at` 和正 version。未撤销行精确为 `revoked_at=NULL, revocation_cause=NULL, version=1, updated_at=created_at`；终态行精确为两项 revoke 字段均非空、cause 在冻结枚举中、`revoked_at>=created_at, version=2, updated_at=revoked_at`。

token 精确为 `gfs_v2_` 加 32-byte CSPRNG secret 的 43 字符无 padding base64url 编码。数据库只保存用途域 `share-token-v2` 下的 keyed HMAC。完整 token 只在创建结果和已由同一 capability 授权的 URL 中出现。`active|expired|revoked` 由当前时间和 `revoked_at` 派生；`revocation_cause` 不进入匿名或普通 management 响应，只用于认证审计和 in-flight 判定。

P4 HTTP 不提供管理员代建 Share，因此在线创建要求 owner 和 creator 都等于当前 actor，display name 保存创建时 username 快照且后续改名不重写。显式 DELETE 写 `revocation_cause=owner`。账号禁用、Resource recycle 和 restore finalization 分别写对应 system cause；它们必须撤销目标 owner 所有仍 `revoked_at IS NULL` 的适用 Share，包括已过期行。Group disabled 或 capability 收紧不改变既有 Share。

`m6_share_download_policies` 和 `m6_share_counters` 都以 `share_id` 为 PK/FK，并在 Share 创建事务中恰好建立一行。policy 的 max 为 NULL 或正数，两个计数非负，version 为正；有限策略 CHECK 固定 `consumed_downloads<=max_downloads` 和 `reserved_downloads<=max_downloads-consumed_downloads`。admission 条件精确为 `max_downloads IS NULL OR reserved_downloads < max_downloads-consumed_downloads`，使用减法避免加法溢出。每次 reserve/release/consume 以 version CAS 并递增；任一 signed int64 计数下一次增量会溢出时在写响应前失败关闭。active Share 的 API `remaining_downloads` 等于 `max-consumed-reserved`；expired/revoked 的有限 Share 固定为零；无限策略在任何状态都为 NULL。

`m6_share_access_events.event_id` 是 43 字符 stable ID。page view event 的 attempt 必须为 NULL；download event 的 attempt 必须非 NULL且 `event_id=transfer_attempt_id`。attempt 建立 `(id,share_id)` 唯一键，event 以 `(transfer_attempt_id,share_id)` 复合 FK 防止跨 Share 绑定，并为 transfer attempt 建唯一索引。event insert 与 counter increment 是同一幂等事务。P4 不在 counter 或 attempt 保存实际传输字节；P5/v12 另建通用 traffic attempt，并可用 nullable 一对一关联绑定既有 Share attempt。

同一 token 同时授权详情页和直接下载：

```text
/s/{token}
/s/{token}/thumbnail
/s/{token}/download
/s/{token}/files/{resourceID}/thumbnail
/s/{token}/files/{resourceID}/download
```

文件夹直接下载必须在每次请求的事务中确认 `resourceID` 当前仍是 Share 根目录的后代，不能只相信详情页此前返回的成员列表。

V1 新 Share 的 `expires_at` 必须晚于创建时间，并且不超过当前有效策略允许的最大生命周期。`max_downloads=NULL` 表示在有效期内不限制下载次数，但仍受流量、带宽和并发限制。

root Folder 本身可以被分享。动态成员是在请求时沿当前 active Folder parent 链验证的 active Resource；Share 不保存 closure 或 entry snapshot。移动进入立即可见，移动离开、回收或删除立即阻止尚未进入 write intent 的请求。只有显式 owner Share revoke 服从 admission grandfather；目录和 Resource 当前状态始终在 write intent 前重新验证。

### 页面访问计数

一次通过 Share token 成功返回详情页数据的 `GET` 记一次页面访问。以下请求不增加页面访问数：

- 静态资源。
- 缩略图。
- `HEAD`。
- 失败、过期、撤销或不存在请求。
- 直接下载请求。

访问计数是持久统计，不参与授权。P4 在页面 shell 成功事务中同步写 stable event 和 counter；commit response 不确定时按 event ID readback，不能重试后重复计数。metadata 和 entries 只读取 counter。

### 下载许可

最大下载次数是授权计数，必须同步、原子执行。`prepared` 只表示 admission 事务提交前的内存阶段，不进入数据库。v10 durable 状态机精确为：

```text
admitted -> released_prewrite
         -> write_intent -> completed
                         -> interrupted
                         -> unknown
```

- `admitted` 事务验证 Share、目标成员关系、Resource、owner 账号和当前 runtime fence。
- 无限策略直接允许；有限策略只有 `reserved < max-consumed` 才能增加 `reserved_downloads`。
- Blob 打开或其他 prewrite 步骤失败时，`admitted -> released_prewrite` 并释放 reservation。
- 第一次写响应前，在数据库事务中把 `reserved_downloads` 转为 `consumed_downloads`，并把 attempt 置为 write intent；事务提交后才尝试写响应头。
- write intent 提交后的连接中断、响应头写入失败或进程故障均保守消耗次数，不再释放许可。
- `HEAD` 不创建下载许可。
- 空文件同样在写响应头前提交 write intent，因此消耗一次。

admission 只对显式 owner Share revoke 完成授权：并发 owner revoke 与 admission 使用同一锁序，只有先提交的一方决定请求是否已准入。write-intent 事务必须重新验证 expiry、owner active、Resource active 和动态成员关系；这些条件失败时 `admitted -> released_prewrite` 并隐藏为 `404`。Share 必须仍为 attempt 保存的 admitted version，或精确为 `version=admitted_version+1` 且 `revocation_cause=owner`；`account_disable|resource_recycle|restore` 均不能 grandfather。耗尽只拒绝新 download admission；page、metadata 和 entries 继续可见并显示扣除 reservation 后的零剩余。到期、撤销、owner disabled 或根 target invalid 则使全部新匿名解析失败。

### v10 runtime fence 和 TransferAttempt

```text
m6_runtime_instances
  fencing_token PK database identity
  instance_id UNIQUE
  current_marker NULL|1 UNIQUE
  state active|released|expired
  started_at
  heartbeat_at
  lease_expires_at
  stopped_at NULL
  updated_at
  UNIQUE(instance_id, fencing_token)

m6_transfer_attempts
  id PK
  share_id
  resource_id
  owner_user_id
  blob_id
  response_size_bytes
  blob_sha256
  artifact_identity
  admitted_share_version
  runtime_instance_id
  runtime_fencing_token
  state admitted|released_prewrite|write_intent|completed|interrupted|unknown
  state_version
  admission_expires_at
  write_intent_at NULL
  created_at
  finalized_at NULL
  updated_at
```

`instance_id` 和 attempt `id` 都是 32-byte CSPRNG 的 43 字符无 padding base64url ID。SQLite `fencing_token` 固定为 `INTEGER PRIMARY KEY AUTOINCREMENT`，MySQL 固定为 signed `BIGINT AUTO_INCREMENT PRIMARY KEY`；runtime 历史行永不 DELETE、fence 永不 UPDATE/RESEED，达到 `MaxInt64` 时启动失败关闭。`instance_id` 唯一，`(instance_id,fencing_token)` 唯一，nullable `current_marker` 唯一。完整 CASE CHECK 固定：active 必须 `current_marker=1`、`stopped_at=NULL`、`started_at<=heartbeat_at<lease_expires_at` 且 `updated_at=heartbeat_at`；released 和 expired 都必须 marker NULL、`stopped_at>=heartbeat_at>=started_at` 且 `updated_at=stopped_at`。released 表示正常排空，expired 表示持有新进程级排他租约的 runtime 已终止并 fence 前任；因此安全 takeover 可以在前任 durable deadline 前把它标为 expired。durable runtime lease 不替代 SQLite 文件锁或 MySQL `GET_LOCK` 的进程级数据库排他租约。

v10 attempt 只表示会消耗 Share 下载许可的原始 Resource GET，不表示 thumbnail、公开或登录下载。它通过复合 FK 同时绑定 Share owner、Resource owner、Blob owner 和 runtime `(instance_id,fencing_token)`，并索引 `(state,runtime_fencing_token,admission_expires_at,id)`、`(share_id,state,id)` 和 `(resource_id,state,id)`。`blob_id`、完整响应大小、SHA-256 和 artifact identity 固化 admission 时解析的不可变原始 Blob descriptor；write intent 必须与已验证文件句柄、当前 Resource 的 blob ID 和当前数据库 Blob 行精确比较。状态 CHECK 精确为：

- `admitted`：`state_version=1`，无 write intent/finalized time，且 admission deadline 晚于创建时间。
- `released_prewrite`：`state_version=2`，无 write intent，有不早于创建时间的 finalized time。
- `write_intent`：`state_version=2`，有不早于创建时间的 write-intent time，无 finalized time。
- `completed|interrupted|unknown`：`state_version=3`，有 write-intent time和不早于它的 finalized time；`unknown` 在 v10 是保守终态。

所有 attempt 要求正 owner/resource/blob/share/runtime fence/admitted version、43 字符 ID、32-byte SHA-256、精确 48 字符 lowercase hex artifact identity、非负响应大小，且 `updated_at` 等于当前状态最后一次变化时间。每个 consumed attempt（`write_intent|completed|interrupted|unknown`）恰好一个同 ID Share download event；其他 attempt 不得有 download event。

正常 handler 状态变化使用 `state_version` 条件更新，并验证 attempt tuple 等于当前 active runtime 的 instance/fence 且 lease 未过期。handler defer 只可把自己仍持有的 admitted attempt 收敛为 released_prewrite。admission deadline 供当前 runtime 协调器发现候选；仅凭超时不能释放仍可能运行的当前 handler，必须先确认 handler 已终止。

应用在取得进程级排他数据库租约后、开放 listener 前，按下一段统一全局顺序预锁全部权威表，再处理 runtime。若没有 `current_marker=1`，包括 fresh start 或上一 runtime 已正常 released，只插入更高 fence 的 current runtime，并确认所有历史 runtime 均无 admitted/write_intent。若恰有一个 active current predecessor，则在同一 takeover 事务把它标为 expired、清除 marker、插入更高 fence 的 current runtime，再 CAS 前一 runtime tuple 的 attempt：其 admitted 全部转为 released_prewrite 并释放 Share policy reservation；其 write_intent 全部转为 unknown 且绝不返还 consumed 次数；terminal 和既有 unknown 保持不变。process-level lease 证明前任不能继续运行，因此不要求等待其 durable deadline。attempt 更新还要求旧 fence 小于 current fence；事务结束前确认 predecessor 不再有 admitted/write_intent。多个 current、无 current 但历史未结 attempt、或其他不闭合状态一律失败关闭。运行期 heartbeat 延长有限 lease；lease 失效后新 admission和当前 fence mutation都失败关闭。graceful shutdown 先停止 admission、排空 handler，再把 runtime 置为 released，最后释放进程级租约。

listener 开放前和运行期有界 verifier 固定对账：每个 Share 恰好一条 policy/counter；每个 Share 的 `reserved_downloads=COUNT(admitted)`；`consumed_downloads=download_count=COUNT(该 Share download events)=COUNT(state IN (write_intent,completed,interrupted,unknown))`；`page_view_count=COUNT(page_view events)`；每个 consumed attempt 恰好一个 event，其他 attempt 无 event。差异失败关闭，不能修 counter 或猜测终态。

v10 业务事务沿用现有 `lockOnlineAuthorityTx` 全局顺序：m1 install/audit/listener/identity，m2 legacy projection，m3 policy/token，m4 content，m5 Publication，最后按 `m6_shares -> m6_share_download_policies -> m6_share_counters -> m6_runtime_instances -> m6_transfer_attempts -> m6_share_access_events -> m6_share_authority` 锁定。Share create/revoke、账号禁用、Resource recycle、admission、write intent、settlement 和 startup reconciliation 都先按该顺序取得所需锁，再执行 mutation；takeover 不得先锁 runtime/attempt 后回头释放 policy，也不得先锁 m6 后追加 AuditHead。

## 存储配额

```text
storage_quota_accounts
  user_id PK
  policy_version
  limit_bytes
  limit_count
  committed_bytes
  reserved_bytes
  committed_count
  reserved_count
  version
  updated_at

storage_quota_reservations
  id PK
  user_id
  purpose upload|derivative
  subject_id
  reserved_bytes
  reserved_count
  state active|committed|released|unknown
  expires_at
  finalized_at
  UNIQUE(purpose, subject_id)

storage_quota_objects
  id PK
  user_id
  target_type resource|derivative
  target_id
  charged_bytes
  charged_count
  state accounted|released
  accounted_at
  released_at
  UNIQUE(target_type, target_id)
```

禁止使用以下非原子模式：

```text
SELECT SUM(...)
if remaining >= requested:
  INSERT reservation
```

必须锁定账户行或使用条件更新，确保并发请求只有满足以下条件时成功：

```text
committed_bytes + reserved_bytes + requested_bytes <= limit_bytes
committed_count + reserved_count + 1 <= limit_count
```

上传状态变化：

- Reserve：`reserved_bytes += expected`，`reserved_count += 1`。
- Commit：释放 byte/count reservation，`committed_bytes += actual`，`committed_count += 1`。
- Fail：释放 byte/count reservation。
- Resource 回收：不改变 committed bytes/count。
- Blob 成功物理清理：扣减 charged bytes/count。
- 提交结果不确定：保留 reservation 并进入 reconciliation。

用户创建的 Resource 占一个 `max_file_count`，其原始 Blob 字节计入同一 Resource charge；文本 Resource 同样具有保存 UTF-8 正文的 Blob。内部 Derivative 在生成前使用 `purpose=derivative` 的通用 byte reservation，成功后形成 `target_type=derivative`、`charged_count=0` 的 charge。Derivative 计入存储字节，但不增加用户可见文件数。并发缩略图任务由 `(purpose, subject_id)` 唯一约束避免重复 reservation 和生成。

## 月度流量和 TransferAttempt

```text
transfer_buckets
  owner_user_id
  period_start_utc
  period_end_utc
  policy_version
  limit_bytes
  committed_bytes
  reserved_bytes
  version
  PRIMARY KEY(owner_user_id, period_start_utc)

traffic_attempts
  id PK
  share_transfer_attempt_id NULL UNIQUE
  source_type share_download|share_thumbnail|publication_download|publication_thumbnail|authenticated_download
  resource_id
  owner_user_id
  content_blob_id
  runtime_instance_id
  runtime_fencing_token
  state admitted|released_prewrite|write_intent|completed|interrupted|unknown
  created_at
  write_intent_at NULL
  finalized_at NULL

traffic_attempt_reservations
  traffic_attempt_id PK
  period_start_utc
  reserved_bytes
  actual_bytes
  settlement_state active|settled|unknown
  updated_at
```

下载流程：

P5/v12 新建通用 traffic attempt，不修改 v10 Share attempt。Share 原始 GET 在同一 admission 事务以 nullable 一对一 `share_transfer_attempt_id` 绑定两者；thumbnail、公开和登录下载只建立 traffic attempt，不伪造 Share policy、下载次数或 Share access event。`content_blob_id` 表示实际发送的原始或 Derivative Blob，因此 thumbnail 可以结算真实字节。Share GET 先完成 capability probe 和 Range 判定，再在同一事务建立 v10 Share reservation、traffic attempt 和完整响应大小的 UTC 月度流量 reservation。prewrite 失败同时释放适用的 Share 与流量 reservation；write intent 同时消费 Share 次数并推进 traffic intent，之后通过计数 writer 结算实际字节。

v10 的 `m6_transfer_attempts` 只承载 Share 原始 GET 下载许可。v12 的通用 traffic attempt 让公开、Share、thumbnail 和登录下载统一绑定流量结算，并以可选一对一关联复用 Share attempt identity，而不修改 v10 表。v12 必须把 TransferBucket、traffic attempt 和 reservation 表按固定顺序追加在全部 m6 锁之后；正常 admission、prewrite release、write intent、settlement 和 startup takeover 使用同一顺序。takeover 对旧 runtime 的 traffic admitted 释放 bucket reservation并进入 released_prewrite，对 traffic write intent 进入 unknown 并保守保留 reservation；若关联 Share attempt，两套状态必须在同一事务一起推进。公开普通内容始终 attachment-only 和 no-store。P7 inline 图片只有在 Publication 和 Resource 当前有效、Blob 验证通过且 `If-None-Match` 精确匹配权威 ETag 时才可返回 `304`；该 `304` 不创建 traffic attempt、不增加公开下载次数，也不占用月度流量。Share 路由使用 `no-store`，不提供 ETag 条件下载。

## 访问和展示计数

公开主页的访问量/下载量排序在 v9 建立 `m5_publication_counters` 和带 stable event ID 的 `m5_publication_access_events`；P3 不依赖后续流量账本。成功返回公开 JSON detail 记一次 view，成功进入公开原文 `200` write intent 记一次 download；listing、`/r` shell、失败 detail、prewrite 失败和 HEAD 不增加两者。P3 没有 `304`；未来 P7 `304` 也不增加两者。

Share 的 `page_views` 和下载次数在 v10 建立 `m6_share_counters`。详情页壳成功返回记 page view；metadata、entries、缩略图和 `HEAD` 不增加 page view。最大下载次数仍由同步下载策略授权，不能以统计 counter 代替。实际传输字节和流量 unknown 结算从 P5/v12 开始；v12 可以增加按日、用户和类型等分析聚合，但不得重定义 v9/v10 的展示计数。

## 回收站和物理清理

```text
recycle_entries
  resource_id PK
  owner_user_id
  recycled_at
  purge_after
  state recycled|restored|purge_pending|purged

purge_jobs
  id PK
  resource_id
  blob_id
  state pending|claimed|purge_intent|purged|reconcile_required
  claim_id
  claim_expires_at
  expected_artifact_identity
  expected_size
  expected_sha256
  updated_at
  UNIQUE(blob_id)
```

资源进入回收站时，在同一数据库事务中：

1. Resource 进入 recycled。
2. 当前 active、unpublished 或 hidden Publication 进入 revoked，并清除 publication head。
3. 所有直接指向该 Resource 的 Share 被撤销。
4. 动态文件夹 Share 在下一请求中不再解析到该 Resource。
5. 创建 RecycleEntry。
6. 写审计事件。

恢复 Resource 不恢复旧 Publication 或直接指向该 Resource 的 Share；需要新的直链时，所有者必须手动新建 Share。仍有效且未撤销的动态文件夹 Share 不是该 Resource 的直接 Share：恢复后的 active Resource 若仍属于其目录范围，会在下一次请求中重新可见。恢复本身不得重新启用任何已撤销的 Share。

每个原始或 Derivative Blob 都有独立 PurgeJob。物理清理必须逐 Blob 先写 `purge_intent`，再验证 storage key、artifact identity、大小和 SHA-256 后删除；每个确认删除的 Blob 只释放对应 quota charge。只有 Resource 的全部 Blob job 都成功，`recycle_entries` 才进入 `purged`；`m2_resources` 保留 `deleted`、`m4_resources` 保留 `recycled` 历史墓碑，不新增 Resource `purged` 状态。任一文件系统结果不确定时，对应 job 进入 `reconcile_required`，不能盲目重试、标记整个 Resource 成功或提前释放剩余配额。

## 迁移方向

当前 v1-v6 保持字节不变。建议增量顺序：

| 迁移 | 目标 |
|---|---|
| v7 | `m3_*` Group、逐列单用户覆盖、默认组、membership、API Token v2 和 Token authority cutover |
| v8 | Blob、Resource v2、Folder、Tag 和现有 Resource 回填 |
| v9 | 六张 `m5_*` Publication generation/public-ID/head/block/counter/event 表和现有 Resource 的默认私有状态 |
| v10 | Share v2、Share counters、下载策略、TransferAttempt 和旧 Share authority cutoff |
| v11 | 存储配额账户、通用 byte/count reservation、object charge 和既有对象回填 |
| v12 | TransferBucket、TransferAttempt 流量扩展和分析统计 |
| v13 | RecycleEntry、PurgeJob 和恢复/清理状态机 |

v7 增加独立的 `m3_api_tokens`、规范化 `m3_api_token_scopes` 和 `m3_api_token_authority` singleton。Token 行以 16-byte unique `lookup_id` 定位，以 32-byte `secret_hmac` 校验 secret，并记录 `key_id`、用户当前 `auth_version`、名称、expiry、使用/撤销时间和创建时间；没有 `updated_at`。`gfp_v2_` secret 使用与 v1 独立的前缀和用途独立 HMAC。expiry 必填、晚于创建时间且最多 90 天；scope 去重后至少一项。

`m3_api_token_authority` 固定且只允许 `id=1`、`contract_version=1`、`legacy_v1_state=disabled`、`v2_state=enabled`。key-aware 离线 operator transition 写入经过现有审计服务认证的唯一 `api_token_authority.transition` cutover event；`cutover_event_id` 是指向该事件的 unique FK，事件时间必须等于 authority `updated_at`，事件 after-state 中的 binding 必须等于 `projection_binding` 的十六进制表示。`projection_binding` 是使用审计密钥和 `p1-api-authority-projection-v1` 用途域，对 contract version、两个 authority state、cutover event ID、legacy inventory digest 和更新时间计算的 HMAC；因此 authority 行、旧 Token inventory 摘要和 authenticated cutover event 被绑定为同一份可验证投影。

该物理合同不给 `legacy_v1_state` 提供 `enabled` 状态：cutover 后旧 `gfp_v1_` 永久 disabled，在全部路由失效，旧 Token 行只保留为被 inventory digest 覆盖的历史投影；transition 不直接改写旧 Token 行，也不把历史 `upload` scope 映射为新 scope。新 Token 只在显式声明 Token security 的 `/api/v1/*` route inventory 中可用。P1 的 Group/User/override、`/me/policy` 和 Token 管理 endpoint 全部 session-only；无前缀 route 不再拥有 Bearer authority。尚未被 V1 slice 替代的无前缀浏览器路径只可作为过渡 Session adapter，且必须拒绝全部 Bearer。普通启动不能绕过未完成的 authority cutover transition。

v10 不保留旧安全 MVP Share 的 URL 兼容，也不直接改写 `m2_resource_shares.revoked_at`，避免破坏该表现有的 HMAC 审计投影。第七张 v10 表固定为：

```text
m6_share_authority
  id PK singleton=1
  contract_version 1
  legacy_m2_state disabled
  v2_state enabled
  cutover_event_id UNIQUE FK(m1_audit_events.event_id)
  legacy_share_id_cutoff
  legacy_inventory_digest
  projection_binding
  updated_at
```

legacy inventory digest 固定为 lowercase hex HMAC-SHA256，而不是裸 hash。用途域为 `p4-share-legacy-inventory-v1`，输入按现有 `keyedHMAC` 长度前缀 framing 依次为：cutover event 前驱 audit head ID 的 big-endian int64、该 head 的 32-byte event hash、ASCII `shares`、legacy row count、`legacy_share_id_cutoff`，随后按 Share ID ASC 对每行加入 ID、Resource ID、creator ID、32-byte token HMAC、key ID、nullable expiry、nullable revoke time、created/updated time和用途域 `share-projection-v1` 的现有 projection binding。nullable int64 固定编码为 `0x00`，或 `0x01 || big-endian int64`。空 inventory 的 count/cutoff 都为零且没有 row fragment。cutover 后 verifier 从唯一 transition event 的 `event_id-1` 和 `previous_hash` 取得固定历史 checkpoint，不读取不断前进的当前 AuditHead；它重算全部 `id<=cutoff` 行并要求精确 count、`MAX(id)=cutoff`，同时拒绝任何 `id>cutoff`、删除或字段变化。

authority event grammar 精确为：`target_type=share_authority`、`target_id=1`、`action=share_authority.transition`、`result=success`、empty before；after 只含 `binding`、`contract_version`、`inventory_digest`、`legacy_share_id_cutoff`、`legacy_state`、`updated_at`、`v2_state`。offline event 使用 null actor、`auth_method=system`、`reason=legacy_share_authority_disabled`、`request_id=legacy-share-authority-transition`、`source_channel=cli`。fresh event 使用 bootstrap administrator actor、`auth_method=bootstrap`、`reason=fresh_share_authority_enabled`、安装请求 ID 和 `source_channel=cli|web`。两种路径都要求全库恰好一个该 action，event time 等于 authority `updated_at`，after binding 等于 singleton binding 的 lowercase hex。`projection_binding` 使用审计密钥和用途域 `p4-share-authority-projection-v1`，按 contract version、两个 state、event ID、cutoff、inventory digest和更新时间的规范顺序计算。

installed 数据库普通升级只能前进并持久停在 exact clean-v9：SQLite 从更早 prefix 到达 v9 时先提交该边界，再在创建任何 v10 对象或 dirty ledger 前返回专用 transition-required；MySQL 每版本隐式提交后同样停在 clean-v9。operator transition 的 SQLite 路径在一个事务中写 v10 全部 DDL、authority event/singleton 和 clean ledger，任一失败回到 clean-v9。

MySQL operator transition 先持久写 `schema_migrations` dirty-v10，再按固定顺序执行七条单表 `CREATE TABLE`：`m6_shares`、`m6_share_download_policies`、`m6_share_counters`、`m6_runtime_instances`、`m6_transfer_attempts`、`m6_share_access_events`、`m6_share_authority`。恢复只接受 exact clean-v9 或该 transition 自身从零到七张表的精确 DDL prefix；已存在表必须逐列、index、FK、CHECK、engine、row format 和 collation 完全匹配，全部 m6 表均须为空，乱序、额外对象或 callback data 一律拒绝。DDL 齐全后在一个 DML transaction 重读并匹配 inspection digest，写 event/singleton，把 ledger 改为 clean，再以 readback 处理 commit response unknown。clean-v10 重入只验证 schema、唯一 event、authority和空/后续合法业务投影后返回 transition-complete，不重复事件或 DDL。

fresh uninstalled 数据库可以普通应用 v10 DDL，但七张表在 bootstrap seal 前全空；bootstrap 权威事务按 fresh grammar 写 event 和 singleton。authority 缺失、重复、binding/digest/event 不匹配，或 cutoff 后 legacy inventory 改变，均失败关闭。V1 resolver 永不读取 `m2_resource_shares` 作为 bearer authority，因此所有旧 token 在 cutover 后统一 `404`，旧行保持只读历史投影。只有 cutover 后新建的 V1 Share 使用详情页和 `/download` 直链。

v10 精确建立上述七张表；DDL statement 顺序、约束名和方言字节以实现时加入 `internal/migrate/catalog.go` 的 v10 entry 为最终物理权威，落地时必须与本文列/关系合同逐项相等并立即固定双方言 checksum。v12 追加月度 TransferBucket、通用 `traffic_attempts` 和 `traffic_attempt_reservations`，不修改冻结后的 v10 SQL。v11 必须从当时所有 active/recycled Resource、原始 Blob、Derivative 和未结束 intake 回填 `committed_*`、`reserved_*` 与逐对象 charge，并在开启 enforcement 前对账总量。每个迁移必须同步更新精确 table/column/index/FK/CHECK inventory、现有行 domain 验证、SQLite/MySQL fresh/upgrade/dirty-prefix/drift 测试。若 Resource authority 语义发生变化，使用显式 operator transition，不能在普通启动中静默重解释历史审计。
