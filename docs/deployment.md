# 从源码到第一次登录：Linux 部署教程

这条路线在一台 Linux 测试机上运行文件平台。**systemd** 负责启动和停止程序，**SQLite** 把账号和文件信息保存在本机数据库中。上传的文件另存在磁盘上。无需另装数据库服务、Docker、Node.js 或配置域名。

> [!WARNING]
> 当前是开发预览，只用可信、隔离的局域网和可丢弃的文件。HTTP 会明文传输密码和文件。程序监听所有 IPv4 网卡，请先确认防火墙只允许测试网段访问 TCP 3000，不做公网端口映射，不复用真实账号密码。

**路线：** [准备机器](#准备机器) → [构建程序](#构建程序) → [安装](#安装) → [首次登录](#首次登录) → [备份与恢复](#备份与恢复)。已有实例请直接看[维护与升级](#维护与升级)，不要从头重装。

## 准备机器

以下以使用 systemd 的 Debian 13 x86_64 测试机为例。其他系统的目标和测试状态见[支持矩阵](support-matrix.md)。Windows 可以作为访问端，在 PowerShell 用 `ssh 用户名@服务器地址` 登录 Linux 后再执行下列命令。第一次连接先向管理员核对主机指纹。

需要一个有 `sudo` 权限的普通账号。使用 Bash，**一段一段运行**，出错就停。前后步骤会用到同一终端中的变量。命令里的 `sudo` 用于系统管理，提示输入的是 Linux 账号密码，输入时屏幕可能没有变化。

```bash
uname -m
ps -p 1 -o comm=
df -h /var /home
sudo apt update
sudo apt install git curl ca-certificates build-essential python3 age iproute2 util-linux
python3 -c 'import sys, tarfile; assert sys.version_info >= (3,11) and hasattr(tarfile,"data_filter"); print("Python OK")'
```

前两项应为 `x86_64` 和 `systemd`。磁盘要能同时放下源码、编译缓存、上传文件、备份临时副本和加密包。若 Python 检查失败，先安装系统安全更新。以下步骤只适用于空白实例。

```bash
getent passwd gfp
getent group gfp
systemctl list-unit-files go-file-platform.service gfp.service
sudo ss -ltn 'sport = :3000'
sudo ls -ld /etc/go-file-platform{,-state,.restore-pending} /var/lib/go-file-platform \
  /usr/local/lib/go-file-platform /var/backups/gfp /opt/gfp-tools
```

两次 `getent` 应没有输出，服务列表应是 0 项，端口表只有标题，最后的 `ls` 应逐项显示不存在。**若出现已有账号、目录、服务、监听或恢复标记，先查明归属**。安装过 Docker 的机器还要检查 `sudo docker compose ls -a`，避免与已有项目重名。不要删除旧实例来通过检查。

## 使用预编译包

从 [RC2 预发行页](https://github.com/pishen12138/go-file/releases/tag/v1.0.0-rc.2) 下载 Linux amd64 安装包和对应的 `SHA256SUMS`，可跳过编译。使用 Docker 的读者请改看 [Docker 安装](docker.md)。

在空目录中放入安装包和校验文件，以下以 `v1.0.0-rc.2` 为例。核对文件来源后执行：

```bash
pkg=go-file-platform-v1.0.0-rc.2-linux-amd64.tar.gz
grep -F "  $pkg" SHA256SUMS | sha256sum -c -
```

确认该文件显示 `OK` 后再解压：

```bash
tar xzf "$pkg"
cd go-file-platform
work=$PWD
"$work/gfp" version
sha256sum "$work/gfp"
```

核对版本和提交号，记下程序摘要。保持当前终端和目录，直接跳到[安装](#安装)。下文的 `source` 根目录对预编译包用户就是当前解压目录。遇到 `GLIBC_… not found` 时改用 Docker 或在目标系统从源码构建，不要手动替换系统 libc。

## 构建程序

构建器要求准确的 Go 版本，并检查 Git 提交。直接下载源码 ZIP 缺少 Git 历史；普通 `go build` 缺少启动所需的版本信息。下面在自己的家目录创建独立工作区，不替换系统 Go。

```bash
work=$(mktemp -d "$HOME/gfp-build.XXXXXXXX")
echo "$work"
cd "$work"
curl -fL --proto '=https' --proto-redir '=https' -o go.tar.gz https://go.dev/dl/go1.26.12.linux-amd64.tar.gz
echo '625e6b3f7170876645a980a9c5813c1bba8b3182ba2d06f002b8dcbb599b9f1f  go.tar.gz' | sha256sum -c -
```

记下第一行输出的工作区路径。只有校验显示 `go.tar.gz: OK` 才继续；可对照 [Go 官方下载页](https://go.dev/dl/)。若已有同版 Go，可跳过下载、校验和解压，仍需创建并进入工作区。

```bash
tar -xzf go.tar.gz
export PATH="$work/go/bin:$PATH" GOTOOLCHAIN=local
go version
git clone --branch master https://github.com/pishen12138/go-file.git source
cd source
git rev-parse HEAD
git status --short
ls cmd/buildartifact/main.go deploy/systemd/init_keys.py docs/deployment.md
```

应看到 `go1.26.12 linux/amd64`、完整提交号、干净的 Git 状态和三个文件。若版本不符或缺少文件，请先检查仓库地址与分支。记录提交号，核对来源后再构建。首次下载依赖需要访问 Go 模块服务。

```bash
revision=$(git rev-parse HEAD)
go mod download
go mod verify
go run ./cmd/buildartifact -artifact=go-file -goos=linux -goarch=amd64 -goamd64=v1 \
  -cgo=1 -version=v0.0.0-preview.local -revision="$revision" -output="$work/gfp"
"$work/gfp" version
sha256sum "$work/gfp"
```

看到版本和相同的提交号才算构建成功。记下最后的文件摘要，供安装后核对。构建输出放在仓库外，保留 `source` 目录以便复查。重连后需把 `work` 重新设为刚才记录的绝对路径，再执行 `cd "$work/source"`。

## 安装

继续在 `source` 根目录操作。第一步创建无登录权限的系统账号 `gfp`，它只负责运行程序。**网页管理员稍后单独创建。**

```bash
sudo useradd --system --user-group -K SYS_UID_MAX=998 -K SYS_GID_MAX=998 --no-create-home --shell /usr/sbin/nologin gfp
id gfp
sudo install -d -o root -g root -m 0755 /usr/local/lib/go-file-platform /etc/go-file-platform /opt/gfp-tools
sudo install -d -o root -g root -m 0700 /var/backups/gfp
sudo install -d -o gfp -g gfp -m 0700 /etc/go-file-platform/secrets /var/lib/go-file-platform /var/lib/go-file-platform/intake
sudo install -m 0755 "$work/gfp" /usr/local/lib/go-file-platform/gfp
sha256sum /usr/local/lib/go-file-platform/gfp
```

核对 UID、GID 都不是 0 或 999，且摘要与构建结果一致。接下来保存同版本工具和配置。`/opt/gfp-tools` 由 root 管理，日后做备份无需从个人工作目录执行管理员脚本。

```bash
sudo install -m 0644 deploy/systemd/{snapshot.py,gfp.service,init_keys.py} /opt/gfp-tools/
read -r _ _ lan_ip _ <<< "${SSH_CONNECTION:-}"
echo "服务器地址：$lan_ip"
```

通过局域网 SSH 登录时会自动识别服务器地址。若为空、是 IPv6 或与预期不符，用 `ip -4 -br addr` 查看网卡，再输入例如 `lan_ip=192.168.1.50`（换成实际内网 IPv4，不带斜杠和端口）。确认地址后执行：

```bash
python3 -c 'import ipaddress,sys; ip=ipaddress.IPv4Address(sys.argv[1]); sys.exit(0 if ip.is_private and not ip.is_loopback and not ip.is_unspecified else "请检查内网 IPv4")' "$lan_ip" &&
  sudo install -m 0644 deploy/systemd/config.http-sqlite.example.yaml /etc/go-file-platform/config.yaml &&
  sudo sed -i "s/files\.example\.invalid/$lan_ip/" /etc/go-file-platform/config.yaml &&
  echo "启动后打开：http://$lan_ip:3000/"
```

记下打印的访问地址。如果没有打印，先检查上一步的 IP。确认无误后生成密钥：

```bash
sudo runuser -u gfp -- python3 -I /opt/gfp-tools/init_keys.py
```

密钥工具应显示 `Created five application keys`。五个密钥分别保护会话、Token、审计、跨站请求防护和分享。只在新安装运行一次，中断后先排查，**不要删除或重新生成旧密钥**。

```bash
sudo runuser -u gfp -- /usr/local/lib/go-file-platform/gfp config validate --config /etc/go-file-platform/config.yaml
```

看到 `PASS configuration`、`PASS protected inputs` 和 `database=sqlite` 后，单独运行下一条命令，在可交互终端中根据提示创建网页管理员。`Administrator username` 是用户名（例如 `admin`），`Administrator password` 是新密码，`Confirm administrator password` 要再输一遍。密码请用密码管理器生成并保存。不要把密码粘到命令行参数里。

```bash
sudo runuser -u gfp -- /usr/local/lib/go-file-platform/gfp install --config /etc/go-file-platform/config.yaml
```

出现 `PASS installation complete` 后，安装服务并启动：

```bash
sudo install -m 0644 /opt/gfp-tools/gfp.service /etc/systemd/system/go-file-platform.service
sudo systemd-analyze verify /etc/systemd/system/go-file-platform.service
sudo systemctl daemon-reload
sudo systemctl start go-file-platform.service
systemctl is-active go-file-platform.service
curl --noproxy '*' -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3000/readyz
```

预期分别是 `active` 和 `204`。204 表示服务已就绪，没有页面正文是正常的。服务刚启动时可稍后再查一次；持续失败见[故障速查](#故障速查)。

## 首次登录

1. 在同一局域网的电脑或手机上打开安装时打印的地址，例如 **`http://192.168.1.50:3000/`**。可以关闭 SSH 窗口。`0.0.0.0` 表示监听所有 IPv4 网卡，`127.0.0.1` 只用于服务器本机检查。分享给其他设备时也请使用内网地址。
2. 点击登录，使用安装时创建的网页账号。新站公开目录为空很正常。
3. 按[使用指南](usage.md)上传小文件、创建分享，用同一电脑的无痕窗口下载、撤销并复查。
4. 在 Linux 终端执行 `sudo systemctl restart go-file-platform.service`，再次检查 204，重新登录确认文件仍可下载。可用 `sha256sum 文件路径` 比较原件和下载件。

## 维护与升级

| 需求 | 在 Linux 终端执行 |
|---|---|
| 查看状态 | `systemctl status go-file-platform.service --no-pager` |
| 查看最近日志 | `sudo journalctl -u go-file-platform.service -n 50 --no-pager`，分享前脱敏 |
| 停止 / 启动 | `sudo systemctl stop go-file-platform.service` / `sudo systemctl start go-file-platform.service` |
| 开机启动（可选） | `sudo systemctl enable go-file-platform.service` |
| 停用并取消自启，保留数据 | `sudo systemctl disable --now go-file-platform.service` |

配置在 `/etc/go-file-platform/config.yaml`。修改前保存副本，停止服务，修改后重新做 `config validate`，通过后再启动。模板的 `max_upload_bytes: 1073741824` 是 1 GiB，个人配额和图片限制仍生效。切勿直接编辑数据库或挪动 `intake` 下的文件。

升级前记录旧版本、摘要、配置和服务模板，完成加密备份并演练恢复。先在隔离副本上核对新版本的迁移说明与工具兼容性。新旧程序不能同时打开同一份数据。数据库结构已变化时，只换回旧程序可能无法回退，须使用匹配的整套快照。详见[升级与卸载边界](../deploy/systemd/README.md#升级备份恢复与卸载边界)。

## 备份与恢复

只复制 SQLite 文件会漏掉上传内容、配置和密钥。下面只适用于上面的 **systemd + SQLite**。`age` 用公钥加密，用私钥解密。首次创建一次密钥对；已有 `identity` 时跳过第一条。请把私钥另存到受保护的离线介质，不要仅与备份存在同一块磁盘上。

```bash
sudo age-keygen -o /var/backups/gfp/identity
sudo age-keygen -y /var/backups/gfp/identity
```

第二条显示的是以 `age1` 开头的公开收件人，可保存供以后使用。下面示例假定私钥仍在原位；移到离线介质后直接将 `recipient` 设为已保存的公钥。**备份会停服，成功后也不会自动启动。** 提前通知使用者并确认没有正在上传的文件。

```bash
recipient=$(sudo age-keygen -y /var/backups/gfp/identity)
archive="/var/backups/gfp/snapshot-$(date -u +%Y%m%dT%H%M%SZ).age"
sudo python3 -I /opt/gfp-tools/snapshot.py backup --recipient "$recipient" --output "$archive"
```

只有备份成功后才执行：

```bash
sudo ls -lh "$archive"
sudo sha256sum "$archive"
sudo systemctl start go-file-platform.service
curl --noproxy '*' -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3000/readyz
```

将密文、摘要、同版工具和版本记录转存到另一处，传输后再核对摘要。文件存在不代表一定能恢复。

**恢复演练请另用隔离环境**：先备好同版服务账号、服务文件、工具、归档和离线私钥，停止服务，确认配置、数据、程序三个目标目录均不存在。不要在原机删目录腾位置。按[恢复密码文件与恢复命令](../deploy/systemd/README.md#备份密钥和恢复密码文件)创建新的管理员恢复密码文件，使用实际归档路径和原管理员用户名。完成后检查 204、重新登录、比对文件摘要并验证旧凭据和旧分享已失效。独立新主机恢复仍需正式验收。

遇到 `.restore-pending` 时不要手动删除：`backup` 排错后换新输出名重试备份；`copying` 保留现场；`ready` 按手册执行 `finalize`。不要绕过服务直接启动。

## 其他部署方式

| 场景 | 选择与区别 |
|---|---|
| 隔离内网多设备访问 | [直接 HTTPS](../deploy/systemd/README.md#direct-https)：准备客户端信任的证书与私钥，填写证书覆盖的域名或 IP，模板端口 3443。限制监听接口和防火墙来源 |
| 已有同机 Nginx | [可信代理](../deploy/systemd/README.md#同机-nginx-终止-https)：代理处理 HTTPS，后端仅监听回环，核对转发头与日志脱敏 |
| 用容器启动应用 | [Compose + SQLite](../deploy/systemd/SQLITE-COMPOSE.md)：先备好同版固定摘要镜像，保留宿主目录，按容器手册初始化，跳过原生服务安装 |
| 需要 Oracle MySQL 8.4 | [MySQL 专用步骤](../deploy/systemd/MYSQL.md)：数据库固定在 Compose；应用可选 systemd 或 Compose。需单独准备卷、证书、账号和连接配置 |

这些是独立安装路线。切换数据库不会自动迁移现有文件和账号。不要在同一实例叠加启动方式，也不要混用历史 quickstart 的卷备份。

## 故障速查

| 看到什么 | 先做什么 |
|---|---|
| `dirty Git checkout` 或 `ignored files` | 重新克隆到空目录，输出放在仓库外。不要强制清理原工作区 |
| `invalid build metadata` | 核对是否用了 `cmd/buildartifact` 及完整 Git 提交号 |
| `configuration` 或 `protected inputs` 失败 | 核对 YAML 缩进、绝对路径、账号和权限；不要设置 `chmod 777`，也不要混入 `GFP_*` 环境变量 |
| 无法读取管理员密码 | 在真实终端单独运行安装命令，不用管道。若提示已安装，停止重复初始化 |
| 本机返回 204，其他设备打不开 | 检查是否在同一局域网、无线网络是否隔离客户端、防火墙是否允许测试网段访问 TCP 3000。服务器 IP 变化后更新 `allowed_hosts` 中的旧地址，校验配置并重启服务 |
| 页面提示地址不允许 | 对比浏览器地址与 `allowed_hosts`，包括端口。不要用通配符绕过限制 |
| 服务反复重启、数据库被占用 | 查日志和恢复标记；确认没有其他实例。停服后按[离线诊断](../deploy/systemd/README.md#systemd--sqlite-故障速查)排查 |
| 上传失败 | 先查磁盘、配额、文件大小和类型；如果结果未知，先到目标目录复查再决定是否重试 |
