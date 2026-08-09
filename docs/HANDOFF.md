# go-file-platform 历史交接文档

> [!IMPORTANT]
> 本文是 2026-07-21 的只读交接快照，已由 `20260723T173237Z-m0-closeout` 批次和后续治理候选提交取代，不再是当前状态或流程的权威来源。当前规范流程始终以 `docs/development-plan-v1.md` 和 `docs/governance/finding-closure-ledger.md` 各自当前文件头版本（现为 v1.5/v1.3）的 Layer A-D `SOLO_COOLOFF` 模型为准；本文中的独立 AUD/OWNER、closure overlay、路径、哈希、未执行项和建议只描述历史状态，不得据此覆盖新证据或授权操作。
>
> 2026-08-01 治理边界补充：本阶段先将 M1/M0-B 收口为单一仓库内冻结候选，并使用仓库外 closure overlay/manifest/AUD/OWNER 记录闭环，不创建审计后的矩阵回填提交。M1 仍须完成 Session idle/absolute 可配置超时、旧 `User.Token` cutoff 和主动内容拒绝；用户删除、独立内容 Origin/Cookie 隔离、历史账号导入移至 M2，当前均为 `NOT_EXECUTED`。正式 Linux runtime 改为固定 digest 的最小 Debian 动态 runtime；生产数据库统一为 Oracle MySQL 8.4 LTS，且只信任 operator-supplied 专用 CA，不依赖系统公共 CA。正式产物仅由 `cmd/buildartifact` 及受控 Docker/CI wrapper 生成，裸 `go build` 只提供开发编译信号。

- 交接日期：2026-07-21
- 交接阶段：M0-A 基线审计与证据修复中止点
- 当前结论：项目可以继续，但固定上游基线不得用于公网、生产数据或发布
- 当前实现状态：产品 Go 源码未修改，只有治理文档、审计文档和 README 警告尚未提交
- 提交状态：无本地新 commit、无暂存；本次工作未执行 push、tag 或 Release，远端当前状态尚未联网核对
- 本文优先级：历史参考；与当前 M0 摘要或 closeout 证据冲突时，以较新的固定证据和独立审计为准

## 1. 一页结论

本项目不是“做不了”，也不是因为安全风险提示而被技术性中断。当前底座可以作为代码和界面来源，但其认证、授权、文件访问和迁移方式不足以构成公网文件分享平台的安全边界。工作停在 M0，是因为用户要求终止当前实施并转交，而不是因为工具禁止继续。

当前最重要的事实如下：

| 项目 | 当前状态 | 说明 |
|---|---|---|
| 固定源码对象 | `NOT_PROVEN`，本地核对一致 | commit 和 tree 与本地 Git 对象一致，但尚未进入完成的签署级 manifest |
| 产品源码修改 | 无 | 尚未修复任何产品缺陷 |
| 治理文档 | 草稿、未提交 | 需求、计划、M0 摘要和本交接文档均不在固定源码 tree 中 |
| 最新 SQLite 负向回归 | `NOT_PROVEN`，结果文件内部一致 | 2026-07-21 的记录显示 harness 退出码为 0、断言为空，但缺签署级 manifest、完整运行器身份和独立执行复核 |
| 本机完整构建记录 | `NOT_PROVEN` | 有摘要和构建产物，但缺本轮不可变的完整命令记录链 |
| 内网 Linux/Docker 记录 | `NOT_PROVEN` | 历史摘要称通过，但原始 stdout/stderr、退出码和最终清理证据未闭环 |
| govulncheck/Gitleaks 执行 | `NOT_PROVEN` | 报告中有结论，但当前证据目录无原始扫描结果；工具当前也不在 PATH |
| 许可证冲突 | `FAIL`，清单未完成 | QRious GPLv3 等可直接从固定源码确认；完整组件清单和法律结论未完成 |
| 自动化产品测试 | `FAIL` | 固定基线没有 `*_test.go`；`go test` 只能提供编译级信号 |
| M0-A 正式门禁 | `IN_PROGRESS / NOT_PROVEN` | 证据 manifest 尚未完成，不能签署 PASS |
| 公网、生产迁移和发布 | `NO-GO` | 已知产品缺陷仍全部存在 |

接手人不应直接从 M1 开始堆叠业务功能。应先修订 M0 文档中的状态夸大、补齐证据链、冻结产品范围，再完成 M0-B 的“继续重构或更换核心底座”决策。

## 2. 工作性质与授权边界

本项目属于用户自有 fork 和用户授权内网测试环境上的防御性软件开发与质量审计。之前容易触发“网络安全风险”提示，是因为工作内容同时包含远程测试凭据、认证缺陷、Token、秘密扫描、容器网络和负向安全回归等敏感术语，不代表项目本身不能继续。

接手时继续遵守以下边界：

- 只操作本地项目、用户明确授权的 fork 和明确授权的隔离测试机。
- 不扫描、探测或测试任何第三方系统。
- 不在回复、Git、普通日志、证据包或命令行参数中记录凭据正文。
- 凭据文件位于 Git 仓库之外、但仍在同一 workspace 的受控 `_temp` 区域；不要将其复制进项目，递归扫描、归档、同步或清理 workspace 时必须显式排除凭据材料。
- 新接手人的远程操作授权不应被默认推定，执行 SSH、Docker 或联网扫描前应再次向用户确认。
- 不修改全局 Git 配置。
- 不向 `upstream` push。
- 每个阶段的 push、tag 和 Release 分别向用户请求确认。
- 发现一个问题后扩展检查同类入口、同类对象、同类数据流和所有支持平台。
- 报告和交付说明继续使用中文。

