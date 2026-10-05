# V1 支持矩阵

## 文档效力和状态

本文从属于 `docs/product-requirements.md`，定义 V1 的目标平台范围和当前测试状态。只有实际具备测试环境并运行当前候选验证的组合才标记为“已测试”。没有测试环境或没有运行当前候选的组合统一标记为“未测试”，不据此推断兼容或不兼容。Windows 不纳入 V1 运行兼容性测试。当前生产、公网和正式发布继续为 `NO-GO`。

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

## Transport

| 模式 | 目标范围 | 当前状态 | 说明 |
|---|---|---|---|
| Direct HTTP | 目标范围 | 未测试当前候选；Ubuntu 24.04 仅运行旧 quickstart | 完整功能，明确明文风险 |
| Direct HTTPS | 目标范围 | 未测试当前候选 | 应用终止 TLS |
| Trusted reverse proxy HTTPS | 目标范围 | 未测试 | Nginx 或 Caddy 至少一个场景 |
| 同时 Direct HTTP + HTTPS | 目标范围外 | 未测试 | 可保留迁移用途，不扩展核心笛卡尔积 |

HTTP 不需要密码学风险批准体系，但安装时必须显式选择并显示风险。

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
