# 固定目录 MySQL 开发部署与恢复

状态（2026-11-02）：Debian 13上的开发路径，两种应用启动方式已在2026-11-01用同一源码快照/开发二进制重跑HTTPS恢复，生产/公网/发布NO-GO。`snapshot.py`复用同一backup/restore/finalize状态机；支持Compose应用或原生systemd应用，两者的数据库均为本目录Compose管理的固定Oracle MySQL 8.4容器。不是原生mysqld安装、托管数据库或跨宿主自动恢复工具。以下命令由root在仓库根目录执行，部署工具目录须root管理且不可被其他用户写入。

## 固定布局与准备

保留同版 `compose.mysql.yml`、`compose.sqlite.yml`、`snapshot.py` 和 `gfp.service`。MySQL 模板从 `compose.sqlite.yml` 继承应用容器定义，数据库仍由 `compose.mysql.yml` 提供；无需另起 SQLite 实例。

先按[README.md](README.md)准备gfp账号、三目录、五个密钥、应用TLS证书和可追溯Linux/CGO二进制。还需要Linux Docker、本地`/var/run/docker.sock`、Compose、Python 3.11+带`tarfile.data_filter`、age、OpenSSL。两种方式都需准备同版不可变应用镜像；Compose镜像含`/bin/sh`和`/go-file`，可用非root身份读取配置并写数据。先拉取或导入镜像，本模板`pull_policy: never`，恢复工具不会从registry自动找回镜像。

| 对象 | 路径或名称 | 权限/约束 |
|---|---|---|
| 项目/数据库容器 | `go-file-platform` / `go-file-platform-mysql-1` | 独立项目，不与历史managed项目混用 |
| 数据库卷 | `go-file-platform_mysql_data` | 不在应用三目录中，须独立保留 |
| 数据库监听 | `127.0.0.1:33307` | 与DSN一致，应用TLS验证SAN `127.0.0.1` |
| MySQL配置/凭据 | `/etc/go-file-platform/mysql` | root:root 0755，无链接/ACL |
| 控制环境 | `/etc/go-file-platform/deployment.env` | root:root 0600，无秘密 |
| DSN | `/etc/go-file-platform/mysql.dsn` | gfp:gfp 0400 |
| 恢复门禁 | `/etc/go-file-platform-state/pending` | 目录root:root 0755，标记root-only |

`--instance NAME --user USER`只替换固定basename/账号；Compose项目必须同名。UID/GID取现有服务账号，数据库镜像内部mysql为999:999，服务账号不要使用999。不要同时启动systemd和Compose应用。

```sh
install -d -o root -g root -m 0755 /etc/go-file-platform/mysql /etc/go-file-platform-state
install -o root -g root -m 0444 deploy/systemd/mysql.server.cnf /etc/go-file-platform/mysql/server.cnf
install -o root -g root -m 0444 deploy/mysql/startup/10-gfp-guard.sql /etc/go-file-platform/mysql/startup.sql
install -o root -g root -m 0600 deploy/systemd/deployment.env.example /etc/go-file-platform/deployment.env
```

填写env里的实际UID/GID及`APP_IMAGE=repository@sha256:<64位小写hex>`；MYSQL_IMAGE必须为模板固定digest，可使用同digest的本地镜像源引用。不要使用浮动tag或将秘密写入env。工具清除继承的镜像/端口及Compose/Docker选择变量，固定使用root-owned env和本地socket；手工操作也先清除这些变量。

首次安装时用 `config.https-mysql.example.yaml` 代替 README 中的 SQLite 配置源文件，按实际访问地址填写 Host 和应用 TLS 路径。若选择明文 HTTP，改用 `config.http-sqlite.example.yaml`，将整个 `database` 块替换为 MySQL 模板中的 `database` 块，保留 HTTP 风险确认。登录密码和文件将明文传输。两种入口的数据库连接都使用 TLS，应用 DSN 固定格式为 `gfp_app:<base64url或hex密码>@tcp(127.0.0.1:33307)/gfp?parseTime=true&tls=true&loc=UTC&multiStatements=false`，不得附加 charset 等额外参数。

