# V1 开发计划

## 文档效力

本计划从属于 `docs/product-requirements.md`，用于把 V1 范围拆分为可验证的垂直切片。它不能删除产品需求或把计划中的能力写成已完成。

## 当前基线

最新状态校正（2026-10-01）：当前位于 P8 功能收口。管理员全站 Resource/Publication 治理、Vue 安装/登录表单、公开类型/发布者筛选、公开/私有三视图、私有批量操作、网页 Session 图片验证/发布与链接工具、安全文本资源创建、持久索引设置与 robots/sitemap，以及私有资源创建日期/公开状态筛选和公开展示补齐均有开发验证。认证视图可见性及退出按钮交互已由 Vue 接管，Session epoch、请求/Cookie/CSRF、写入忙锁和退出请求仍由 `app.js` 统一负责；下一项为扩展真实服务端产品 E2E 与键盘/可访问性验证。历史各阶段 proof 不替代当前正式候选验收。

已提交的 `c8f658e` 是过渡性安全底座，已具备：

- 安装管理员、用户、密码、Session、CSRF 和 API Token。
- 私有单文件 intake、SHA-256、原子提交和启动恢复。
- 扁平 Resource、单文件高熵 Share 和逻辑删除。
- SQLite/MySQL 双方言版本化迁移，最新 v6。
- 单实例数据库租约、Host/Origin/Cookie 边界和进程内限流。
- 嵌入式中英文原生前端。
- Docker Compose 和 Linux 构建基础。

当前开发源码包含 P1/v7 用户组和策略、P2/v8 Blob/Resource/Folder/Tag/单文件上传、P3/v9 Publication、P4/v10 Share v2、P5/v11 存储配额、P5/v12 流量与统计、P6/v13 回收与物理清理、P7-A/v14 Derivative、P7-B 图片上传/公开 inline，以及 P8/v15 搜索索引设置。P1–P7 主要后端切片已有 SQLite/MySQL 开发验证，仍须正式候选验收。P8 已建立固定 Node/npm、Vue 3、TypeScript、Vite 源码和锁文件，以固定资产嵌入 Go：账户用量、公开目录/详情、匿名 Share 浏览、API Token、多文件上传、回收站、Folder/Resource/Tag、owner Publication/Share、管理员 User/Group/override、全站 Resource/Publication 治理与统计及索引设置；登录/安装表单、视图可见性和退出按钮交互已迁入 Vue，共享 Session/CSRF 与退出请求保持 `app.js` 单一权威。公开类型/发布者筛选、公开/私有三视图、安全私有图片预览、批量资源操作、Session 图片及安全文本创建、robots/sitemap、私有资源创建日期/公开状态筛选、公开文件名和标签展示、图片详情预览与二维码已有开发验证。完整产品 E2E 和全面键盘/可访问性验证尚未完成，详见 P8 剩余清单。不确定写入只做目标绑定复查、不自动重发。Debian 13 有开发证据；Ubuntu 上固定 MySQL proof 仅证明数据库语义，不代表 Ubuntu 24.04 完整候选宿主验收。Debian 12、Ubuntu 24.04 当前完整候选和其他宿主/架构仍未验收；Windows/macOS 不纳入运行兼容性测试。P7 curl 真实客户端验证已通过；PicGo、Typora、curl 的真实客户端上传验收均不是 V1 发布必过项，可跳过且不得把未运行记为通过。动画 WebP 不进入 V1 图片路径并继续 fail-closed。P9 部署恢复和 P10 同一候选验收仍待完成；生产、公网和发布继续 `NO-GO`。

## 实施原则

- v1-v14 历史迁移保持字节不变；当前 v15 同样以冻结 checksum 验证，后续 schema 继续追加新版本。
- 保留 `internal/startup`、`internal/authn`、`internal/intake` 和显式 HTTP route inventory。
- 不重新接入 legacy `router`、`controller`、`model` 或物理路径文件服务。
- 先完成数据库权威和事务，再接 HTTP 和 UI。
- 每个阶段形成可运行垂直切片，不积累无法验收的大批半成品表。
- SQLite 和 MySQL 8.4 在同一阶段验证，不能后补数据库语义。
- 前端构建产物保持同源并嵌入 Go，不增加生产 Node 服务。
- 未完成正式候选验收前保持生产、公网和发布 `NO-GO`。

## P0：需求和权威重置

交付：

- `docs/product-requirements.md`。
- `docs/domain-model.md`。
- `docs/api-v1.md`。
- `docs/security-model.md`。
- `docs/support-matrix.md`。
- 本开发计划。
- README 和历史 MVP 文档效力调整。
- worklog 记录全部产品决策。
- Debian 12 宿主检查修正。

完成条件：

- 新产品需求成为唯一产品范围权威。
- 旧 MVP 明确标为历史实现基线。
- 所有文档明确区分目标和当前实现。
- 当前生产、公网和发布仍为 `NO-GO`。
- 现有测试未因纯基线改造而回归。

## P1：用户组和策略权威

Schema 方向：v7，P1 新物理对象统一使用 `m3_*` 前缀。

后端：

