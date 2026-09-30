# 历史安全 MVP 开发与发布计划

> [!IMPORTANT]
> 本文件记录此前收缩版安全 MVP 的执行与证据计划，自 V1 产品重置后不再是当前计划。当前需求是 [`product-requirements.md`](product-requirements.md)，当前实施计划是 [`development-plan.md`](development-plan.md)。固定 32 条路由、禁止预览和计数、SQLite 仅测试等历史约束不得覆盖 V1 决策。

## 基线

`docs/mvp-requirements.md` 是本历史计划对应的需求快照。本文件仅用于解释当前代码如何形成，不再定义后续范围。V1 工作由 `docs/development-plan.md` 管理。

下表“已实现”表示当前工作树中存在相应实现，不等于当前候选已完成发布环境验证。任何历史 Windows、Linux、Oracle MySQL、Compose 或扫描结果只对其明确绑定的候选和环境有效；最终候选必须重新执行适用门禁。

## 实现盘点

| 项目 | 当前状态 | 发布前动作 |
|---|---|---|
| 安全启动、认证、Session、API Token、CSRF、审计 | 已实现 | 运行默认、race 和安全负向测试 |
| 任意字节上传、私有存储、SHA-256 完整性 | 已实现 | SQLite E2E、Linux 文件系统和容量/故障测试 |
| Resource 所有者/管理员列表、元数据、下载、删除 | 已实现 | 多用户隔离、管理员覆盖、附件响应验收 |
| 高熵、可过期、可撤销的同源 Share | 已实现 | 生命周期、日志脱敏和同源剩余风险验收 |
| 嵌入式 HTML/CSS/原生 JavaScript UI | 已实现 | 默认简体中文、当前页面英文切换、桌面/移动端、键盘和无第三方请求检查 |
| 双方言迁移与 live schema 校验，最新 v6 | 已实现，含 v5 Resource authority transition、迁移前精确 prefix 与锁内复核 | 固定 MySQL 8.4 upgrade、drift 和双模式实测 |
| secret-file 输入、bootstrap 策略、`/healthz`、`/readyz` | 已实现 | Linux 权限负向测试和实际 secrets 挂载验收 |
| 单应用实例与数据库排他租约 | 已实现 | 第二副本启动失败测试 |
| Dockerfile | 已存在 | 构建、版本、非 root、镜像扫描和 digest 固定 |
| Docker Compose 四 transport | 已实现 `direct-http`、`direct-https`、`direct-dual`、`trusted-proxy` | 用最终 immutable image 对所选模式重跑并绑定 endpoint/readback 证据 |
| 无监听恢复、文件身份重绑、恢复 bearer 全失效 | 已实现 | 按 MVP clean-host unpublished restore/rollback 合同用最终候选演练 |
| 备份、恢复和发布回滚 | age/Ed25519 reference helper、canonical application payload framing 与双门禁 deterministic two-pass reference profile 已实现并接线；旧 schema-v6 明文 checksum-only test plumbing 仍隔离保留，所有 reference 结果固定 `off_host=false`、`production_capable=false`、`production_gate=NO_GO` | 实现 production trusted-control member profile、production-capable off-host backend、clean-host restore、unpublished acceptance 和 rollback |

## 阶段 1：冻结接口与范围

- 以 `internal/secureapp` 的 32 条精确 method/path route 为唯一 HTTP surface，不增加 `/api` 兼容路由、重定向或结尾斜杠别名。
- API Token 只保留 `upload` scope；Resource/Share 管理只接受 Session，按 owner/admin 授权。
- 上传继续接受任意字节，但所有 Resource/Share 下载只允许完整 `200` 附件响应；继续全局拒绝 `Range`，不实现预览。
- 最新 schema 固定为 migration v6；v5 是非空 v4 Resource authority 的显式 operator transition，v6 增加 durable HTTP listener control。任何后续 schema 变化必须成为新迁移，不修改已发布迁移 SQL 或校验和。
- 保持延期项不进入候选：密码 Share、Range、counts、preview、GC、API v2、Redis、多实例、legacy import。

