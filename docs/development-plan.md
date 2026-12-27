# V1 开发计划

## 文档效力

本计划从属于 `docs/product-requirements.md`，用于把 V1 范围拆分为可验证的垂直切片。它不能删除产品需求或把计划中的能力写成已完成。

## Fluent V3 优化计划与审计（2026-12-13）

见 [Fluent V3 分批计划、接口边界与验收](fluent-v3-plan.md)。`baaf99e` 已包含账号切换保护、文件与分享工作区、移动布局和管理员公开访问分析。下方 V2 清单继续作为功能回归基线。

## Fluent V2 功能与入口清单（2026-12-13）

| 原有能力 | 新入口与验收重点 |
|---|---|
| 初始化、登录、登出、会话失效、中英文、明文风险 | 独立访客页、顶栏；换账号清空私有状态 |
| 公开目录、分类、搜索、排序、分页、三视图 | 首页；详情返回保留列表，画廊外不为卡片取原图 |
| 公开详情、下载、复制、二维码、图床格式 | `/r/…`；首选操作和扩展复制分组 |
| 目录浏览、新建、改名、移动、分享 | 我的文件 → 路径与目录工具；首屏保留上传和列表 |
| 文件、图片、文本、搜索、标签、日期、发布状态 | 我的文件 → 搜索、筛选与视图；筛选范围沿用当前目录 |
| 文件下载、编辑、移动、标签、回收、批处理与部分失败 | 文件行与选中工具栏；失败和结果未知保留核对路径 |
| 图片公开、发布、撤下、重新发布、轮换、统计、阻断 | 文件行 → 公开发布；已发布筛选沿用目录范围 |
| 私密分享创建、策略限制、一次性链接、分页与撤销 | 文件或目录 → 分享；我的分享 → 历史；`/s/…` 接收页 |
| 多文件、拖放、粘贴图片、文本、元数据、队列、复查 | 上传与传输；切页不中断，未知不自动重试 |
| 恢复、永久删除、存储、月流量、限速 | 回收站、用量统计；永久删除独立确认 |
| Token 范围、期限、一次性展示与撤销 | API Token；离开清除密钥 |
| 全站统计、用户、用户组、单用户覆盖、配额、资源处置、索引、HTTP | 仅管理员 → 分区管理；HTTP 控制仍以 HTTPS 和服务端授权为准 |

## 前端体验优化计划（2026-12-13）

基线 `c02b65d`（历史预览构建标记 `997a5b0`）。按单人维护节奏一次完成一项，先交付可体验的首页、登录与文件管理，再完善上传和分享。以 [V1 产品需求](product-requirements.md) 为准，沿用 Vue 3、现有接口与链接。每批可独立预览和回退。

### 方向：Windows 11 文件资源管理器风格

测试机空站首页同时展示公开目录和登录表单，出现两个 `main`。搜索区并列三个输入框、两个下拉框，未筛选时也提示“没有匹配的公开资源”。私有资源库源码中，文件夹、标签管理、资源列表和发布管理共处一个面板。优先减少用户找到文件前需要经过的操作。

- **公开首页**：顶栏放 GFS、语言和“管理文件”。主区依次为搜索、类型与筛选、排序与视图、资源结果。详情返回时恢复筛选和浏览位置。
- **登录后**：默认进入“我的文件”。桌面左侧为文件、分享、回收站、用量和 Token，管理入口按权限显示；右侧是当前目录、上传与新建、文件列表。手机改用可收起导航，保留当前目录与上传入口。
- **视觉**：采用 Windows 11 的浅色文件管理布局。浅蓝灰背景 `#f3f6fb`、白色内容面板、主文字 `#202124`、强调蓝 `#0067c0`。导航选中态用浅蓝底和竖向标记，键盘焦点用清晰描边。面板圆角 8px，控件 6px，弱化阴影。沿用系统字体和本地图标，避免远程字体或新增组件库。
- **信息层级**：文件名为第一层，大小、时间、发布者为第二层。列表行与卡片共用文件类型图标，缩略图按比例裁切。公开、私密分享、已撤销用文字区分。HTTP 风险提示始终可见。窄屏将侧栏变为横向类型选择或折叠导航，保留搜索和主要操作。

### 第一批：首页、登录和文件管理

- [ ] **1. 首页与登录分区。** `/` 默认显示公开目录；“管理文件”进入 `/#login-view`，已登录则进入工作区。直接访问登录锚点、刷新、浏览器前进后退、退出和会话过期均有明确落点。一次只暴露一个主区域，跳转链接和焦点指向当前区域。保留初始化、`/r/…` 详情与 `/s/…` 私密分享的独立入口。
- [ ] **2. 简化搜索。** 保留一个主搜索框，标签和精确发布者收进“更多筛选”，生效条件可见、可清除。保留类型、三种排序、列表/卡片/画廊及游标加载。空站提示“还没有公开资源”，筛选无结果提供“清除筛选”，请求失败提供“重试”。画廊的图片限制也算筛选。验收：无资源、有资源、筛选无结果、加载失败四种状态互不混淆。
- [ ] **3. 文件优先。** 当前路径与常用操作置顶；标签管理、文件夹编辑按需展开，选中文件后出现批量操作。验收：从登录到首个文件无需穿过设置表单；切换面板不丢上传队列，切换目录不误操作旧选中项；返回目录可继续浏览。

Fluent V2 开发预览（基于 `997a5b0`）已分开公开目录和登录，详情用新标签打开以保留原列表。工作区单面板切换，目录编辑、标签、筛选与创建表单按需打开。Chromium 1280×900、390×844 真实 SQLite 和双协议键盘流程通过；隔离夹具 1440、390、320 宽度复拍，单目录单文件样例的文件列表顶部为 348、449、499 px。未覆盖实体手机。当前目录的公开状态筛选与全站公开目录是两个不同入口。

### 第二批：上传和分享

- [ ] **4. 上传结果可追踪。** 选择、拖放、粘贴共用队列，逐项显示目标目录、进度及下一步。混合结果只重试允许重试的项；提交结果未知时保持人工核对或已有复查入口。上传成功不等于已公开，只有发布成功后才提供公开直链及格式复制。
- [ ] **5. 区分公开发布和私密分享。** 在操作前说明“谁能看到”，操作后明确链接类型、有效期及撤销入口。私密链接一次性展示和复制失败回退保持可用。验收：文件与目录分享、分页失败重试、过期或撤销、键盘关闭和焦点返回；私密链接不写入持久前端存储。

### 第三批：低频管理与一致性

- [ ] **6. 回收站、用量、Token 和管理页。** 常用信息优先，危险操作明确对象、范围和后果。恢复不会自动重新公开；空间、流量、限速分别标明单位。用普通用户和管理员核对入口权限，测试中英文长文案、长文件名与错误反馈。

### 落地与验收

1. 先核对 `internal/webui/assets/index.html`、`app.js`、`app.css` 与 `web/src/main.ts` 的多挂载点和会话切换，再改 `PublicCatalog.vue`、`AuthShell.vue`、`LibraryPanel.vue` 等对应组件。共享样式沿用现有 CSS 变量。`vue.js`、`vue.css` 由构建生成。
2. 每批检查 1280×900、390×844，补 320px 窄屏及键盘 Tab、Enter、Escape。页面无整体横向滚动，主操作可见，弹窗不遮挡确认操作，隐藏面板不接受焦点。记录同场景首屏请求数、静态资源大小和原图请求，列表不得为缩略图额外拉取原图。
3. `web` 下运行 `npm test`、`npm run build`；隔离 Debian 跑受影响的 `browser-smoke.mjs` 和真实 Chromium 流程。涉及登录、分享时复验 HTTP/HTTPS 键盘流程。提交前核对嵌入资源和第三方通知哈希。实体手机和屏幕阅读器另记实测状态。

## 单人维护执行记录（2026-12-13）

按下列顺序一次推进一项。先对照已有测试和证据，只补缺口或修复可复现的问题。下列优先级仅用于本轮排序，沿用原有 P8–P10 的阶段定义。

### 第一批：操作失败后可恢复（P8）

- [x] **1. 私密分享重试。** 详情、目录与追加分页失败后重试原请求；覆盖 503、截断响应、连续点击、游标保留和 404 清除旧入口。
- [x] **2. 上传与批量操作。** 普通 500 提示人工核对，仅对符合合同的 `commit_unknown` 提供按 ID 复查。覆盖多文件混合结果、429 单独重试、重复提交、批量部分失败和不确定结果锁定。
- [x] **3. 窄屏与文案。** Chromium mock `1797140929592510800` 验证两种尺寸、长文件名、重试焦点和中英文按钮。真实 SQLite HTTP `1797140066351219800`、双协议键盘 `1797140967941961500` 通过。

### 第二批：并发正确性与性能（P10 开发预检）

- [x] **4. 配额、流量和限速。** 双库最后一份额度竞争只允许一次下载。`1797139932831512400` 覆盖存储竞争、中断、图片 304；同组两用户各写 64 KiB，全局、组分别限 64 KiB/s、单用户各限 32 KiB/s，扣除初始突发后聚合实测 65455、63881、65515 B/s。仅测应用写入器，不代表公网吞吐。
- [x] **5. 公开读取性能。** 每页一项，比较 1 和 4 轮编辑/回收/恢复的列表、详情、解析加准入。SQLite `1797139792310325300` 优化前分别 42→66、45→69、130→178 条 SQL；批量回放用户历史后 `1797139932831512400` 两轮均为 38、41、122。MySQL 两模式均为 38、40、174 次 SELECT。逐事件校验仍读取历史行，耗时见各轮日志。

### 第三批：降低维护成本（P9–P10）