- `m3_groups` 和每账号恰好一条的 `m3_user_group_memberships`；管理员也必须有 membership。
- 不可删除的 `default_admin`、`default_user` 系统 Group；两者初始 active、全部 capability=true、全部 numeric=0。
- fresh bootstrap 管理员进入 `default_admin`；v6 transition 按当时 role 映射两个默认组，之后 role 变化不自动换组。
- Group 与 `m3_user_policy_overrides` 将七项 capability 和七项 numeric 分别建列，不使用 CSV/JSON/位集合。
- 每用户版本化 nullable full override；DELETE clear 后保留版本状态。
- 有效能力和数值逐项解析器：override NULL 继承、numeric 0 表示该层不设限，并在最后应用系统硬上限。
- 系统单文件 hard cap 读取运行配置且不超过 intake 2 GiB；未来 Share lifetime hard cap 365 天；其他系统 numeric 0 表示不设限。
- 用户创建时强制指定 Group，固定创建 ordinary active user。
- 账号禁用事务扩展点。
- Group disabled 在下一次登录、Session/Token 认证和敏感授权立即拒绝，但普通策略收紧不撤销已有 Publication/Share。
- Group、membership 和 override 审计。
- `m3_api_tokens`/scope authority、独立 `gfp_v2_` 类型和新 scope；expiry 必填、未来且不超过 90 天，scope 至少一项。
- key-aware authenticated legacy-token cutoff；旧 `gfp_v1_` 行只作历史投影，不迁移 scope。
- 在全部无前缀历史路由关闭 Bearer authority；过渡 Session adapter 随对应 V1 slice 删除。

API：

- OpenAPI 3.1 合同 `docs/openapi-v1.yaml`，完整覆盖 P1 request/response schema、错误 envelope、安全方案和关键状态码；本阶段不宣称生成 client 已存在。
- 管理员 Group CRUD：`GET/POST /api/v1/groups` 和 `GET/PUT/DELETE /api/v1/groups/{groupID}`。
- 管理员 User API：`GET/POST /api/v1/users`、`PUT /api/v1/users/{userID}/status`、`PUT /api/v1/users/{userID}/group`。
- 管理员 override API：`GET/PUT/DELETE /api/v1/users/{userID}/policy-override`。
- session-only `GET /api/v1/me/policy`。
- session-only `GET/POST /api/v1/tokens` 和 `DELETE /api/v1/tokens/{tokenID}`；创建时只返回一次完整 secret，列表绝不返回 secret。
- Group PUT 是携带 `expected_policy_version` 的 full replacement；override PUT 是携带 `expected_policy_version` 的全字段 nullable replacement；DELETE override 是 clear。
- P1 列表统一 `before_id`，`limit` 默认 20、最大 100，并返回 `has_more`/`next_before_id`。
- 所有 P1 route 仅 JSON 且 `no-store`；状态变更强制 Session+CSRF+Origin；admin endpoint admin-only；Bearer 不能调用 Token 管理或 `/me/policy`。

测试：

- SQLite/MySQL fresh 和 v6 到 v7。
- fresh bootstrap、fresh v7 和 v6 transition 后每个普通/管理员账号恰好一个组，映射和默认策略精确。
- role 变化不自动换组，显式 Group 变更不改变 role。
- 两个系统 Group 不可删除，自定义 Group 仅在无成员时可删除，status 仅 active/disabled。
- schema inventory 证明 capability/numeric 均为独立列且全部 P1 表使用 `m3_*`。
- 策略变更立即影响新请求。
- Group numeric 0、override NULL/0、nullable capability、系统 hard cap 和逐项覆盖优先级。
- Group disabled 对下一次登录、Session/Token 认证和敏感授权立即生效，且不批量撤销已有 Publication/Share。
- Group/override stale `expected_policy_version` 确定性返回 `409` 且不产生部分更新。
- 最后一个管理员保护。
- Session/Token 在账号禁用后失效。
- Group/User/Token 三个列表的 `before_id` 边界、空页、默认/最大 limit 和无重复翻页。
- P1 每个成功/错误响应均为 JSON、`no-store`；CSRF、Origin、非管理员和 Bearer 负向矩阵。
- Token expiry 缺失、已过期、恰好/超过 90 天和空/重复/未知 scope；secret 仅创建响应一次可见。
- API 上传、公开发布和 Share 等尚未上线能力的 policy resolver/service authorization 合同测试。
- v6 到 v7 cutover 后，旧 `gfp_v1_` 在新旧路由均为 `401`，且旧审计投影仍通过。
- `gfp_v2_` 不能访问 `/intakes`、`/resources`、`/auth/tokens` 等无前缀历史路由，只能访问显式允许其 scope 的 `/api/v1/*`。

完成条件：`docs/openapi-v1.yaml` 与实现 route inventory 一致；用户组真实控制当前过渡网页上传和 V1 Token 创建；API 上传、公开发布和 Share 等后续能力已有稳定、可测试的 policy resolver/service authorization 合同。默认组和系统 hard cap 不收紧当前已交付行为，Group disabled 与账号 disabled 的不同撤销语义均有测试。旧 Token 和旧 Bearer route authority 已确定性关闭，不能通过历史上传路径绕过新策略；无前缀 route 仅可保留明确的过渡 Session adapter。`gfp_v2_` 的首个真实上传端点不属于 P1，由 P2 的 `/api/v1/uploads/files` 交付并完成端到端策略验收。

## P2：Blob、Resource、Folder 和 Tag

Schema 方向：v8，必要时增加显式 Resource authority transition。

后端：

- Blob 与 Resource 分离。
- 为现有 Resource 建立 Blob 和 Resource v2 投影。
- 每用户根目录。
- Folder 创建、重命名、移动和循环检测。
- Resource 重命名、移动、标题、描述和 Tag。
- 搜索、筛选和 cursor 分页。
- 上传请求绑定目标 Folder。

API：

- `/api/v1/folders/*`。
- `/api/v1/resources/*`。
- `/api/v1/tags/*`。
- `/api/v1/uploads/files`。

测试：

- 历史 Resource 无扩大可见性的回填。
- Folder owner、循环、同名和跨用户负向用例。
- 多文件客户端并发下每文件事务独立。
- Resource 移动、重命名和搜索双库一致。
- `gfp_v2_` 的 `upload:file` scope 与 P1 有效策略共同授权 `/api/v1/uploads/files`，任一不足均拒绝。

