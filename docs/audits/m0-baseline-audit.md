# M0-A 固定基线审计报告

- 审计日期：2026-07-20 至 2026-07-26
- 审计 commit：`825fd7f404df93f38a7c100841dc9cc43f8b906b`
- 审计 tree：`0c5af270f81403c56f298932a8c1b74b82766b74`
- 分支：`work/m0-baseline-audit`
- 首轮证据批次：`20260720T152632Z-m0-baseline`（只读历史）
- closeout 证据批次：`20260723T173237Z-m0-closeout`
- closeout 证据根：`C:\Users\Administrator\Documents\opencode\plan\_temp\audit\go-file-platform\20260723T173237Z-m0-closeout`
- signoff 证据批次：`20260726T033739Z-m0-signoff`（从 closeout 字节级派生；不声称重新执行）
- signoff 证据根：`C:\Users\Administrator\Documents\opencode\plan\_temp\audit\go-file-platform\20260726T033739Z-m0-signoff`

> 历史治理说明：本文的状态词汇、"独立复核" prerequisite 和 signoff 接受条件只记录 2026-07-20 至 2026-07-26 的旧双人治理批次，不是当前新候选的规范流程。历史结论不追溯改写，也不得按单人模型直接重签；新候选始终以 `docs/development-plan-v1.md` 和 `docs/governance/finding-closure-ledger.md` 各自当前文件头版本（现为 v1.5/v1.3）的 Layer A-D `SOLO_COOLOFF` 流程为准。

## 0. 状态词汇

本报告使用统一状态真值表，禁止混用 `GO`/`PASS`/`NO-GO`/`IN_PROGRESS`：

| 状态 | 含义 | 可否放行依赖门禁 |
|---|---|---|
| `PROVEN_PASS` | 固定输入上检查通过，且有原始记录、退出码、工具版本、哈希和独立复核 | 是 |
| `PROVEN_FAIL` | 有源码或运行证据证明不符合 | 否 |
| `NOT_PROVEN` | 有摘要、脚本或口头记录，但原始证据不足 | 否 |
| `IN_PROGRESS` | 取证或复核尚未结束 | 否 |
| `BLOCKED` | 缺环境、授权、输入或决策 | 否 |
| `NOT_EXECUTED` | 尚未运行 | 否 |
| `NO-GO` | 由一个或多个非通过状态推导出的部署/发布决定 | 否 |
| `GO` | 只能由全部前置门禁 `PROVEN_PASS` 推导，不作为单个测试状态 | 视范围而定 |

聚合规则：任一前置项非 `PROVEN_PASS`，其派生的阶段/部署/发布决定即为 `NO-GO` 或阻断。

## 1. 结论

> 说明：`20260723T173237Z-m0-closeout` 已重建本地、远程和扫描原始记录；`20260726T033739Z-m0-signoff` 排除不可公开的 host-key 标识源、固定凭据 harness 源码和编译缓存后重建安全索引，完整根 payload inventory 由最终 manifest 生成。下表是仓库内保守状态快照；当前证据接受状态以 signoff 批次中绑定精确 governance commit/tree 的 manifest 和独立证明为准。源码或运行证据已经证明不符合的项目始终标为 `PROVEN_FAIL`。

| 判定 | 当前状态 | 依据/待办 |
|---|---|---|
| Git/源码基线可复现 | `NOT_PROVEN` | closeout 原始记录通过；待最终 manifest 和独立复核 |
| Windows amd64 编译 | `NOT_PROVEN` | Go 1.26.4 全命令 exit 0；待最终 manifest 和独立复核，产物不可发布 |
| Linux amd64 Go 1.19.13 编译 | `NOT_PROVEN` | 固定 archive 重跑 exit 0；待最终 manifest 和独立复核 |
| Docker + Oracle MySQL 8.4 LTS + Redis 7 启动 | `NOT_PROVEN` | 历史 MySQL 8.0 功能记录仅作为基线；新 scratch 镜像尚未在本机运行，默认 builder cache 精确恢复未证明 |
| 现有自动化测试 | `PROVEN_FAIL` | 仓库无 `*_test.go`；`go test` 仅编译级 |
| SQLite 运行时负向回归 | `NOT_PROVEN` | closeout 新产物完整复现；待最终 manifest 和独立复核；产品对应结论为 `PROVEN_FAIL` |
| 公网安全 | `NO-GO` | 已知产品缺陷全部存在 |
| 生产数据迁移 | `NO-GO` | 迁移框架未建立 |
| 供应链发布 | `NO-GO` | 工具链/SBOM/许可证未闭环 |
| v1.0 Release | `NO-GO` | 前置门禁未通过 |