完成条件：路由清单、迁移目录和延期清单与 `docs/mvp-requirements.md` 一致。

## 阶段 2：完成部署交付

- 保持一个 `app`、固定 Oracle MySQL 8.4 和精确一个 transport 模式，不加入 Redis。四种候选模式为 `direct-http`、`direct-https`、`direct-dual`、`trusted-proxy`。
- `app` 固定单副本；MySQL 仅私网可达。仅发布所选 transport 合同声明的 endpoint；`trusted-proxy` backend 必须只绑定 host loopback。
- 为 MySQL 数据和 `GFP_INTAKE_ROOT` 使用独立持久卷。管理员外部 edge 或 direct TLS 状态不属于应用卷，必须另行认证和 escrow；文件存储不得放入容器可写临时层。
- 使用 Compose secret files 提供 MySQL DSN、Session/Token/Audit/CSRF/Share HMAC key；fresh install 临时提供 bootstrap secret，安装后删除其配置。所有 secret 只读挂载并满足服务 UID 的 `0400`/`0440` 检查。
- 提供只读专用 MySQL CA。`trusted-proxy` 仅信任固定 Compose gateway `/32`，并验证伪造或非管理员 edge 的转发头不能绕过 HTTPS/客户端地址边界。
- 所选 transport 和任何外部 edge 的访问日志不得保留完整 `/s/:shareToken`；错误与指标也不得带 capability path。UI 和 API 不加载第三方 origin。
- `direct-http` 或生产启用 `direct-dual` HTTP endpoint 时，强制 exact host allowlist，生成并一次性消费 detached Ed25519 `CLEARTEXT_TRANSPORT_APPROVAL_V1`；实现用途隔离 key registry、strict closed record、原子 durable claim/replay rejection、publication receipt 和 expiry 自动 closure。环境确认短语不得替代该记录。
- healthcheck 使用 `/readyz`，编排顺序不能代替应用自身的数据库、迁移、审计和存储就绪门禁。

完成条件：全新 Linux 主机能由一条受控 Compose 启动流程获得所选 transport 服务，外部只能访问合同声明的 endpoint，MySQL 不暴露，第二 app 副本不能取得数据库租约；任何明文生产 endpoint 的 detached 风险接受和一次性消费均通过。

## 阶段 3：数据库与迁移验证

- SQLite 快速测试覆盖 fresh v6、重复 apply、历史 prefix 到 v4、v4 到 v5 authority transition、v6 listener control、迁移校验和、dirty、精确 table/index/FK/check/domain 漂移、零写入拒绝和 Resource 对已提交上传的对账。
- Oracle MySQL 8.4 使用固定 digest、专用空库、专用 CA、`require_secure_transport=ON` 和受限账号运行 live proof。
- MySQL 测试必须实际运行而非 skip，并分别覆盖要求的 `partial_revokes=OFF` 与 `partial_revokes=ON` 环境；两种模式都必须使用禁用 event scheduler、精确权限和 root-definer guard，逐项证明 trigger、event、procedure、function 被认证 inventory 拒绝，并记录候选 commit、容器 ID、镜像 digest 和非敏感结果。
- 验证 MySQL InnoDB、`utf8mb4_bin`、UTC、strict SQL mode、持久化设置、外键/check/index、`CHECK ENFORCED`、index visibility/order、v1/v2/v3 prefix upgrade、精确空 ledger crash-resume、迁移锁和运行期排他租约。
- 在迁移前生成一致备份；注入迁移失败，确认不开放 listener，且只能按恢复流程处理 dirty 状态。

建议命令如下，均为待实际执行项：

```text
go test ./...
go test -race ./...
go run -tags=mysql84integration ./internal/liveproof/cmd/mysql84evidence
```

完成条件：SQLite 与两套 MySQL 8.4 结果全部通过，且结果明确表明目标测试实际运行、未跳过。