完成条件：用户可以在登录工作台 API 中完整管理轻量目录和资源，旧物理路径仍不可访问。

## P3：公开发布垂直切片

Schema 方向：v9。

后端：

- Publication、稳定 public ID 和发布者记录。
- publish、unpublish、republish 和 rotate。
- 管理员代发布、hide、unhide 和永久 revoke，且与所有者 unpublish 使用不同 API 动作。
- 管理员永久 revoke 的 publication block，以及管理员 clear-block/new-generation 动作。
- 公开搜索、标签、类型、发布者和排序查询。
- v9 公开 view/download counters 和 stable events，使访问量/下载量排序在 P3 可独立工作。
- Resource 回收和账号禁用时永久 revoke。
- Publication 代次和 head，确保 revoked URL 永不复活，显式重新发布使用新 public ID。
- 公开 raw 路由的附件行为。

前端可以开始正式联调：

- 公开主页信息架构。
- 公开资源详情。
- 工作台发布操作。

首个完整垂直切片：

```text
管理员创建用户组
-> 创建并分组用户
-> 用户上传到根目录
-> 用户公开发布
-> 匿名主页可见
-> 稳定 URL 可下载
-> 取消公开后立即失效
```

完成条件：V1 最核心的公开分享价值在 SQLite 和 MySQL 8.4 均可端到端运行。

P3 必须覆盖所有者 unpublish/republish、管理员代发布、hide/unhide、永久 revoke、publication block、管理员解除 block、public ID 轮换和系统撤销后新代次发布的权限及状态矩阵。管理员手工 revoke 后，所有者在 block 清除前必须无法规避治理并重新发布。阶段不能只凭普通用户发布流程关闭。

## P4：Share v2、详情页和直接下载

Schema 方向：v10。

后端：

- 文件或文件夹 target。
- 升级时终态撤销全部旧安全 MVP Share，不保留旧 `/s/{token}` 下载行为。
- 分享者显示名快照、页面访问和最大下载策略。
- v10 Share page/download counters，使详情页统计在 P4 可独立工作。
- 新 Share 强制有限未来过期时间。
- 动态文件夹成员解析。
- 原子下载许可 reservation。
- admitted attempt 的 runtime lease、prewrite 释放和启动 reconciliation。
- 完整 Share 下载状态机：admitted、released_prewrite、write_intent、completed、interrupted 和 unknown reconciliation。
- 详情页与直接下载路由分离。
- 单文件和文件夹成员的 capability-bearing 缩略图路由。
- Share metadata 和带 folder/cursor 的匿名 entries 浏览路由。
- 单文件和文件夹文件的 `HEAD`。
- 继续拒绝 `Range`。

必须实现的直接下载：

```text
GET  /s/{token}/download
HEAD /s/{token}/download
GET  /s/{token}/files/{resourceID}/download
HEAD /s/{token}/files/{resourceID}/download
```

测试：

- URL 粘贴浏览器立即下载。
- curl、wget 和至少一个下载工具行为。
- 详情页不消耗次数。
- `max_downloads=1` 并发只允许一个 GET 准入。
- 中断下载仍消耗次数。
- HEAD 不消耗次数。
- admitted/prewrite 崩溃后重启释放 reservation；write-intent 崩溃后保持保守消耗并进入 unknown reconciliation。
- 有效 token 的 Range 返回 400，无效 token 即使带 Range 仍返回 404。
- 动态目录新增、移出、回收和移动。
- 到期、撤销、账号禁用统一 404。
- 完整 token 不进入日志、审计和管理列表。
- 升级前旧 token 在 v10 后全部 404，且不会误打开 V1 详情页。
- fresh bootstrap 建立唯一 authenticated Share authority；installed clean-v9 普通启动 fail-stop，不能静默越过 cutoff。
- SQLite v10 transition 任一失败原子回到 clean-v9；MySQL 对 0 到 7 张表的 exact dirty-DDL prefix 可恢复，乱序、额外对象、schema drift 和 callback 残留均失败关闭。
- clean-v10 transition 重入不重复 DDL 或 cutover event；Share/policy/counter/attempt/event 和 runtime fence 投影持续精确对账。
- P4 route inventory 与 OpenAPI 精确一致，历史无前缀 Share management adapter 已删除，旧 `/s/{gfs_v1_token}` 不再执行下载。
- Share attempt 的 source/FK/event 负向约束，以及 fresh、released predecessor、crashed active predecessor、lease expiry 和损坏 runtime 历史矩阵。
- owner revoke grandfather 与到期、账号禁用、restore、Resource recycle、目录移出不 grandfather 的并发竞争，并执行锁序/死锁测试。
- Share expiry 只接受规范 UTC `Z` 输入；全部 HEAD 成功和错误响应均无正文且携带冻结的 metadata headers。

完成条件：单文件 Share 同时返回详情 URL 和直接下载 URL，文件夹详情为每个当前成员返回可直接使用的下载 URL；严格次数、全部 attempt 终态、runtime takeover、legacy cutoff、fresh/upgrade/reentry/drift 在 SQLite 和 Oracle MySQL 8.4 均通过不得 skip 的正式验收。

## P5：存储配额、流量和带宽

 Schema 方向：v11 存储配额；v12 月度流量、带宽和统计。v11/v12 已完成 Debian 13 开发环境的 SQLite 与 Oracle MySQL 8.4 双库验证，但不标为 Debian 12 正式宿主验收；生产、公网和发布继续为 `NO-GO`。

后端：