## 3. 工作区和固定对象

### 3.1 项目路径

| 用途 | 路径 |
|---|---|
| 项目仓库 | `C:\Users\Administrator\Documents\opencode\plan\go-file-platform` |
| 原始需求和计划 | `C:\Users\Administrator\Documents\opencode\plan\_temp\go-file-tmp` |
| M0 外部证据根 | `C:\Users\Administrator\Documents\opencode\plan\_temp\audit\go-file-platform\20260720T152632Z-m0-baseline` |
| 最新本机基线二进制 | `C:\Users\Administrator\AppData\Local\Temp\opencode\go-file-platform-m0.exe` |

原始需求和计划只作输入证据，不要原地覆盖。修订版位于项目 `docs/`。

### 3.2 Git 对象

| 字段 | 值 |
|---|---|
| 当前分支 | `work/m0-baseline-audit` |
| HEAD | `825fd7f404df93f38a7c100841dc9cc43f8b906b` |
| HEAD tree | `0c5af270f81403c56f298932a8c1b74b82766b74` |
| origin | `https://github.com/pishen12138/go-file` |
| upstream fetch | `https://github.com/songquanpeng/go-file` |
| upstream push | `DISABLED` |
| staged changes | 无 |
| 本阶段本地 commit | 无 |
| 本次工作中的 push/tag/Release 命令 | 未执行 |
| 远端分支、tag、Release 当前状态 | `NOT_PROVEN`；本次交接按用户要求不联网核对 |

### 3.3 当前工作树

交接文档创建前的状态为：

```text
## work/m0-baseline-audit
 M README.md
?? UPSTREAM.md
?? docs/
```

`git diff --stat` 只显示 README，是因为 `UPSTREAM.md` 和整个 `docs/` 尚未被 Git 跟踪，并不表示只有 README 有内容。

产品 `.go` 文件、模板、静态资产、Dockerfile、workflow 和依赖文件均未修改。所有已知产品缺陷因此仍然存在。本轮曾创建的干净 detached worktree 仅用于准备重新取证，未执行取证命令，现已移除；接手人应自行从固定 commit 创建新的唯一临时 worktree。

## 4. 用户要求和流程约束

此前确认的执行方式如下，接手人不要擅自简化：

```text
限定范围实现
-> 相关测试
-> 实施者自审
-> 同类问题扩展检查
-> 本地原子提交
-> 冻结 commit/tree SHA
-> 独立审计
-> 记录证据状态和门禁结论
-> 用户确认同一 SHA
-> 仅向 origin push
-> 回读远端 SHA、CI 和产物
-> 对远端不可变 SHA 再复核
```

以下行为会使之前的代码审计结论失效：新 commit、amend、rebase、merge、cherry-pick、依赖锁变化、生成文件变化、workflow 变化、构建工具链变化和容器 digest 变化。

## 5. 已完成工作

### 5.1 文档审计和重写

已阅读原始需求和原始开发计划，并新增以下草稿：

| 文件 | 用途 |
|---|---|
| `UPSTREAM.md` | 固定 fork、upstream、commit/tree 和许可证边界 |
| `docs/requirements-v1.md` | 安全重构后的 v1.0 需求基线 |
| `docs/development-plan-v1.md` | M0 至 M7 的阶段计划 |
| `docs/audits/m0-baseline-audit.md` | 固定源码基线审计摘要 |
| `README.md` | 在上游历史说明前增加明确 `NO-GO` 警告 |
| `docs/HANDOFF.md` | 当前交接文档 |

这些文档尚未提交，尚无 governance commit/tree。不能把上游源码 tree `0c5af270...` 当作文档自身的审计标识。

### 5.2 仓库基线

已完成并在摘要中记录：

- clone fork 并建立 `origin`/`upstream` 映射。
- 从固定 commit 建立 `work/m0-baseline-audit`。
- 将 upstream push URL 设置为 `DISABLED`。
- 未发现子模块、LFS 对象或自定义 hooks。
- 固定基线没有 `*_test.go`。
- 固定基线没有 Dockerfile 所引用的 `VERSION` 文件。

其中 commit/tree 和当前远端配置可由本地 Git 重新证明；其他历史检查应在正式 M0 取证时重新保存原始输出。

### 5.3 源码安全审查

源码审查已定位下列阻断问题，详细说明见 `docs/audits/m0-baseline-audit.md`：

