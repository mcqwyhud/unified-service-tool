# 供应商配置清单

仓库当前包含以下供应商配置：

- Vultr
- UpCloud
- 阿里云 ECS
- 阿里云域名
- OnesProxy 动态住宅
- OnesProxy 静态住宅
- Rainproxy
- example（示例配置）

各供应商实际支持的操作以对应目录中的 `workflows/` 文件为准；可使用 `ust providers list` 查看当前安装的供应商及操作。

## Discover 目录

Discover 目录模板、各供应商的模板对应关系及字段覆盖情况统一维护在 [供应商统一目录模板索引](CATALOG_TEMPLATES.md)，本文件不重复维护映射表。

注意：存在供应商配置不代表已配置 discover，也不代表真实账户端到端验证通过。阿里云域名当前配置的是域名注册采购工作流，并未配置 discover 工作流。供应商 API 的响应、费用和异步状态以实际结果为准；example 使用示例地址。