- 用户存储 quota account、byte/count reservation 和 object charge。
- 既有 Resource、Blob、Derivative 和未结束 intake 的配额总账回填与对账。
- UTC 月度 TransferBucket。
- 新建通用 traffic attempt 和 TransferBucket；Share 原始 GET 以 nullable 一对一关联绑定 P4 Share attempt，thumbnail、公开和登录下载不伪造 Share 计数。
- 全局、Group 和 User 聚合带宽桶。
- 每 IP、每 Share 和全局并发配置化。
- v12 只提供 session-only `GET /api/v1/me/stats`（当前用户空间、文件数、当前 UTC 月流量及有效限速）和 `GET /api/v1/admin/stats`（全站空间、文件数及当前 UTC 月流量合计）；不增加按日/来源分析、历史月份或额外统计写入 API。
- 流量归属 Resource owner，不归属下载者或 Publication 发布者；登录用户、管理员、公开、Share 原始 GET 和对外 thumbnail 正文均计费，上传、静态资源、健康检查、失败鉴权不计。发送前按完整正文预留，结束按实际发送字节结算；unknown 保守占用。
- HEAD 不创建流量 reservation、不计 Share 或公开下载次数；P3 公开附件与 Share 均无 ETag/304。仅 P7 验证后的公开 inline 图片可在确认当前可见且 ETag 匹配时返回 304，且不增加下载次数或正文流量。

测试：

- 两个上传争抢最后空间时不能同时成功。
- 两个小文件上传争抢最后一个文件计数时不能同时成功。
- 两个下载争抢最后月度流量时不能超卖。
- 中断下载按实际字节结算。
- 结算 unknown 保守占用。
- 公开、私密、所有者和管理员下载归属正确。
- admitted 窗口进程崩溃在重启后释放，write-intent 窗口保持保守占用。
- startup takeover 对 Share attempt、traffic attempt 和 bucket reservation 使用同一全局锁序并原子推进。
- 三级带宽取最严格值。
- 用户和管理员统计按 UTC 自然月返回正确归属、已结算和未结算预留值；匿名入口不能泄露用户统计，Bearer 不能调用 session-only 统计。
- v11/v12 Debian 13 开发验证仅说明 Debian 13 该测试环境已通过；Debian 12、Ubuntu 24.04 和其他没有测试环境的系统标记为未测试，不推断兼容性。v12 双库 fresh/upgrade、并发、崩溃恢复和 `partial_revokes=OFF/ON` 已通过；Windows 不进入测试矩阵。

完成条件：重启不能丢失配额和月度流量权威，进程内 limiter 只负责瞬时发送速率。当前 Debian 13 双库开发验证已满足本阶段代码 proof；其他系统保持未测试，正式发布门禁仍未满足。

## P6：回收站和物理清理

Schema 方向：v13。

后端：

- Resource 回收、恢复和永久删除。
- Publication 和 Share 联动撤销。
- 保留期和后台 purge worker。
- durable purge intent、claim 和 reconciliation。
- 原始 Blob 和每个 Derivative 的独立 purge job。
- 物理清理后释放 storage object charge。
- 物理清理执行器仅实现 Linux retained-dirfd、quarantine、unlink 和目录同步语义；Windows 不属于 V1 运行或兼容性范围，不实现或验证 Windows purge 行为。

测试：

- 回收后立即不可公开或 Share 下载。
- 恢复不复活旧 Publication 或已撤销的直接 Resource Share；仍有效的动态文件夹 Share 会重新看到范围内的 active Resource，直链须手动新建。
- purge 与下载、恢复和重复 worker 并发。
- 文件身份不匹配时拒绝删除。
- 崩溃点恢复和 unknown reconciliation。
- 文件系统、并发和崩溃恢复行为只在 Linux 目标实现及 Debian 13 开发环境验证；Windows 不进入执行清单。

完成条件：误删可恢复，到期文件可靠清理，数据库与磁盘不因单次故障静默失配。

## P7：图片处理和图床 API

P7-A 已完成并验证 PNG 缩略图、Derivative quota、Share thumbnail serving 和多 Blob purge。P7-B1/B2 已在 Debian 13 Linux/CGO 和 Oracle MySQL 8.4 `partial_revokes=OFF/ON` 完成开发验证：JPEG、PNG、GIF 和静态 WebP 的有界真实字节解码与 PNG 缩略图、经 intake 审计绑定的公开图片 inline/CORS/ETag/`304`、免 `X-File-Size` 的 `/api/v1/uploads/images`，以及 `publish=true` 同事务 Resource/Publication 提交。动画 WebP 不属于 V1 图片支持范围并继续 fail-closed；curl 已有真实客户端开发验证，PicGo/Typora 未验收，三者真实客户端验证均不再阻断 V1；正式候选图片/API 合同 proof 仍未完成，因此 P7 整体未达完成条件。

后端：

- JPEG、PNG、GIF、静态 WebP magic 和受限解码；动画 WebP fail-closed。
- 图片尺寸、帧数、内存和时间预算。
- 缩略图 derivative 和 generator version。
- 公开图片 inline/raw，主动内容强制附件。
- `/api/v1/uploads/images`。
- `upload:image` 和 `publish:public` scope。

外部客户端接入示例（真实客户端验收可跳过）：

- PicGo 自定义 Web Uploader。
- Typora 通过 PicGo。
- Typora 自定义命令。
- curl 示例。

测试：

- 正常格式和扩展名/MIME 欺骗。
- 图片炸弹、超大像素和畸形帧。
- SVG/HTML 不同源执行。
- 缩略图去 EXIF。
- 公开图片 CORS 和取消公开缓存边界。
- Derivative 生成的 byte reservation，且不占用户可见文件数。

完成条件：受支持图片可稳定生成链接和缩略图，不支持内容不会进入 inline 路径。

## P8：Vue 3 + TypeScript 前端

目录：

```text
web/
  package.json
  src/
  public/
  vite.config.ts
  tsconfig.json
```

基础技术：