| ID | 问题 | 主要源码位置 | 当前状态 |
|---|---|---|---|
| B-01 | 空密码字段被 GORM 零值忽略，认证查询失真 | `controller/user.go:14-21`、`model/user.go:36-40` | 未修复 |
| B-02 | 固定管理员凭据，密码和 Token 明文保存 | `model/main.go:13-21`、`model/user.go:8-15` | 未修复 |
| B-03 | 文件和图片删除缺少对象所有权授权 | `router/api-router.v1.go:15-22`、`controller/file.go:140-167`、`controller/image.go:66-100` | 未修复 |
| B-04 | `/upload`、`/image`、`/explorer`、`/video` 存在分裂的文件访问路径 | `router/web-router.go:23-39` | 未修复 |
| B-05 | Token 不检查账号状态，`NoTokenAuth` 实际无效，Session 信任旧角色 | `model/user.go:43-52`、`middleware/auth.go:42-117` | 未修复 |
| B-06 | Cookie 属性不足、无 CSRF/Origin 强制校验、登录开放重定向 | `main.go:65-68`、`controller/user.go:44-48` | 未修复 |
| B-07 | 上传缺少统一资源限制、类型校验、配额和失败补偿 | `controller/file.go`、`controller/image.go` | 未修复 |
| B-08 | 无版本 AutoMigrate，错误处理和 DB/FS 一致性不足 | `model/main.go:29-44`、`model/file.go`、`model/image.go` | 未修复 |
| B-09 | Typora 示例中存在硬编码 Token 形状值 | 历史 `script/typora.py:9`；当前文件已删除 | IN_PROGRESS，仍待凭据所有者确认轮换 |
| B-10 | 嵌入资产存在非 MIT 或来源不完整组件 | 历史 QRious/ECharts/icon/artwork；当前清单见 `docs/governance/frontend-components.csv` | IN_PROGRESS，仍待干净候选和 AUD |
| B-11 | Actions、基础镜像和发布输入未固定 | `.github/workflows/`、`Dockerfile`、`.dockerignore` | IN_PROGRESS；当前工作树已有固定 digest Debian 动态 runtime、专用 MySQL CA 和包清单，仍待候选容器、SBOM/漏洞扫描和不可变证据 |
| B-12 | 缺少 `VERSION` 时 Docker 构建未失败关闭 | `Dockerfile`、`cmd/buildartifact/`、`internal/buildinfo/` | IN_PROGRESS，正式 buildartifact 边界已定义但 Docker 尚未在本机运行；裸 `go build` 不属于正式产物入口 |

图片模型没有主键，`DB.Delete(image)` 可生成无 WHERE 的表级删除。当前负向回归证明删除两条元数据后行数由 2 变 0，同时只删除目标文件，留下无关物理文件成为孤儿。

### 5.4 最新运行时负向回归

最新 harness：

```text
C:\Users\Administrator\Documents\opencode\plan\_temp\audit\go-file-platform\20260720T152632Z-m0-baseline\40-test\runtime_smoke.py
```

最新结构化结果：

```text
C:\Users\Administrator\Documents\opencode\plan\_temp\audit\go-file-platform\20260720T152632Z-m0-baseline\40-test\runtime-smoke-result.json
```

结果摘要：

- 开始时间：`2026-07-21T10:24:04Z`
- 结束时间：`2026-07-21T10:24:05Z`
- evidence runner 所启动的 `runtime_smoke.py` 命令退出码：`0`；这不是 Go 服务进程的正常退出码
- runner 结果的 `stdout` 字符串内嵌 JSON 中，`assertion_failures` 为空数组
- 同一内嵌 JSON 中，`all_expected_baseline_defects_reproduced` 为 `true`
- binary SHA-256：`22e79b5e0c2155995fe98acf942894f0e1cbe7d0d9b90142fbf637134b0b3188`
- harness SHA-256：`ce95109a064cd67a85f10a69364cfe962d150d4f0d4c880edc15dc9db8fb481c`

本轮修复了旧 harness 的假阳性和弱断言：

- 游客请求使用从未登录的独立 CookieJar，不再复用空密码登录后的管理员会话。
- 直接核对游客文件和图片的 uploader 字段与物理文件。
- 直接核对默认管理员明文密码、普通用户明文密码和明文 Token 的数据库值，但输出不记录实际随机测试凭据或 Token。
- 直接核对管理员禁用请求的 JSON 结果和数据库 `status=2`。
- 直接核对禁用用户旧 Token 上传后的 owner 和物理文件。
- 在 Bob 删除前核对图片确属 Alice，删除后核对目标行、目标文件、无关行和无关文件。
- 明确断言图片元数据由 2 行变 0 行，且无关物理图片仍可匿名读取。
- 分别核对图片和普通文件下载响应缺少 `X-Content-Type-Options`。
- 将 CSRF 相关结果准确表述为“服务器接受带 cross-site 元数据的有效 Session 请求”；这不单独证明浏览器可完成需要 CORS 预检的跨域 JSON PUT。
- Session secret 和测试用户密码均在运行时随机生成，不写入证据结果。

该 harness 是“固定缺陷基线复现器”，它预期缺陷存在。产品开始修复后，不应继续要求这些缺陷断言为真；应保留一份固定基线复现器，并新增正向安全回归测试，要求相同行为被拒绝或安全处理。

Go 服务由 harness 在 `finally` 中主动终止，当前结果没有记录服务终止退出码，也没有单独保存临时数据库、上传目录和监听端口均已清理的后置盘点。该结果可用于定位和复现，但在完整 manifest、运行器身份、清理记录和独立执行复核补齐前，正式门禁状态仍是 `NOT_PROVEN`。

### 5.5 历史构建和环境验证

此前执行并在摘要中报告过：

- Windows Go 1.26.4：依赖下载、校验、测试、vet、race 编译级检查和构建。
- Linux Go 1.19.13：模块、测试、vet 和构建。
- Ubuntu 24.04 / Docker 29.6.0 / Compose 5.1.4。
- 历史 MySQL 8.0、Redis 7、应用容器和 `/status`；当前目标已改为 Oracle MySQL 8.4 LTS。
- 原始 Dockerfile 在缺少 `VERSION` 时仍生成空版本镜像。
- 测试容器、镜像、网络和卷清理。

这些结果当前只有 narrative summary 或脚本，缺少完整不可变原始执行记录。因此交接状态必须是 `NOT_PROVEN`，不能作为正式 PASS 签署。

### 5.6 历史供应链检查

此前报告过：

