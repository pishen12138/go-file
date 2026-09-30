# V1 安全模型

## 文档效力

本文从属于 `docs/product-requirements.md`。V1 以实用自托管为目标，不采用此前收缩 MVP 的复杂发布治理，但不放弃认证、对象授权、凭据保护、内容隔离、配额和日志脱敏等必要底线。

## 信任边界

V1 假设：

- 单个受管理员控制的 Ubuntu 24.04 或 Debian 12 `amd64` 主机。
- 一个应用实例。
- 本地磁盘由该主机管理员控制。
- SQLite 文件或 Oracle MySQL 8.4 由同一部署管理员控制。
- 反向代理模式下，代理配置和到应用的本机链路属于管理员信任边界。

V1 不试图防御已经取得主机 root、数据库管理员或应用 HMAC key 的攻击者。

## HTTP 和 HTTPS

HTTP 是正式支持的完整功能，不要求 detached approval、签名风险记录、可信时间 claim 或到期自动关闭。

HTTP 下必须：

- 安装时显式选择 HTTP。
- 登录页、工作台和管理页显示明文传输警告。
- 使用独立的 HTTP Session/CSRF Cookie 名。
- 保持精确 Host、Origin 和 CSRF 校验。
- 不设置 `Secure` Cookie 属性，因为浏览器在 HTTP 下不会发送它。
- 文档明确说明同网段观察者可读取密码、Token 和文件内容。

HTTPS 下必须：

- Cookie 使用 `Secure`、`HttpOnly`、Host-only 和合适 SameSite。
- 支持应用直接 TLS 或可信反向代理 TLS。
- 默认安装引导推荐 HTTPS，但不能用 HTTPS 缺失阻断已明确选择的 HTTP 部署。

HTTP 和 HTTPS 的凭据不跨 scheme 复用。

## 身份和凭据

- fresh install 没有默认账号或默认密码。
- 首个管理员通过一次性安装流程创建。
- 密码使用 Argon2id。
- Session、API Token、Share 和 bootstrap secret 使用 CSPRNG。
- 数据库只保存密码 hash 或用途独立 keyed HMAC。
- API Token 和 Share token 只在创建时显示完整 secret。
- V1 API Token 使用 `gfp_v2_` 类型，只在显式允许的 `/api/v1/*` 路由生效；旧 `gfp_v1_` 和无前缀 Bearer authority 在 v7 cutover 后永久关闭。
- 密码、角色、状态和账号禁用立即撤销适用凭据。
- 管理员不能读取用户密码、API Token secret 或 Share token。

## 对象授权

每个敏感操作在数据库事务中重新校验：

- actor 当前状态。
- 用户角色。
- 用户组和单用户覆盖策略。
- Resource 或 Folder 所有权。
- Publication 或 Share 当前状态。
- API Token scope。
- 配额和并发限制。

不存在和越权对象对普通用户使用一致 `404`，避免枚举。管理员覆盖必须是显式代码路径并写审计。

## 公开资源

公开发布是用户明确选择的可发现状态：

- 公开主页、搜索、标签和 sitemap 可能暴露资源元数据。
- public ID 不提供保密性。
- 栅格图片可被外部网页直接引用。
- 管理员应只公开允许公开的内容。
- 取消公开会立即阻止服务端新请求；公开图片的规范缓存最多可继续复用 60 秒，外部转载和已下载副本无法收回。

fresh install 默认 `noindex`，降低误配置后被搜索引擎发现的概率。开启索引必须由管理员显式操作。

## 私密 Share

Share 是 bearer capability。持有详情页链接的人可以把同一 token 用于直接下载，持有直链的人也能推导详情页。

Share 防护：

- token 至少 256 bit 随机熵。
- V1 token 精确使用独立 `gfs_v2_` 类型；v10 cutover 后历史 `gfs_v1_` 永久不是 bearer authority。
- 数据库只保存专用 HMAC。
- 路由支持到期、撤销和严格最大下载次数。
- Share 页面和响应设置 `noindex,nofollow`。
- `Referrer-Policy: no-referrer`。
- 不进入公开搜索或 sitemap。
- 日志、代理、错误监控和指标不记录完整 token 或完整路径。
- 管理 API 不重新展示 token。
- 无效状态统一隐藏为 `404`。