- Vue 3。
- TypeScript。
- Vite。
- 当前切片使用服务端精确路径与增量 mount，不引入 Vue Router；只有需要客户端路由时再评估。
- OpenAPI client 或严格薄封装。
- 构建产物嵌入 Go。

页面：

- 公开主页、搜索、标签和资源详情。
- Share 详情、文件夹浏览和复制直链。
- 登录、上传、Folder、Resource、Publication、Share、回收站和 Token。
- 管理员 User、Group、全站 Resource、统计和设置。
- 安装向导。

交付要求：

- 桌面和移动端。
- 键盘可操作和基本可访问性。
- 中英文界面。
- 无运行时 CDN 和第三方追踪请求。
- 上传进度和每文件失败重试。
- 自动化组件测试和真实浏览器 E2E。

Vue 视觉原型可以在 P1 后开始，正式 API 联调在 P2/P3 合同稳定后开始。

当前完成状态：账户用量、匿名公开目录/详情、匿名 Share 详情/文件夹浏览、API Token、网页多文件上传、Resource 回收站、私有资源库、所有者 Publication 管理、owner Share 管理和 Folder Share 创建，以及管理员 User/Group、全站 Resource/Publication 治理、统计与索引设置页面已迁移到 Vue。登录/安装表单、认证视图可见性和退出按钮交互已迁移；Session epoch、Cookie/CSRF、忙锁和退出请求仍由 app.js 统一桥接。私有资源库、Publication、Share 和管理员管理复用既有认证壳、Session epoch、mutation 锁和严格薄 bridge；管理员页面使用 Group/override policy version 处理并发冲突；Folder 候选只包括已浏览/发现目录；Share UI 默认有效期为7天并受有效策略上限约束。管理员资源分页读取、单对象 GET 复查与 Publication 治理 UI、公开筛选、公开/私有三视图、私有批量移动/回收/添加和移除标签、索引设置和 robots/sitemap，以及私有资源日期/公开状态筛选与公开展示补齐均已完成开发验证。真实服务端完整产品 E2E 与全面键盘/可访问性验证等仍未完成，完整余项见下方清单，不能据此宣称 P8 整体完成。

管理员交互收口（2026-09-27）：刷新重建 Group 草稿；全站统计独立失败，不阻断 User/Group 列表；mutation 响应绑定目标、替换内容和策略版本，旧 Session 响应不得回写。结果不确定时仅只读复查，未确认的创建保持写入锁。Node 36 项测试、相关 Go focused 检查及 Debian 普通用户 Chromium mock-API 浏览器交互通过；覆盖独立分页、创建/状态/换组、Group 冲突恢复与删除保护、override 的 null/false/0/clear、截断响应与错误目标响应、创建锁定，并保留 owner 交互回归。此证据不代表真实服务端端到端或 P8 整体验收；下一切片为 Vue 登录/安装壳。

Vue 登录/安装壳（2026-09-27）：登录/安装模板迁入 `AuthShell.vue`，静态 HTML 仅保留 `auth-app` mount。Vue mount 就绪后才启动既有认证控制器，继续复用双语文案、CSRF Cookie、Session 事件和视图切换；认证控制器仍位于 `app.js`，本切片不宣称其已完全响应式迁移。补齐重复提交保护、规范初始化令牌末字符校验、提交后敏感字段清理、成功状态/framing 与账号形状校验。初始化结果不确定时只读复查 `/setup/status`，不重发 bootstrap。后续收口增加明确的不确定结果文案和可重复只读复查入口、锁定与 busy 文案分离，以及 pre-auth 响应与 CSRF Cookie 绑定校验。Node 36 项、当前完整快照 Debian Linux/CGO 全仓 test/vet 和 Chromium mock-API 回归通过；Windows Go 行为测试不作为目标平台证据。

### P8 当前剩余清单与顺序

2026-09-28 管理员治理切片：session/admin-only `GET /api/v1/admin/resources` 使用 ID 降序分页，全 owner metadata + current Publication head/active block；新增 `GET /api/v1/admin/resources/{resourceID}`，与列表单项同形并绑定目标。复用 Resource/Publication parser、既有 POST 权威、busy/epoch/不确定写锁；UI 按合法状态提供代发布、hide/unhide、rotate、带原因和永久失效确认的 revoke、仅清除 block 或清除并发布新代次。owner-unpublished 不经 unhide 恢复。响应不确定时不重发 POST，仅单对象 GET 复查；创建代次缺少可信新身份时，即使观察到 active head 也保持写锁，需人工核对后重新建立会话。资源读取错误独立，不阻断 User/Group；回收状态准确显示。Node 38 项、Vite、npm audit、最终完整快照 Debian Linux/CGO 全仓 test/vet（含 HTTP/OpenAPI 检查）和普通用户 Chromium 治理/mock-API 回归已通过；新增查询与状态、owner、回收/disabled owner 语义已在 SQLite 和固定 Oracle MySQL 8.4 OFF/ON proof 通过。MySQL proof 在 Ubuntu 隔离资源运行，仅为数据库证据；完整服务端产品 E2E 仍待完成。

2026-09-29 公开筛选切片：公开列表/detail 增加服务端展示分类 `image`，复用已验证 raw-inline MIME 与历史受限 PNG 证明，普通 `file` 排除这些图片；私有 Resource kind 仍为 file/text。筛选在 SQL keyset 分页前执行，游标继续绑定类型/发布者等全部条件。Vue 接入全部/图片/普通文件/文本、精确发布者、标签/搜索/排序组合与重置；草稿编辑不影响已有页的 load-more，append 失败保留已读页与 cursor，旧隐藏视图响应不回写。Node 38 项扩展断言、Vite、npm audit 0、Debian Linux/CGO 全仓 test/vet、固定 Oracle MySQL 8.4 OFF/ON 均通过；Debian 普通用户系统 sandbox Chromium 在请求的 1280×900 和 390×844 窗口验证筛选、分页、重试、重置、长度拒绝、双语、溢出与焦点。数据库 proof 包含已验证图片、声明 MIME 未验证文件、历史 PNG 证明、list/detail 一致性与 cursor 类型/发布者错绑定拒绝。首次浏览器 fixture 等待旧未筛选页面中的图片过早，修正条件后通过；不是完整移动端/a11y 或真实服务端产品 E2E 验收。