- govulncheck 指出本机 Go 1.26.4 标准库存在一条可达 `GO-2026-5856`，修复于 Go 1.26.5。
- 另有导入包和模块漏洞被报告为当前调用链不可达。
- Gitleaks 报告在全部 223 个 commit 和工作树中命中 `script/typora.py:9`，首次出现于 `b163056c...`。
- QRious 标注 GPLv3，DOMPurify、MySQL driver、Redis client 等许可证不是单一 MIT，其他资产来源仍需补齐。

当前证据目录没有 govulncheck、Gitleaks 和完整许可证工具的原始结果；交接时 `govulncheck`、`gitleaks` 和 `go-licenses` 也不在 PATH。因此扫描次数、扫描范围和漏洞计数应视为 `NOT_PROVEN`。源码中的 Token 形状字面量和 QRious 许可证头可直接重验，但 Token 是否曾经或仍然有效无法从代码证明，应按可能泄漏处理并由凭据所有者决定轮换。

交接终审发现本机临时目录曾残留两个包含完整 Gitleaks 命中值的 JSON 和一个完整 Git history bundle。它们不属于受控证据，已在交接完成前删除，未把命中值复制到本文。固定基线 `script/typora.py:9` 中的原始字面量仍然存在，这是 B-09 的已登记产品发现，不应与“临时扫描产物已清理”混为一谈。接手人重跑扫描时必须使用脱敏输出格式，原始敏感命中若确需保留，应进入访问受控、加密且有保留期限的证据位置。

## 6. 证据状态真值

接手后先统一状态，不要混用 `GO`、`PASS`、`NO-GO` 和 `IN_PROGRESS`：

| 状态 | 含义 | 是否允许依赖门禁继续 |
|---|---|---|
| `PASS` | 固定输入上的检查通过，原始记录、退出码、工具版本、哈希、清理记录和独立复核齐全 | 是 |
| `FAIL` | 固定源码或运行证据确认不符合；证据足以复现具体不符合项 | 否 |
| `NOT_PROVEN` | 有摘要、脚本或口头记录，但原始证据不足 | 否 |
| `IN_PROGRESS` | 取证或复核尚未结束 | 否 |
| `BLOCKED` | 缺环境、授权、输入或决策 | 否 |
| `NOT_EXECUTED` | 尚未运行 | 否 |
| `NO-GO` | 由一个或多个非通过状态推导出的部署/发布决定 | 否 |
| `GO` | 只能由全部前置门禁 `PASS` 推导，不能作为单个测试状态 | 取决于明确范围 |

当前证据矩阵：

| 范围 | 证据状态 | 工程结论 |
|---|---|---|
| 本地 HEAD/tree | `NOT_PROVEN`，当前本地核对一致 | 固定对象可读取，尚未进入完成 manifest |
| 最新 SQLite 负向回归 | `NOT_PROVEN`，现有结果显示 harness 成功复现 | 只能作复现线索和补充证据，不能签署 PASS |
| 自动化产品测试存在性 | `FAIL` | 固定源码中无测试文件 |
| 空密码、明文认证、越权删除、文件旁路等 | `FAIL` | 固定源码可直接复现分析，运行结果提供补充印证；公网 `NO-GO` |
| Windows 构建完整过程 | `NOT_PROVEN` | 需重跑并保存原始记录 |
| Linux Go 1.19.13 构建 | `NOT_PROVEN` | 需重跑并保存原始记录 |
| Docker/MySQL/Redis | `NOT_PROVEN` | 需授权后重跑 |
| 远端资源最终清理 | `NOT_PROVEN` | 不应假定测试机仍为空，应只读复核 |
| govulncheck | `NOT_PROVEN` | 用固定工具版本和新 Go 重跑 |
| 全历史秘密扫描 | `NOT_PROVEN` | 用固定 Gitleaks 版本和明确范围重跑 |
| 完整许可证/SBOM | `NOT_EXECUTED` | M0-B 阻断 |
| 生产迁移、备份恢复、性能、回滚 | `NOT_EXECUTED` | 发布阻断 |

## 7. 当前证据文件和哈希

### 7.1 原始输入和项目草稿

| 文件 | SHA-256 |
|---|---|
| `_temp/go-file-tmp/file-sharing-platform-requirements.md` | `0d37225629a2327d5262ef23703622bdd57c970025aa1615daeb4d638cdaf800` |
| `_temp/go-file-tmp/go-file-platform-development-plan.md` | `ad97e0e246714592f46e7081378569780f3b96f72f337ea7113c45ded32951e0` |
| `docs/requirements-v1.md` | `01d5dfb3a79cc44e1049e8393a1abee303e148da647e7d0ac3272173baf8c0de` |
| `docs/development-plan-v1.md` | `03ed8589a557099fade741cc959499affd26a9e36462ba26ee3fd37ea84ed7f5` |
| `docs/audits/m0-baseline-audit.md` | `d75c2b9b5b370240c2c1318593faa00a28656dab55226fef73a9f2b59df26571` |
| `UPSTREAM.md` | `b8c98298ce812d7dde1bffb0506c0fca23fe28a397d30477a5ce7c4d982e2f45` |
| `README.md` | `6c185ddadca0a18825cea3a2a217c208fbe891eafeed0f77fa4c1223897069fb` |

这些哈希是交接前快照。任何修订都会使其变化；正式治理 commit 应重新记录 commit/tree 和文档哈希。`docs/HANDOFF.md` 不在自身内容中记录自哈希，避免自引用；最终 SHA-256 应在文档冻结后写入仓库外的审计证明或最终 manifest。