这些措施不能防止链接通过聊天记录、截图、剪贴板、浏览器历史或接收方转发而泄露。产品和帮助文档必须明确提示该剩余风险。

直接下载不依赖 Cookie 或 API Token。环境凭据不得扩大 Share 的目标范围。文件夹 Share 每次请求重新验证动态成员关系。

P4 management 只接受 owner 浏览器 Session，不接受 Bearer，也不建立隐式管理员代建或读取 secret 的路径。完整 capability 只在创建成功响应，以及持有同一 token 后取得的匿名 metadata/entries URL 中出现。应用、反向代理、APM 和错误监控只能记录 route template，不能记录 `/s/*` 原始 URI、path、query、Referer 或 response body；Share 创建 endpoint 禁止 response-body capture。

最大下载次数耗尽时，新的 download admission 使用隐藏式 `404`，但有效 Share 的详情页、metadata 和 entries 可以继续显示剩余次数为零。到期、撤销、owner disabled 或根 target invalid 时，全部匿名 Share route 都隐藏为 `404`。thumbnail 只读取已经安全重编码并验证的栅格 derivative；P4 不以原始文件回退，P7 前没有 derivative 即 `404`。

## 下载计数和流量

最大下载次数属于授权，不是最终一致统计。并发请求必须通过数据库原子 reservation，不能先查询计数再异步增加。

P4 在发送响应前预留 Share 下载许可；P5/v12 流量账本上线后，同一 admission 事务还按完整正文预留月度流量。Share admission 只对随后发生的显式 owner revoke 成为授权线性化点；到期、账号禁用、restore finalization、Resource recycle 或目录移动必须在 write intent 前重新验证并立即阻止。进入响应 write intent 后，客户端中断仍消耗一次下载次数；自 P5/v12 起流量按实际发送字节结算。结果不确定时保守保留适用的次数或流量 reservation，等待 reconciliation。

每个 admitted Share GET 绑定持久 runtime instance 和单调 fencing token。应用必须先取得进程级排他数据库租约，再按统一权威锁序注册/续租 durable runtime；新 admission、write intent 和 settlement 都验证当前 fence。监听前 reconciliation 按同一锁序释放前一 runtime 的 prewrite reservation，但把其 write intent 保守转为 unknown，绝不返还下载次数。仅凭 admission deadline 不能释放仍可能运行的当前 handler。

V1 所有文件正文路由都不支持 Range，也不得返回 `206`，避免多区间、重试和最大下载次数之间产生不清晰语义。服务端先完成认证和对象可见性解析，再对有效目标拒绝 Range，避免用错误码枚举私有对象。

## 上传和文件系统

- 上传必须已认证，不允许匿名上传。
- 使用服务端生成的 storage key，不把用户文件名作为磁盘路径。
- 私有目录和文件使用最小权限。
- 拒绝符号链接和路径穿越。
- 上传要求确定长度和单文件上限。
- 进行磁盘空间、水位、inode、并发和存储配额检查。
- 临时文件完整写入、sync 和验证后再原子提交。
- 下载前验证 artifact identity、大小和 SHA-256。
- 数据库与文件系统结果不确定时进入显式恢复状态，不能假装普通失败。

## 图片内容

客户端声明 MIME 只作输入提示，不决定 inline 行为。

允许 inline 的内容必须：

- 由服务端按真实字节识别为 JPEG、PNG、GIF 或静态 WebP。
- 通过受限解码器验证。
- 满足文件大小、像素、宽高、帧数、内存和时间限制。
- 返回 `X-Content-Type-Options: nosniff`。

动画 WebP、SVG、HTML、JavaScript、XML 和其他不受支持内容不通过图片路由 inline。原始文件若允许保存，只作为附件下载。缩略图由服务端安全重编码并去除 EXIF。

公开栅格图片可以设置 `Access-Control-Allow-Origin: *` 以满足图床；认证 API、私密 Share 和管理路由保持 CORS 关闭。

V1 不提供病毒扫描。管理员应把未知来源文件视为不可信附件。

## 浏览器安全