固定基线的编译和启动能力已在 closeout 批次重建原始记录，但 M0-A 聚合状态仍为 `IN_PROGRESS / NO-GO`，直到治理提交、最终 manifest 和独立复核完成；Docker cache 清理限定不会被隐藏。go-file 只能作为条件性代码来源，继续重构必须经 M0-B 决策并建立 M1 安全底座。

## 2. 已完成验证

### 2.1 Git

- origin 和 upstream 的 master 均为固定 commit。
- 工作树在测试前后保持干净。
- 无子模块、Git LFS 对象和自定义 hooks。
- `git fsck --full` 通过。
- upstream push URL 已禁用。

### 2.2 构建

> 状态：`NOT_PROVEN`，执行结果已通过但待最终 manifest 和独立复核。原始记录见 closeout `30-build/`、`40-test/`、`70-remote/` 与 `99-integrity/`。

- Windows Go 1.26.4：`go mod download`、`go mod verify`、`go list -m -json all`、`go test ./...`、`go vet ./...`、`go test -race ./...`、`go build -trimpath` 和 `go version -m` 全部 exit 0。
- Linux Go 1.19.13：上传固定源码 archive 后，payload、commit/tree、模块校验、test、vet 和编译通过；两次 GitHub clone 超时失败记录也完整保留。
- 所有 `go test` 包均显示 `[no test files]`，只能视为编译级检查，不得当作产品测试覆盖（`PROVEN_FAIL`）。
- Ubuntu 24.04 / Docker 29.6.0 上历史 MySQL 8.0、Redis 7、应用容器和 `/status` 通过；首次 Docker Hub metadata 超时和成功重试均保留。当前 Tier 1 目标为 Oracle MySQL 8.4 LTS，不能把该历史运行记录作为当前 Docker Gate 证据。
- 最终容器、镜像、卷、批次网络和临时目录为零；默认 builder 留有与既存记录混合的 cache，因无法安全按本批次归属删除而保持 `NOT_PROVEN`。详见 `70-remote/remote-summary.md`。

### 2.3 运行时安全负向测试

在临时 SQLite 数据库、临时上传目录和合成账号上复现：

- 空密码登录管理员成功。
- 登录响应签发 Session Cookie。
- Cookie 有 HttpOnly，但缺少 Secure 和 SameSite。
- 登录后重定向接受外部 Referer。
- 游客可上传普通文件和图片。
- 同一图片可通过 `/image`、`/upload/images`、`/video` 和 `/explorer` 多条路径读取。
- Token 可以调用本应禁止 Token 的自助更新接口。
- 用户被禁用后旧 Token 仍可上传。
- 普通用户可以删除他人文件和图片。
- 删除一个 Image 会删除 `images` 表全部元数据行，已在两行数据上复现。
- 带恶意 Origin/Sec-Fetch-Site 的状态变更请求被接受。
- 文件响应缺少 `X-Content-Type-Options`，图片直链没有明确缓存控制。

harness 在 `finally` 中尝试终止服务并递归删除仓库外临时根；现有记录未单独保存服务最终退出码或清理后路径盘点，因此精确清理结果保持 `NOT_PROVEN`。测试未以项目目录作为运行数据根。

## 3. 阻断发现

### B-01 空密码绕过登录

`controller/user.go:14-21` 使用提交值构造 GORM struct；`model/user.go:36-40` 的零值不会进入查询条件。空密码使查询只按用户名进行，甚至可能在用户名和密码均为空时退化为首行查询。

该问题已由运行时测试复现，严重性为 Critical。

### B-02 固定默认管理员和明文密码

`model/main.go:13-21` 创建固定默认管理员凭据；具体值不在治理仓库重复。`model/user.go:8-15` 明文保存密码和 Token。数据库泄漏等同于全部账号和 API 凭据泄漏。

### B-03 对象级授权缺失

`router/api-router.v1.go:15-22` 的删除接口只要求基本 API 认证；`controller/file.go:140-167` 和 `controller/image.go:66-100` 不检查所有权。运行时已复现普通用户删除他人资源。

同类扩展检查还发现 `Image` 无主键，`model/image.go:29-33` 的 `DB.Delete(image)` 删除全表元数据，运行时已复现两行变零行。

### B-04 文件路径和访问控制旁路

`router/web-router.go:23-39` 暴露 `/upload`、静态 `/image`、`/explorer` 和 `/video`。`controller/file.go:171-200`、`controller/page-explorer.go:19-62` 和 `controller/page-video.go:16-112` 使用字符串前缀或直接文件服务。

同一上传图片已在四条匿名路径读取成功。仅新增 Share 表不能形成安全边界，必须关闭裸路径并统一授权。

### B-05 Token 和会话生命周期失效