### 7.2 最新运行时证据

| 文件或产物 | SHA-256 |
|---|---|
| `40-test/runtime_smoke.py` | `ce95109a064cd67a85f10a69364cfe962d150d4f0d4c880edc15dc9db8fb481c` |
| `40-test/runtime-smoke-result.json` | `4bec0dec2fff9a50b5779d0ccc476163948ca6f2eee672b146fbef0f57cd0501` |
| `99-integrity/evidence_runner.py` 当前版本 | `77790260def5aabd88cc0af667d83db1815e68aea4e2abaf97d35f137d2cf711` |
| `99-integrity/manifest.json` 当前版本 | `a707f7b711d336ca7b280ca4ee63c18d055eb2e879b00d7a1fc26758f20a2d02` |
| `go-file-platform-m0.exe` | `22e79b5e0c2155995fe98acf942894f0e1cbe7d0d9b90142fbf637134b0b3188` |

注意：`runtime-smoke-result.json` 生成后，`evidence_runner.py` 又增加了拒绝覆盖、运行时长、平台、运行器哈希及 stdout/stderr 哈希字段。因此现有结果不包含这些新增字段，其真实性主要由文件自身 SHA-256、内嵌 binary/harness 哈希和退出码支撑。不要覆盖该结果；后续运行使用新文件名。

`manifest.json` 仍为 `IN_PROGRESS`，没有完整 artifact inventory，也没有最终 manifest hash。它目前不是签署级完整性清单。

## 8. 外部证据目录中的脚本状态

外部证据目录不是产品仓库，包含审计 harness 和远程辅助脚本。不要把它们误认为已经审查通过的生产脚本。

| 文件 | 状态 | 接手注意事项 |
|---|---|---|
| `40-test/runtime_smoke.py` | 最新本机运行已通过 | 仅用于固定缺陷基线；修复分支应使用相反安全预期的新测试 |
| `99-integrity/evidence_runner.py` | 结果生成后又修改，当前版本未完整复验 | 先用无敏感输出的简单命令做自测；保持结果文件不可覆盖 |
| `70-remote/readonly_probe.py` | 增加固定 host key 指纹后未重跑 | 对主机配置只读，但会主动请求 GitHub 和 Go proxy，且单项命令失败不会使脚本整体非零；重跑前删除联网探测或另行获得授权，并汇总失败状态 |
| `70-remote/run_remote_script.py` | 增加固定 host key 指纹后未重跑 | 使用可预测的固定 `/tmp` 路径并覆盖写入，最终删除命令未等待或核验，且原样转发远端 stdout/stderr；必须使用安全唯一临时路径、脱敏输出并验证删除 |
| `70-remote/docker_commands.sh` | 已改为随机临时密码、命名卷和 buildx，但未重跑 | 会删除固定运行根、切换当前 buildx builder、联网 clone/pull 可变输入；密码和 DSN 留在容器配置直至容器删除，并会删除通用镜像标签；不得直接运行 |
| `70-remote/cleanup_test_resources.sh` | 修改后未重跑，不得原样执行 | 依赖过时的空主机假设、输出全部 Docker 资源名、用 `|| true` 隐藏失败、删除通用镜像，且没有完整清理应用镜像、builder/cache 和工作根 |
| `70-remote/go119_and_pure_docker.sh` | 旧草稿 | 会联网 clone/pull 可变输入、删除通用镜像标签和所有 dangling volumes，不得在共享主机直接运行 |
| `70-remote/run_isolated_commands.py` | 旧草稿 | 未固定批准的 host key，远端单项命令失败后仍整体返回 0，并原样转发 stdout/stderr，不能作为当前安全入口 |

任何远程重跑前应先完成脚本安全复核，并满足以下条件：

- 重新获得用户对目标主机和本次操作的明确授权。
- 先只读记录容器、镜像、网络、卷、build cache 和磁盘状态。
- 若主机存在与本项目无关资源，停止并向用户确认，不能清理或覆盖。
- 所有资源名使用新的唯一 run ID。
- 测试密码在远端运行时随机生成，不写 stdout/stderr；同时避免将其长期保留在 Docker inspect 可见的容器环境，或至少将其视为临时敏感数据并验证容器元数据已删除。
- 只删除本次 run ID 创建且已记录 ID 的资源。
- 清理后再次只读盘点，并保存原始输出、退出码和哈希。
- 不把凭据文件、主机地址、密码、Token 或完整 DSN写入证据包。

现有 `remote-docker.md` 中的 `host_id` 是对主机地址做无密钥截断哈希，不是强匿名标识；低熵内网地址可能被枚举恢复。完整 SSH host-key fingerprint 也可跨数据源关联同一主机。新证据应使用随机证据别名，并将别名到主机的映射放在独立受控位置；公开摘要只保留是否匹配批准指纹，不直接发布完整指纹。旧脚本中的 GitHub/Go proxy 可达性检查属于主动第三方网络请求，不应被描述为纯只读离线盘点。

`40-test/remote-docker.md` 记录的是历史执行脚本哈希，但对应原始脚本内容没有按该哈希保留；当前 `docker_commands.sh` 已经修改且未重跑。因此旧报告中的脚本身份无法独立闭环，不能用当前脚本重算结果来替代。远程重跑必须使用新 run ID、冻结新脚本、先记录脚本 SHA-256，再执行并保存完整结果。

## 9. 独立审计指出但尚未修复的文档问题

### 9.1 M0 状态夸大