2026-09-29 三视图切片：公开/私有均提供原生按钮选择的列表、卡片、图片画廊，双语、选中状态、懒加载和预览失败占位。画廊切到服务端 type=image 筛选后从首页读取；切出保留图片筛选，重置恢复全部类型，分页绑定已提交条件。私有 JSON/kind 不变，image 是 file 子集，复用可信 MIME/历史 PNG 证明；新增 Session owner/admin GET `/api/v1/resources/{resourceID}/preview`，复用完整 hash、流量/带宽与最终权限/identity/MIME复查，no-store，仅支持可信图片。公开图片使用现有 raw 合同，增加原图下载/流量计数。Node38/38、build/audit及SQLite/MySQL OFF/ON开发回归通过；普通用户系统sandbox Chromium覆盖公开/私有三视图、图片正确目标、非图不请求、分页草稿隔离、错误占位、1280×900/390×844请求窗口和旧Session清除；不代表完整产品E2E或全面a11y验收。最终Linux回归和证据见施工worklog。

已完成批量切片（2026-09-29）：三视图勾选、全选已加载项、清空及数量，每批最多100个资源；append保留选择，目录/提交筛选/会话切换清空。移动/添加/移除标签使用 owner Session/CSRF PATCH，在既有事务内锁定当前metadata并只合并目标字段，保留其余标签及非目标字段；无变化200且不新增审计，回收复用DELETE撤销Publication/直接Share并明确确认对象/数量。顺序独立事务，部分失败保留成功结果；逐项成功/失败/未执行/不确定，未知仅原ID GET复查、停止剩余项、Session内保留目标写锁，不自动重发。Node41项、build/audit0、Debian13 Go1.26.7/CGO完整当前树test/vet、真实SQLite HTTP局部更新/owner隔离/回收撤销、固定MySQL OFF/ON写入proof与普通用户sandbox mock浏览器开发回归通过。MySQL后的修改仅SQLite测试fixture及前端上限检查/文档，产品数据库逻辑未变；这不代表同一正式候选或完整真实产品E2E。

已完成切片（2026-09-30）：私有资源 UTC 创建日期范围、当前公开状态筛选与分页游标绑定；公开列表/卡片文件名和标签展示、图片详情预览、详情/原图链接复制与二维码，以及 Session 公开图片原图二维码均已落地。浏览器回归发现旧 `app.js` 薄 bridge 拒绝新增查询参数，修复后在 Debian 13 使用同源归档通过 Linux/CGO 全仓 test/vet、普通用户 Chromium mock-API 桌面/移动端冒烟，Oracle MySQL 8.4 `partial_revokes=OFF/ON` 均通过含新筛选的 liveproof；Node 44 项、前端构建和 npm audit 0 通过。隔离测试证据仅在仓库外 `_temp/go-file-platform/artifacts/`；这些是开发验证，不是完整真实服务端产品 E2E 或候选发布验收。

真实服务端 E2E 起步（2026-09-30）：固定时钟 SQLite fixture 上的本机 TLS HTTP 客户端回归，经过真实 Cookie/CSRF 往返验证网页、初始化、登录、Session 图片上传并公开、私有库公开状态筛选、管理员全站资源读取、匿名原图字节及退出后拒绝；Debian 13 Linux/CGO 全仓 test/vet 通过。另有 Debian 13 普通用户 Chromium 连本机实际 HTTP/SQLite 服务端的 opt-in 回归（`-tags browser_e2e`），桌面/移动端窗口验证安装、登录、会话 Cookie/CSRF、网页图片发布及匿名原图、管理员隐藏及匿名链接失效、退出和认证表单焦点。该开发验证只覆盖所列路径；未完成认证控制器迁入 Vue、完整产品 E2E 或正式候选矩阵。

安装/登录表单迁移（2026-10-01）：`AuthShell.vue` 接管安装提交、重复提交锁、敏感字段清理、不确定结果锁定及手动只读复查、登录提交与 busy 文案；原 `app.js` 仅保留这一表单所需的严格请求/错误/翻译桥接，仍负责 Session epoch、Cookie/CSRF 校验、视图切换、退出和跨组件事件。Node 44 项、前端构建、Debian Linux/CGO 全仓 test/vet、Chromium mock-API 三种认证异常/原有冒烟与真实服务端桌面/移动端纵向路径均通过。真实浏览器路径还覆盖管理员创建 Group/User、写入单用户策略覆盖以及持久状态与完整审计链复查。此切片未完成认证控制器整体响应式迁移、全面可访问性和完整真实服务端产品 E2E。

Session/视图/退出交互收口（2026-10-01）：`AuthShell.vue` 接管安装、登录、公开路径和工作区的可见性以及账户栏退出按钮的渲染/点击；`app.js` 仍负责共享 Session epoch、同源请求/CSRF、所有写入忙锁、退出请求及 `gfs:session` 事件。视图在事件处理时同步设置 DOM 可见性，避免其他 Vue 面板读取旧的 `#app-view.hidden`。Node 44 项、build/audit 0、Debian Linux/CGO 全仓 test/vet、mock Chromium 及真实 HTTP/SQLite Chromium 1280×900/390×844 均通过；真实服务端回归另核对退出按钮可聚焦及退出后 Session 失效。仅覆盖所述路径，不代表全部认证控制器已响应式迁移或 P8 整体验收。

