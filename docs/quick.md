# 简易启动：一个数据目录，网页创建管理员

适合 Linux amd64 单机、SQLite 和可信隔离局域网。**从 `v1.0.0-rc.2` 开始支持**。已有 RC1 实例继续使用原启动命令，不要将旧数据卷挂入新布局。

`quick-http` 显式选择明文 HTTP，默认监听 `0.0.0.0:3000`，密码、令牌和文件均未加密。限制防火墙来源，不要映射到公网。需要 HTTPS、反向代理或 MySQL 时使用[固定目录部署](deployment.md)。

## 1. 选一种方式启动

### Docker

先确认容器名 `go-file`、卷名 `go-file-data` 和端口 3000 未被占用。使用 Docker 命名卷可免去手动配置 UID 和目录权限。在线安装直接执行下方命令。离线安装先按[离线镜像说明](docker.md#2-选择一种方式获取镜像)校验和导入，然后将本页镜像名换成 `go-file-platform:v1.0.0-rc.2`。

```bash
docker run -d --name go-file --restart unless-stopped --stop-timeout 40 -p 3000:3000 -v go-file-data:/data ghcr.io/pishen12138/go-file-platform:v1.0.0-rc.2 quick-http /data
```

首次创建管理员时在服务器终端查看一次性令牌：

```bash
docker exec go-file cat /data/secrets/setup.key
```

### Docker Compose

在仓库根目录运行，使用[简易模板](../deploy/compose.simple.yml)。以后操作同一实例时保持项目名和卷名不变。Compose 默认创建 `go-file_data`，与上面单命令示例的 `go-file-data` 是两个卷，切勿交替使用。

```bash
export APP_IMAGE=ghcr.io/pishen12138/go-file-platform:v1.0.0-rc.2
docker compose -p go-file -f deploy/compose.simple.yml up -d
docker compose -p go-file -f deploy/compose.simple.yml exec app cat /data/secrets/setup.key
```

### NAS、宝塔和 1Panel

若面板支持 Docker Compose 项目，在容器管理中导入上面的简易模板，设置项目名 `go-file` 和上面的项目环境变量 `APP_IMAGE`。先确认主机 CPU 架构与镜像匹配。仅支持单容器表单时按下表填写。

| 字段 | 值 |
|---|---|
| 镜像、容器名 | `ghcr.io/pishen12138/go-file-platform:v1.0.0-rc.2`、`go-file` |
| 启动命令（保留镜像入口） | `quick-http /data` |
| 端口 | 主机 TCP 3000 → 容器 TCP 3000 |
| 持久化 | 新命名卷 `go-file-data` → `/data`，读写 |
| 重启策略、停止超时 | `unless-stopped`、40 秒 |

保留镜像默认用户，不启用特权模式。启动后在应用容器终端执行 `cat /data/secrets/setup.key`。如果面板只能挂载宿主目录、强制以 root 运行或无法保留镜像入口，建议使用上面的 Docker 命令。各面板版本的字段名称可能不同，尚未实机验证。

### Linux 程序

使用普通账号在自己的私有工作目录运行[校验并解压的预编译程序](deployment.md#使用预编译包)。以下假定程序名为 `gfp`。默认使用当前目录下的 `data`，也可以执行 `./gfp quick-http /绝对路径` 指定目录。

```bash
./gfp quick-http
```

在第二个终端进入同一目录，执行 `cat data/secrets/setup.key`。关闭第一个终端会停止前台服务。

## 2. 创建管理员

在同一局域网打开 `http://服务器内网IP:3000/`。输入用户名、新密码、确认密码和刚才的 43 位令牌。初始化成功后令牌失效，令牌文件自动移除。以后重启直接使用原账号登录。请勿将令牌截图、粘贴到聊天、写进命令参数或上传日志。

再次打开首页看到公开目录时，点击 **管理文件** 进入登录页。若网页提示结果未知，先重新检查安装状态或尝试登录。若原本已有账号却再次看到初始化页，立即停止，核对启动目录、卷名及挂载，切勿创建第二个管理员。

## 3. 日常管理

- Docker 用 `docker logs --tail 40 go-file` 查看启动错误，`docker restart go-file` 重启。Compose 禁止使用 `down -v`，否则会删除数据卷。
- `config.yaml` 包含监听地址、单文件字节上限和 `allowed_hosts`。空列表接受语法有效的主机名；有固定地址时建议配置为 `allowed_hosts: ["192.168.1.50:3000"]`，替换成实际浏览器地址。停机后修改，保留权限 `0600`。简易模式不混用 `GFP_*` 环境变量。
- `gfp.sqlite`、`intake/`、`secrets/` 和配置必须一起保管。服务以非 root 账号运行。自备目录需归运行账号所有，权限 `0700`，不能有符号链接或额外 ACL。缺库、缺密钥或发现不明内容时不要清空目录重试。
- 升级前停止写入，备份完整目录和原程序或镜像。确认新版本支持原数据后再挂载同一个卷，避免两个实例同时运行。数据库升级后不能只回退二进制。

## 4. 停机备份和恢复

下面以 Docker 单命令实例为例。确保已安装 `age`，已在安全位置保存解密私钥，并将对应公开收件人设置为 `AGE_RECIPIENT`。备份目录只允许管理员访问。需要足够空间同时保存数据和备份。先停止服务，确认无其他写入者。

```bash
docker stop -t 40 go-file
docker inspect -f '{{.State.ExitCode}}' go-file
```

确认退出码为 `0`。在 Bash 中执行，保留本次输出目录；任何失败都不要使用未完成的备份。

```bash
set -o pipefail
backup=$(mktemp -d "$HOME/go-file-backup.XXXXXXXX") &&
docker run --rm --network none --volumes-from go-file:ro --entrypoint tar ghcr.io/pishen12138/go-file-platform:v1.0.0-rc.2 -C /data -cf - . |
  age -r "${AGE_RECIPIENT:?请指定公开收件人}" -o "$backup/data.tar.age" &&
  sha256sum "$backup/data.tar.age"
```

核对密文、摘要并在独立环境演练恢复。需要继续使用原实例时执行 `docker start go-file`。Linux 原生实例可在完全停机后将管道左侧换为 `tar -C data -cf - .`。不要对本布局调用固定目录的 `snapshot.py`。

恢复只使用自己生成并验证的可信备份。请在隔离环境中操作，原实例保持停止。使用新的空目录，切勿覆盖现有数据。以下 Linux 示例以原服务账号执行，`AGE_IDENTITY` 是离线私钥文件路径，`admin` 换成备份中的管理员名。

```bash
set -o pipefail
restored=$(mktemp -d "$HOME/go-file-restored.XXXXXXXX") &&
age -d -i "${AGE_IDENTITY:?请指定私钥文件}" "${backup:?请指定备份目录}/data.tar.age" |
  tar -xf - --no-same-owner -C "$restored" &&
  ./gfp quick-restore "$restored" admin
```

恢复命令只处理已解包的副本，会要求输入新的恢复管理员密码并撤销旧凭据和链接。**仅在成功后**执行 `./gfp quick-http "$restored"`。检查新密码登录、文件内容、旧链接失效，并在重启后复查。解包或恢复失败时保持副本离线，保留原始密文和原实例，禁止直接启动未完成的副本。