`docs/audits/m0-baseline-audit.md:12-17` 把构建和远端启动写成 PASS，`docs/development-plan-v1.md:87-104` 把 M0-A 范围写成“已完成”并给出构建 `GO`，`UPSTREAM.md:18-20` 也未加限定地描述多环境构建和启动。`docs/requirements-v1.md:3-5` 将自身标为“M0 审计后实施基线”，但它仍是未提交、未签署草稿。在原始执行记录和治理复核补齐前，执行结论应改为 `NOT_PROVEN` 或明确标注“历史执行摘要，不是签署级证据”，需求文档状态应改为 Draft。

### 9.2 治理文档没有不可变身份

需求、计划、审计和 README 都不属于固定源码 tree。Git commit 不能在自己的内容中记录尚未生成的自身 SHA，因此必须使用“治理候选提交 + 仓库外审计证明”的两层身份，不能要求单个提交自引用。

治理候选提交自身只记录：

- source commit/tree。
- 两份原始输入 SHA-256。
- 文档版本、状态和证据批次引用。

候选提交创建后，在仓库外生成审计证明，记录：

- governance commit/tree。
- 候选提交中各治理文件的 blob ID 和 SHA-256。
- evidence manifest SHA-256。
- 独立复核人、时间、结论和发现。

若复核要求修改文档，创建新 commit，并废弃旧 commit 对应的审计证明；不得 amend 已审计提交。只有外部证明复核通过并得到用户对精确 governance SHA 的确认后，才考虑 push。不要为了把审计证明写回同一分支而新增一个“最终指针提交”，否则会产生新的、未经复核的 governance SHA。

### 9.3 缺少可执行追踪矩阵

当前需求有 `REQ-*` ID，但没有逐条映射到 Work Item、Gate ID、Test ID、环境、预期结果、实现 SHA、证据 hash 和 reviewer。复合需求还应拆成原子子条款，否则一个 PASS 会隐藏未测子项。

建议使用机器可读 CSV、JSON 或 YAML，每行至少包含：

```text
requirement_id
clause_id
priority
source_disposition
stage
work_item_id
gate_id
test_id
environment_id
expected_result
implementation_sha
evidence_path
evidence_sha256
status
implementer
independent_reviewer
user_approval
```

### 9.4 原始需求处置不完整

需要建立“原始条款 -> 保留/强化/延期/拒绝”的逐条 decision ledger。当前至少以下现有能力未明确处置：

- 是否继续支持可配置游客上传和下载。
- Explorer 本地目录浏览及向当前目录上传。
- 基础视频目录和播放能力。
- P2P/CLI UDP rendezvous 模式。
- 多文件、拖拽、粘贴、进度、描述和纯文本分享 UX。
- 图床页面、Markdown 复制和返回 URL 合约。
- 搜索字段、排序、分页、元数据和历史计数迁移。
- QR、复制链接、移动端和基本预览矩阵。
- 用户管理、站点设置、公告、页脚和管理统计。
- `/api/file`、`/api/image`、`/status`、Typora、PicGo、ShareX 和 CLI 的兼容截止矩阵。
- Windows、macOS、Linux arm64、自动打开浏览器和命令行参数支持范围。

这些不是全部都必须进入 v1.0，但必须明确保留、重做、延期或删除，不能保持隐式。

### 9.5 验收条件仍不够量化

以下概念需要固定数值和测试 oracle：

- Argon2id/bcrypt 参数和升级规则。
- Protected Share grant TTL。
- 上传、解析器、像素、CPU、内存和超时限制。
- 允许时钟偏差。
- Public cache TTL。
- 本地限频后备的容量和淘汰规则。
- 性能测试的数据分布、预热、持续时间、重复次数、百分位算法和错误分母。
- 备份回滚的触发条件、RTO、决策人和升级后新增数据处理。

### 9.6 Gate、职责和排期缺失

当前计划章节使用匿名“门禁”条目，没有稳定 Gate ID，也没有 RACI、独立性要求、负责人、预计人日、环境资源和时间窗口。B-01 至 B-12 也没有逐条 owner、目标阶段、Test ID 和 closure evidence。

### 9.7 push 后复核和发布流程缺失

计划只写了 push 后回读 SHA/CI，尚未要求：

- remote ref 与批准 SHA 相等。
- required CI 在该不可变 SHA 上成功。
- workflow/action 身份固定。
- CI run ID、artifact digest、attestation 和 provenance 保存。
- 对 push 后 SHA 和产物再次独立复核。

现有 tag workflow 会自动创建 Release，和“tag、Release 分别确认”存在冲突。接手人应先改为候选产物构建与显式 promote 分离，再允许 tag。

### 9.8 许可证和漏洞例外规则不一致

完整发布物不能简单声明为“仅 MIT”。QRious 应优先替换为许可证兼容且来源明确的组件；若选择法律审查，必须记录批准结论和发布义务。

需求一处允许 Critical/High 例外，另一处要求无未关闭 Critical/High。接手后应统一成明确政策，至少定义可豁免范围、批准人、VEX/可达性证据、补偿措施、到期时间和到期自动转 FAIL。

### 9.9 README 仍有误导风险

README 顶部已增加警告，但下方仍保留固定密码、公开部署、旧 Token 和在线演示信息。建议把完整上游 README 移到明确标记的历史文件，根 README 只保留当前 `NO-GO`、本地开发限制、上游归属和治理文档链接。

## 10. 建议接手顺序

### 步骤 1：只读接管和重新授权