- [x] **6. 运维说明。** 补充 [SQLite 故障速查](../deploy/systemd/README.md#systemd--sqlite-故障速查)。开发构建 `1797140457160359300` 已完成下表全部组合的加密恢复及重启撤销验证。
- [x] **7. 交付盘点。** 归档 `1797140056273536200` SHA-256 `ed1f9441a84f6a47b1d309b3b5eb1bc381f9596a6c459c592cc83de5db6b9379` 含 462 文件，22 项未跟踪。前端 45/45、类型检查、构建、通知哈希通过。普通全仓测试 `1797140066376719900` 通过，race 累计超时；`1797141118279712200` 复验 vet、全仓 race（20 分钟包上限）通过。MySQL OFF `1797140066415291500`、ON `1797140457154783600` 各 28 事件无失败或跳过。归档后只补文档与 mock 测试。清理复核 `1797141800955469100`。本轮未更新漏洞扫描，已有发现见下文依赖安全整改；正式候选及发布仍未完成。

每项完成后记录验证结果、证据位置与临时资源清理情况。缺少独立恢复主机、其他目标 OS、宿主重启或断电环境、实体设备与屏幕阅读器的项目保留未测试；可选真实客户端暂缓。上述项目不占本轮排期，正式发布条件见 P10。

### 交付复验（2026-12-13）

**开发版：Go 告警已消除，Debian 应用镜像已安装本轮扫描列出修复版本的全部更新。** 旧构建复扫 `1797153807363864300` 报告根包 GO-2026-7052、GO-2026-6859，二进制 7 项。升级到 Go 1.26.12、x/net 0.64、x/crypto 0.60、x/sys 0.50、x/text 0.44，更新 CI 构建镜像、工具链检查和许可通知。

- 归档 `1797154874295115900` SHA-256 `cabc3d77269641bb136a498729d609ed93734d59cc41279f8ba2fce151a20841`。构建 `1797154884622845900` 的 Linux amd64/CGO 二进制 SHA-256 `d2faaf0c0f5dee144cdf2a9577f99f614be598ad1f1ca5cdca7aafb2400f5d21`。
- 全仓 test/race/vet `1797154884591139400`、MySQL 8.4 OFF/ON `1797155057353563000` / `1797155444680435300`、SQLite Chromium 双尺寸 `1797154884650624000`、双协议键盘 `1797156108344679300` 通过。npm 锁文件审计 0。govulncheck 1.1.4 根包、全仓、二进制均无发现。
- 扫描 `1797156076121916000`：Trivy 0.76.1，数据库更新于 12-13 07:11 UTC。开发镜像 ID `sha256:f8973b4237bc082a37dd907987caf46b63de9936ff2d84b2052b918ac9cd286a`，CycloneDX 112 组件。镜像内二进制、许可文件、88 个系统包与锁定输入一致，34 项 Go 模块许可证散列及工具链法律文本核对通过。
- Trivy Go 层 0；Debian 层 261 条、131 个 CVE（严重 1、高 26、中 118、低 99、未知 17 条）。严重和高危合计 12 个 CVE，其中 18 条包记录涉及下列 6 个有修复版本的 CVE。包级结果不等于应用可达性，11 月的适用性结论不能覆盖新增项。

| Debian 源包 | CVE | 扫描报告修复版本 |
|---|---|---|
| glibc | CVE-2026-136270 | `2.36-9+deb12u15` |
| pam | CVE-2025-6020 | `1.5.2-6+deb12u3` |
| apt | CVE-2026-109518 | `2.6.2` |
| libzstd | CVE-2026-124851 | `1.5.4+dfsg2-5+deb12u1` |
| util-linux | CVE-2026-53613 | `2.38.1-5+deb12u4` |
| zlib | CVE-2026-85091 | `1:1.2.13.dfsg-1+deb12u1` |

#### Debian 应用镜像更新结果

11-23 版 `bookworm-slim` 只满足表中 apt 版本。保留固定基础摘要，从 Debian 安全快照取得上述 18 个二进制包及 tzdata 2026f，逐包对照已验签索引固定 SHA-256。BuildKit 校验下载后断网安装。此变更只覆盖通过 Dockerfile 构建的新应用镜像，不覆盖宿主、旧 quickstart 辅助镜像、MySQL 或 Nginx。

- 归档 `1797159433374845400` SHA-256 `a3db1e12a4ce1f01fc73417c2d6ce2e1298a2b8d781da084a751eeaab0ade651`，复用上述 Go 1.26.12 二进制。复扫 `1797161253833038600` 镜像 ID `sha256:6d27291022a482991b937815117a5945b8ee0838ede8a2492d0865c6327893f0`。88 个包与锁及许可表匹配，CycloneDX 112 组件。
- 与更新前使用字节相同的 Trivy 数据库。Go 层 0，Debian 261 → 207 条、131 → 116 个 CVE，高危或严重 12 → 6 个 CVE（8 条高危、1 条严重）。余项均无 `FixedVersion`。六项均见下文历史适用性核查；不能由此判定新镜像无风险，尤其 zlib 版本已变化。
- 新镜像分别构建，Compose SQLite HTTP/HTTPS `1797159444917132700`、`1797159504281935200`，Compose MySQL 8.4 HTTP/HTTPS `1797159535554042100`、`1797159606658463900` 均通过加密恢复、重新发布及重启撤销。清理复核 `1797161671636907300`。

正式构建前需将归档中 22 个未跟踪文件纳入版本管理（含 `deploy/systemd/`、恢复实现及 `LICENSE-GO-1.26.12.md`），从干净检出按实际 revision 重新构建并验证同一候选。

#### 运行镜像选型与剩余风险（2026-12-13）

保留已更新 19 个包的 Debian 12 应用镜像。`1797161890479797100` 使用与上述复扫相同的 Trivy 数据库比较 Linux amd64 系统包；`1797162049617559800` 逐层校验替代镜像后，均能在非 root、只读、断网、无 capabilities 条件下运行同一二进制的 `--version`。替代项只测基础镜像，未做完整部署验收。

| 对象 | 系统包 | CVE / 其中高危或严重 | 结论 |
|---|---:|---:|---|
| Debian 12 应用镜像 | 88 | 116 / 6 | 当前版本已通过双库双协议恢复，继续使用 |
| Debian 13 trixie-slim | 78 | 114 / 15 | 4 个高危有修复版本；另 11 个未列修复版本，迁移收益不足 |
| Distroless base-debian13:nonroot | 10 | 13 / 0 | `/bin/sh` 启动退出 127，固定目录 Compose 依赖它检查恢复状态；镜像含系统 CA，无法通过现有交付检查 |

若改用 Distroless，须先将 `deploy/systemd/compose.sqlite.yml`（MySQL 共用）的 pending 检查移到可靠的无 Shell 入口，保留目录不可访问时拒绝启动的行为，并解决系统 CA、目录权限、许可和 CI 检查，再复验双库恢复。

本轮对更新后的 Debian 12 镜像复核如下，原告警保留，详细触发条件见下文“剩余告警适用性核查”：

- CVE-2023-45853、CVE-2026-16742、CVE-2026-9538：导出文件系统中未找到 MiniZip、systemd-homed/homectl 或 Perl `Archive/Tar.pm`。新版 `libz.so.1.2.13` 未含 `zipOpenNewFileInZip4_64` 符号名。
- CVE-2026-41992、CVE-2025-69720：镜像带 `gzip`、`infocmp`；根包运行依赖不含 `os/exec`，未发现应用将用户输入交给这两个工具。引入外部解压或终端分析时重审。
- CVE-2026-54369：`libacl` 仍在。固定目录 Compose 以服务 UID、无 capabilities 运行；历史 quickstart 两处 `copy_tree` 仍使用 65532:65532、`--cap-drop ALL`、`no-new-privileges`。权限限制降低影响，未修复库本身。辅助镜像和宿主须分别评估。

### 单人维护版部署回归

Go 1.26.12 复验：上述归档 `1797154874295115900`、构建 `1797154884622845900` 在 Debian 13.6 上完成以下九组。各组复用同一二进制和演练脚本，Compose 镜像分别构建。

| 应用与数据库 | HTTP | HTTPS |
|---|---|---|
| systemd + SQLite | 1797156089383390800 | 1797156113558298300 |
| Compose + SQLite | 1797156157375098600 | 1797156235705579300 |
| systemd + Compose MySQL 8.4 | 1797156268231744000 | 1797156325577900800 |
| Compose + MySQL 8.4 | 1797156383691714300 | 1797156449249336700 |

Nginx 回环 HTTPS → systemd + SQLite `1797156515110299900` 同时通过 Share 日志脱敏检查。九组均通过图片直链、加密恢复、旧凭据和链接拒绝、重新发布及重启后撤销检查。清理复核 `1797156547640978400`、`1797156558942200300`。

#### 升级前的开发构建

Debian 13.6，归档 `1797140056273536200`，应用二进制 SHA-256 `5ec7d0dd969f5c6fc03b82d12befd7484dae82efbc8777c516596213fdfedaa1`。各组使用同一份应用二进制和演练脚本，Compose 镜像分别构建。表内为 `gfp-real-browser-编号.log` 的编号。

| 应用与数据库 | HTTP | HTTPS |
|---|---|---|
| systemd + SQLite | 1797140862954525700 | 1797141918125303400 |
| Compose + SQLite | 1797141972309028500 | 1797141934087493500 |
| systemd + Compose MySQL 8.4 | 1797142060340535300 | 1797142000553067200 |
| Compose + MySQL 8.4 | 1797142122710725000 | 1797140968007744600 |

另有 Nginx 回环 HTTPS → systemd + SQLite `1797142188584903400`，覆盖 Share 日志脱敏。九组均验证 scoped Token 图片上传与匿名原图、加密恢复后旧凭据及链接拒绝、重新发布后仅新链接可用、应用重启后撤销持续生效。独立清理复核 `1797142225502067900`。

## 当前基线

2026-12-13 续工：修复图片 Markdown 转义、Share 模态复制和撤销刷新，补详情页下载上限及类型。Debian 13.6 已分批验证固定目录四组合 HTTP、直接 HTTPS 及同机 Nginx，含加密恢复和重启撤销。MySQL systemd 升级须更新 unit。证据、构建差异及提交拆分见下文；P10 正式候选未验收，生产/公网/发布 NO-GO。

安全整改更新（2026-11-03）：Go固定到1.26.10，x/net0.62、x/image0.45及其最小依赖crypto0.58/sys0.49/text0.43，go指令由依赖要求升为1.26.0；Debian运行及helper固定到10-27版amd64 manifest。新开发快照全仓test/race/vet、MySQL OFF/ON、真实浏览器/HTTPS键盘及适用部署恢复通过。生产根包govulncheck可达结果0；binary/镜像Go层余1项openpgp模块告警，OS余216条/101个CVE，仍需适用性处置，不能记安全全通过。详见“依赖安全整改（2026-11-03）”。正式候选和缺环境项保持开放，未提交，NO-GO不变。

交付审查更新（2026-11-02）：下方11-01功能回归仍有效，但最新依赖检查发现Go标准库/模块及固定Debian运行镜像漏洞，须先整改再准备候选。通知bundle hash及部署操作说明已校正；具体发现、扫描范围和后续顺序见“交付收口清单（2026-11-02）”。本次未改生产代码或依赖，未提交。

当前执行摘要（2026-11-01）：已补运行中真实HTTP图片/Derivative后台永久清理，以及HTTP/HTTPS双尺寸Share忙态/历史分页真实键盘。固定完整源码归档后，Go全仓test/race/vet、MySQL8.4 OFF/ON proof、真实/模拟API Chromium及worker均通过；固定同一开发二进制复跑四种部署组合、HTTP/HTTPS适用场景、Nginx与同schema升级/失败回退及加密恢复，详见下方统一快照表。前端固定Node/npm ci、45项test、build/audit0通过。源码/产物hash绑定开发验证，不是正式候选commit；P9仍缺独立clean-host和正式目标同候选验收，P10未完成，生产/公网/发布NO-GO。无环境的host reboot/断电、实体设备及屏幕阅读器继续记未测试。下列日期化记录保留为历史。

执行摘要（2026-10-19）：P9原生SQLite已新增仓库内backup/restore/finalize入口，正式/etc unit保留，通过持久标记阻断未完成恢复；隔离HTTPS演练直接调用交付工具，通过损坏密文、unit漂移拒绝、错误管理员及finalize重试、多账号/Derivative/Share/Publication恢复与重启撤销。仍为开发验证；当时下一项为MySQL部署恢复及适用综合回归，已由2026-10-23补证更新。

执行摘要（2026-10-18）：P1–P7已有主要实现与双库开发证据；P8标签删除、永久删除/worker、认证及分享对话框真实键盘切片通过，但未宣称完整验收。当前转P9 systemd + SQLite最小部署生命周期，随后HTTPS/代理和MySQL部署恢复，最后按同一候选执行P10。独立clean-host目标、屏幕阅读器及实体移动设备暂无条件，记录未测试，不阻塞其他开发。以下日期化记录保留为历史证据。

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

旧管理员读取响应真实浏览器验证（2026-10-05）：隔离测试代理先从真实 HTTP/SQLite 服务端取得旧管理员 `GET /api/v1/groups` 的 200，然后暂扣响应；浏览器真实退出管理员并登录普通用户后才显式放行。桌面/移动 Chromium 验证旧会话 `gfsAdminAPI` Promise 被拒绝、普通用户页面不出现管理区且管理 API 返回 403。后续让 Vue 管理面板的“刷新”通过 `load()` 自身发出该列表 GET，代理确认旧 200 包含管理员 Group；普通用户登录后放行，浏览器确认收到 200，Vue 管理列表及账户视图不回写。此证据覆盖所述跨会话读取路径，不代表其他全部延迟请求已验证。

Share 到期真实浏览器验证（2026-10-05）：同一隔离真实 HTTP/SQLite 服务中的 Vue 创建第二个短期文件夹 Share；匿名 metadata 和目录在有效期内可读，测试夹具以 SQLite 保存的实际 `expires_at` 等待真实服务器时钟越过边界，再核对详情、metadata、entries 和文件直链均为 404。数据库复核该 Share 未撤销且确已到期；不推进 Session 时钟或运行租约，不把浏览器虚拟时间误当服务器时间。

Share 并发和基础键盘语义点检（2026-10-05）：第二个短期文件夹 Share 在有效期内用匿名并发 `GET` 争抢 `max_downloads=1`；测试 HTTP 夹具等待两个 GET 都到达才放行进入真实服务端，一个获得正确正文、另一个为 404；SQLite 确认该 Share consumed=1、reserved=0、一次 transfer attempt。桌面/移动真实 Chromium 还核对匿名文件直链的可访问名称与焦点、管理员区域标题关联、Share 原生 dialog 标题和输入 label 关联及关闭键焦点。已有 authn 层并发 admission 事务测试；浏览器点检不等于全站键盘和系统性可访问性验收。以上均为 Debian 13 开发验证，未代替正式双库同一候选生命周期验收。

Folder/Tag/回收局部扩展（2026-10-05）：真实浏览器在文件夹内恢复已回收文本资源，确认恢复控件具有关联文件名的可访问名称、可获焦；随后在 Vue 标签管理中聚焦重命名按钮、检查编辑框名称、将已绑定标签改名，并由页面和 SQLite 关系表核对恢复资源仍绑定新名称。此测试只覆盖一条状态路径和局部焦点/名称，不等于目录移动、到期清理或全站键盘/可访问性验收。

动态目录移出验证（2026-10-06）：真实浏览器另建仍有效的文件夹 Share，确认子目录和成员可匿名浏览；关闭 Share 模态框后用 Vue 将子目录移至根目录，匿名根目录不再列出该子目录，其旧 entries 路径和原成员直链均为 404；SQLite 确认资源随子目录归属根目录。桌面/移动 Chromium 的此条路径为局部开发验证，不代表所有目录移动竞争状态或双库正式候选验收。

标签删除真实浏览器验证（2026-10-18）：为既有资源另绑定专用待删除标签，Vue 首次点击仅进入确认且服务端 DELETE 计数为0，确认后恰好一次 DELETE；标签列表和资源展示移除该标签，刷新后资源及原重命名标签仍保留。SQLite 核对删除标签不存在、资源只剩原标签关联且仍 active，完整审计链通过。Debian 13 普通用户 Chromium 1280×900/390×844 双窗口回归16.59s通过、目录清理通过，证据 `artifacts/gfp-real-browser-1792254025396976600.log`。仅测试夹具变更，不代表真实键盘导航或 P8 整体验收。

永久删除切片（2026-10-18）：桌面/移动真实浏览器首次点击不发送purge POST、确认后恰好一次，显示请求已提交待后台清理，刷新后不重现。随后测试显式调用生产purge权威与存储方法，验证请求接受后文件/配额仍保留，实际删除后文件不存在、配额精确释放、job/recycle entry终态及审计链。17.73s PASS及目录清理PASS，证据 `artifacts/gfp-real-browser-1792254843514969500.log`。夹具不含startup后台调度器，本轮不代表调度端到端或图片Derivative永久清理验收。

后台worker补证：Linux/CGO startup集成测试覆盖保留期到期、保留期前显式永久删除请求两场景，真实Runtime Serve后由worker领取/删除/终结；确认文件消失、配额精确释放、终态及审计链。Debian两场景1.18s PASS、目录清理PASS，证据 `artifacts/gfp-real-browser-1792255304078611200.log`。请求在Runtime启动前通过真实Manager提交，poll通道由测试注入；与浏览器测试互补，不冒称同一Runtime浏览器一体化E2E或运行中新增请求轮询验证。

真实键盘认证切片（2026-10-18）：Chromium CDP Input发送Tab、Shift+Tab、Enter、Space，覆盖初始化字段顺序/标签、反向Tab、创建管理员、登录及退出，真实服务端Session 401和审计链通过；无DOM focus/click/requestSubmit替代键盘。1280×900及390×844窗口2.62s PASS、目录清理PASS，证据 `artifacts/gfp-real-browser-1792255833385209600.log`。小窗口不是移动设备，不代表屏幕阅读器或全面a11y验收。

分享对话框键盘补证：Enter打开根目录分享，焦点进入且具备标题；正反Tab循环未落入背景控件（允许Chromium循环时body过渡焦点）；Escape关闭、Space重开及Enter激活关闭按钮，均返回原按钮。双窗口3.44s PASS及目录清理PASS，证据 `artifacts/gfp-real-browser-1792256290201171700.log`。空列表状态通过，不涵盖创建中/历史分页等全部状态；屏幕阅读器、实体移动设备当前无验证条件，按用户要求跳过并记未验证。

P8剩余执行清单：

- 已通过：上列标签删除、永久删除请求及实际清理、startup worker、认证键盘；2026-11-01补运行中真实HTTP图片/Derivative worker永久清理及HTTP/HTTPS分享忙态、历史分页键盘，见下方证据。
- 开发回归已完成：11-01同快照已覆盖上列路径；管理员延迟/不确定状态、Folder/Tag沿用现有底层/浏览器证据。当前可执行主线为依赖漏洞整改及交付身份收口，随后绑定正式候选复用既有测试，不把“完整E2E”作为无具体缺口的无限扩测任务。
- 无环境跳过：屏幕阅读器、实体移动设备；小窗口不代替真实设备。
- 新增数据库语义仍同步验证SQLite/MySQL 8.4；共享Session/CSRF、epoch及写忙锁保持单一权威。

已完成切片（2026-09-29）：Session 图片上传→同事务发布→匿名原图完成真实 SQLite/HTTP 回归；修复提交后 Session 读取资源与 Publication 被误拒绝造成 `commit_unknown` 的问题。安全文本资源新增 Session-only `POST /api/v1/uploads/text` 和 Vue 创建表单，UTF-8 Blob 经 intake reservation/commit 与审计 replay 绑定到 `kind=text`。真实 SQLite/HTTP 覆盖 CSRF/Bearer/非法字节、公开附件及私密 Share 附件、篡改 kind 拒绝；Oracle MySQL 8.4 OFF/ON 均通过文本 kind/审计回放 proof。Node 44 项、Vite、npm audit、Debian Linux/CGO 全仓 test/vet 和 Chromium mock 浏览器通过；不代表正式同一候选或真实完整产品 E2E。

已完成切片（2026-09-30）：追加 v15 单例持久索引开关，fresh 默认关闭；管理员 Session+CSRF/Origin、版本冲突、同事务审计与管理面板只读复查。`/robots.txt` 与 `/sitemap.xml` 用校验的 request origin；后者仅遍历公开 Publication 权威列表（50000 上限）、关闭返回 404，私密 Share 不入站点地图；首页及公开详情默认 noindex。SQLite 真实 HTTP/审计/Publication 回归、MySQL 8.4 OFF/ON 设置读写与审计回放、Debian 全仓 CGO test/vet、Node 44/44、前端构建与 Chromium smoke 通过；未完成完整产品 E2E 或正式候选验收。证据见 `_temp/go-file-platform/worklog.md`。

这些项目均从属于产品需求，不因最小实现而删除。管理员与登录壳局部通过不代表 P8 整体完成；P9/P10 和发布仍未完成。上方日期化收口记录为历史进度，本清单为当前执行顺序。

2026-12-13 补充：无效筛选保持原视图、画廊失败可重试、公开状态变化同步筛选结果与选择状态，Chromium mock `1797128092955713300`、`1797128222515729100`、`1797128400858686400`。真实回归暴露回收恢复后公开文本下载 500：公开读取改为回放资源及文件生命周期，MySQL 匿名只读事务读取根目录不加写锁。归档 `1797129920308915200` 的 SQLite HTTP Chromium `1797129928698959000` 在 1280×900、390×844 均通过恢复、标签变更、筛选下发布、匿名正文校验、取消公开后拒绝及后续切换会话。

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

当前进度（2026-10-06）：`operator restore-rebind USER` 支持终端隐藏输入或受保护密码文件；finalize 在同一事务中为指定可登录管理员更换新密码、轮换其他全部账号的密码并要求重置，逐账号记录可重放审计事件，拒绝复用任一快照账号密码。SQLite 定向测试已核实旧管理员/普通用户密码失效、新管理员密码可登录、bearer/Share 撤销及重启校验；旧格式已完成的 restore 审计在普通启动时失败关闭，离线复核并用新格式再次终结后才能运行。Debian 13 Linux/CGO 全仓 test/vet 与 mock Chromium 有开发证据；同源 Oracle MySQL 8.4 固定 digest `partial_revokes=OFF/ON` proof 已验证恢复后旧管理员和普通用户密码失效、普通用户要求重置。此前 Debian 固定镜像拉取超时不计通过；Ubuntu proof 仅为数据库语义，不替代宿主验收。双库 clean-host、Compose/systemd、目标宿主和同一正式候选的完整演练尚未完成。恢复和发布继续 `NO-GO`。

SQLite 离线快照开发切片（2026-10-06）：Debian 13/Linux CGO 定向测试在停写后以 SQLite `VACUUM INTO` 生成独立数据库快照，将 intake 文件复制到备份目录，再从该目录恢复到新的数据库/intake 目录；逐文件 SHA-256 对账后离线 `restore-rebind`，检查恢复审计、文件账本、旧 Session/旧密码失效、新密码可登录及正常启动，测试目录定向清理通过。证据位于仓库外 `artifacts/gfp-sqlite-restore-1791299270985105400.log`；第一次 fixture 把真实 `staged` 状态误记为 `committed` 而失败，失败日志 `gfp-sqlite-restore-1791299005275424900.log` 保留。该切片使用测试密钥和测试数据，未实现加密、manifest、密钥/部署资产还原、销毁原环境或目标宿主 clean-host 演练；不计 Compose + SQLite 验收。现有 SQLite quickstart 没有受支持的备份/恢复，受管 `Backup.sh` 是 MySQL-only 测试入口，`Restore-Retry.sh` 仅为外部已分阶段恢复的 MySQL 重试；当前仓库也无 systemd 部署资产。MySQL clean-host、Compose/systemd 四种组合均未测试，继续 `NO-GO`。

Compose + SQLite 原型（2026-10-07，仍未完成）：新增显式测试门禁下的 `gfpctl backup/restore`，使用 quickstart lifecycle lock、停写卷复制、age 加密、v1 SHA-256 清单、独立空卷还原、pending 标记和无网络/无端口 `operator restore-rebind`。Debian 13 隔离环境中以测试数据完成一次加密备份→销毁原卷→空卷还原→离线终结，证据在仓库外 `artifacts/gfp-quickstart-restore-1791310983087787900.log`，该次定向清理通过；此前镜像拉取/测试驱动解密错误等失败日志亦保留。随后增加 `up/ready/down` 验证时隔离机文件系统变为只读且 SSH 不可达，最终残留状态及新增生命周期检查**未验证**；不得据此记 Compose + SQLite 验收通过。本原型仅支持 test-only direct HTTP，尚缺 Blob/Derivative、配置与发布物恢复、可操作的异常回滚和候选绑定的完整目标矩阵；生产/公网/发布维持 `NO-GO`。

续验（2026-10-07）：Debian 测试机恢复可达且根文件系统可写；只读核查确认上轮残留仅为唯一命名测试目录，固定项目容器、卷及 registry 均不存在，定向清理目录 PASS。新的独立演练 `artifacts/gfp-quickstart-restore-1791346818269171800.log` 证明隔离 Compose SQLite 测试数据经 age 加密备份、原卷删除、空卷还原、无网络 operator 终结、`gfpctl up`/`ready`/`down` 均 PASS，项目容器/卷、测试 registry 和目录清理 PASS；后续单独核对并清理测试镜像。属于 Debian 13 direct HTTP **开发验证**，未包含真实 Blob/Derivative、多账号/旧 bearer 与公开链接、篡改/中断恢复负向矩阵，也未恢复部署资产或验证目标 Ubuntu 24.04/Debian 12、HTTPS/systemd/MySQL；完整 P9/P10 和生产/公网/发布仍 `NO-GO`。

续验（2026-10-09）：此前隔离 Compose SQLite 单 Blob 的 HTTP 上传→age 备份→销毁卷→恢复→磁盘/HTTP 校验、旧 Session/密码失效及篡改密文拒绝通过，证据 `artifacts/gfp-quickstart-restore-1791473112055701200.log`。图片/thumbnail Derivative 扩展在备份前确认三个 staged 文件和关系，但离线 `restore-rebind` 拒绝，证据 `artifacts/gfp-quickstart-restore-1791475784252189600.log`，该轮卷/registry/镜像/目录清理有回执。追查发现恢复文件清单只覆盖原始 Resource，遗漏单独的 Derivative Blob；已扩展隔离恢复清单、审计和 Blob 身份重绑，并让终结核对 Derivative 覆盖。Ubuntu/Linux CGO 的 SQLite 真实回归、`internal/authn`/`internal/startup`/`internal/intake` 完整包测试及 vet 通过，证据 `artifacts/gfp-derivative-check-1791478442431218500.log`；最终缺 Derivative 时拒绝终结的新增定向回归通过，证据 `artifacts/gfp-derivative-check-1791478841717351100.log`。三文件 Compose 复跑在解包/构建阶段因 Debian 根卷 I/O 错误变为只读，未进入恢复断言，失败证据 `artifacts/gfp-quickstart-restore-1791477453679667500.log`；测试容器/卷/镜像已清理，但唯一命名目录仍留在只读宿主，待文件系统恢复可写后定向核验清理。图片/Derivative 完整 HTTP 恢复和生命周期尚**未通过**，继续 `NO-GO`。

同日后续：Debian 根目录恢复实际写入能力；精确核验前次唯一目录已不存在，测试项目、两个卷和 registry 亦不存在，无法从现有回执确定该目录的删除时机，不把此前清理失败改记通过。新一轮隔离演练 `artifacts/gfp-quickstart-restore-1791479982227593700.log` 完成真实图片 HTTP 上传与 thumbnail Derivative 创建→age 加密备份→删除原卷→篡改密文建卷前拒绝→新卷离线恢复，恢复后三个 staged 文件 SHA-256、Derivative SQL 关系、HTTP 下载正文、旧 Session/旧密码拒绝、新密码登录及 `up/ready/down` 全部 PASS；该轮测试容器、卷、registry、镜像和目录有定向清理回执。属于 Debian 13、test-only direct HTTP 开发验证；多账号/旧 Token/Share/Publication、缺文件/密钥与中断负向矩阵、配置/TLS/代理资产恢复、MySQL clean-host、systemd 双库、Ubuntu 24.04/Debian 12 正式目标宿主和 P10 同一候选仍未验收，生产/公网/发布继续 `NO-GO`。

多账号与失败关闭开发续验（2026-10-09）：隔离 Debian 13 Compose + SQLite direct HTTP 演练 `artifacts/gfp-quickstart-restore-1791520530375866100.log` 在备份前创建管理员、普通用户及各自 Session、scoped `gfp_v2_` Token、文件/文件夹 Share、Publication、真实图片与 thumbnail，并由 Token 上传第四个 staged 文件；age 加密备份后删除原卷。篡改密文、从有效归档去掉一个 Blob 或审计密钥均被拒且未建卷；有效归档指定不存在的 recovery admin 导致离线终结失败，`.restore-pending` 阻止普通 `up` 发布前端。定向清理失败恢复卷后，正常恢复的四文件 SHA-256、Derivative/账号/撤销 SQL、HTTP 旧管理员及普通用户 Session/密码、Token、Share、Publication 失效和 `up/ready/down` 均通过；再次 `up/ready/down` 后旧 authority 仍失效。该轮容器、卷、registry、镜像、目录清理回执及独立资源缺席复核通过。随后为夹具补充预期错误文本断言而复跑的 `artifacts/gfp-quickstart-restore-1791521682923667300.log` 在构建阶段遇到 Debian 根文件系统只读，**未到达**新增断言；本轮唯一命名目录清理失败，实际 `df` I/O 错误且 Docker daemon 查询不稳定。待宿主恢复可写后定向核验并清理残留、再复跑错误原因断言；中断恢复、部署资产/TLS/代理、MySQL clean-host、systemd 双库、正式目标宿主和 P10 同一候选仍未完成。上述均为工作树镜像开发演练，生产/公网/发布继续 `NO-GO`。

2026-10-10 续查：Debian 13 隔离机 `findmnt` 仍显示 `rw`，但 `df` 返回 I/O error、Docker 服务为 failed 且 daemon 连接失败；上轮 `/root/gfp-quickstart-restore-1791521682923667300` 目录仍在。daemon 不可用时 `docker volume inspect` 失败不能证明卷不存在；目前无法完成项目容器/网络/卷/registry/镜像的残留核验。暂停该机写入和清理。仓库外夹具已增加实际写入及 `docker info` 预检、缺 manifest 与既有负向路径具体报错匹配，并为测试门禁下的恢复脚本增加创建 pending 后自发 SIGTERM 的确定性中断点；中断场景夹具将核查 pending、`up` 拒绝且前端未发布，并定向删除本次测试卷后复跑成功恢复。新中断点和新增断言**尚未执行**；须先修复宿主、按唯一命名资源核查及清理、再运行演练。当前 P9/P10 与发布状态不变。

2026-10-15 续验：Debian 13 Docker 恢复 active，实际写入通过；前次唯一目录已不存在，不能倒填此前清理失败。夹具改用成功 Docker 列举证明资源缺席，并核对负向退出码和原因；本地 shell 回归覆盖 daemon 错误、资源存在、超时/错误退出码及错误原因。完整隔离演练 `artifacts/gfp-quickstart-restore-1792060395981838000.log` 通过篡改密文、缺 Blob/审计密钥/manifest 建卷前拒绝；pending 创建后 SIGTERM 精确退出143，`up` 拒绝且无运行项目容器/前端网络；invalid-admin 同样保持 pending 并禁止启动。定向清理失败恢复卷后，正常恢复四文件 SHA-256、Derivative/账号/撤销 SQL、HTTP 旧凭据与链接失效、两轮 `up/ready/down` 及最终容器/卷/网络/registry/镜像/目录清理均通过。只证明指定点 SIGTERM，不代表断电、SIGKILL 或其他窗口；缺 manifest 不代表内容损坏。下一项补 manifest 内容损坏及其他中断边界，再推进部署资产恢复、MySQL clean-host 和 systemd 双库。仍为工作树 test-only direct HTTP 开发证据；P8 完整 E2E/a11y、正式目标矩阵与 P10 同一候选未完成，生产/公网/发布 `NO-GO`。

同日扩展（2026-10-15）：`artifacts/gfp-quickstart-restore-1792069931272354900.log` 在完整隔离演练中新增合法 JSON 但 schema 改为 -1 的 manifest 内容错误，退出1且精确匹配清单不符错误，未分配卷；新增 data/secrets 复制完成、离线终结前 SIGTERM，精确退出143，核对数据库及四个 staged 文件已存在，pending 和普通 `up` 拒绝、无运行项目容器/前端网络均通过。随后从原有效快照恢复，四文件 hash、Derivative/账号/撤销 SQL、旧密码/Session/Token/Share/Publication 拒绝与重启持久化再次通过，测试容器/卷/网络/registry/镜像/目录清理回执通过。本轮只覆盖清单语义错误及两个 SIGTERM 点，不覆盖非法 JSON、SIGKILL、断电或所有中断窗口；下一步推进正式部署资产恢复与 clean-host 操作流程，并补离线终结后、解除 pending 前的中断边界。P8/P9/P10 整体及生产/公网/发布仍 `NO-GO`。

同日控制资产与终结边界续验（2026-10-15）：`artifacts/gfp-quickstart-restore-1792071936547810700.log` 在备份后独立 age 加密 deploy 树和环境文件，核对密文 hash，删除原 deploy 目录/环境文件后解密到新的 recovery 控制目录；后续全部负向、正常恢复及两轮生命周期均用该目录执行。新增离线 operator 成功后、解除 pending 前 SIGTERM，精确退出143；SQL 确认 Publication head 为空且两条用户恢复审计已提交，pending 仍阻止 up。完整四文件 hash、多账号旧凭据/链接失效、重启持久化与本轮资源清理均通过。镜像、age identity 和 Docker 宿主仍保留，因此只记同宿主控制资产重建，不计 clean-host、镜像独立获取或 TLS/代理恢复。部署说明已补控制资产保管、重建顺序和失败时不得手工绕过 pending；正式可支持的操作流程、MySQL clean-host、systemd 双库和目标宿主矩阵仍待完成，P8/P9/P10 与发布保持 NO-GO。

镜像重取续验（2026-10-16）：`artifacts/gfp-quickstart-restore-1792081724885896400.log` 在控制资产重建及原卷删除后，确认测试镜像 revision、tag/image ID 一致且无容器引用，删除本地应用镜像，并以成功的 Docker 全量 image ID 列举确认缺席；从隔离回环 registry 按备份绑定 digest 拉回，比对 image ID 与 RepoDigest 一致。随后全部归档负向、三处 SIGTERM、invalid-admin、四文件 hash/SQL/HTTP 正常恢复、两轮生命周期及本轮资源清理通过。拉取有多层 Already exists，原 registry 和 Docker 宿主仍在，不能计全层冷启动或独立目标 clean-host。下一步需在独立且无既有 quickstart 的 Linux 目标/独立 Docker daemon 上验证传输、镜像获取、控制树重建和恢复；不能覆盖已有 Ubuntu 预览项目。MySQL/systemd/HTTPS 及正式目标矩阵、P8 完整 E2E/a11y、P10 仍未完成，NO-GO 不变。

独立目标预检及清理校正（2026-10-16）：Ubuntu 24.04 的既有 quickstart app/registry 和持久卷仍占用固定项目资源；Debian 13 为当前开发源宿主，两机均未见 /dev/kvm，未确认可用独立空白恢复目标。Ubuntu 的 lxc 命令是安装包装器，版本查询意外触发 LXD 及依赖 snap 安装；核实无 LXD 实例/存储池后已移除本轮 LXD/core24/snapd snaps，回读无 snaps，原两个 Docker 容器持续运行。独立目标恢复尚未执行。另发现 registry 镜像声明匿名数据卷，旧夹具删除容器未删除匿名卷，历史“资源全部清理”应缩小为明确检查过的命名资源；历史匿名卷归属待核实，不批量清理。夹具已改为将 registry 数据绑定到唯一演练目录并断言挂载类型/路径，完整复跑 `artifacts/gfp-quickstart-restore-1792123019463923900.log` 通过控制资产重建、镜像重取、全部负向/三处 SIGTERM、正常恢复/重启及命名资源和包含 registry 数据的目录清理。下一步需要独立空白 Linux 测试目标，或先转 P8/systemd 等不依赖该目标的工作；clean-host 与正式矩阵继续未测试，NO-GO 不变。

P9原生部署续验（2026-10-18）：新增deploy/systemd的unit、严格HTTP/SQLite配置示例与权限/安装/日志/停止/卸载及升级恢复边界说明。Debian13真实systemd以唯一无登录账号、独立StateDirectory运行生产install/serve，模板仅替换账号/路径/端口及精确allowlist，初始化→ready204→登录/上传→服务重启→新登录/hash一致下载→正常停止Result=success/ExecMainStatus=0通过；unit/账号/组/数据及构建目录定向清理通过。证据 `artifacts/gfp-real-browser-1792258357301021600.log`。RestrictSUIDSGID在本机导致严格密钥读取失败，移除后通过，系统调用层原因未证明。该项仅工作树开发验证、回环客户端；跨机LAN、host reboot、原生升级/备份恢复、HTTPS/MySQL和正式目标候选仍未验收。

Direct HTTPS补证（2026-10-18）：systemd + SQLite同一隔离演练增加严格HTTPS模板，一日测试证书仅由测试客户端显式信任，不更改系统信任库；未信任客户端证书校验失败，Secure Cookie/Session HttpOnly及错误Origin、跨站上传403通过。初始化、ready、登录上传、重启后hash下载与正常停止通过，证据 `artifacts/gfp-real-browser-1792289876258306900.log`，unit/账号/数据及源码目录清理通过。Python客户端显式提供Sec-Fetch-Site，不冒称HTTPS真实浏览器；Nginx/Caddy未安装，代理场景本轮未测试。

### 原生恢复补证（P9，2026-10-18）

Debian13 systemd + SQLite + HTTPS隔离演练：停服务后数据/密钥/TLS/配置/二进制及SHA-256 manifest经age加密，篡改密文拒绝；删除原数据与控制目录后还原、全文件hash核对及权限重建，离线restore-rebind后旧密码和Session均401、新密码下载正文一致。证据 `artifacts/gfp-real-browser-1792293620786565500.log`，资源清理通过。首轮TLS证书解包权限失败日志 `1792293539165415800` 保留，修正夹具权限后通过。仅同宿主单管理员单文件，runtime mask不代表断电/reboot门禁，无独立clean-host及完整撤销矩阵，不计正式恢复验收。

原生恢复多账号续验：`artifacts/gfp-real-browser-1792294755115063600.log` 通过备份前普通用户/管理员Session、Token真实上传、文件Share/Publication匿名读取；恢复后以及再次服务重启后，旧密码/Session/Token401、文件Share详情/metadata/下载及公开原图404，新管理员下载一致。离线SQL核对普通账号reset_required、管理员无需重置、Publication head为空；全部定向清理通过。尚未覆盖原生Derivative/文件夹Share、host reboot门禁及独立目标恢复。

原生图片/文件夹续验：`artifacts/gfp-real-browser-1792295851983405100.log` 真实PNG上传生成thumbnail，核对Derivative关系、大小/SHA-256及字节；文件夹Share匿名entries/图片直链备份前可用。恢复后关系及字节一致，恢复后及再次服务重启后原图下载一致、旧文件夹Share详情/metadata/entries及图片直链404。既有多账号/Token/公开URL撤销、加密及清理均通过；未独立验证thumbnail HTTP预览，不代替clean-host、host reboot门禁或通用恢复工具验收。

原生恢复失败门禁续验：`artifacts/gfp-real-browser-1792296717515492600.log` 使用/etc/systemd/system持久mask；错误恢复管理员终结精确退出1并匹配原因，daemon-reload后start仍拒绝、inactive且端口未监听。有效终结成功后仍保持mask，SQL确认后才解除；全套多账号/Derivative/文件夹分享及恢复重启回归通过，持久mask/其他隔离资源清理通过。未执行host reboot/断电/强杀；正式/etc unit冲突处理及通用恢复工具仍未交付。

原生工具收口（2026-10-19）：deploy/systemd/snapshot.py支持固定布局SQLite backup/restore/finalize，age加密、完整清单/权限/属主重建、SQLite checkpoint、单操作锁及持久phase标记；unit增加ExecStartPre门禁，正式/etc unit不修改，漂移/drop-in拒绝。失败终结保留ready标记，可finalize重试；copying期中断保留现场，文档规定人工调查后重做，不自动覆盖。`artifacts/gfp-real-browser-1792424945115441700.log` 已直接调用交付入口通过漂移/密文负向、错误管理员阻断、重试及完整恢复回归/清理。未正式clean-host/host reboot/强杀，不支持MySQL，NO-GO不变。

### 顺序施工开发收口（2026-10-23）

- SQLite有限收口`1792680401188276500`及最终`1792688352605092700`：原子marker回归、age失败重试、缺成员/hash/copying拒绝、完整HTTPS恢复/重启撤销/清理通过。
- Compose MySQL最终`1792687385331547400`、systemd应用 + Compose MySQL最终`1792687756436259900`：生产工具/template、TLS、manifest、文件流dump/import、恶意继承环境忽略、错误管理员/finalize、多账号/Token/Share/Publication/Derivative和数据库容器控制路径重建/重启撤销通过。仅保留独立MySQL卷/服务账号/guard后将应用schema置空导入，非clean-host或原生mysqld；partial_revokes=ON，非本轮OFF/ON全部proof。操作见`deploy/systemd/MYSQL.md`。
- Nginx代理`1792684129456975600`覆盖真实后端探针、伪造头替换、回环backend/client、精确Host及Share日志脱敏；旧HEAD `8d322ca`至工作树同schema升级/退出77失败回退`1792684327110423100`通过。未做schema降级、Caddy、外部client或HTTPS真实浏览器。
- Go全仓test/race/vet `1792684881631581700`通过；修复共享VerifyDatabaseSettings的SQLite schema锁重试并新增真实锁回归，MySQL分支与冻结迁移未改。固定Node24.16.0/npm11.13.0 ci、45项test、Vite8.3.5 build和audit0证据`gfp-frontend-1792688352058439000.log`；原active Share fixture随日期过期，改测试时钟并补到期边界，产品校验不变。
- 重建前端资产后Debian mock Chromium `1792688352605164900`通过；真实HTTP SQLite/Chromium双窗口`1792688794533226300`、真实键盘/分享对话框焦点`1792688864074122900`通过。末轮并行CGO编译曾耗尽2GiB /tmp tmpfs（`1792688456152425300`/`1792688456236800200`），未到测试；两轮目录清理通过，驱动改磁盘/var/tmp并串行重跑成功。不把不同源码归档拼作单一正式候选；Go默认全仓测试不包含browser_e2e/liveproof tags。
- 交付包含MySQL env/server/HTTPS示例、初始化与日志/升级/备份/恢复/卸载说明。现有managed脚本和quickstart测试门禁不混用。缺环境的独立clean-host、host reboot/断电/强杀、Debian12/Ubuntu24.04当前候选、实体设备/屏幕阅读器记未测试；P9/P10与NO-GO不因开发通过而关闭。
- 门禁权限最终补验：snapshot创建state目录显式0755（不受077 umask变成0700），检查root属主与服务可遍历性；Compose入口先验证目录可读/可遍历。不可访问目录拒绝及全套MySQL恢复最终Compose `1792689194316398000`/systemd `1792689408263661400`通过，取代前述两条作为该修复最终证据。

### V1需求—证据盘点（2026-11-01）

按`product-requirements.md`验收摘要盘点；下表“已有”指开发证据，不代表同候选正式验收。既有底层测试保留，不机械扩展浏览器排列组合。

| 需求 | 现有实现及证据 | 实际下一步 |
|---|---|---|
| 公开主页、筛选、稳定URL、取消公开失效 | P3双库proof、公开三视图/筛选mock浏览器、真实图片发布/匿名原图/管理员隐藏路径已有 | 候选回归复用现有测试 |
| 文件/动态文件夹Share、直链、HEAD、到期/撤销/严格次数 | P4双库proof，真实浏览器目录移动、到期和并发限额；HTTP/HTTPS忙态/历史分页键盘四场景已同快照通过 | 正式候选复用现有测试 |
| 多文件、拖拽、图片粘贴、独立进度与重试 | UploadPanel现有队列/并发2、drop/paste、确定失败retry与不确定结果只读复查；mock浏览器已补实际drop事件及独立完成断言，同快照通过 | 正式候选复用现有测试 |
| 用户组/单用户覆盖、管理员治理 | P1双库proof，真实浏览器创建/冲突/不确定结果/旧响应跨会话已有 | 不重复全套异常排列；候选运行现有proof |
| 存储/月流量并发与三级带宽 | P5双库authority/HTTP开发证据、最新同快照MySQL OFF/ON proof通过 | 正式候选复用底层测试，不用慢浏览器替代事务证明 |
| 回收恢复、永久清理及正确释放空间 | 运行中真实HTTP图片上传、回收/永久删除，同Runtime worker清理原件/Derivative及精确空间释放已同快照通过 | 正式候选复用worker及双库proof |
| 网页/scoped API图片与publish=true | P7双库图片proof、Session真实浏览器和部署演练PNG/Derivative已有 | 候选复跑；PicGo/Typora/curl客户端按约定可跳过 |
| 双库、Compose/systemd、HTTP/HTTPS/可信代理 | P9四种组合、Nginx及升级恢复已用固定源码/同一开发二进制复跑通过 | 独立目标与正式候选仍待环境；MySQL是容器服务，恢复保留原卷/账号 |
| clean-host、目标宿主、reboot/断电、实体设备/屏幕阅读器 | 当前缺隔离环境或未运行当前候选 | 明记未测试，不扩建虚拟化、不冒称兼容 |

上述开发执行顺序已于11-01完成：关键缺口补证→固定完整源码快照/产物身份→Go/前端/浏览器及MySQL OFF/ON/适用部署综合验证。当前下一步见交付收口清单；未获提交授权，源码hash仅绑定开发验证，正式候选commit及发布结论另行处理。

关键补证：`gfp-real-browser-1793464559808869100.log`验证真实TCP Runtime运行后HTTP上传PNG、回收204/purge202，注入poll后后台worker删除原件/thumbnail、job终态、配额精确释放及审计；`gfp-real-browser-1793465183067111800.log`验证HTTP/HTTPS双尺寸真实键盘、21条历史20+1分页、创建忙态不重复POST/焦点约束及201后一次性URL焦点、22条历史关闭返回。HTTPS仅限定证书SPKI例外，Secure/HttpOnly Cookie及secure context通过；两轮均清理PASS。不是同Runtime浏览器到worker一体化测试，亦不代替实体设备/屏幕阅读器或正式候选验收。

### 统一开发快照回归（2026-11-01）

归档`gfp-real-browser-1793466066047832500.tar.gz` SHA-256：`9eb65adbe924570917b4d2bc04bbbe5ddca79b49dfeac884b24f485a8c78cfbd`。开发Linux/amd64 CGO二进制`1793468795010253700.linux-amd64` SHA-256：`82ac085da0de9a420cb3561117b94dc1794276ab681765eab833287ef24080d3`。二进制保留历史HEAD `8d322ca`元数据和test版本，真实身份由归档/hash绑定，不是clean Git受控发布产物。执行后只更新证据文档，运行代码/资产与归档一致。

下列编号为仓库外`artifacts/gfp-real-browser-编号.log`；均验证同一上传归档hash，部署均验证同一二进制hash，清理PASS。

| 检查 | 最终证据编号 | 结果/范围 |
|---|---|---|
| Linux Go1.26.7/CGO全仓test、race、vet | 1793467104689825100 | PASS；不隐含opt-in tags |
| Oracle MySQL8.4 partial_revokes OFF / ON | 1793468014106228500 / 1793468273720764500 | 非skip proof PASS；两份确定性源码及harness hash一致，JSONL/manifest/清理回执已取回 |
| 真实HTTP SQLite Chromium双窗口 | 1793468524252099400 | PASS |
| HTTP/HTTPS真实键盘四场景 | 1793468612544192800 | PASS；历史分页/忙态/一次性URL焦点及HTTPS Cookie |
| 运行中图片/Derivative及普通文件worker | 1793468683308098100 | PASS；保留期及显式永久删除 |
| mock API Chromium，含多文件/drop/paste/retry | 1793468749726789500 | PASS |
| 同一开发二进制构建及取回 | 1793468795010253700 | PASS；Go1.26.7/CGO、PIE/trimpath |
| SQLite/systemd HTTP / HTTPS加密恢复 | 1793469716527388700 / 1793468847339010700 | PASS；负向门禁、完整凭据/链接撤销及重启 |
| MySQL/Compose应用 / systemd应用 HTTPS恢复 | 1793468879569488600 / 1793469078031529200 | PASS；数据库始终Compose，独立原卷/账号保留，partial_revokes=ON |
| Nginx可信代理及Share日志脱敏 | 1793469296117215400 | PASS；回环backend/client和伪造头替换 |
| 旧HEAD→开发binary升级/退出77回退 | 1793469329266337500 | PASS；同schema，不证明schema降级 |
| Compose SQLite HTTP加密恢复 | gfp-quickstart-restore-1793469473499787900.log | PASS；控制树重建、digest镜像重取、负向及三处SIGTERM、旧凭据/链接撤销与重启 |

MySQL proof明确使用缓存引用`127.0.0.1:5501/library/mysql@sha256:8dbcf531a03aade657e181b9cf2f1d1803ce621a1d55610cb44cb531ab7d7db6`；只允许同固定digest，额外核对daemon RepoDigests和容器image ID，不冒称canonical引用下载成功。前端固定工具链证据`gfp-frontend-1793465733226886200.log`：ci、45项、build、audit0；构建输入/嵌入资产已纳入归档。同一开发二进制打包的Compose SQLite镜像digest为`sha256:3e3229761ae0f8cc2394bac0898ddd635caa5e27a671f3639fdb72bd0e83c686`，回环重取后已清理。

全仓初次507源于2GiB /tmp容量、第二次安全路径拒绝源于root测试的隔离祖先属普通用户；仅修runner的TMPDIR/独占目录属主后同归档通过，失败证据保留。不改变生产容量/路径校验。全部为Debian13开发证据；clean-host、host reboot/断电/SIGKILL、正式目标与候选、实体设备/屏幕阅读器仍未测试。P8/P9/P10整体及发布状态不因该回归表自动关闭。

最终归档/二进制/证据哈希、当前非文档文件与快照一致及MySQL OFF/ON同源聚合检查：`gfp-snapshot-evidence-1793469890161947500.log` PASS。只读资源终审`gfp-closeout-1793469890189312900.log`覆盖54轮real-browser资源及本轮quickstart/proof目录，容器0，独占unit/账号/目录/卷/网络/应用镜像缺席；保留48个历史匿名卷、4个基础镜像和build cache。`git diff --check`及改动Go文件gofmt检查通过，未提交/推送/发布。

### 交付收口清单（2026-11-02）

本次审查范围为当前未提交交付文件、通知/资产身份、部署操作与既有脚本一致性、上轮固定源码/binary依赖及镜像。不是对全部历史代码重新进行完整安全审计。生产/公网/发布继续NO-GO。

| 项目 | 实际结果 | 下一步 |
|---|---|---|
| Vue通知与打包身份 | 旧JS hash修正为97ef7f…，CSS原hash正确；34条记录的Go模块license文件hash匹配，应用镜像内LICENSE/完整legal目录逐字节一致 | 正式候选重生成；当前打包验证不等于全部源代码分发义务完成 |
| 部署说明 | 补备份目录、离线doctor、Compose交互`--no-tty=false`，校正.partial清理行为及最新证据索引 | 当前命令语法检查通过；交互TTY安装未在本轮实际输入运行 |
| Go源码漏洞 | govulncheck1.1.4对生产根包报告11项symbol结果，text模式退出3；另有8项imported/9项required但未发现调用。含32-bit限定项，报告不等于每项在amd64可利用 | 核实官方修复版本后升级Go1.26.7及x/net0.56.0、x/image0.40.0；按调用范围处理其他模块项 |
| 现有二进制漏洞 | 对82ac085…开发binary扫描退出3，27项symbol结果；二进制模式不证明每个symbol实际可达 | 修复后重建并重扫，不能沿用旧binary的功能通过声称安全通过 |
| 运行镜像漏洞 | Trivy0.76.1：Debian88包与lock一致，240条包级记录/125个CVE，Critical4/High40/Medium107/Low83/Unknown6；11条High/Critical记录有修复版本。应用Go层另33条记录/28个ID | 更新固定Debian基础镜像并同步包/许可证清单；未修复/延期项按实际包、平台和调用判定，不一律忽略 |
| 当前打包机械检查 | 同binary封装唯一开发镜像，ELF PIE/interpreter/libc、非root、无缺库、无系统CA bundle及许可证字节检查通过；镜像/容器已清理 | 此镜像是审查用对象，非正式候选或旧演练镜像 |
| 功能证据 | 11-01同快照功能/双库/部署回归通过；本轮核对原归档417个非docs路径，414项一致，3项部署README/MYSQL说明改变 | 旧417项全匹配结论仅属11-01时点；依赖整改改变构建输入后，按新快照执行适用回归 |
| 正式候选 | HEAD仍8d322ca，现有工作树未提交，buildartifact要求clean checkout | 整改后审查提交边界；获提交授权后再形成真实revision候选 |
| 缺环境项 | clean-host、正式目标当前候选、host reboot/断电/SIGKILL、实体设备/屏幕阅读器 | 保持未测试，不扩建虚拟化或推断兼容 |

扫描证据：`gfp-delivery-1793629999050736100.log`及同前缀原始JSON/DB metadata/hash、基础镜像SBOM；`gfp-delivery-1793630546717203900.log`及同前缀root/binary文本、应用镜像JSON/SBOM/inspect/ELF。应用镜像ImageID为`sha256:cc77440acde79eef7ee30cf6f1651435f68c730958675206ae0ebf2b923bf63d`（与Trivy ArtifactID区分），包内binary仍82ac085…；镜像legal文件取自本轮修订归档`1f6f1e1dcceb410ae755a39677c50d2c4d82b08e1e3e959dc9f8184cf1062825`，其后又修订了部署说明和计划。固定工具版本及文件hash已记日志，Go advisory使用扫描时在线数据库；这些是开发扫描，未宣称独立冻结全部advisory数据库或正式供应链证明。JSON模式退出0不表示无漏洞；单文件`trivy fs`未识别Go内容的首轮结果已由完整应用镜像扫描替代，不计安全通过。

整改版本线索（来自原报告，尚未独立验证下载/构建）：Go1.26分支至少1.26.10、x/net至少0.62.0、x/image至少0.45.0；binary还报告x/text0.39.0的修复为0.41.0。x/crypto的SSH/openpgp项须结合实际导入/符号处理，不能把模块存在直接当入口可达。11条有修复的High/Critical系统包记录分别指向`libpcre2-8-0`（最高修复版本10.42-1+deb12u2）及`perl-base`（5.36.0-7+deb12u4）；其余33条High/Critical记录没有FixedVersion，仍需逐项判定。原始记录、统计与文件hash核验见仓库外`gfp-delivery-scan-summary.txt`。

本轮最终身份/文档检查`gfp-delivery-local-1793631641144257600.log`通过：实际资产与notice、前端lock版本、通知文件hash、文档引用/Python片段、3个PowerShell脚本语法及原归档差异核对。只读终审`gfp-closeout-1793631639050301700.log`通过：54轮旧演练及本轮两轮delivery目录/项目资源/应用镜像缺席；Debian容器0，保留48个旧卷、4个基础镜像及build cache；文档shell片段与Compose交互flag解析通过。未执行真实交互TTY安装。

建议顺序：**先升级/整改Go及图像/HTTP依赖→更新固定运行基础镜像及通知清单→新快照扫描和适用回归→提交边界审查/获授权形成候选**。本次审查不自动执行跨工具链/基础镜像升级；修复版本以可取得且经校验的官方版本为准，不能直接把报告字段当已存在的构建输入。

### 依赖安全整改（2026-11-03）

#### 已实施的构建输入变更

- 官方Go1.26.10 Linux归档SHA-256为`ccfe7ae822d2c2f41f4fe7c956199967a4dac22d0ee0d2b2bfdb440aab3b20c5`，每次隔离下载后校验，不替换宿主工具链。buildartifact仍严格要求clean checkout/真实revision；仅更新所需Go版本，未绕过门禁。
- CI Linux builder固定为`golang:1.26.10-bookworm@sha256:2bba1f6b063d0e09c5297fbd0a7b9664c4931afc4476a779d7c9a3062704f949`；已核对官方amd64 manifest，尚未实际运行该完整builder镜像或GitHub workflow。本轮编译使用已校验官方Go归档与Debian13现有CGO编译器。
- 模块更新由Go最小版本选择产生：net0.62/image0.45要求crypto0.58/sys0.49/text0.43及go1.26；go.mod/go.sum与隔离生成文件一致，未扩展其他依赖。34条通知license hash再次匹配，Go LICENSE/PATENTS按原始字节检查通过。
- runtime与Compose初始化/备份helper同步固定`debian:bookworm-slim@sha256:a3bba7dc7dbcc1f37c2856c51fc9a7fac96608f50cb87b1b4e4d8b8c85ae988e`；88包/63源包，更新pcre2、perl、liblzma、tzdata，实际包清单与lock一致。通过唯一loopback registry代理拉取同digest，未宣称daemon直拉通过。

官方元数据证据`gfp-security-inputs-1793633048251068600.jsonl`，模块/基础镜像准备`gfp-security-1793632898229948500.log`。旧失败记录保留；第一次go get版本冲突和直拉超时未改产品逻辑。

#### 身份与验证结果

全仓/构建归档`gfp-real-browser-1793633406836503000.tar.gz` SHA-256 `4ab848064ed4638d72ad9ed242b8edab82c96b1a94cf11a108eb77b72a2f7ed3`。随后仅校正Go许可证原始换行/空格，扫描与部署归档`1793634874113513300.tar.gz` SHA-256 `0654fa9b4b0a6457643abcd63eb0011db9f8114ad179b75662b90b1b356c662c`；逐文件确认只有`docs/legal/LICENSE-GO-1.26.10.md`不同，运行源码/依赖一致。开发二进制`1793634470450205800.linux-amd64` SHA-256 `8cae7628250bcde13dd04f65abe0b61d7f88ff190beb811c76d9dab02273b86f`，仍为test.systemd/历史HEAD元数据，非正式候选。

| 检查 | 仓库外证据编号 | 结果 |
|---|---|---|
| Go1.26.10/CGO全仓test/race/vet | real-browser-1793633429453974100 | PASS |
| 开发binary单次构建 | real-browser-1793634470450205800 | PASS；PIE/trimpath |
| 真实HTTP SQLite Chromium双窗口 | real-browser-1793635990242643400 | PASS |
| HTTP/HTTPS真实键盘四场景 | real-browser-1793635045856829800 | PASS；限定SPKI证书例外 |
| MySQL8.4 OFF/ON | real-browser-1793635141932686600 / 1793635423445450800 | 非skip PASS，同源/harness hash及cleanup receipt匹配 |
| SQLite/systemd HTTPS加密恢复 | real-browser-1793635718103169600 | PASS；同binary/负向/撤销/重启 |
| Compose应用 + Compose MySQL HTTPS恢复 | real-browser-1793635787383098600 | PASS；新版运行base |
| systemd应用 + Compose MySQL HTTPS恢复 | real-browser-1793635990242534300 | PASS |
| Compose SQLite HTTP完整恢复 | quickstart-restore-1793635892010868800 | PASS；新版应用及交付helper；控制树/镜像重取/负向门禁/重启撤销 |
| Nginx代理及Share日志脱敏 | real-browser-1793636198307045400 | PASS；同binary |
| 漏洞扫描及打包机械检查 | delivery-1793634889738523500 | 执行完成，有剩余发现；非安全全通过 |

以上文件均以`gfp-`开头、`.log`结尾。全仓已覆盖图片解析/worker底层检查，本轮未重复前端构建（前端输入/资产未变）或所有旧部署排列。MySQL证据文件前有5行Go下载提示，原始文件及hash保留；聚合检查严格识别这些提示后解析事件，确认无fail/skip，不把混合输出冒称纯JSONL。

#### 剩余安全发现与下一步

- 生产根包govulncheck1.1.4：0项symbol、0项imported、1项仅required；全仓JSON亦仅`GO-2026-5932`模块级结果。原剥离符号binary模式退出3，Trivy Go层亦余此1项（UNKNOWN、无FixedVersion）。后续导入闭包、独立pclntab和保留符号对照证据支持当前应用不适用，原因及边界见下节；原扫描记录保留。
- OS层由240条/125个CVE降为216条/101个CVE：Critical1/High32/Medium98/Low83/Unknown2，High/Critical中FixedVersion记录为0。33条高危/严重包级记录归并为9个CVE：util-linux挂载/分区解析3项、gzip LZH、libacl路径、systemd-homed、ncurses、Perl Archive-Tar、zlib minizip。扫描的affected/fix_deferred/will_not_fix保留，不能把无FixedVersion当无风险。
- 当前应用ELF NEEDED仅libc，生产internal路径不执行这些系统工具；容器非root/无capability有实际打包检查。后续逐项复核8个系统CVE在本次交付路径下不适用，libacl的root复制调用已作权限边界修复并完成定向恢复回归，详见下节；这些结论不整体豁免基础镜像。
- 新镜像打包核验license字节、ELF、非root/无系统CA/缺库和88包lock通过；扫描镜像ImageID `sha256:46b98c7f476b86b07757b2ae3f49e2b6029067aac1947b172c58336ff588c840`，已删除。当前copyright原文件/hash已取回，源代码分发履约及正式候选法律闭包继续开放。

本地绑定检查`gfp-security-local-1793636424652259500.log` PASS：417个非docs路径与新扫描快照一致，生成module文件一致、OFF/ON证据hash/同源正确。资源终审`gfp-closeout-1793636424686250000.log` PASS：67轮real-browser及所有delivery/security/quickstart独占资源缺席、容器0，保留48个历史卷/4个原基础镜像/cache；新增Debian镜像已定向删除。缺环境项不变，未提交/推送/发布。下一步优先处置剩余告警并审查候选提交边界；发布继续NO-GO。

#### 剩余告警适用性核查（2026-11-03）

范围固定为上述源码`0654fa9…`、开发binary`8cae762…`及Debian manifest `a3bba7…`的linux/amd64运行/初始化/备份helper。官方原文和实际文件采集为`gfp-delivery-1793637727737618100.*`，补充对照为`gfp-delivery-1793638226112622900.*`，均在仓库外artifacts保存，日志绑定输入与每份结果SHA-256。没有运行漏洞载荷。结论只覆盖表内明确路径，不外推到宿主系统、MySQL/Nginx镜像或其他部署。

**openpgp：证据支持当前应用不适用。** [GO-2026-5932](https://vuln.go.dev/ID/GO-2026-5932.json)针对废弃OpenPGP包的全部版本，无修复版本或具体symbol列表。生产入口及`cmd/backupartifact`的`go list -deps`均无这些包；从原剥离PIE的pclntab独立解析13,502个函数，无openpgp。govulncheck1.1.4的`internal/vulncheck/binary.go`在`len(bin.PkgSymbols)==0`时调用`allKnownVulnerableSymbols`，明确回退到go.mod粒度；未列symbol的包使用通配符。因此原报告不能证明该包已链接或可达。同归档、Go1.26.10/CGO/PIE/trimpath的保留符号对照binary经同版scanner检查：0项symbol、0项imported、1项required，`go tool nm`亦无openpgp。对照binary仅为实验，未替换已验证交付binary；未将Trivy的实现原因也归给govulncheck。未来新增OpenPGP导入、更换入口/依赖/链接方式或扫描器时重审；不添加替代OpenPGP库或全局ignore。

原33条High/Critical记录核对后确为以下9个ID。表中“限定不适用”不是包已修复；Bookworm版本及原始affected/fix_deferred/will_not_fix记录不变。

| CVE / 本次版本 | 缺陷与实际分发/调用 | 结论及重审条件 |
|---|---|---|
| [CVE-2026-53613](https://security-tracker.debian.org/tracker/CVE-2026-53613) / util-linux 2.38.1-5+deb12u3 | restricted非root mount对fstab目标祖先替换的TOCTOU。`mount/umount/findmnt`及libmount确实分发；镜像fstab仅UNCONFIGURED注释。应用无mount调用，init和backup helper不执行mount；Docker建立卷挂载属于daemon宿主行为，不是镜像内mount。 | **限定不适用**：交付路径没有授权用户fstab挂载入口；不只依赖非root判断。添加fstab用户挂载、SYS_ADMIN/privileged配置或任意运维命令入口时重审。宿主mount不在本结论内。 |
| [CVE-2026-53615](https://security-tracker.debian.org/tracker/CVE-2026-53615) / 同上 | libblkid的`parse_dos_extended()`32位扇区加法与范围检查缺陷，可伪造分区元数据；不是已证明任意代码执行。`blkid/lsblk`和libblkid确实存在，但应用/init/backup不探测磁盘镜像或块设备，受限检查容器`/dev`无块设备。 | **限定不适用**：上传文件仅作应用数据，不送入分区探测器。新增磁盘/镜像探测、设备映射或调用libblkid时重审；“库被链接”不能代替触发条件。 |
| [CVE-2026-78410](https://security-tracker.debian.org/tracker/CVE-2026-78410) / 同上 | restricted bind mount未固定fstab源路径，结合X-mount.owner/group/mode可改重定向inode属主/权限。mount/libmount存在；当前fstab无此条目，交付脚本不调用它们。 | **限定不适用**：没有fstab restricted bind入口或X-mount权限选项。增加相关条目、特权/挂载入口时重审。 |
| [CVE-2026-41992](https://security-tracker.debian.org/tracker/CVE-2026-41992) / gzip 1.12-1 | 同一GNU `gzip -d`进程先处理特制LZW再处理LZH，残留共享全局状态导致越界读。gzip/gunzip存在；应用不启动它们；backup/helper使用未压缩tar，quickstart与systemd恢复由Python tarfile读取tar流，无GNU gzip多输入解压。开发工具解压官方Go归档不是该运行入口。 | **限定不适用**：没有不可信多格式GNU gzip解压路径。新增自动解压、tar的外部gzip过滤或运维批量gzip解压时重审。 |
| [CVE-2026-54369](https://security-tracker.debian.org/tracker/CVE-2026-54369) / libacl1 2.3.1-3 | `acl_get_file/acl_set_file/acl_extended_file/acl_delete_def_file`的pathname组件可被symlink替换。`cp/install/tar`动态导入受影响函数；进一步取得实际版本原始源码及Debian patches，coreutils目录分支`copy_acl(...,-1,...,-1,...)`和gnulib默认目录ACL确用pathname。无恶意输入的动态拦截也确认root `cp -a`调用上述路径接口。原停机/私有stage边界不足以单独排除本地同UID writer。 | **已修复交付调用权限边界，基础包仍受影响**：两处复制共用`copy_tree`，以65532:65532、cap_drop ALL/no-new-privileges执行；root仅以CHOWN/FOWNER/DAC_OVERRIDE准备固定挂载根，不递归处理树。无特权复制保留owner/mode及ACL语义，不能借root ACL权限操作任意root文件。完整backup/restore/中断门禁/重启撤销回归通过。重新启用root/capability复制、增加任意特权ACL路径或更换helper时重审；未宣称一般symlink竞争或所有系统ACL漏洞都消失。 |
| [CVE-2026-16742](https://security-tracker.debian.org/tracker/CVE-2026-16742) / systemd 252.39-1~deb12u2 | 缺陷属于systemd-homed对homed管理的已登录本地用户组变更。镜像只有相关库包，未分发systemd-homed/homectl，也不运行homed服务；不是libsystemd/libudev任意调用即可触发。 | **限定不适用（缺陷组件未分发）**。引入homed或评估宿主账号管理时单独重审；systemd部署宿主不被本镜像结论覆盖。 |
| [CVE-2025-69720](https://security-tracker.debian.org/tracker/CVE-2025-69720) / ncurses 6.4-4 | 缺陷在`progs/infocmp.c:analyze_string`；`infocmp`确实分发，不能因bash只链接libtinfo就说组件缺席。应用/init/backup均无infocmp调用，不将上传内容送入terminfo分析。 | **限定不适用**：没有infocmp分析入口。新增终端数据库分析或把不可信输入交给infocmp时重审；libtinfo包记录不等于此函数可达。 |
| [CVE-2026-9538](https://security-tracker.debian.org/tracker/CVE-2026-9538) / perl-base 5.36.0-7+deb12u4 | Perl `Archive::Tar::_read_tar()`按不可信header尺寸分配内存。实际查找未发现Archive/Tar，隔离`require Archive::Tar`确认未安装；GNU tar和Python tarfile是其他实现。 | **限定不适用（缺陷组件未分发）**。增加完整Perl/Archive::Tar或Perl归档路径时重审；perl-base升级修复此前其他CVE不代表本CVE已修。 |
| [CVE-2023-45853](https://security-tracker.debian.org/tracker/CVE-2023-45853) / zlib1g 1:1.2.13.dfsg-1 | 缺陷是MiniZip `zipOpenNewFileInZip4_64`，不是zlib通用解压。Debian官方注明Bookworm src:zlib不构建contrib/minizip；镜像未发现minizip文件/库，libz动态符号无该入口。 | **限定不适用（缺陷组件未分发）**。新增minizip/pyminizip或自带受影响实现时重审；保留原CRITICAL包级记录及官方ignored理由。 |

交付调用边界：Compose init只运行固定sh/coreutils初始化。`Backup.sh`的镜像内tar为创建归档及user.* xattr；对应tar1.34源码`src/xattrs.c`的ACL归档受`acls_option > 0`控制，同参数良性动态拦截未调用受影响pathname接口。quickstart测试密码的普通文件`install`同样未调用这些pathname接口，不能外推目录或其他参数。systemd `snapshot.py`用Python tarfile/shutil并拒绝ACL，与GNU/Perl实现分开评估。宿主`cp/install/tar`的具体版本未由本镜像检查覆盖。

libacl补证：源码与Debian补丁`gfp-delivery-1793638803450000700.*`（原始归档按官方dsc的SHA-256核对，未宣称独立验证dsc签名）；root良性动态调用`1793638906386411300`；非root同操作`1793639093524858700`确认uid65532、CapEff=0、NoNewPrivs=1及复制成功。没有执行竞争替换或漏洞载荷，未宣称已演示任意提权。

修复后归档`gfp-real-browser-1793639078476461400.tar.gz` SHA-256 `d1197e4affba2343d4dfad351d890897006562cf8ea7391dda584b6c6079f370`：相对扫描归档，非docs路径仅`deploy/scripts/Quickstart-Snapshot.sh`变化，应用Go/依赖/资产未变，复用原`8cae762…`binary。完整quickstart定向回归`gfp-quickstart-restore-1793639122353381600.log`通过：age备份、控制树重建、镜像digest重取、密文/缺成员/manifest拒绝、三处SIGTERM持久门禁、invalid-admin、Blob/Derivative hash、多账号与Token/Share/Publication撤销及两次重启。开发应用镜像`sha256:435ae1329be109cfd33d3178bed69b20be0d6c0f5086e6d97f282bee9d039219`已删除；fixture两处密码拷贝仍用旧Debian，不混作交付helper。复跑由部署脚本变更触发，未重复无关全仓测试。

结果为3项系统缺陷组件未分发、5项当前调用条件不成立、1项交付权限边界修复；原216条/101个CVE及其余严重性记录均保留，不把此次9项核查当成全部OS漏洞已处理。仓库外`tools/check_applicability.py`可复核结果hash、同源/同digest、33条记录归并、导入/符号对照、受限复制与完整恢复证据；它是证据一致性检查，不是漏洞载荷或所有分支安全证明。全部本轮容器/卷/网络/registry/应用镜像/隔离目录已定向清理；暂供定向回归的新base亦经`gfp-security-base-cleanup-1793639218046860700.log`确认删除，旧base保留。完整builder/CI、正式目标当前候选和既有缺环境项状态不变，发布继续NO-GO。

### 2026-12-13 前端与首次安装回归

开发源码 `gfp-real-browser-1797094424647410100.tar.gz`，SHA-256 `a1e92b8edb9ac249fb47dc9bd4cce2cc04fdff11b0ce77ccca1d3bd1fc08b462`。固定 Node/npm 下 45 项测试、类型检查和构建通过，JS/CSS 与通知匹配。下列编号对应仓库外 `artifacts/gfp-real-browser-编号.log`，均为 Debian 13.6 开发验证，清理通过。

- `1797094432583235400` mock Chromium：复制失败保留按钮含义、重试 Markdown 内容、撤销成功后刷新 503 及手动重读；原失败 `1797094299031231900` 暴露固定日期过期和刷新错误被覆盖，保留严格响应校验。
- `1797094550290974000` SQLite 真实服务 HTTP/HTTPS 双尺寸键盘；`1797094748352342200` 真实 HTTP 双尺寸交互。异常注入仅属 mock 场景。
- `1797095025607261000` SQLite/systemd 直接 HTTPS：非 root 服务账号通过伪终端安装，输入密码及确认时关闭回显，离线 doctor、上传重启、加密备份恢复、失败门禁和重启后撤销通过。使用独占路径和开发构建，非独立 clean-host。Compose MySQL 交互安装后续已实测，见 `1797096821687851200`。

本次没有重跑双库全套、升级和扫描。11 月的对应证据仅绑定当时快照。SQLite Compose quickstart 的备份恢复仍为 test-only，不可作为正式运维入口。

### 2026-12-13 固定目录四组合回归

固定目录 [SQLite Compose](../deploy/systemd/SQLITE-COMPOSE.md) 与 MySQL 共享应用定义及持久门禁。历史 quickstart 保持 test-only。交付镜像默认工作目录下 SQLite 首次迁移失败（`1797096662552625900`），改为与 systemd 一致的宿主数据挂载目录后成功。SQLite 快照仅读写已有库，checkpoint 后跑离线 doctor。恢复密码示例的无回显、二次确认、权限和拒绝覆盖：`1797096455662660500`。

Debian 13.6 开发归档 `1797096719120215400` SHA-256 `29b3e2c0ebd85a9d7089814795478ad674f882f96a1de8cd47f6c08202ac47cf`，Go 1.26.10 开发构建 `1797096728844001200` SHA-256 `b23274cd9656ec8f98b57289098d09252e83ccba8f1f4f3b64707d75cf8c82bf`。以下均是 `artifacts/gfp-real-browser-编号.log`，使用同一二进制、实际 age/age-keygen 1.2.1、直接 HTTPS。应用容器分别打包，Dockerfile 首行用逐层校验的相同 Debian manifest 本地独占引用。不是单一候选镜像。

| 应用 / 数据库 | 编号 | 结果 |
|---|---|---|
| Compose / SQLite | 1797096799219468600 | PASS，交互安装、缺库拒绝且未创建空库 |
| Compose / Compose MySQL 8.4 | 1797096821687851200 | PASS，交互安装、重建数据库容器 |
| systemd / SQLite | 1797096885840607000 | PASS，交互安装、缺库拒绝且未创建空库 |
| systemd / Compose MySQL 8.4 | 1797096897772053200 | PASS，密码文件安装、重建数据库容器 |

包括上传重启、完整性核对、加密失败重试、恢复失败阻断、多账号与旧链接撤销及重启保持。MySQL 保留独立原卷及账号，仅恢复空应用 schema。清理复核 `1797096974428497100`。后续前端变动不在该二进制内。

### 2026-12-13 Share 展示及复制回归

开发源码 `1797097114248174500` SHA-256 `aa8b843c28b1ce9eaf8454a2343395d382f19d8572eca2007277e7a2bbf7f439`。Share 详情补最大次数及资源类型；剪贴板回退在模态内选择并恢复原焦点，失败可手动复制。前端 45 项、类型检查、构建、通知哈希匹配。mock Chromium `1797097129144740600`、真实 SQLite HTTP 两尺寸 `1797097129116460400`、HTTP/HTTPS 双尺寸键盘 `1797097129165332300` 通过。键盘断言真实 copy 事件选区等于页面展示的地址，拦截默认写入，不证明系统剪贴板内容。此前失败 `1797096843888233900` 使用合成 URL，后续失败诊断仅记录状态行。

### 2026-12-13 HTTP 与代理回归

上节 `aa8b84…` 源码构建 `1797097281698893900`，开发二进制 SHA-256 `cc680104a7aa33d53b457fad9d514274be5a1a7d7b5fd4f00c1f33d009078d86`。在 Debian 13.6 用 age 1.2.1 完成安装、上传重启、加密备份、恢复失败门禁和重启撤销。对应 `artifacts/gfp-real-browser-编号.log`：

| 应用 | HTTP + SQLite | HTTP + Compose MySQL 8.4 |
|---|---|---|
| Compose | 1797097376735727200 | 1797097440327415000 |
| systemd | 1797097546723218600 | 1797097496654640500 |

Nginx HTTPS → 回环 systemd + SQLite `1797097558762423900` 另验证转发头替换、回环客户端地址和 Share 日志脱敏。清理复核 `1797097653221025200`。MySQL Compose 首次调度 `1797097403696073900` 在端口预检失败，调整测试监听预检后重跑。所用开发二进制与较早的四组直接 HTTPS 验证不同。

`1797097554756221700` 相对 `aa8b84…` 仅变更文档和键盘测试；`1797097564968948000` 真实 Chromium 双尺寸确认安装、登录及登录后的明文风险提示仅在 HTTP 显示。MySQL 手册 8 段 shell 语法及模拟导入失败保留初始化脚本、成功后移除：`1797097520575857500`。

MySQL systemd 门禁补测：归档 `1797097765402456500` SHA-256 `dfb9f8724e592b952e0c3fbf1f57b9b2c581de05dce098f41bb7cbaffe876cfa`，应用输入未变，复用 `cc6801…`。直接 HTTPS `1797097776301628600`、HTTP `1797097863685770300` 均确认实际服务账号无法遍历状态目录时启动失败。前者恢复新清单，后者恢复模拟旧 unit 的清单并保留已安装的新 unit。升级须先按 [MySQL 手册](../deploy/systemd/MYSQL.md) 更新 unit 并重新加载。

备份前离线检查已覆盖双库。开发归档 `1797098776279938100` SHA-256 `fddb19d5980df433b6746db1fc793894d8edc47dd7617452c30cb0435706802b`，复用 `cc6801…`。空 MySQL schema `1797098825668589300` 未生成备份、未创建表且保留重试标记；正常 MySQL 8.4 实例 Compose `1797098866418517600`、systemd `1797098940419495500` 均通过 HTTPS 备份恢复及重启撤销。

恢复密码文件预检：归档 `1797099142091200800` SHA-256 `8fb5f27a30213b0668981c13687d922a5f618b48aa7603d7f09cfe4df1c283f5`，开发二进制 `cc6801…`。SQLite Compose `1797099152835554900`、MySQL systemd `1797099179725490600` 在文件缺失或权限 0600 时均提前退出，未创建密码文件、安装目录或恢复标记，修正后完成恢复和重启。清理复核 `1797099266016772800`。

### 2026-12-13 恢复后重新发布与图片直链

Debian 13.6 开发归档 `1797130196797891600`，构建 `1797132797223099500`，以下各组使用同一 Linux/CGO 二进制，SHA-256 `f3fd7de39a6e9c32ba4d43db443dc5913414b15fd366483cab35085ebd11bcd5`。日志见 `artifacts/gfp-real-browser-编号.log`。

| 应用与数据库 | HTTP | HTTPS |
|---|---|---|
| systemd + SQLite | 1797133287506813100 | 1797133109747639100 |
| Compose + SQLite | 1797133303254414000 | 1797133238366893700 |
| systemd + Compose MySQL 8.4 | 1797133325346759600 | 1797133185589646200 |
| Compose + MySQL 8.4 | 1797133380545816100 | 1797133122222555600 |

另有 Nginx 回环 HTTPS → systemd + SQLite `1797133260929996300`。九组均通过普通用户 scoped Token 图片上传 `publish=true`、含空格文件名直链的协议与编码、匿名原图比对。age 加密恢复后，旧 Token 和旧直链失效；管理员重新发布原文件获得新 ID，搜索仅返回新记录，详情链接与正文正确。应用重启后重复验证。清理复核 `1797133464457530100`。客户端使用 Python HTTP 库，未测真实 PicGo、Typora、curl 或独立 clean-host。

## P10：候选验收

2026-12-13 开发预检：Debian 13.6 linux/amd64、CGO、Go 1.26.10，归档 `1797097554756221700` SHA-256 `0929ae690c94035328ce4d3cb95fd849201606f38a9c6ec11fd05fa331973d12`。模块校验、`go test ./...`、`go test -race ./...` 和 `go vet ./...` 通过，日志 `gfp-real-browser-1797097677902733800.log`。默认测试命令不能证明带标签的集成测试或全部必测项无跳过。

同一 `0929ae…` 归档的 Oracle MySQL 8.4 集成验证：`partial_revokes=OFF` 为 `1797098776308821100`，`ON` 为 `1797099043981582500`。两次 `TestOracleMySQL84M1` 均执行通过，各 19 条 JSON 事件无 fail/skip。核对清单、证据哈希与清理回执，两次规范化源码 SHA-256 均为 `5c7c6024a65ff9d9357fc17de7380d3f1826b869fb0ef3b99a9b951723dfc8e1`，镜像 digest 相同。首次 `1797098671684003300` 因依赖下载代理连接失败，改用已校验模块缓存离线执行。独立清理复核 `1797099333742564100`。

公开资源恢复回归：归档 `1797129343203799000` 的 MySQL 8.4 OFF `1797129352580802700`、ON `1797129768008410400` 均通过，包含恢复后发布、下载解析与再次回收失效，各 19 事件无 fail/skip，证据与清理回执哈希匹配。后续归档 `1797130196797891600` 仅变更开发计划及浏览器测试，真实 SQLite HTTP Chromium `1797130206602735200` 双尺寸通过匿名文件名与标签组合搜索、详情链接、正文及取消公开后全部失效。

修复后全仓复验：归档 `1797129920308915200`，日志 `1797129928600229300`，Go 1.26.10 Linux/CGO 模块校验、`go test ./...`、`go test -race ./...`、`go vet ./...` 及清理通过。此前 `1797128890365241800` 的 `authn` 包 race 累计超时；复验保留默认超时，耗时 544.336 秒。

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

当前工作树基于 `8d322ca`，下方 P0–P9 是历史拆分参考。建议按依赖顺序复核本轮实际改动：

1. 恢复时账号处理、内容与审计重绑、离线命令及 SQLite/MySQL proof（保留冻结迁移）。
2. systemd 固定目录、MySQL Compose、snapshot 工具和安装手册；单列历史 Compose 控制器及 quickstart 隔离演练，明确 test-only。
3. 后台清理和真实浏览器测试；图片链接与 Share 状态修复连同 Vue 测试、构建结果及对应通知哈希一起交付。
4. 工具链和依赖、CI、固定镜像及运行包清单、许可证与通知同步；按内容拆分与前述共用的文件，最后更新证据索引。各批重新验证可构建性，获授权提交后才从干净 checkout 创建候选。

历史拆分参考：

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
