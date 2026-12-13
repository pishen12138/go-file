# systemd / 固定目录 Compose 开发部署

本页步骤默认使用 **systemd + SQLite**。容器应用见 [Compose + SQLite](SQLITE-COMPOSE.md)；MySQL 数据库始终在 Compose 中运行，见 [MySQL](MYSQL.md)。同一实例只能选择一个启动入口。

状态（2026-11-02）：上述部署路径已在2026-11-01以同一源码快照/开发二进制完成适用综合回归，包含systemd + SQLite HTTP/HTTPS、两种MySQL应用启动方式的HTTPS恢复、Nginx可信代理和同schema升级/失败回退；证据索引见[开发计划](../../docs/development-plan.md#统一开发快照回归2026-11-01)。生产/公网/发布仍NO-GO；独立clean-host、host reboot/断电及正式目标宿主当前候选未测试。MySQL的准备、固定目录和重试操作见[MYSQL.md](MYSQL.md)，不是原生mysqld安装或任意外部数据库恢复工具。

2026-12-13：[固定目录四组合](../../docs/development-plan.md#2026-12-13-固定目录四组合回归) 和 [HTTP 与代理回归](../../docs/development-plan.md#2026-12-13-http-与代理回归) 已分批通过 Debian 13.6 开发验证。已有 systemd + MySQL 实例升级时先按 [MySQL 初始化与运行](MYSQL.md#初始化与运行) 更新两条启动前检查。

## 文件与权限

- `gfp.service`：单实例前台进程，专用账号gfp，无登录shell；正常停止40秒宽限。
- 二进制：`/usr/local/lib/go-file-platform/gfp`，root:root、0755。使用可追溯的Linux amd64/CGO构建产物；不得把工作树构建标成冻结候选。
- 配置：`/etc/go-file-platform/config.yaml`，root:root、0644，只含路径和非秘密配置。其祖先目录必须root:root、不可被普通用户写入、无symlink/ACL。
- 密钥目录：`/etc/go-file-platform/secrets`，gfp:gfp、0700；五个密钥各自gfp:gfp、0400。密钥为独立32随机字节的无填充base64url文本，不能写原始二进制。
- 数据目录：`/var/lib/go-file-platform`及`intake`，gfp:gfp、0700；SQLite文件由应用创建为0600。启动前初始化也需要预建目录。

`ProtectSystem=strict`只开放数据目录写入；配置/密钥/二进制位于只读目录。保留NoNewPrivileges、ProtectHome、PrivateTmp、空capability集合。不要直接加`RestrictSUIDSGID=yes`：本次Debian测试中该设置导致应用严格密钥读取失败，移除后启动通过；尚未完成系统调用层根因证明。

## 新安装

以下由root在可信的仓库根目录执行，仅用于新的独立实例。若账号、配置、unit、恢复门禁或数据已存在，先核对归属，禁止覆盖或重新初始化已有实例。每步失败立即停止。MySQL 容器保留 UID/GID 999，创建服务账号时将两个系统分配上限临时限制到 998，不修改宿主默认配置。

```sh
useradd --system --user-group -K SYS_UID_MAX=998 -K SYS_GID_MAX=998 --no-create-home --shell /usr/sbin/nologin gfp
id gfp
install -d -o root -g root -m 0755 /usr/local/lib/go-file-platform /etc/go-file-platform
install -d -o root -g root -m 0700 /var/backups/gfp
install -d -o gfp -g gfp -m 0700 /etc/go-file-platform/secrets
install -d -o gfp -g gfp -m 0700 /var/lib/go-file-platform /var/lib/go-file-platform/intake
```

核对账号 UID 和主 GID 均非 0、999。将 `GFP_BINARY` 指向已核对来源和哈希的 Linux amd64 二进制。以下示例仅适用 SQLite + 明文 HTTP，密码和文件会明文传输。HTTPS 请改用下方 Direct HTTPS 模板；MySQL 请先转至 [MYSQL.md](MYSQL.md)，不要执行 SQLite 初始化。

```sh
install -o root -g root -m 0755 -- "${GFP_BINARY:?请先指定已核验的二进制路径}" /usr/local/lib/go-file-platform/gfp
install -o root -g root -m 0644 deploy/systemd/config.http-sqlite.example.yaml /etc/go-file-platform/config.yaml
```

编辑配置，将 `allowed_hosts` 中的 `files.example.invalid:3000` 替换为浏览器实际使用的主机名或 IP 和端口（不含协议或路径）。该示例绑定所有IPv4接口以支持局域网；网络防火墙和客户端可达性需要在实际安装环境另验。

用Python标准库生成密钥，不打印内容，不覆盖既有文件：

```sh
python3 - <<'PY'
import base64, os, pathlib, pwd, secrets
account = pwd.getpwnam('gfp')
for name in ('session', 'token', 'audit', 'csrf', 'share'):
    path = pathlib.Path('/etc/go-file-platform/secrets') / (name + '.key')
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o400)
    with os.fdopen(fd, 'wb') as stream:
        os.fchown(stream.fileno(), account.pw_uid, account.pw_gid)
        stream.write(base64.urlsafe_b64encode(secrets.token_bytes(32)).rstrip(b'='))
PY
```

以下仅用于 systemd 应用。Compose 应用在此转到对应的 [SQLite](SQLITE-COMPOSE.md) 或 [MySQL](MYSQL.md) 初始化命令。MySQL 必须先完成数据库准备。

```sh
runuser -u gfp -- /usr/local/lib/go-file-platform/gfp config validate --config /etc/go-file-platform/config.yaml
runuser -u gfp -- /usr/local/lib/go-file-platform/gfp install --config /etc/go-file-platform/config.yaml
```

install使用终端交互输入管理员凭据。自动化可使用`--admin-username USER --admin-password-file ABS`，密码文件须服务用户拥有、0400，使用后定向删除；密码不能放命令行。

```sh
install -o root -g root -m 0644 deploy/systemd/gfp.service /etc/systemd/system/go-file-platform.service
systemd-analyze verify /etc/systemd/system/go-file-platform.service
systemctl daemon-reload
systemctl start go-file-platform.service
systemctl status go-file-platform.service
```

以配置allowlist中的真实authority请求`/readyz`，预期204；登录后上传，`systemctl restart go-file-platform.service`，新登录后下载并核对原始文件hash。需要开机自启时执行`systemctl enable go-file-platform.service`，但本轮尚未做host reboot验证。

日志入口为`journalctl -u go-file-platform.service`；分享URL、Cookie、密码及密钥禁止复制到普通施工日志。正常停止用`systemctl stop go-file-platform.service`，核对Result=success、ExecMainStatus=0。

离线诊断：先停止应用并确认没有其他实例，再以服务账号运行：

```sh
runuser -u gfp -- /usr/local/lib/go-file-platform/gfp doctor --config /etc/go-file-platform/config.yaml
```

doctor检查已安装状态、数据库设置/schema和authority/审计，不监听、不迁移或修复，也不解除恢复门禁。成功退出后仍须由操作员决定是否启动；非零退出保留现场调查，不手动删pending强启。

## Direct HTTPS

使用`config.https-sqlite.example.yaml`替代HTTP示例，填写真实访问authority与证书路径。证书须覆盖访问DNS/IP且客户端信任签发者；证书文件0444，私钥服务账号拥有0400，祖先目录遵循上述严格所有权规则。默认高位3443端口无需额外capability；unit无需修改。不要通过关闭客户端证书校验进行验收。

2026-10-18的证书信任/拒绝、Secure Cookie和Origin负向证据来自Python客户端。2026-11-01另以真实Chromium验证HTTP/HTTPS双尺寸认证及Share历史分页/忙态键盘，证书例外仅限本次SPKI，secure context与Secure/HttpOnly Session通过（`gfp-real-browser-1793468612544192800.log`）；未修改系统信任库。该浏览器切片不包括HTTPS图片上传或代理浏览器路径，完整部署恢复另有同快照证据。

## 同机 Nginx 终止 HTTPS

固定目录 Compose 使用宿主网络，和 systemd 一样可将应用限制到回环地址。仅适合宿主上的其他进程也可信的部署。将配置中的整个 `transport` 块替换为：

```yaml
transport:
  mode: trusted-proxy
  listen_address: "127.0.0.1:3000"
  trusted_proxy_cidrs:
    - "127.0.0.1/32"
  http_access: disabled
```

`security.allowed_hosts` 填外部 HTTPS 的实际 authority，例如 `files.example.org`，不要填上游回环地址。参照 [Nginx 示例](../examples/proxy/nginx.conf) 在 `http` 上下文中配置真实域名及证书，先检查 `nginx -t`。默认示例使用 443；若使用其他端口，两处 `proxy_set_header Host` 均须改为含端口的固定外部 authority，和 allowlist 一致。保留 `/s/` 的日志限制，转发头由代理覆盖。示例的 `client_max_body_size 10m` 是整个请求的上限；按实际上传策略预留 multipart 开销，否则大文件会在到达应用前返回 413。

重新校验应用配置、启动应用和代理，再通过外部 HTTPS 检查 `/readyz`、登录、上传、复制及匿名下载链接。代理证书、私钥和配置在应用快照之外，需另行保管和恢复。

## 升级、备份恢复与卸载边界

### systemd + SQLite 故障速查

默认实例先检查 `/etc/go-file-platform.restore-pending`。有标记时只读取其中的 `phase`，不要手动清除标记启动服务。其他部署组合使用各自手册中的状态路径和命令。

| 现象或阶段 | 下一步 |
|---|---|
| 备份失败，`backup` | 确认服务停止，检查磁盘空间、收件人和输出路径。排除原因后用新的输出文件名重试 `backup`。 |
| 恢复失败，`copying` | 保留半恢复目录和标记，保持停机。禁止执行 `finalize`；按下文保全现场后从原密文重新恢复。 |
| 恢复失败，`ready` | 检查恢复管理员名及密码文件路径、属主和 0400 权限。只重试 `finalize`。若终结结果不确定，换用另一新密码。 |
| 标记无法读取或阶段未知 | 保持停机，检查实例名称、权限及失败日志，不猜测阶段。 |
| 恢复成功 | 确认标记已移除，显式启动，检查 `/readyz` 返回 204。用新密码登录并核对下载文件哈希，验证旧密码、旧会话、Token 和旧链接失效。 |

需要重新公开时，在资源管理页主动发布，核对新链接可下载且旧链接仍不可用。再重启应用并复查两条链接，确认后再分发新链接。

升级必须先有已验证可恢复的加密备份，记录旧/新构建hash及schema版本，停服务后替换二进制并验证配置和启动。schema已推进时不能仅换回旧二进制。2026-10-23开发演练已验证旧HEAD `8d322ca`到当前工作树的同schema升级及未推进schema时的可执行文件失败回退；不代表schema降级或正式候选升级验收。

原生SQLite备份恢复使用本目录`snapshot.py`，不能调用Compose卷脚本。固定布局操作及重试说明见下文；当前仍为开发验证，不代替完整候选/clean-host验收。

卸载服务：先stop/disable，删除精确unit文件后daemon-reload。默认保留配置、密钥和数据；只有明确确认销毁该实例数据后才定向删除，不能使用通配符或对共享路径清理。专用账号仅在确认无进程、无其他服务依赖后删除。

## 备份密钥和恢复密码文件

以下适用于固定目录的两种数据库与两种应用启动方式。使用 `age` / `age-keygen`，首次在独立保管位置生成密钥，已有密钥不要重新生成。示例假定该位置为受保护的 `/var/backups/gfp`；请将 identity 安全转存到离线介质，平时备份只需保存公开收件人，恢复时才需要取回私钥。仅有密文无法找回丢失的私钥。

```sh
age-keygen -o /var/backups/gfp/identity
AGE_RECIPIENT=$(age-keygen -y /var/backups/gfp/identity)
```

只在准备恢复时生成新密码文件。交互输入两次，避免终端回显、命令行记录及末尾换行。使用一个全新的强密码，以下默认服务用户为 `gfp`：

```sh
python3 -I - <<'PY'
import getpass, os, pwd, warnings
warnings.simplefilter('error', getpass.GetPassWarning)
value = getpass.getpass('New recovery password: ')
if not value.strip() or value != getpass.getpass('Confirm: '):
    raise SystemExit('Empty password or confirmation mismatch')
user = pwd.getpwnam('gfp')
fd = os.open('/etc/gfp-recovery-password', os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o400)
with os.fdopen(fd, 'wb') as stream:
    stream.write(value.encode('utf-8'))
    stream.flush()
    os.fchown(stream.fileno(), user.pw_uid, user.pw_gid)
PY
```

## 证据边界

### 仓库内原生 SQLite 工具（2026-10-19）

依赖Linux/root、Python 3.11+且具备`tarfile.data_filter`（含相应安全更新）、age、systemd、runuser及现有非root服务账号。入口直接检查标准库能力，不再机械要求3.12；Debian12自身尚未验收。不增加Python第三方依赖。将`snapshot.py`与同版`gfp.service`一起保存在root管理的部署目录；不要从可被其他用户写入的目录执行root脚本。

默认固定布局：`/etc/go-file-platform`（配置/所有密钥/TLS）、`/var/lib/go-file-platform`（SQLite及intake）、`/usr/local/lib/go-file-platform/gfp`（二进制），unit为`/etc/systemd/system/go-file-platform.service`，用户gfp。**此前示例安装名gfp.service需先停服务并改为go-file-platform.service**；不可同时保留两个启动入口。unit内容必须精确等于同版模板，无drop-in。`--instance NAME --user USER`只替换这些固定路径的basename和账号，不支持任意路径映射。

备份包括完整三目录、文件hash/大小/权限/属主类别及unit模板身份，采用age加密；拒绝symlink/hardlink/特殊文件/ACL及外置凭据路径。备份输出及identity/archive必须位于root拥有、不可被其他用户写入的祖先目录，文件root-only。备份目录与安装目录分开。

```sh
# AGE_RECIPIENT是公开recipient，不是私钥；输出必须尚不存在。
python3 -I deploy/systemd/snapshot.py backup --recipient "$AGE_RECIPIENT" --output /var/backups/gfp/snapshot.age
```

备份设置持久`/etc/go-file-platform.restore-pending`门禁后停止服务，checkpoint SQLite、核对完整性及前后文件清单，加密完成才移除门禁。成功和失败都不自动启动。成功后核对输出并显式`systemctl start go-file-platform.service`。失败保留phase=backup标记，可排除问题后用新的输出路径重新backup；本次创建的`.partial`会清理，预先存在的`.partial`则拒绝覆盖，须保留调查。锁文件留在/run防止并发操作，不应在操作运行时删除。

恢复要求三目录均不存在；工具不删除或覆盖现有实例。先另行保全旧目录及备份、停服务，保留现有精确unit和服务账号。新宿主必须先准备同版unit/账号，执行daemon-reload，尚不可启动。age identity放在安装目录外独立保管。

四种固定目录部署均须提前准备恢复密码文件。`restore` 和 `finalize` 先检查文件存在、使用三目录外的规范绝对路径、服务账号拥有且权限为 0400。缺失或权限不符时，先修正文件再重试原命令。后续密码内容及账号校验仍可能在 `ready` 阶段失败，此时只重试 `finalize`。

```sh
python3 -I deploy/systemd/snapshot.py restore --identity /var/backups/gfp/identity --archive /var/backups/gfp/snapshot.age --admin admin --password-file /etc/gfp-recovery-password
```

密码文件需服务用户拥有、0400、无ACL/symlink，祖先可被服务用户读取且不可被其他用户写入。工具不会打印密码，也不会删除调用者提供的密码文件；完成后由操作员删除。先完整解密/核对归档，再写持久phase=copying门禁，复制文件、恢复权限并同步，推进phase=ready；离线终结成功才删除门禁。正式unit不替换、不mask；ExecStartPre检查门禁，错误管理员、校验错误或终结失败不能开放listener。root仍不得绕过unit手动运行二进制。

若phase=ready终结失败，修正管理员/密码文件后：

```sh
python3 -I deploy/systemd/snapshot.py finalize --admin admin --password-file /etc/gfp-recovery-password
# 成功后才启动；验证旧凭据/链接失效和资源下载。
systemctl start go-file-platform.service
```

若phase=copying中断，不自动finalize，也不覆盖半恢复目录。保留门禁和三目录调查；需要重做时，先保持服务停止并由管理员把半恢复目录及标记移动到受保护的调查目录，再从原密文重新restore。若离线终结已提交但清标记前中断，重试必须使用另一新密码，不能复用快照或已提交恢复密码。不会把未知结果当成成功。

开发证据：`gfp-real-browser-1792424945115441700.log`直接调用仓库入口，通过unit漂移拒绝、篡改密文拒绝且不落地、错误管理员保持门禁且原unit不变、finalize重试，以及完整多账号/Token/Share/Publication/Derivative恢复和重启撤销检查。前三轮失败（锁目录权限、SQLite sidecar、密码祖先读取权限）保留日志，未放宽应用校验。该2026-10-19切片仅SQLite；后续MySQL能力和限制见[MYSQL.md](MYSQL.md)。未验证真实host reboot/断电/强杀、复制期自动恢复、跨宿主clean-host。

有限收口补证（2026-10-22）：`gfp-real-browser-1792680401188276500.log`验证加密进程失败后phase=backup阻断start，重新backup成功；合法加密但缺文件/hash错误归档不落地，copying阶段拒绝finalize且标记不变。原子标记改用随机独占临时文件，仓库内`python3 -I deploy/systemd/snapshot_test.py`检查旧临时文件/symlink不影响重试或改变其他文件。完整HTTPS恢复回归及清理继续通过；首轮仅夹具reset-failed调用失败（1792680311056876500）保留。该copying检查是状态拒绝验证，不是强杀/断电模拟。

最终SQLite回归（2026-10-23）：共享工具扩展MySQL后，`gfp-real-browser-1792688352605092700.log`重跑上述完整HTTPS恢复、负向门禁、多账号/Derivative/链接撤销及清理通过；默认SQLite/systemd入口保持可用。

2026-10-18原生恢复开发补证：HTTPS隔离服务停机后将数据、全部五个密钥、TLS证书/私钥、配置和当前二进制连同逐文件SHA-256清单打包并age加密。篡改密文拒绝，删除原数据和控制目录后解密校验、重建权限，离线restore-rebind后旧密码/Session返回401，新密码下载正文一致。证据 `gfp-real-browser-1792293620786565500.log`。

多账号续验 `gfp-real-browser-1792294755115063600.log`：恢复前验证管理员、普通用户Session及普通用户scoped Token上传、文件Share和Publication匿名下载可用。恢复后及再次服务重启后，旧两账号密码/Session和Token均401，旧Share详情/metadata/下载及公开原图均404；新管理员下载正文一致。离线SQL确认普通账号reset_required、管理员无需重置、Publication head为空。

图片/文件夹续验 `gfp-real-browser-1792295851983405100.log`：真实上传PNG并创建thumbnail，备份前核对Derivative数据库大小/SHA-256及磁盘正文；文件夹Share匿名entries及图片直链可读。恢复后Derivative关系与字节保持一致；恢复后及再次服务重启后，原图所有者下载一致，旧文件夹Share详情/metadata/entries及图片直链均404。未单独验证thumbnail HTTP预览端点。

恢复门禁续验 `gfp-real-browser-1792296717515492600.log`：将恢复期间的mask置于`/etc/systemd/system/唯一测试unit.service`而非/run。不存在的恢复管理员使离线终结精确退出1并匹配凭据终结失败；daemon-reload后仍LoadState=masked、start拒绝、服务inactive且端口未监听。随后有效终结成功仍保持mask，完成SQL核对后才解除并运行全部恢复回归。持久mask及隔离资源最终定向清理通过。

以上2026-10-18记录为仓库外夹具的历史证据；2026-10-19仓库入口已改为持久标记配合unit ExecStartPre，保留正式unit，见前述操作章节。正式恢复验收、真实host reboot/断电及独立目标仍待完成。

隔离演练用唯一unit、专用无登录账号及StateDirectory，调用生产install/serve和真实HTTP接口。源码归档SHA-256保存在仓库外日志；构建携带历史HEAD元数据，属于工作树开发版本。演练直接读取本目录unit与HTTP/HTTPS配置模板，仅替换隔离账号、路径及端口/allowlist地址。绑定0.0.0.0，客户端来自本机回环；跨机局域网、系统默认目录及开机自启未计通过。MySQL/代理后续证据如下，独立clean-host仍未测试。

## 2026-10-23 代理与升级开发证据

- Nginx固定digest容器复用`deploy/examples/proxy/nginx.conf`，仅替换隔离证书/authority/端口：TLS回环入口转发到应用HTTP `127.0.0.1`，应用只信任代理`/32`。真正后端探针确认伪造Forwarded/X-Real-IP/X-Forwarded-Host清除、XFF覆盖为回环客户端、XFP=https和精确Host；真实应用恢复回归及Share日志脱敏通过，证据`gfp-real-browser-1792684129456975600.log`。未验证外部客户端地址、Caddy或HTTPS真实浏览器。
- 同schema升级证据`gfp-real-browser-1792684327110423100.log`：真实旧HEAD构建初始化和上传；替换成退出77的可执行文件后精确核对systemd退出状态，恢复旧文件下载hash一致，再原子换当前工作树文件并核对version/hash/配置/完整恢复回归。没有修改冻结迁移/checksum，不证明schema降级。
- MySQL两种应用启动方式及归档版本限制详见[MYSQL.md](MYSQL.md)。所有演练隔离资源有定向清理回执；不同归档的记录不拼作同一正式候选。