- 阅读 `docs/HANDOFF.md`、`docs/requirements-v1.md`、`docs/development-plan-v1.md` 和 `docs/audits/m0-baseline-audit.md`。
- 运行只读 Git 状态检查，确认没有他人新增改动。
- 向用户确认接手人是否可联网下载工具、访问 fork、访问内网测试机以及是否可创建本地 commit。
- 不默认获得 push、tag 或 Release 权限。

建议的首组只读命令：

```powershell
git status --short --branch
git rev-parse HEAD
git rev-parse "HEAD^{tree}"
git remote -v
git diff --check
git diff --cached --quiet
```

### 步骤 2：修订治理文档状态

- 把没有原始证据的 M0 PASS 改为 `NOT_PROVEN`。
- 增加统一状态真值表和聚合规则。
- 增加原始需求处置 ledger。
- 增加原子 requirement-to-work-to-test 追踪矩阵。
- 为所有阶段门禁分配 Gate ID。
- 增加 RACI、资源、估时、独立审计规则和 finding closure ledger。
- 增加 push 后 CI/产物复核门禁和独立 Release promote 门禁。
- 增加可执行回滚 gate。

### 步骤 3：形成治理文档候选本地提交

提交前至少执行：

```powershell
git status --short --branch
git diff --check
git diff -- README.md
git diff --no-index -- NUL UPSTREAM.md
git diff --no-index -- NUL docs/requirements-v1.md
git diff --no-index -- NUL docs/development-plan-v1.md
git diff --no-index -- NUL docs/audits/m0-baseline-audit.md
git diff --no-index -- NUL docs/HANDOFF.md
```

`git diff --no-index` 在成功发现差异时按设计返回退出码 1；这里应审阅输出，不能把 1 自动判成工具故障。退出码大于 1 才表示命令错误。

先做提交前独立文档审计，再创建本地原子候选 commit。不要把外部证据、凭据或临时二进制加入 Git。此时不得 push；提交后应按步骤 7 在仓库外生成绑定精确 commit/tree 的 manifest 和独立审计证明。

### 步骤 4：重建本地签署级证据

在固定 commit 的干净 detached worktree 中重跑，不能在含文档改动的工作树构建。每条命令输出到新的唯一文件，记录：

- UTC 开始和结束时间。
- cwd 和完整 argv。
- 仅非敏感环境覆盖。
- 工具版本和工具二进制 SHA-256。
- commit/tree。
- exit code。
- 完整 stdout/stderr 及各自 SHA-256。
- 构建产物 SHA-256 和 `go version -m`。

最低本机集合：

```text
git status --porcelain=v2 --branch
git rev-parse HEAD
git rev-parse "HEAD^{tree}"
git fsck --full
go version
go env GOOS GOARCH GOVERSION CGO_ENABLED GOPROXY GOSUMDB
go mod download
go mod verify
go list -m -json all
go test ./...
go vet ./...
go test -race ./...
go build -trimpath
go version -m <artifact>
runtime_smoke.py <artifact>
```

其中裸 `go build -trimpath` 只验证开发编译，不产生可提升或发布的正式产物。正式 buildartifact 必须改走 `cmd/buildartifact` 或受控 Docker/CI wrapper，校验非空合法版本与精确源码身份，并由外部 manifest 绑定产物 hash。

本机默认 Go proxy 曾超时。此前只在单条命令环境中使用 `GOPROXY=https://goproxy.cn,direct` 和 `GOSUMDB=sum.golang.google.cn`，没有修改全局配置。接手人应继续采用命令级覆盖并将其记录在证据中。

### 步骤 5：固定供应链工具后重跑

- 发布工具链至少升级到已修复已知可达标准库问题的 Go 版本，并固定精确版本。
- 在外部临时目录安装固定版本的 govulncheck、Gitleaks、SBOM、许可证和容器扫描工具。
- 记录工具来源、版本、SHA-256 和安装命令。
- 对当前 worktree 和完整 Git 历史分别扫描。
- 不在报告中打印命中的完整 Token 值。
- 对可达性结论建立 VEX 或等价记录；依赖和代码改变后重跑。

### 步骤 6：安全审查远程脚本后再重跑

只有获得新授权、脚本安全复核通过且测试机资源状态明确后，才重跑 Linux/Docker/MySQL/Redis。必须保存前置只读盘点、每个脚本结果、镜像 digest、构建产物标识和清理后盘点。

### 步骤 7：完成 M0 manifest、外部治理证明和独立审计

当前 M1/M0-B 使用单一冻结候选；仓库内矩阵只保留冻结时状态。最终 closure overlay 与 manifest 至少列出：

```text
run_id
source_commit
source_tree
governance_commit
governance_tree
tool identities
environment identities
artifact inventory
artifact SHA-256
command record SHA-256
expected and actual status
reviewer
review timestamp
final decision
```

closure overlay 还必须逐 clause/Gate/finding 记录冻结时状态、证据引用、AUD 结论和 OWNER 决定。manifest 自身生成 SHA-256 后不得再修改；不得以审计后矩阵回填提交写回结论。任何补充证据应创建新 run ID 或新版本 manifest，而不是静默覆盖；若需修改候选，废弃原候选并重新冻结唯一候选。

独立审计证明必须绑定步骤 3 的 governance commit/tree 和最终 manifest SHA-256。复核通过后，用户确认的对象是该精确 governance SHA 及其外部证明；只有此时才可请求 origin push 授权。push 后还要回读 remote ref、CI run 和产物 digest，并对远端不可变 SHA 做第二次复核。

### 步骤 8：执行 M0-B 底座决策

建议用一个短期、可丢弃的架构 spike 回答：

