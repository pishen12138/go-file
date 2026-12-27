# Go File Platform

在自己的 Linux 服务器上保存文件、分享文件夹、托管图片和发布公开资源。一个应用实例使用本地磁盘，数据库可选 SQLite 或 Oracle MySQL 8.4。

**[安装教程](docs/deployment.md) · [Docker 安装](docs/docker.md) · [第一次使用](docs/usage.md) · [全部文档](docs/README.md)**

> [!WARNING]
> 目前是开发预览，仅供隔离环境使用测试数据。尚未完成正式发行验收，请勿暴露到公网或存放重要资料。HTTP 示例监听所有 IPv4 网卡，密码和文件以明文传输。

## Docker 快速启动（Linux amd64）

新建 SQLite 实例前，确认端口 3000、容器名和卷名未被占用。已有 RC1 实例请继续使用原部署布局。

```bash
docker run -d --name go-file --restart unless-stopped --stop-timeout 40 -p 3000:3000 -v go-file-data:/data ghcr.io/pishen12138/go-file-platform:v1.0.0-rc.2 quick-http /data
```

在服务器上读取一次性令牌：

```bash
docker exec go-file cat /data/secrets/setup.key
```

打开 `http://服务器内网IP:3000/`，填写管理员用户名、密码和令牌。初始化完成后令牌自动失效。保留 `go-file-data` 卷，重建容器时继续挂载它。

[简易安装、备份与恢复](docs/quick.md) · [下载 RC2 离线包](https://github.com/pishen12138/go-file/releases/tag/v1.0.0-rc.2)

## 可以做什么

- 在浏览器里管理文件夹、批量移动文件、查看上传进度，从回收站恢复误删文件。
- 用可撤销的私密链接分享文件或文件夹。拿到链接的人就能访问，请妥善保管。
- 将选定资源发布到可搜索的公开目录，复制图片直链、Markdown、HTML 或 BBCode。
- 管理用户、用户组、存储配额及流量，查看近 7 天或 30 天的公开浏览与下载排行。

## 其他安装方式

| 已有条件 | 推荐路线 |
|---|---|
| 一台 Linux 测试机 | [systemd + SQLite](docs/deployment.md)，可从源码构建或使用已取得的预编译包 |
| 已有 Docker Compose | [从 GHCR 拉取或导入离线镜像](docs/docker.md) |
| 需要 MySQL | [Oracle MySQL 8.4 容器部署](deploy/systemd/MYSQL.md) |

固定目录部署请按 [Docker 教程](docs/docker.md) 准备配置、密钥和数据目录。环境要求见[支持范围](docs/support-matrix.md)。

## 参与项目

[开发与贡献](CONTRIBUTING.md) · [报告安全问题](SECURITY.md) · [上游归属](UPSTREAM.md) · [MIT 许可证](LICENSE) · [第三方许可](docs/legal/THIRD_PARTY_NOTICES.md)