- 状态变更使用 CSRF token 和精确 Origin。
- 登录轮换 Session。
- 本地跳转只允许规范站内绝对路径。
- 管理和 Share 页面不加载第三方脚本、字体或统计服务。
- Vue 构建产物本地嵌入，不依赖运行时 CDN。
- 默认 CSP 禁止任意脚本和对象嵌入，并按 Vue 构建需求使用可审查的静态资源策略。
- JSON API 使用 `nosniff` 和 `no-store`。
- Share token 不写入 Cookie、localStorage 或 analytics。

## 限流和资源耗尽

至少限制：

- 登录和密码重认证速率。
- 每 IP 请求速率。
- 全局请求并发。
- 上传全局和单用户并发。
- 下载全局、每 IP 和每 Share 并发。
- Blob 完整性 hash 并发。
- 全局、用户组和用户下载带宽。
- 图片解码并发和资源预算。
- 单用户存储和 UTC 月度下载流量。

V1 是单实例，因此瞬时 token bucket 可驻留进程内；配额、最大下载次数和月度流量必须持久化到数据库。

## 审计和日志

关键事件写入持久审计：

- 安装和管理员创建。
- 登录安全事件、改密和凭据撤销。
- 用户、角色、状态、用户组和策略变更。
- API Token 创建和撤销。
- 上传 commit 或不确定结果。
- Resource 移动、重命名、回收、恢复和清理。
- Publication 创建、取消、轮换和撤销。
- Share 创建、撤销和策略变更。
- 配额和系统设置变更。

日志和审计不得记录：

- 密码。
- Session、API Token、bootstrap secret。
- 完整 Share token 或 URL。
- HMAC key。
- 数据库密码或完整 DSN。
- 主机私有文件路径。

高频页面访问和传输事件可以进入独立统计表，不要求全部进入 HMAC 审计链。授权计数不能依赖异步日志。

## 回收和删除

逻辑删除立即阻止访问并撤销 Publication 和直接 Resource Share。物理清理延后执行。

GC 必须验证数据库 intent 和精确文件身份。删除结果未知时进入 `reconcile_required`。只有确认物理对象已清理后才释放存储配额。

恢复 Resource 不恢复旧公开 URL 或已撤销的直接 Resource Share；需要直链时必须手动新建。仍有效的动态文件夹 Share 按当前 active 成员解析，恢复到其范围内的 Resource 会再次可见，恢复操作不重新启用任何已撤销的 Share。

## 备份和恢复

基础正式备份必须包含同一一致点的：

- SQLite 数据库或 MySQL 逻辑备份。
- 完整 Blob/Derivative 目录。
- 应用 HMAC key 和必要 secrets。
- 非敏感配置、版本和 schema 信息。
- SHA-256 manifest。

备份在离开主机前应加密。恢复必须在 clean host 验证数据库、文件和抽样 SHA-256。此前高保证 backup artifact 协议可以作为实验性增强，但不再是基础 V1 唯一发布路径。

从历史备份恢复会回滚数据库内的撤销和账号状态。为避免恢复点之后已撤销的凭据重新生效，clean-host restore 必须在开放 listener 前执行离线 restore finalization：

- 验证审计链和全部 Blob 身份。
- 递增全局 credential epoch 和所有用户 auth version。
- 撤销快照内全部 Session、API Token 和 Share，包括旧安全 MVP Share。
- 将快照内所有 active、unpublished 或 hidden Publication 终态撤销并清除 head。
- 除本次离线建立并获得新密码的 recovery administrator 外，将每个普通或管理员账号设为 `reset_required`，并使快照内旧密码无法登录。
- 记录 restore finalization 审计事件。

恢复后旧 Share 和公开 URL 不会自动恢复；管理员和用户必须显式建立新的 Publication、Share 和 API Token。该保守边界优先于保持旧外链可用性。

## 明确剩余风险

- HTTP 会暴露明文凭据和内容。
- Share 链接泄露后，持有者可在撤销或到期前下载。
- 公开内容可能被缓存、转载和搜索引擎保存。
- V1 不扫描恶意附件。
- 单机磁盘或管理员误操作仍可能造成数据丢失。
- 单实例在进程或主机故障期间不可用。
- root、数据库管理员或 HMAC key 泄露超出应用安全边界。