在新的空目录独占创建随机凭据和bootstrap SQL，不打印秘密、不把密码放参数：

```sh
python3 - <<'PY'
import os, pathlib, pwd, secrets
os.umask(0o077)
root = pathlib.Path('/etc/go-file-platform')
account = pwd.getpwnam('gfp')
root_secret, app_secret = secrets.token_hex(32), secrets.token_hex(32)
files = {
    root/'mysql/root-password': root_secret,
    root/'mysql/root.cnf': '[client]\nuser=root\npassword='+root_secret+'\nprotocol=socket\n',
    root/'mysql.dsn': 'gfp_app:'+app_secret+'@tcp(127.0.0.1:33307)/gfp?parseTime=true&tls=true&loc=UTC&multiStatements=false',
    root/'mysql/bootstrap.sql': 'CREATE DATABASE gfp CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;\n'
        +"CREATE USER 'gfp_app'@'%' IDENTIFIED BY '"+app_secret+"' REQUIRE SSL;\n"
        +pathlib.Path('deploy/mysql/startup/10-gfp-guard.sql').read_text()
        +pathlib.Path('deploy/mysql/init/10-gfp-app.sql').read_text(),
}
for path, text in files.items():
    with path.open('x') as output:
        output.write(text)
    path.chmod(0o400)
os.chown(root/'mysql.dsn', account.pw_uid, account.pw_gid)
PY
```

单独准备数据库专用CA、server证书与私钥为`mysql/ca.pem`、`server-cert.pem`、`server-key.pem`。CA须包含有效CA约束；server证书有IP SAN `127.0.0.1`及serverAuth。CA/root:root 0444，server证书和私钥999:999 0400。CA签发私钥离线保管，不放数据库容器；应用只信任该CA，不使用系统公共信任池。应用HTTPS证书与数据库证书是两套资产。

## 初始化与运行

在清除继承的 `GFP_*`、`APP_IMAGE`、`MYSQL_IMAGE`、`MYSQL_PORT`、`COMPOSE_*`、`DOCKER_*` 变量的 root shell 中定义：

```sh
dc() {
  docker --host unix:///var/run/docker.sock compose --project-name go-file-platform \
    --env-file /etc/go-file-platform/deployment.env -f deploy/systemd/compose.mysql.yml "$@"
}
dc config --quiet && dc up -d mysql
```

启动成功后单独执行以下检查，等待返回 `1`。启动过程中 socket 可能只连到临时 server，不能代替 TCP + TLS 检查。

```sh
docker --host unix:///var/run/docker.sock exec go-file-platform-mysql-1 \
  mysql --defaults-extra-file=/run/gfp/root.cnf --protocol=tcp -h127.0.0.1 --ssl-mode=REQUIRED -NBe 'SELECT 1'
```

仅首次初始化执行。导入失败时保留脚本，核对数据库和账号的实际创建状态后再处理。

```sh
docker --host unix:///var/run/docker.sock exec -i go-file-platform-mysql-1 \
  mysql --defaults-extra-file=/run/gfp/root.cnf < /etc/go-file-platform/mysql/bootstrap.sql &&
rm -- /etc/go-file-platform/mysql/bootstrap.sql
```

bootstrap仅用于新schema/账号，不能对现有数据库重跑。每次MySQL启动由`init_file`重建独立root-definer guard及收紧应用权限，event_scheduler固定DISABLED。应用启动还会核验TLS、schema、审计及权限，不以SELECT 1代替应用readyz。

