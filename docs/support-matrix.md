# V1 支持矩阵

## 文档效力和状态

本文从属于 `docs/product-requirements.md`，定义 V1 的目标平台范围和当前测试状态。只有实际具备测试环境并运行当前候选验证的组合才标记为“已测试”。没有测试环境或没有运行当前候选的组合统一标记为“未测试”，不据此推断兼容或不兼容。Windows 不纳入 V1 运行兼容性测试。当前生产、公网和正式发布继续为 `NO-GO`。

2026-11-02交付审查：既有功能开发证据保留；当前Go工具链/模块及固定Debian运行镜像扫描发现漏洞，安全检查未通过。具体整改项与证据见[开发计划](development-plan.md#交付收口清单2026-11-02)，下表已测试场景不代表安全或正式候选验收通过。

2026-11-03整改：Go1.26.10/更新模块及10-27版固定Debian镜像的新开发快照通过test/race/vet、MySQL OFF/ON、真实浏览器与HTTP/HTTPS键盘、SQLite/systemd及Compose/systemd应用+MySQL HTTPS恢复、Compose SQLite HTTP恢复和Nginx检查。生产根包可达漏洞0；binary余openpgp模块告警，OS余216条/101个CVE，仍未安全全通过。身份、范围和剩余处置见[开发计划](development-plan.md#依赖安全整改2026-11-03)，不改变正式目标/候选未测试状态。

2026-11-03适用性补证：同源码保留符号对照与原binary独立pclntab/导入闭包支持openpgp在当前应用不适用，原剥离binary告警保留。9个系统高危/严重CVE中3项缺陷组件未分发、5项当前调用条件不成立；libacl实际root目录复制调用已确认，backup/restore两处改为服务UID且清空capabilities，修复后完整quickstart加密恢复/负向门禁/两次重启撤销通过（1793639122353381600）。基础libacl包仍受影响，原扫描记录保留；逐项依据及重审条件见开发计划“剩余告警适用性核查”。不覆盖宿主或其他镜像，不代表全部OS漏洞已处理，NO-GO不变。

2026-12-13：Debian 13.6 上固定目录 Compose/systemd × SQLite/Compose MySQL 8.4 四种组合通过直接 HTTPS、真实 age CLI 备份恢复和重启撤销开发验证。另有 Compose 双库交互安装与 SQLite 缺库拒绝。见[开发证据](development-plan.md#2026-12-13-固定目录四组合回归)。同宿主、同开发二进制，镜像分别构建；独立 clean-host 及正式目标状态不变。

同日另一个开发构建完成[四组合 HTTP 与同机 Nginx HTTPS 回归](development-plan.md#2026-12-13-http-与代理回归)，覆盖加密恢复和重启撤销。浏览器明文提示通过双协议双尺寸检查。代理客户端为回环地址，外部网络未测。

修复公开读取后的[首轮验证](development-plan.md#2026-12-13-恢复后重新发布与图片直链)及后续[单人维护版部署回归](development-plan.md#单人维护版部署回归)均覆盖四组合双协议与 Nginx。后者使用包含分享重试、上传复查与审计查询优化的开发二进制，验证 scoped Token 图片直链、加密恢复后重新发布和旧链接持续失效。

最新[交付复验](development-plan.md#交付复验2026-12-13)：Go 1.26.12 开发版通过全仓 test/race/vet、MySQL 8.4 双模式及 SQLite 浏览器、键盘验证。govulncheck 和 Trivy Go 层均无发现。[应用镜像更新 19 个 Debian 包](development-plan.md#debian-应用镜像更新结果)后，Compose 双库双协议恢复复验通过。系统包剩余 116 个 CVE，其中 6 个高危或严重；正式发布仍为 `NO-GO`。

同一 Go 1.26.12 开发二进制也通过 Debian 13.6 上[四组合双协议及 Nginx 回环 HTTPS](development-plan.md#单人维护版部署回归)共九组恢复和重启撤销验证。

已比较 [Debian 13 slim 与 Distroless](development-plan.md#运行镜像选型与剩余风险2026-12-13) 的基础镜像扫描和启动依赖。当前保留已更新的 Debian 12 应用镜像；两种替代镜像未做完整部署验收。

## 支持级别

| 级别 | 含义 |
|---|---|
| 目标范围 | 产品计划中的能力；未测试时不代表兼容 |
| 已测试 | 当前候选已在明确测试环境中运行过对应验证 |
| 未测试 | 没有环境或当前候选尚未运行；不判断兼容性 |
| 不纳入范围 | 明确不做该平台/能力的兼容性验证 |
| 延期 | 可能在后续版本设计，V1 不提供 |

## 宿主系统

| 平台 | 架构 | 目标范围 | 当前状态 |
|---|---|---|---|
| Ubuntu 24.04 LTS | `amd64` | 目标范围 | 未测试 |
| Debian 12 | `amd64` | 目标范围 | 未测试 |
| Debian 13 | `amd64` | 开发验证环境 | 已测试 |
| 其他 Ubuntu/Debian 版本 | 任意 | 目标范围外 | 未测试 |
| 其他 Linux 发行版 | 任意 | 目标范围外 | 未测试 |
| Windows/macOS 宿主 | 任意 | 不纳入范围 | 不做兼容性测试 |
| `arm64`、`386` 等 | 任意 | 目标范围外 | 未测试 |

Windows 仅可作为源码编辑和不依赖目标运行环境的辅助工具，不执行 Windows 运行、部署或兼容性测试，也不以 Windows 结果推断其他系统行为。

## 数据库

| 数据库 | 目标范围 | 当前状态 | 说明 |
|---|---|---|---|
| SQLite | 目标范围 | 已测试（Debian 13） | 单实例、本地持久卷或 systemd 数据目录 |
| Oracle MySQL 8.4 LTS | 目标范围 | 已测试（Debian 13） | InnoDB、`utf8mb4`、UTC、strict mode |
| MariaDB | 目标范围外 | 未测试 | 不作兼容性判断 |
| Percona Server | 目标范围外 | 未测试 | 不作兼容性判断 |
| TiDB/Aurora MySQL 等 | 目标范围外 | 未测试 | 不作兼容性判断 |

SQLite 和 MySQL 8.4 必须具有相同产品语义。不能把 SQLite 仅标为测试数据库。

## 文件存储

| 后端 | 目标范围 | 当前状态 |
|---|---|---|
| 本地磁盘或本地挂载块存储 | 目标范围 | 已测试（Debian 13 开发验证） |
| NFS/SMB 共享目录 | 目标范围外 | 未测试 |
| S3 兼容对象存储 | 延期 |
| 多存储策略 | 延期 |

## 部署方法

| 方法 | 目标范围 | 当前状态 | 数据库 |
|---|---|---|---|
| Docker Compose | 目标范围 | 未测试当前候选；Ubuntu 24.04 仅运行旧 quickstart | SQLite、MySQL 8.4 |
| 原生二进制 + systemd | 目标范围 | 未测试当前候选 | SQLite、MySQL 8.4 |
| Kubernetes | 延期 | 未测试 | 无 |
| 多应用副本 | 目标范围外 | 未测试 | V1 固定单实例 |

Compose 和 systemd 同等支持，文档、升级、备份和恢复不能只覆盖其中一种。

2026-10-18开发补证：Debian13 systemd + SQLite + Direct HTTP已完成隔离初始化、登录上传、服务重启后hash一致下载及正常停止；使用专用账号、StateDirectory和精确Host allowlist。仅工作树开发证据（`gfp-real-browser-1792258357301021600.log`），不改变上表正式候选状态；原生升级、备份恢复、host reboot、跨机LAN及HTTPS/MySQL尚未验证。

2026-10-23更新（上段为历史）：systemd + SQLite HTTPS恢复最终`gfp-real-browser-1792688352605092700.log`、Compose应用 + MySQL `1792687385331547400`、systemd应用 + Compose MySQL `1792687756436259900`已通过隔离生命周期、age加密/manifest/负向门禁、完整多账号/链接撤销及重启、定向清理。MySQL固定8.4/TLS/partial_revokes=ON，保留独立数据库卷与服务账号，清空应用schema后导入并重建容器绑定恢复控制路径；不是原生mysqld或独立clean-host。同schema升级/执行文件退出77失败回退`1792684327110423100`通过，不证明schema降级。正式目标/同候选/host reboot状态不变，操作限制见`deploy/systemd/MYSQL.md`。

门禁权限修复后最终MySQL重跑：Compose `1792689194316398000`、systemd `1792689408263661400`均通过不可遍历state目录拒绝、全套恢复及清理；此前记录保留，不拼作同一正式候选。

## Transport

| 模式 | 目标范围 | 当前状态 | 说明 |
|---|---|---|---|
| Direct HTTP | 目标范围 | 未测试当前候选；Ubuntu 24.04 仅运行旧 quickstart | 完整功能，明确明文风险 |
| Direct HTTPS | 目标范围 | 未测试当前候选 | 应用终止 TLS |
| Trusted reverse proxy HTTPS | 目标范围 | 未测试 | Nginx 或 Caddy 至少一个场景 |
| 同时 Direct HTTP + HTTPS | 目标范围外 | 未测试 | 可保留迁移用途，不扩展核心笛卡尔积 |

HTTP 不需要密码学风险批准体系，但安装时必须显式选择并显示风险。

2026-10-18补证：Debian13 systemd + SQLite Direct HTTPS隔离开发生命周期、测试证书信任/拒绝、Secure Cookie及Origin负向检查通过（`gfp-real-browser-1792289876258306900.log`）。客户端为Python，不代替HTTPS真实浏览器或正式候选验收。Nginx/Caddy未安装，本轮代理场景未测试。

2026-10-23更新：Nginx固定digest容器代理`gfp-real-browser-1792684129456975600.log`已验证伪造Forwarded/X-Real-IP/X-Forwarded-Host清除、XFF覆盖为真实回环client、XFP/精确Host、HTTP backend仅loopback、真实应用恢复与Share日志脱敏。没有修改宿主信任库或安装宿主Nginx；Caddy、外部client与HTTPS真实浏览器未测试，不改变正式候选表状态。

2026-11-01补证：Debian13真实Chromium在HTTP/HTTPS各1280×900/390×844窗口验证认证、Share历史分页和创建忙态键盘路径，HTTPS secure context及Secure/HttpOnly Session通过，`gfp-real-browser-1793465183067111800.log`及清理PASS。证书例外限定本次SPKI，不修改系统信任；此路径不包括HTTPS图片上传/代理浏览器或完整正式候选。运行中真实HTTP Runtime图片原件/thumbnail后台永久清理、配额及审计另由`1793464559808869100`通过。

2026-11-01统一快照：源码SHA-256 `9eb65adbe924570917b4d2bc04bbbe5ddca79b49dfeac884b24f485a8c78cfbd`、开发二进制SHA-256 `82ac085da0de9a420cb3561117b94dc1794276ab681765eab833287ef24080d3`绑定Debian13回归。全仓test/race/vet、MySQL OFF/ON、真实/模拟API浏览器、HTTP/HTTPS键盘和worker通过；同binary的SQLite/systemd HTTP/HTTPS、Compose SQLite HTTP、Compose/systemd应用 + Compose MySQL HTTPS恢复、Nginx和同schema升级/回退通过，详见`development-plan.md`统一快照表。MySQL proof使用同固定digest缓存引用，验证RepoDigests/image ID，不冒称canonical拉取；恢复仍保留原数据库卷/账号。不是正式release artifact或clean-host，正式目标矩阵仍未测试。

## 图片格式

| 格式 | 原图存储 | 安全预览/图床 inline |
|---|---|---|
| JPEG | 是 | 是 |
| PNG | 是 | 是 |
| GIF | 是 | 是 |
| 静态 WebP | 是 | 是 |
| 动画 WebP | 可作为普通附件 | 否 |
| SVG | 可作为普通附件 | 否 |
| HTML/JavaScript/XML | 可作为普通附件 | 否 |
| PDF/Office | 可作为普通附件 | 延期 |
| 视频/音频 | 可作为普通附件 | 延期 |

## 下载协议

| 能力 | V1 级别 |
|---|---|
| 完整 `GET` 下载 | V1 必须支持 |
| 私密 Share 无登录直接下载 | V1 必须支持 |
| 直接下载 `HEAD` 元数据 | V1 必须支持 |
| HTTP Range/断点续传 | 不支持 |
| 多线程分片下载 | 不支持 |
| 文件夹 ZIP 下载 | 延期 |

PicGo、Typora 和 curl 的真实客户端上传验收可跳过，不是 V1 发布必过项；V1 的网页图片上传及 scoped API Token 图片上传合同仍须验证。已运行的客户端证据按实际记录，未运行的不标为“已测试”。

## 正式验收矩阵

目标矩阵由以下维度组成，只有具备相应测试环境时才执行：

```text
2 OS x 2 deployment methods x 2 databases x 2 direct transports = 16 scenarios
```

| OS | 部署 | 数据库 | Transport | 当前状态 |
|---|---|---|---|---|
| Ubuntu 24.04 | Compose/systemd | SQLite/MySQL 8.4 | HTTP/Direct HTTPS | 未测试 |
| Debian 12 | Compose/systemd | SQLite/MySQL 8.4 | HTTP/Direct HTTPS | 未测试 |
| Debian 13 | 当前测试方式 | SQLite/MySQL 8.4 | 当前已运行的 proof | 已测试 |

另增加至少一个 trusted reverse proxy HTTPS 场景。代理场景不必对 16 个组合全部重复，但必须验证转发头替换、loopback backend、真实客户端地址和 Share 路径日志脱敏。

每个核心场景至少验证：

- fresh install 和管理员创建。
- 登录和普通用户创建。
- 上传、重启和完整性下载。
- 公开发布、匿名公开访问和取消公开。
- Share 详情、直接下载、到期和撤销。
- 备份和 clean-host 恢复。
- graceful shutdown 和 readiness。

发布候选中的目标场景只有在提供对应测试环境后才进入执行清单。环境不可用或场景未运行只记录为“未测试”，不能推断为成功、兼容或不兼容；Windows 不进入执行清单。