- 能否在一个受控阶段内彻底移除固定/明文认证和旧 Session/Token 旁路。
- 能否让 `/upload`、`/image`、`/explorer`、`/video`、HEAD、Range 和旧 URL 全部进入一个 authorization service。
- 能否建立有主键、有不可变 owner 的 Resource/Share 模型和版本化迁移。
- 能否在 SQLite 与 Oracle MySQL 8.4 LTS 保持相同语义并提供恢复路径。
- 能否在不延续旧控制器错误语义的前提下保留需要的 UI/客户端兼容。

若不能在 M1-M2 的受控范围内证明以上能力，应停止在旧控制器上增量修补，改为新建安全核心，只选择性复用前端、上传 UX 和非敏感工具代码。

## 11. 推荐的实施优先级

M0-B 决策允许继续使用该代码库后，推荐顺序如下：

| 顺序 | 工作 | 理由 |
|---|---|---|
| 1 | 建立真实测试 harness、双数据库测试和迁移 ledger | 没有测试基础时修复认证和迁移风险过高 |
| 2 | 首启 bootstrap、密码 hash、Session/Token 撤销 | 先消除固定和明文认证边界 |
| 3 | 统一 Resource/Share/owner 和 authorization service | 对象级授权和所有文件路径依赖这一层 |
| 4 | 统一上传流水线和主动内容隔离 | 公网文件平台的核心攻击面 |
| 5 | 软删除、quarantine、幂等 GC 和 DB/FS 对账 | 避免继续出现全表删除、孤儿和静默丢失 |
| 6 | 配额、限频、权威计数和可信代理 | 防止资源耗尽和次数绕过 |
| 7 | 公开主页、客户端兼容、统计和管理 UI | 必须建立在统一授权之上 |
| 8 | 生产部署、恢复、回滚、供应链和 Release | 只有全部前置门禁通过后进行 |

不要先做公开首页美化、客户端扩展或新增分享功能。这些功能会扩大当前未经授权服务保护的攻击面。

## 12. 交接后首次独立审计重点

独立审计人至少验证：

- 除已登记的固定基线 B-09 字面量外，没有新引入凭据、完整 Token、主机地址、生产 DSN 或测试数据；B-09 的修复和可能轮换有独立 closure evidence。
- source 和 governance 使用不同的 commit/tree 标识。
- M0 每个 PASS 都能追溯到原始命令记录和 SHA-256。
- 最新 harness 不再把已登录会话误称为游客。
- CSRF 结论区分“服务器不校验 Origin”与“真实浏览器可利用性”。
- 图片删除断言同时验证 owner、DB 行、目标文件、无关行和孤儿文件。
- `go test ./...` 的 `[no test files]` 不被标成产品测试通过。
- 远程清理只影响本批次创建的资源。
- govulncheck、秘密扫描和许可证结论来自固定工具版本。
- README 不再把旧部署说明呈现为当前可执行建议。
- tag 不会在用户单独批准 Release 之前自动公开产物。

## 13. 明确禁止事项

在 M0-B、M1 和相应发布门禁通过前，不得：

- 将固定基线部署到公网。
- 导入或操作生产数据库、真实上传目录或真实用户凭据。
- 将现有 Docker 镜像作为生产镜像发布。
- 复用 README 中的默认管理员信息或示例 Token。
- 把现有 `go test` 输出描述为自动化测试覆盖。
- 把当前 M0 摘要中的构建 PASS 当成签署级证明。
- 在共享主机直接运行包含广泛 volume/image 清理逻辑的旧远程脚本。
- 向 upstream push。
- 未经用户逐次确认执行 origin push、tag 或 Release。
- 为通过门禁而隐藏、降级或删除已知发现。

## 14. 接手验收清单

- [ ] 已确认 repo、branch、HEAD、tree 和 remote 与本文一致。
- [ ] 已确认工作树只有预期文档改动，没有产品源码改动。
- [ ] 已确认 staged area 为空。
- [ ] 已确认本地 commit/tag 状态，并明确区分“本次未执行 push/tag/Release”与“远端当前状态尚未核验”。
- [ ] 已重新向用户确认网络、远程测试和提交权限。
- [ ] 已阅读外部证据目录中的脚本安全注意事项。
- [ ] 已将现有 M0 PASS 按证据真实状态修订。
- [ ] 已建立原始需求处置 ledger 和追踪矩阵。
- [ ] 已分配 Gate ID、Test ID、owner、reviewer 和预计工期。
- [ ] 已使用固定工具版本重新生成本地原始证据。
- [ ] 已在新授权后安全重跑远端证据，或明确保持 `NOT_PROVEN`。
- [ ] 已生成完整 manifest 和绑定治理 SHA 的仓库外审计证明，并完成独立审计。
- [ ] 已取得用户对精确 governance SHA 的确认后才 push。
- [ ] 已完成 M0-B 的继续重构/更换底座决策。

## 15. 最终交接结论

当前成果的主要价值是固定了源码基线、建立了较完整的安全需求方向、定位了底座的系统性问题，并用改进后的隔离 SQLite harness 可靠复现了多项关键缺陷。当前成果不是可部署产品，也不是完成的 M0 签署包。

接手人应把本项目视为“有可复用 UI 和流程代码的安全重构项目”，而不是在现有控制器上继续加功能的常规迭代。先闭环治理和证据，再做 M0-B 架构决策；只有统一认证、对象授权、文件访问、迁移和恢复边界建立后，项目才适合进入公开功能和生产化阶段。
