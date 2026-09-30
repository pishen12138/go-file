# Upstream Baseline

本项目基于 `go-file` 的 MIT 代码建立独立维护分支。

当前产品方向和范围见 `docs/product-requirements.md`。固定上游 README、旧控制器和旧数据模型仅作为来源与交互参考，不定义 V1 功能或安全边界。

## Repository Mapping

- `origin`: `https://github.com/pishen12138/go-file`
- `upstream`: `https://github.com/songquanpeng/go-file`
- upstream default branch: `master`
- frozen baseline commit: `825fd7f404df93f38a7c100841dc9cc43f8b906b`
- frozen baseline tree: `0c5af270f81403c56f298932a8c1b74b82766b74`
- local baseline branch: `work/m0-baseline-audit`

`upstream` 仅用于读取和审计，不允许直接推送。任何上游同步必须固定提交，审查源码、依赖、许可证、迁移和 API 兼容性，并对同步后的新提交重新执行完整门禁。

## Baseline Status

固定基线已在 `20260723T173237Z-m0-closeout` 执行批次重建 Windows Go 1.26.4、Linux Go 1.19.13 和 Docker/MySQL/Redis/应用启动原始记录；`20260726T033739Z-m0-signoff` 是用于生成脱敏、全量 inventory 的历史签署候选包。Windows/Linux 命令和 Docker 功能执行成功；其 manifest/独立证明与旧双人规则只描述历史证据，不是新候选的规范 prerequisite，也不得按 `SOLO_COOLOFF` 重签。Docker 默认 builder 缓存因无法与既存缓存安全分离而始终保持 `NOT_PROVEN`。无论构建是否可复现，固定基线均不满足公网部署要求。主要阻断包括固定默认管理员密码、明文密码和 Token、空密码登录、对象级授权缺失、CSRF、上传和文件路径旁路、数据库迁移不可审计、可达 Go 标准库漏洞、硬编码 Token 形状值、GPL/未知许可证资产及不可复现供应链。

详细证据见 `docs/audits/m0-baseline-audit.md`。

## License

上游根许可证为 MIT，原版权和许可证文本保留在 `LICENSE`。发布前仍须补齐所有 Go 依赖、前端库、图标、脚本、容器基础镜像和构建工具的第三方许可证清单。当前嵌入式前端资产包含非 MIT 组件，不能把完整发布物简单声明为“仅 MIT”。