## 阶段 4：功能与安全 E2E

- Fresh bootstrap：空安装要求一次性 secret，首个管理员创建成功一次；并发或重复 bootstrap 失败；安装后带 bootstrap secret 重启失败。
- 认证：登录轮换 Session，Session cookie/CSRF/Origin 负向用例通过；HTTPS 严格要求 `Sec-Fetch-Site: same-origin`，非可信 HTTP origin 允许浏览器完全省略 Fetch Metadata 但拒绝任何存在且非 `same-origin` 的值；密码、角色、状态和全局失效按预期撤销凭据。
- 上传：用空文件、随机二进制、NUL/非 UTF-8、HTML/JavaScript 标记和接近上限文件验证任意字节路径；错误长度、超限、并发和中断不留下可访问 Resource。
- Resource：至少两个普通用户和一个管理员验证分页列表、元数据、完整下载、逻辑删除、对象存在性隐藏和管理员覆盖。
- 下载：普通 Resource 与 Share 都固定 `application/octet-stream`、`attachment`、`nosniff`、`no-store`、CSP、`no-referrer`；正文 SHA-256 相同；任何 `Range` 返回 `400`。
- Share：验证 token 仅创建时返回、数据库/审计/日志无明文；有效下载成功；到期、主动撤销和 Resource 删除后立即 `404`。
- 路由：逐项检查 32 条精确 method/path route；旧 `/api/file`、`/upload`、`/image`、`/explorer`、`/video` 及大小写/斜杠变体保持 `404` 且无重定向。
- UI：在当前桌面与移动浏览器检查简体中文默认界面、中英文即时切换、登录、上传、分页、下载、删除、Share 创建/复制/撤销；检查静态及运行时文案无中英混杂、键盘基本可用、无横向溢出、无第三方网络请求和无内联脚本放宽 CSP。

完成条件：功能正向与安全负向用例均通过，失败响应不泄露路径、DSN、secret、对象存在性或完整 Share URL。

## 阶段 5：运维演练

- 在 fresh Compose 环境完成 bootstrap，随后移除 bootstrap secret 挂载并重启，确认服务仍就绪。
- 停止唯一 app 副本，在同一个 app/database/renewal lock 窗口内以确定性 member producer 对同一点 MySQL、完整 intake 卷、五个 HMAC key、专用 CA、部署/transport 配置和镜像 digest 执行 hash-only measurement，再重新生成并把逐字节一致的 canonical payload 直接流式输入 encryption；两遍均不得把完整明文生产归档或可重构分片写入持久介质。
- 从独立 trusted control 使用一个或多个 age X25519 recipient 加密完整 payload，以用途独立的 Ed25519 backup signing key 生成 detached signature，并通过 closed backend adapter create-only 写入 off-host immutable storage。reference adapter 必须固定 `production_capable=false`。
- `docs/backup-artifact-contract.md` 仅记录当前 helper/reference adapter 的从属 wire contract 和已实现边界；不得将其当作生产资格、脚本接线或发布授权。
- 由独立 trusted control readback 并验证 policy、ciphertext digest/size、recipient set、detached signature、storage receipt、key state 和 replay state；缺少经验收的 production-capable backend 时不得进入生产恢复。
- 在 clean-host 隔离环境恢复整套备份，不提供 bootstrap secret，并保持普通 app 和所有 frontend 停止；仅运行 `operator restore-rebind`，确认 durable begin、文件 marker/native identity 重绑、finalize、`global_epoch` 增加及全部 restored Session/API Token/Share 撤销。
- operator 成功后只用无 host publication、无 frontend network member的 unpublished acceptance profile 启动普通应用，并由独立 trusted control 通过受控内部通道验收；前后 readback 精确容器/image/config 和未发布拓扑，失败立即停 app 并复验 closure。
- 演练失败升级回滚：停止服务，恢复发布前数据库、文件和 key 的一致快照，再对该快照运行同一 offline operator，最后运行上一候选。禁止只恢复数据库或只恢复文件，也不执行手写 down migration。
- 记录并接受边界：没有仓库外 monotonic checkpoint 时，内部一致的完整数据库历史回滚会连同 audit anchor、密码 hash 和用户状态一起回滚，数据库内验证不能自行识别。
- 记录恢复点、开始/结束时间、命令、镜像/commit、数据量、抽样哈希和结果，不记录 DSN、key 或 Share URL。