Compose应用：用`dc run --rm --no-deps -T --entrypoint /go-file app config validate --config /etc/go-file-platform/config.yaml`核验，再在终端用`dc run --rm --no-deps --interactive --no-tty=false --entrypoint /go-file app install --config /etc/go-file-platform/config.yaml`交互初始化管理员，最后`dc up -d --no-deps app`。Compose使用`--no-tty=false`，没有`docker run`的`--tty`选项。自动化须以只读bind挂载服务账号拥有的0400密码文件，使用`-T`及`--admin-username USER --admin-password-file ABS`，不能把密码本身传参。正常运行entrypoint检查只读挂载的pending门禁；不得手动绕过此entrypoint运行serve。

systemd 应用：按 README 离线 validate/install，安装 `gfp.service` 时将原来的 `ExecStartPre` 一行替换为以下两行，其余内容不变、无 drop-in：

```ini
ExecStartPre=/usr/bin/test -x /etc/go-file-platform-state
ExecStartPre=/usr/bin/test ! -e /etc/go-file-platform-state/pending
```

第一行确保服务账号可以遍历门禁目录。旧版仅检查 `pending` 的 unit 也须停机更新，保留已有标记，执行 `systemd-analyze verify` 和 `systemctl daemon-reload` 后再使用新版快照工具。仅在无待完成操作、数据库就绪时启动。unit 不管理 Docker 依赖。不要同时启用 Compose app。

验证真实authority `/readyz`为204，登录上传、停止/重启应用后新登录下载并核对hash。Compose日志用`dc logs app`，停止用`dc stop app`；systemd用README命令。分享URL/凭据不复制到普通日志。数据库启停、日志由`dc stop/start/logs mysql`管理。

离线doctor：先停止应用并确认无运行实例，保持MySQL运行，再执行`dc run --rm --no-deps -T --entrypoint /go-file app doctor --config /etc/go-file-platform/config.yaml`；systemd应用使用README的runuser命令。doctor不会迁移或修复数据库，非零退出须调查，不能作为绕过pending门禁的理由。

## 加密备份与恢复