真实浏览器产品路径扩展（2026-10-01）：Debian 13 普通用户 Chromium 连实际 HTTP/SQLite 服务端的双窗口回归新增 Folder/Tag 创建、带标签文本定向上传、文件夹 Share 创建、无 Cookie 的匿名详情/metadata/entries 和直链正文、撤销后 404、回收与恢复；以 SQLite Folder/Tag/Resource/Share 计数和审计链复核。测试用限速器独立时钟补充 Session 令牌，运行 fence 和数据库仍用真实时间。当前 Linux/CGO 全仓 test/vet、mock Chromium 和 opt-in 真实双窗口通过；匿名详情页只检查服务端页面响应，尚未在独立顶层导航验证 Vue 渲染。完整产品 E2E 和候选验收仍未完成。

匿名 Share 顶层页面验证（2026-10-05）：扩展同一 opt-in 真实 HTTP/SQLite Chromium 测试，在独立无 Cookie 浏览器 profile 顶层导航文件夹 Share，验证 `ShareDetail.vue` 渲染根目录文件、子目录文件以及返回父目录；核对新建子目录资源的 SQLite 父子归属。保留服务端 `frame-ancestors 'none'`，仅测试服务端在成功页面注入同源驱动，不改产品资产或匿名授权。Debian 13 普通用户系统 sandbox Chromium 的 1280×900/390×844 双窗口与 Linux/CGO 全仓 test/vet、原有 mock 冒烟均通过；管理员异常/会话切换、基本可访问性系统验证及下载限制等仍属 P8 余项。

管理员冲突与会话切换真实浏览器验证（2026-10-05）：同一隔离 HTTP/SQLite Chromium 桌面/移动回归让管理员创建 Group/User/override 后以另一次实际 Session 请求推进 Group policy version，再从旧 Vue 草稿提交，确认 409 冲突且未覆盖服务端值；刷新取回新版本与草稿。退出管理员后以普通用户重新登录，验证管理区不出现，管理 API 返回 403；SQLite membership/Group version、override v2 和完整审计链复查仍通过。Debian Linux/CGO 全仓 test/vet、mock Chromium 与真实服务端双窗口通过；尚未覆盖管理员结果不确定/旧请求延迟回写的真实网络路径。

Share 下载上限真实浏览器验证（2026-10-05）：上述真实 HTTP/SQLite 文件夹 Share 设置 `max_downloads=1`；匿名 `HEAD` 不消耗次数，首个 `GET` 返回准确文本正文，第二次 `GET` 返回 404。SQLite 持久账本确认上限1、已消耗1、预留0和一次 transfer attempt，撤销后详情及 metadata 均 404。测试的认证/全站请求限速时钟单独推进以补充令牌，authn 数据库时钟与 runtime fence 仍用真实时间。Debian 13 普通用户 Chromium 桌面/移动、Linux/CGO 全仓 test/vet 与 mock 冒烟通过；到期及并发限制的真实浏览器路径仍待扩展，原有 HTTP/双库 proof 不视为同一正式候选验收。

管理员创建结果不确定真实浏览器验证（2026-10-05）：隔离测试代理让真实 HTTP/SQLite `POST /api/v1/groups` 完成提交后仅将一次 201 JSON 响应替换成格式错误的 201；桌面/移动 Chromium 确认 Vue 提示“操作结果不确定”并阻止重发，管理员只读刷新可见已创建 Group 但不解除创建写入锁。SQLite 仅有一个目标 Group，代理累计仅一次目标创建 POST；仅修改 opt-in 测试夹具，未变更生产协议或安全边界。

旧管理员读取响应真实浏览器验证（2026-10-05）：隔离测试代理先从真实 HTTP/SQLite 服务端取得旧管理员 `GET /api/v1/groups` 的 200，然后暂扣响应；浏览器真实退出管理员并登录普通用户后才显式放行。桌面/移动 Chromium 验证旧会话 `gfsAdminAPI` Promise 被拒绝、普通用户页面不出现管理区且管理 API 返回 403。此证据证明跨重新登录的共享 Session epoch 隔离，尚不证明旧 Vue 管理列表请求回写边界；后者仍待单独验证。

Share 到期真实浏览器验证（2026-10-05）：同一隔离真实 HTTP/SQLite 服务中的 Vue 创建第二个短期文件夹 Share；匿名 metadata 和目录在有效期内可读，测试夹具以 SQLite 保存的实际 `expires_at` 等待真实服务器时钟越过边界，再核对详情、metadata、entries 和文件直链均为 404。数据库复核该 Share 未撤销且确已到期；不推进 Session 时钟或运行租约，不把浏览器虚拟时间误当服务器时间。

Share 并发和基础键盘语义点检（2026-10-05）：第二个短期文件夹 Share 在有效期内用匿名并发 `GET` 争抢 `max_downloads=1`；测试 HTTP 夹具等待两个 GET 都到达才放行进入真实服务端，一个获得正确正文、另一个为 404；SQLite 确认该 Share consumed=1、reserved=0、一次 transfer attempt。桌面/移动真实 Chromium 还核对匿名文件直链的可访问名称与焦点、管理员区域标题关联、Share 原生 dialog 标题和输入 label 关联及关闭键焦点。已有 authn 层并发 admission 事务测试；浏览器点检不等于全站键盘和系统性可访问性验收。以上均为 Debian 13 开发验证，未代替正式双库同一候选生命周期验收。