完成条件：bootstrap、recipient-encrypted backup、detached verification、off-host immutable readback、clean-host unpublished restore 和回滚均有候选绑定的成功记录，并满足约定恢复时间。

## 测试策略

| 层级 | 重点 | 发布要求 |
|---|---|---|
| Go 单元测试 | 密码、凭据、审计、迁移、路由、header、解析、存储故障 | Linux 候选上 `go test ./...` 通过 |
| SQLite 集成/E2E | 快速验证完整业务、事务回滚、任意字节、Resource/Share | 默认测试实际运行且通过 |
| Race/并发 | bootstrap、Session、审计、上传配额、删除/撤销竞态 | `go test -race ./...` 通过或记录明确平台拆分命令 |
| MySQL 8.4 live proof | 双方言差异、权限、TLS、v6 schema、v5 authority transition、锁与事务 | 固定 digest 两个模式实际运行且通过 |
| Compose E2E | 四 transport 合同、secrets、卷、单副本、就绪、重启与 offline restore operator | 所选模式在全新和恢复环境各通过一次；明文模式另验证 detached 风险批准 |
| 浏览器人工检查 | 嵌入式原生 UI、桌面/移动、附件行为 | 候选版本通过并记录浏览器版本 |
| 发布安全检查 | `go vet`、漏洞/secret/镜像扫描、许可证材料 | 无未处置 Critical/High 或真实 secret |

任何命令未运行、测试 skip、环境不是固定 MySQL 8.4、结果不绑定候选 commit，状态都只能写“待验证”，不能推断为通过。

## 发布清单

- [ ] 候选 commit、版本、`go-file`/`backupartifact` 两个正式 Linux 构建和应用镜像 digest 已固定；helper 未进入应用镜像。
- [ ] 32 条精确 method/path route 与全部明确延期项未漂移。
- [ ] `go test ./...`、race、SQLite E2E 已实际通过且无 skip。
- [ ] 固定 Oracle MySQL 8.4 的两个 live proof 已实际通过且无 skip。
- [ ] 四 transport 合同已冻结；所选模式只暴露精确 endpoint，日志脱敏、独立 readback 和单 app 副本已验证。
- [ ] `direct-http` 或启用 `direct-dual` HTTP endpoint 时，detached、一次性、候选/endpoint/expiry 精确绑定的风险接受已验证并消费；普通环境确认短语未被当作生产授权。
- [ ] secret 文件、专用 MySQL CA、无默认账号和一次性 bootstrap 已验证。
- [ ] fresh v6、历史 prefix upgrade、v4 到 v5 authority transition、v6 listener control、dirty、结构/数据 drift 零写入场景已在 SQLite 与固定 MySQL 8.4 验证，迁移前备份存在。
- [ ] 任意字节上传、owner/admin 隔离、附件下载、Share 过期/撤销/删除已通过 E2E。
- [ ] `Range`、预览、旧路由、Redis 和第二 app 副本均未意外启用。
- [ ] recipient-encrypted backup、detached signature、production-capable off-host immutable backend 和独立 readback 已通过；reference test adapter 未被当作生产 backend。
- [ ] clean-host unpublished restore 与上一候选回滚演练成功，数据库、文件和 key 为同一恢复点，offline operator 已完成文件重绑并撤销全部 restored bearer。
- [ ] 漏洞、secret、镜像和许可证检查已完成，无未处置发布阻断项。
- [ ] 同源 Share 剩余风险已接受，完整 capability URL 不进入日志或证据。