`model/user.go:43-52` 的 Token 验证不检查用户状态。`middleware/auth.go:42-117` 没有设置 `authByToken`，导致 `NoTokenAuth` 无效；运行时复现 Token 自助更新及禁用后继续上传。

Web/API 会话也信任 Cookie 中旧角色，不重新检查账号状态。用户封禁、删除和降权不能立即生效。

### B-06 CSRF、Cookie 和开放重定向

`main.go:65-68` 只设置 HttpOnly。状态变更 API 没有 CSRF/Origin 校验。运行时复现跨站 Origin 请求成功。`controller/user.go:44-48` 直接使用 Referer 跳转，运行时复现外部重定向。

### B-07 上传和主动内容安全

默认四种权限均为游客：`common/constants.go:37-42`。上传没有统一大小、MIME、magic、配额、临时目录、磁盘水位和失败补偿。服务端保留图片原始扩展名，并通过同源静态路径返回。当前不满足公网任意文件上传要求。

### B-08 数据库迁移和删除不可审计

`model/main.go:29-44` 启动时执行无版本的 AutoMigrate，并忽略四次迁移错误。File/Image 只保存 uploader 字符串，无法可靠回填不可变 owner。File/Image 写入先落盘再写数据库，删除覆盖 DB/FS 错误，存在孤儿和丢失风险。

### B-09 历史秘密命中

`script/typora.py:9` 存在硬编码 Token 形状字面量，可直接从当前工作树源码确认（`PROVEN_FAIL`）。closeout 批次用固定版本 Gitleaks（`v8.18.4`）对工作树与完整历史重跑，确认（`PROVEN_FAIL`）：

- 工作树扫描：1 处命中，`script/typora.py:9`，rule `generic-api-key`。
- 全部可达历史共有 **223** 个 commit：220 个非 merge commit、3 个 merge commit。Gitleaks v8.18.4 报告扫描 220 个非 merge patch，命中 1 处，首现于 `b163056c6abe086d0667c55b12dd5beb1c8d2e82`（2022-07-17T05:28:16Z）。
- 保留报告使用 `--redact=100`，`Match` 与 `Secret` 只含 `REDACTED`；曾含完整匹配值的不合规报告已删除且不进入 manifest。

扫描过程未打印秘密值；原始报告保存在 `20260723T173237Z-m0-closeout/50-scan`。无论历史范围如何，该字面量必须按已泄露凭据处理：删除示例值、禁止直接复用，并由凭据所有者确认是否需要轮换。

### B-10 许可证边界与“纯 MIT”声明冲突

`common/public/lib/qrious.min.js` 明确为 GPLv3，并被 `go:embed` 打入二进制。DOMPurify 为 Apache-2.0/MPL-2.0，MySQL driver 为 MPL-2.0，Redis client 为 BSD，ECharts 和多个图标的版本/来源不完整。

根 MIT LICENSE 不能代表完整发布物。发布前必须替换或完成法律审查、许可证文本、归属和对应源代码义务。

### B-11 供应链与发布不可复现

固定 commit 的 `git ls-tree` 已确认 `.github/workflows/` 存在 `docker-image.yml`、`linux-release.yml`、`macos-release.yml`、`windows-release.yml` 四个 workflow（`PROVEN_FAIL` 的源码事实）。据此：

- GitHub Actions 全部使用可变标签而非完整 SHA。
- Release workflow 拥有 contents write，Docker workflow 拥有 packages write。
- Dockerfile 使用浮动 `golang`/`alpine`、构建时网络和 `apk upgrade`。
- 没有 `.dockerignore`，`COPY . .` 可能把 `.git` 和 checkout 凭据送入 builder/context。
- `script/update.sh` 先删除现有二进制，再下载和执行未签名的 `latest`。
- Release 无校验和、SBOM、签名和 provenance。

注：workflow 的 write 权限与自动 Release 行为可从 YAML 直接读取确认。closeout 已完成 Go 漏洞、秘密、Go 许可证和 Go SBOM 扫描；容器漏洞/许可证扫描仍为 `NOT_EXECUTED`，已发现项的修复处置仍开放。

### B-12 Docker 版本输入缺失不会阻止构建

纯净 checkout 没有 `VERSION`，Dockerfile 的 `cat VERSION` 报错，但 shell 命令替换失败没有阻止 `go build`，最终镜像构建成功并注入空版本。运行 `-version` 只输出换行。构建必须显式要求版本输入，缺失时失败关闭。

## 4. 依赖和工具结论

> 本节动态扫描结论在 `20260723T173237Z-m0-closeout` 批次用固定版本工具重跑并保存原始结果后确认。工具身份：govulncheck v1.1.4、Gitleaks v8.18.4、go-licenses v1.6.0、cyclonedx-gomod v1.9.0。原始输出与哈希见 closeout 批次 `50-scan` 与 `99-integrity/phase3-evidence-hashes.txt`。

