# 文档导航

首次试用请准备隔离的 Linux 测试机和可以丢弃的数据。开发版尚未批准用于公网、生产数据或正式发布。

| 我想做什么 | 从这里开始 |
|---|---|
| 从源码装好并登录 | [新手部署教程](deployment.md)：构建、安装、远程访问、排错、备份和停用 |
| 上传、分享、发图、看统计 | [第一次使用](usage.md) |
| 管理服务、配置证书或反向代理 | [固定目录运维手册](../deploy/systemd/README.md) |
| 使用 Docker Compose | [SQLite](../deploy/systemd/SQLITE-COMPOSE.md) · [Oracle MySQL 8.4](../deploy/systemd/MYSQL.md) |
| 接入上传工具或写客户端 | [API 说明](api-v1.md) · [OpenAPI](openapi-v1.yaml) · [图片上传](api-v1.md#p7-b-图片上传与图床合同) |
| 确认哪些环境测过 | [支持矩阵](support-matrix.md) · [开发记录](development-plan.md) |
| 反馈缺陷或修改代码 | [贡献指南](../CONTRIBUTING.md) · [安全反馈](../SECURITY.md) |

## 维护者参考

[产品需求](product-requirements.md) 定义 V1 范围；[领域模型](domain-model.md)、[安全模型](security-model.md) 和 [界面计划](fluent-v3-plan.md) 分别说明数据、权限和交互。计划中的功能不代表已经交付。

再分发前阅读 [上游归属](../UPSTREAM.md)、[许可证](../LICENSE)、[第三方声明](legal/THIRD_PARTY_NOTICES.md) 和 [Debian 运行包说明](legal/LICENSES-DEBIAN-RUNTIME.md)。

## 旧资料如何使用

[旧版交接](HANDOFF.md)、[治理档案](governance/README.md) 和 [上游 README](upstream-readme-historical.md) 供追溯。维护已有 quickstart 或 managed 实例时，先核对[旧布局说明](../deploy/README.md)。不同布局的卷、快照、脚本不可互换。
