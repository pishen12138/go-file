# Docker Compose 安装：GHCR 或离线镜像 + SQLite

本页适用于 `v1.0.0-rc.1` 的固定目录部署。新开发构建可选[单卷简易启动](quick.md)。两种布局不能直接共用数据卷。

适用于一台装有 Docker Engine 和 Compose 插件的 Linux x86_64 测试机。数据库和上传文件保存在宿主机上，容器重建后仍可使用。仅限可信隔离局域网，HTTP 会明文传输密码和文件。模板使用宿主网络，直接监听 `0.0.0.0:3000`，请先限制防火墙来源。

## 1. 准备文件

在线安装从 GHCR 拉取公开镜像，并从 GitHub 取得同版部署模板，无需登录、下载发行附件或编译程序。全程使用 Bash，某一步出错时先停下。

仅离线安装需要将以下文件放入同一个空目录：

- `go-file-platform-v1.0.0-rc.1-docker-linux-amd64.tar.gz`：只在离线安装时需要。
- `go-file-platform-v1.0.0-rc.1-linux-amd64.tar.gz`：配置、工具及同版程序。备份工具需要保留程序，宿主机不启动它。
- `SHA256SUMS`：两个文件的校验值。

先按[准备机器](deployment.md#准备机器)检查系统、账号、端口和旧数据。确认本机 Docker 可用，项目列表没有 `go-file-platform`，镜像列表没有同名标签。已有同名实例请按[升级说明](../deploy/systemd/SQLITE-COMPOSE.md)处理。

```bash
sudo docker version
sudo docker compose version
sudo docker compose ls -a
sudo docker image ls ghcr.io/pishen12138/go-file-platform
sudo docker image ls go-file-platform
```

## 2. 选择一种方式获取镜像

**在线安装**：直接拉取指定版本，再按固定摘要运行版本检查。请保留 `image` 变量，后面创建容器时还会用到。

```bash
sudo docker pull ghcr.io/pishen12138/go-file-platform:v1.0.0-rc.1
image=ghcr.io/pishen12138/go-file-platform@sha256:69f06d4c4f6436454d8d416ea75f08a9128bbc1dd64648878c5fedaf814e7715
sudo docker run --pull=never --rm --network none "$image" version
```

**离线安装**：已经在线拉取的用户跳过此段。

```bash
sha256sum -c SHA256SUMS &&
sudo docker load -i go-file-platform-v1.0.0-rc.1-docker-linux-amd64.tar.gz
image=go-file-platform@sha256:69f06d4c4f6436454d8d416ea75f08a9128bbc1dd64648878c5fedaf814e7715
sudo docker run --pull=never --rm --network none "$image" version
```

应看到 `v1.0.0-rc.1` 和以 `c697c7f` 开头的提交号。若离线导入后无法按摘要找到镜像，请检查 `sudo docker image inspect go-file-platform:v1.0.0-rc.1 --format '{{json .RepoDigests}}'`。部分旧版镜像存储不会恢复摘要，请使用支持保留摘要的 Docker 环境，勿改成 `latest`。

## 3. 准备宿主目录

**在线安装**：从固定提交取得部署模板，从刚才的镜像取出备份所需的程序。临时容器只用于复制文件，不会启动。

```bash
work=$(mktemp -d "$HOME/gfp-docker.XXXXXXXX")
git init -q "$work/source"
cd "$work/source"
git fetch --depth=1 https://github.com/pishen12138/go-file.git c697c7f8f32df46fbd736da481a4a917ec445fc8
git checkout FETCH_HEAD -- deploy/systemd
cid=$(sudo docker create --network none "$image" version) &&
  sudo docker cp "$cid:/go-file" "$work/gfp" &&
  sudo docker rm "$cid"
echo "e18cdf07ad1d7facf1b55566a7996aebbf5b5164a1b7ddbddfefea8eb1052eff  $work/gfp" | sha256sum -c -
```

看到 `gfp: OK` 后，跳过下一段离线解压命令。校验失败请停止安装。

**离线安装**：只需解压程序包。

```bash
tar xzf go-file-platform-v1.0.0-rc.1-linux-amd64.tar.gz
cd go-file-platform
work=$PWD
```

在当前终端执行 [Linux 安装](deployment.md#安装) 中从 `sudo useradd` 开始的步骤，**看到 `Created five application keys` 就返回本页**。跳过宿主机的 `config validate`、`install` 和 systemd 服务安装。容器会完成初始化。

保存启动配置。这里用服务账号的实际数字 ID 访问宿主目录。`-state` 目录供备份和恢复时阻止误启动，请保留。

```bash
sudo install -d -o root -g root -m 0755 /etc/go-file-platform-state
sudo install -m 0644 deploy/systemd/compose.sqlite.yml /opt/gfp-tools/
sudo install -m 0600 /dev/null /etc/go-file-platform/deployment.env
printf 'GFP_INSTANCE=go-file-platform\nGFP_UID=%s\nGFP_GID=%s\nAPP_IMAGE=%s\n' \
  "$(id -u gfp)" "$(id -g gfp)" "${image:?请先完成镜像导入}" | sudo tee /etc/go-file-platform/deployment.env >/dev/null
```

## 4. 创建网页管理员并启动

在没有额外 `DOCKER_*`、`COMPOSE_*`、`GFP_*`、`APP_IMAGE` 环境设置的终端中定义 `dc`。这是 Compose 命令的简写，每次新开终端重新执行这个函数即可。

```bash
dc() {
  sudo docker --host unix:///var/run/docker.sock compose --project-name go-file-platform \
    --env-file /etc/go-file-platform/deployment.env -f /opt/gfp-tools/compose.sqlite.yml "$@"
}
dc config --quiet
dc run --rm --no-deps -T --entrypoint /go-file app config validate --config /etc/go-file-platform/config.yaml
```

看到 `PASS configuration` 和 `PASS protected inputs` 后，单独运行一次以下命令。按提示输入管理员用户名和两次新密码。不要把密码写入配置或命令参数。

```bash
dc run --rm --no-deps --interactive --no-tty=false --entrypoint /go-file app install --config /etc/go-file-platform/config.yaml
```

出现 `PASS installation complete` 再启动：

```bash
dc up -d --no-deps app
dc ps
curl --noproxy '*' -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3000/readyz
```

返回 `204` 后，在同一局域网的浏览器打开 `http://服务器内网IP:3000/`。按[使用指南](usage.md)上传小文件，执行 `dc restart app` 后确认文件仍可下载。

## 5. 常用操作

| 操作 | 命令 |
|---|---|
| 查看状态和最近日志 | `dc ps`、`dc logs --tail 50 app`，发给他人前脱敏 |
| 停止、再次启动 | `dc stop app`、`dc up -d --no-deps app` |
| 重启 | `dc restart app` |
| 修改配置 | 停止后编辑 `/etc/go-file-platform/config.yaml`，重新校验并启动 |

备份须使用 [Compose 快照操作](../deploy/systemd/SQLITE-COMPOSE.md#加密备份与恢复)，保留离线镜像、工具、配置和密钥。不要重新生成密钥、删除恢复标记或混用旧版卷备份。需要 MySQL 时从一开始选择 [MySQL 专用方案](../deploy/systemd/MYSQL.md)。