### govulncheck（`PROVEN_FAIL`，closeout 固定工具确认）

- 可达漏洞：标准库 `GO-2026-5856`（`crypto/tls@go1.26.4`，修复于 `crypto/tls@go1.26.5`），当前代码调用链可达。
- 另有 13 个导入包漏洞和 21 个模块漏洞，扫描判定当前代码未调用其脆弱符号（不可达）。
- 发布工具链必须升级到 ≥ Go 1.26.5 并固定；“当前不可达”结论须在依赖升级和代码变化后重跑，并建立 VEX 记录。

### 许可证与 SBOM（执行完成，发布 `PROVEN_FAIL`）

- 固定 go-licenses v1.6.0 重跑报告的 Go 包许可证为 MIT / BSD-2/3-Clause / Apache-2.0 / MPL-2.0，无 GPL Go 包。
- CycloneDX 1.6 Go SBOM 包含 41 个组件和 42 个 dependency node；工具无法推导主模块 release 版本，SBOM 文件由伴随的 `sbom-scope.md` 绑定本报告 commit/tree，不伪造 release semver。SBOM 主组件自身没有 commit/tree 字段。
- `frontend-components.csv` 和逐文件 Git-blob/checkout hash 记录覆盖 `go:embed public` 的 29 个文件，并扩展到脚本、容器输入和 CI actions。
- 发布仍为 `PROVEN_FAIL`：QRious GPL-3.0-or-later 未处置；ECharts custom bundle、favicon 和 inline SVG 来源未闭环；完整 notices/license texts、容器许可证/漏洞、签名和 provenance 均未完成。

### 撤回/旧依赖（可从 `go.mod`/`go.sum` 静态确认）

- `github.com/gomodule/redigo v2.0.0+incompatible` 已撤回。
- `github.com/mattn/go-sqlite3 v2.0.3+incompatible` 为意外发布并已撤回。
- GORM v1、MySQL driver、sessions 和多个 x/* 版本陈旧。

### 前端安全（`NOT_PROVEN`，待真实浏览器验证）

- DOMPurify 2.3.8 落入多个公开修复范围，并承担用户 README 清洗边界。
- 管理页把 GitHub Release body 经 marked 后直接写入 innerHTML，没有 DOMPurify（可从源码静态确认调用路径）。
- 需用真实浏览器补 XSS、CSP、CSRF 和 Cookie 测试。

## 5. 数据迁移结论

当前 checkout 不含真实数据库和上传目录，因此不能给出生产数据迁移 GO。正式迁移前必须在只读副本上完成：

- 真实 SQLite/MySQL DDL、版本、字符集和 collation 盘点。
- File.Link/Image.Filename 重复、大小写碰撞和历史格式。
- DB 到文件缺失、文件到 DB 孤儿、symlink 和 checksum。
- uploader 到 owner 候选，不确定项进入 system owner/quarantine。
- 旧 `/upload`、`/image`、Explorer、Video URL 的显式 LegacyRoute 策略。
- 迁移失败、重复执行、恢复和 forward-fix 演练。

## 6. 同类问题扩展范围

本轮没有只记录单点：

- 从 File 删除扩展检查到 Image 删除，发现并复现全表删除。
- 从 `/image` 扩展检查 `/upload/images`、`/explorer` 和 `/video`，确认多路径旁路。
- 从 Token 状态扩展到 Session、NoTokenAuth、用户封禁和降权。
- 从固定密码扩展到空密码、明文密码、首启抢注和管理员恢复。
- 从 Go 依赖扩展到前端资产、Actions、Docker、更新脚本和 Release。
- 从当前工作树秘密扩展到全部 Git 历史。
- 从当前 Go 1.26.4 扩展到声明的 Go 1.19.13 和 Docker 工具链。

## 7. M0-B 必须完成

1. 删除或隔离硬编码示例 Token，并确认轮换要求。
2. 固定并升级可达漏洞工具链；建立持续 secret/vulnerability 扫描。
3. 依据已完成组件清单处置 QRious GPLv3、ECharts custom bundle、未知 artwork 与缺失 notices。
4. 增加真实自动化测试 harness。
5. 实证 SQLite/MySQL DDL、Image 删除和 AutoMigrate 失败行为。
6. 冻结 owner、旧 URL、Explorer/Video 和删除生命周期决策。
7. 对统一授权和版本化迁移做最小架构 spike。
8. 决定继续重构或更换底座。

M0-B 通过前，任何功能实现只能在隔离环境和默认关闭的分支上进行，不得部署公网或接触生产数据。
