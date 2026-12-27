# Go File Platform

在自己的 Linux 服务器上保存文件、分享文件夹、托管图片和发布公开资源。一个应用实例使用本地磁盘，数据库可选 SQLite 或 Oracle MySQL 8.4。

**[安装教程](docs/deployment.md) · [Docker 安装](docs/docker.md) · [第一次使用](docs/usage.md) · [全部文档](docs/README.md)**

> [!WARNING]
> 目前是开发预览，仅供隔离环境使用测试数据。尚未完成正式发行验收，请勿暴露到公网或存放重要资料。HTTP 示例监听所有 IPv4 网卡，密码和文件以明文传输。

## 可以做什么

- 在浏览器里管理文件夹、批量移动文件、查看上传进度，从回收站恢复误删文件。
- 用可撤销的私密链接分享文件或文件夹。拿到链接的人就能访问，请妥善保管。
- 将选定资源发布到可搜索的公开目录，复制图片直链、Markdown、HTML 或 BBCode。
- 管理用户、用户组、存储配额及流量，查看近 7 天或 30 天的公开浏览与下载排行。

## 怎么安装

新建 SQLite 测试实例可试用[简易启动](docs/quick.md)：一条命令启动服务，读取一次性令牌后在网页创建管理员。需要包含 `quick-http` 的新构建，已发行的 `v1.0.0-rc.1` 仍使用下表中的安装步骤。

| 已有条件 | 推荐路线 |
|---|---|
| 一台 Linux 测试机 | [systemd + SQLite](docs/deployment.md)，可从源码构建或使用已取得的预编译包 |
| 已有 Docker Compose | [从 GHCR 拉取或导入离线镜像](docs/docker.md) |
| 需要 MySQL | [Oracle MySQL 8.4 容器部署](deploy/systemd/MYSQL.md) |

Linux amd64 候选镜像已在 [GHCR](https://github.com/users/pishen12138/packages/container/package/go-file-platform) 公开，无需登录即可拉取：

```bash
docker pull ghcr.io/pishen12138/go-file-platform:v1.0.0-rc.1
```

启动前请按 [Docker 教程](docs/docker.md) 准备配置、密钥和数据目录。安装后用同一局域网的设备访问 `http://服务器内网IP:3000/`。环境要求见[支持范围](docs/support-matrix.md)。

## 参与项目

[开发与贡献](CONTRIBUTING.md) · [报告安全问题](SECURITY.md) · [上游归属](UPSTREAM.md) · [MIT 许可证](LICENSE) · [第三方许可](docs/legal/THIRD_PARTY_NOTICES.md)
