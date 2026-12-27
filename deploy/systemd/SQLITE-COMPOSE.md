# 固定目录 SQLite + Compose

适用于新建的单实例开发部署。只启动 `app`，SQLite 和文件保存在宿主目录。不是 `gfpctl` quickstart 卷布局，不能直接接管它的卷或备份。生产、公网、发布仍为 NO-GO。

## 安装与首次启动

在可信仓库根目录用 root 操作，需要 Linux amd64、Docker 本地 socket、Compose、Python 3.11+（含 `tarfile.data_filter`）、`runuser`、`age`。使用与二进制同版、含 `/bin/sh` 和 `/go-file` 的不可变镜像，先行离线导入或按 digest 拉取；模板不自动拉取。每步出错即停。

1. 确认无同名 Compose 项目、systemd unit、旧数据或恢复标记。按[新安装](README.md#新安装)创建服务账号、三目录、备份目录，安装二进制、配置并生成五个密钥。**执行完 `init_keys.py` 就停下**，下方用容器执行 validate/install，不安装 unit。推荐 [HTTPS](README.md#direct-https)，配置实际证书和访问地址。若明确选 HTTP，密码和正文均为明文。容器使用宿主网络，端口由应用配置决定。
2. 新建启动门禁目录和非秘密配置文件：

```sh
install -d -o root -g root -m 0755 /etc/go-file-platform-state
install -o root -g root -m 0600 deploy/systemd/deployment.env.example /etc/go-file-platform/deployment.env
id -u gfp
id -g gfp
```

将 `deployment.env` 的 `GFP_UID`、`GFP_GID` 填为以上实际数字，`APP_IMAGE` 填为 `仓库名@sha256:64位小写十六进制`，保留默认 `GFP_INSTANCE`。SQLite 不使用 `MYSQL_IMAGE` 和 `MYSQL_PORT`，可移除这两行。

3. 在无继承 `DOCKER_*`、`COMPOSE_*`、`GFP_*`、`APP_IMAGE` 的 root 终端定义以下函数，每次新终端需重新定义：

```sh
dc() {
  docker --host unix:///var/run/docker.sock compose --project-name go-file-platform \
    --env-file /etc/go-file-platform/deployment.env -f deploy/systemd/compose.sqlite.yml "$@"
}
dc config --quiet
dc run --rm --no-deps -T --entrypoint /go-file app config validate --config /etc/go-file-platform/config.yaml
dc run --rm --no-deps --interactive --no-tty=false --entrypoint /go-file app install --config /etc/go-file-platform/config.yaml
dc up -d --no-deps app
dc ps
```

仅首次交互初始化管理员，密码不传命令行。使用真实访问地址请求 `/readyz`，应为 204。登录上传文件，`dc restart app` 后重新登录下载并核对 SHA-256。查看日志用 `dc logs app`，不外传凭据或完整分享链接。离线诊断先 `dc stop app`，确认 `dc ps --status running -q app` 成功且无输出，再运行：

```sh
dc run --rm --no-deps -T --entrypoint /go-file app doctor --config /etc/go-file-platform/config.yaml
```

## 加密备份与恢复

保全同版部署工具、镜像和服务账号信息；备份包含配置、密钥、二进制、SQLite、原件及缩略图，不包含镜像。[准备 AGE_RECIPIENT 和恢复密码文件](README.md#备份密钥和恢复密码文件)。私钥离线保管，备份目标必须不存在。运行期间禁止手动启动或切换实例。

```sh
python3 -I deploy/systemd/snapshot.py --deployment compose backup --recipient "$AGE_RECIPIENT" --output /var/backups/gfp/snapshot.age
```

工具写入 `/etc/go-file-platform-state/pending` 后停应用。成功后服务保持停止；核对备份后用 `dc up -d --no-deps app` 恢复运行。失败若处于 `backup` 阶段，排除原因后用新输出路径重试。禁止删除门禁或覆盖备份。

**恢复不是备份的下一步。** 先用原配置 `dc down` 并确认应用已停止，另行保全旧目录。要求 `/etc/go-file-platform`、`/var/lib/go-file-platform`、`/usr/local/lib/go-file-platform` 均不存在，保留独立门禁目录、同名同 UID/GID 账号、同版模板及本地镜像。恢复密码文件按[原生恢复要求](README.md#仓库内原生-sqlite-工具2026-10-19)准备，位于三目录之外，服务账号拥有、0400。将 `admin` 换为快照中的恢复管理员。

```sh
python3 -I deploy/systemd/snapshot.py --deployment compose restore --identity /var/backups/gfp/identity --archive /var/backups/gfp/snapshot.age --admin admin --password-file /etc/gfp-recovery-password
```

若 `copying` 中断，保全现场调查，不执行 finalize。仅在 `ready` 终结失败时修正原因后运行：

```sh
python3 -I deploy/systemd/snapshot.py --deployment compose finalize --admin admin --password-file /etc/gfp-recovery-password
```

成功后移除本次密码文件，确认门禁已解除，`dc up -d --force-recreate app`。检查 `/readyz`、新密码登录、文件哈希，确认旧密码、Session、Token、分享和公开链接失效，其他账号要求重置，重启后重新核对。

## 升级与卸载

先验证备份可恢复，保留旧二进制、镜像 digest、部署工具和 schema 版本。停止应用后同步替换镜像引用、二进制和配套模板，重新 validate，再 `dc up -d --force-recreate app`，检查 readyz 和下载。失败时先停应用；只有确认 schema 未推进且数据兼容时才切回旧版本，否则从升级前的完整备份恢复。卸载使用 `dc down`，保留宿主数据、配置、密钥和备份。
