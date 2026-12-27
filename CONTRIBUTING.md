# 开发与贡献

普通问题请附提交号、系统、浏览器、数据库、部署方式、最小复现步骤和预期结果。涉及安全或隐私时按[安全反馈](SECURITY.md)处理。

## 从哪里读代码

- `main.go` → `internal/startup` 负责命令、配置及启动；`internal/secureapp` 处理 HTTP，`internal/authn` 负责身份、权限及相关业务。根目录旧 `controller`、`model`、`router`、`middleware`、`common` 仅供追溯；`main_test.go` 检查运行时依赖边界。
- `web/src` 是 Vue 3 源码。`internal/webui/assets` 包含页面外壳和嵌入资源，`vue.js`、`vue.css` 由构建生成，勿手改。
- `deploy/systemd` 包含固定目录部署模板和恢复工具。改接口时同步核对 [API](docs/api-v1.md)、[OpenAPI](docs/openapi-v1.yaml) 和前端调用。数据库修改须兼顾 SQLite 和 Oracle MySQL 8.4，保留已冻结迁移。

## 本地检查

Linux amd64、Go 1.26.12、CGO 和 GCC 的准备见[部署教程](docs/deployment.md)。在仓库根目录运行：

```sh
go test ./...
go test -race -timeout=20m ./...
go vet ./...
python3 -B deploy/systemd/init_keys_test.py
python3 -I -B deploy/systemd/snapshot_test.py
git diff --check
```

前端使用 Node.js 24.16.0 和 npm 11.13.0。在单独的开发副本中执行：

```sh
cd web
npm ci --ignore-scripts
npm test
npm run build
npm run test:browser
```

浏览器测试需要 Chromium，找不到时设置 `BROWSER_BIN` 为可执行文件路径。构建后复核生成文件和[第三方声明](docs/legal/THIRD_PARTY_NOTICES.md)中的 SHA-256。生成安装包时另用干净的 Git 副本，构建器也会拒绝 `node_modules` 等忽略文件。

提交前说明改动目的、用户可见影响、测试结果和未覆盖环境。普通单测不会证明双库、实机部署或恢复均已通过。请勿提交测试数据、私钥、凭据或未脱敏截图。不要假定远端工作流会自动执行。
