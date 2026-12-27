# 支持范围与已知限制

当前仅供隔离试用。下列结果针对 Linux x86_64 单机、单实例和本地磁盘，不代表可以用于公网或生产数据。

| 项目 | 范围 |
|---|---|
| Linux | 在 Debian 13 上做过开发验证。预编译程序依赖 glibc；Debian 12、Ubuntu 24.04 和其他系统尚未完成同版验收 |
| Docker | Linux amd64、Docker Engine 和 Compose 插件，本机 Docker socket、宿主网络。未验证 Docker Desktop、ARM 或多节点 |
| SQLite | 适合首次试用，账号、文件信息和上传内容都保存在宿主机，备份时须同时保留配置与密钥 |
| MySQL | 仅支持由配套 Compose 模板管理的 Oracle MySQL 8.4。应用可用 systemd 或 Compose；数据库卷需单独保留 |
| 网络 | 开发验证覆盖 HTTP、直接 HTTPS 和同机 Nginx 反向代理。HTTP 仅用于可信隔离网络，限制防火墙来源 |
| 浏览器 | Chromium 已做桌面与移动尺寸开发测试，实体手机、读屏及其他浏览器仍需验证 |
| 图片 | JPEG、PNG、GIF、静态 WebP，最大 32 MiB，同时受实例与账户限制 |

正式发行仍需在同一候选上核验完整测试、双库、浏览器、独立新机恢复、主机重启、镜像漏洞和再分发许可。已有开发测试不能替代这些检查。