备份前准备 [AGE_RECIPIENT](README.md#备份密钥和恢复密码文件)，恢复前再按同一节准备密码文件。下例用于 Compose 应用；systemd 应用把 `--deployment compose` 换为 `--deployment systemd`，保留 `--database mysql`。三条命令独立使用，禁止连续粘贴执行：

```sh
python3 -I deploy/systemd/snapshot.py --database mysql --deployment compose \
  backup --recipient "$AGE_RECIPIENT" --output /var/backups/gfp/snapshot.age
```

仅在满足下方恢复前提后导入：

```sh
python3 -I deploy/systemd/snapshot.py --database mysql --deployment compose \
  restore --identity /var/backups/gfp/identity --archive /var/backups/gfp/snapshot.age \
  --admin admin --password-file /etc/gfp-recovery-password
```

仅在 `ready` 阶段终结失败、已纠正原因后重试：

```sh
python3 -I deploy/systemd/snapshot.py --database mysql --deployment compose \
  finalize --admin admin --password-file /etc/gfp-recovery-password
```

**restore不是接在backup后直接运行的命令**：先保持应用停止并保全原三目录；restore要求三目录不存在、同名数据库容器运行且`gfp`表集为空，工具不DROP已有库。数据库服务账号、root密码、guard和独立卷必须仍存在，或由管理员在独立环境正确准备；本轮仅验证保留原卷/账号的同宿主空schema导入。其他写入者必须全部停止。

归档含三目录、`mysql.sql`及hash/大小/权限/属主清单，不包含MySQL系统库、账号和卷物理文件。导入导出走文件流，不整体加载SQL到Python内存；临时明文位于root-only `/var/lib`目录，仍需足够空间容纳解密tar、解包和恢复副本，大库性能/空间上限未验证。archive/identity/密码权限和phase重试遵循README。schema=1归档现在必须有database/deployment及MySQL hash字段；此前缺这些字段的开发归档不兼容，不自动猜测或迁移。

门禁在backup/restore期间阻止应用运行，backup/finalize成功也不会自动启动。工具要求state目录root:root 0755，创建时显式修正umask影响；Compose entrypoint先检查目录可读/可遍历，再检查pending，不能把权限错误误当成标记不存在。ready阶段错误管理员可修正后finalize；copying阶段失败必须保全现场并人工重做，不能删标记强启。服务账号恢复密码文件0400，恢复后清除调用者提供的文件。离线终结撤销旧密码/Session/Token/Share/Publication、要求其他账号重置并重绑Blob/Derivative。

已运行MySQL容器的bind仍绑定旧控制目录inode。保全旧config时不要删除其`mysql`子树；成功finalize后先保持应用停止，用`dc up -d --force-recreate mysql`绑定已恢复控制路径，TCP+TLS ready后才启动应用。数据库卷不得删除。本轮已验证容器重建、startup guard与恢复后两次应用运行/撤销；仍不是数据库卷毁损或独立host恢复。

升级先做有效备份、记录旧/新二进制/镜像digest/schema，停应用后切换同版binary及APP_IMAGE，核验配置、readyz和下载。schema已推进不能只回退旧镜像。卸载先停应用，再停数据库；默认保留三目录、卷、凭据和备份，未经销毁授权不使用`down --volumes`。

备份在停应用后先用应用账号执行离线 `doctor`，通过后才执行 `mysqldump`。仅数据库可连接不足以证明应用已安装。若检查失败，保留 `backup` 标记，核查实例配置、数据库及密钥，排除问题后重试备份。不要重新初始化已有实例。

## 开发证据

- 2026-12-13 备份前检查：`1797098825668589300` 空应用 schema 被拒绝，无输出且未创建表；`1797098866418517600` Compose 和 `1797098940419495500` systemd 使用正常实例通过 HTTPS 加密备份、恢复和重启验证。

- 2026-12-13 更新后的 systemd unit 在目录不可遍历时拒绝启动。`1797097776301628600` HTTPS 使用新清单；`1797097863685770300` HTTP 使用按旧版 unit 格式生成的清单，两组均通过恢复和重启验证。工具仅兼容清单内的旧模板，宿主仍须安装新版 unit，恢复不会把它换回旧版。

- 2026-12-13 固定目录 HTTPS：Compose `1797096821687851200`（含终端交互初始化和离线 doctor）、systemd `1797096897772053200`（密码文件初始化）。两组均使用 age 1.2.1 完成恢复和重启验证，见[开发计划](../../docs/development-plan.md#2026-12-13-固定目录四组合回归)。

- 2026-11-01同快照/同开发二进制最终回归：Compose应用`gfp-real-browser-1793468879569488600.log`、systemd应用`gfp-real-browser-1793469078031529200.log`，上述完整HTTPS恢复/门禁/重启撤销及清理通过。数据库语义另有同源OFF/ON liveproof `1793468014106228500`/`1793468273720764500`；恢复演练本身仍仅ON。固定缓存引用与canonical引用区分、源码/binary hash见[开发计划](../../docs/development-plan.md#统一开发快照回归2026-11-01)。

- Compose MySQL最终：`gfp-real-browser-1792689194316398000.log`；systemd应用 + MySQL最终：`gfp-real-browser-1792689408263661400.log`。两者直接读取交付模板，覆盖HTTPS、多账号/Token/Share/Publication/PNG/Derivative、不可遍历state目录拒绝、加密失败重试、缺成员/hash/密文/copying拒绝、错误管理员门禁/finalize、恢复后数据库容器重建、重启撤销及定向清理。此前`1792687385331547400`/`1792687756436259900`记录保留。
- 同轮验证清除恶意继承APP_IMAGE/MYSQL_IMAGE/MYSQL_PORT/COMPOSE_PROFILES，绑定数据库项目/卷/DSN监听。仅partial_revokes=ON；不能当成OFF/ON全部liveproof。
- Debian 12/Ubuntu 24.04当前候选、独立clean-host、host reboot/断电/强杀、外部MySQL、原生mysqld和大数据集未测试。测试镜像与identity仍来自已准备的开发环境，不能声称全冷启动重建。