1. 全面组件行为、桌面/移动端、键盘和基本可访问性验证，以及真实服务端完整产品 E2E（管理员旧 Vue 列表延迟回写及其他不确定结果、Folder/Tag/回收站更完整状态路径）。新增读取/筛选数据库语义继续同步验证 SQLite/MySQL 8.4。共享 Session/CSRF、epoch、写入忙锁与退出请求继续保持单一权威，不以表单及视图迁移冒称全部认证控制器响应式迁移。

已完成切片（2026-09-29）：Session 图片上传→同事务发布→匿名原图完成真实 SQLite/HTTP 回归；修复提交后 Session 读取资源与 Publication 被误拒绝造成 `commit_unknown` 的问题。安全文本资源新增 Session-only `POST /api/v1/uploads/text` 和 Vue 创建表单，UTF-8 Blob 经 intake reservation/commit 与审计 replay 绑定到 `kind=text`。真实 SQLite/HTTP 覆盖 CSRF/Bearer/非法字节、公开附件及私密 Share 附件、篡改 kind 拒绝；Oracle MySQL 8.4 OFF/ON 均通过文本 kind/审计回放 proof。Node 44 项、Vite、npm audit、Debian Linux/CGO 全仓 test/vet 和 Chromium mock 浏览器通过；不代表正式同一候选或真实完整产品 E2E。

已完成切片（2026-09-30）：追加 v15 单例持久索引开关，fresh 默认关闭；管理员 Session+CSRF/Origin、版本冲突、同事务审计与管理面板只读复查。`/robots.txt` 与 `/sitemap.xml` 用校验的 request origin；后者仅遍历公开 Publication 权威列表（50000 上限）、关闭返回 404，私密 Share 不入站点地图；首页及公开详情默认 noindex。SQLite 真实 HTTP/审计/Publication 回归、MySQL 8.4 OFF/ON 设置读写与审计回放、Debian 全仓 CGO test/vet、Node 44/44、前端构建与 Chromium smoke 通过；未完成完整产品 E2E 或正式候选验收。证据见 `_temp/go-file-platform/worklog.md`。

这些项目均从属于产品需求，不因最小实现而删除。管理员与登录壳局部通过不代表 P8 整体完成；P9/P10 和发布仍未完成。上方日期化收口记录为历史进度，本清单为当前执行顺序。

## P9：部署、安装和恢复

交付：

- Compose + SQLite。
- Compose + MySQL 8.4。
- systemd + SQLite。
- systemd + MySQL 8.4。
- 有对应测试环境的目标宿主 host check；Ubuntu 24.04、Debian 12 当前未测试，Windows 不纳入检查。
- HTTP、Direct HTTPS 和 trusted proxy 指南。
- 初始化、升级、备份、restore、doctor 和卸载文档。
- SQLite 和 MySQL clean-host restore。
- 扩展离线 restore finalizer，使其理解 V1 Share、Publication head、用户 reset 状态和全部 bearer epoch。

此前高保证 backup artifact helper 标为实验性增强。V1 基础发布不能继续被一个尚无 production backend 的协议永久阻断，但仍必须有加密备份、manifest、clean-host 恢复和抽样 hash 验证。

完成条件：`docs/support-matrix.md` 的正式场景都能从 release artifact 或 immutable image 完成真实生命周期验收。

每条 clean-host restore 路径必须在开放 listener 前执行 V1 restore finalization，并验证旧 Session、API Token、旧/V1 Share 和公开 URL 全部失效，Publication head 为空；除本次离线建立的 recovery administrator 外，每一个普通或管理员账号都必须 `reset_required`，旧密码不能登录。随后只允许创建新的 Publication、Share 和 Token。

## P10：候选验收

### 代码和数据库

- `go test ./...`。
- Linux `go test -race ./...`。
- `go vet ./...`。
- SQLite 和固定 Oracle MySQL 8.4 fresh/upgrade/drift。
- schema checksum、dirty、外键、索引和并发事务。
- required test 不允许 skip。

### 产品 E2E

- 公开主页、筛选和稳定 URL。
- Share 详情和下载工具直链。
- 严格次数、存储配额、月度流量和带宽。
- Folder、Tag、回收站和图片。
- scoped API Token 图片上传、`publish=true` 与图床直链合同；PicGo、Typora、curl 真实客户端上传验收可跳过，不作为发布必过项，未执行仍记为未测试。
- 管理员用户组和策略。

### 平台

- 有对应测试环境的目标矩阵场景；当前 Debian 13 开发验证已完成的组合见 `docs/support-matrix.md`，其他组合标记未测试。
- 至少一个 trusted proxy HTTPS 场景。
- graceful shutdown、重启和 host reboot。
- 备份、销毁原环境、clean-host 恢复。
- 恢复后快照内旧 Session/API Token/Share/Publication 全部失效且不会因重启恢复。
- 除 recovery administrator 外的每个账号旧密码登录失败并要求重置。
- 日志 secret 和完整 Share URL 扫描。
- 镜像、依赖、许可证和漏洞检查。

完成条件：已执行的场景绑定同一候选 commit、构建版本和镜像 digest。未运行、skip、没有环境或环境不匹配只能标为未测试，不推断兼容性；Windows 不在候选测试矩阵。

## 建议提交边界

1. P0 文档权威重置和 Debian 12 修正。
2. v7 Group schema、策略 service 和双库测试。
3. Group/User API 和管理基础。
4. v8 Blob/Resource/Folder/Tag schema 和迁移。
5. Resource/Folder API 垂直切片。
6. Publication 和公开主页 API。
7. Share v2、详情和直接下载。
8. 配额、流量和带宽。
9. 回收站和 purge worker。
10. 图片处理和图床 API。
11. Vue 前端分区交付。
12. Compose/systemd、备份恢复和完整矩阵。

不要把 schema、全部后端、Vue、部署和文档塞入一个不可复核的大提交。每一批必须保持仓库内部一致并运行适用测试。
