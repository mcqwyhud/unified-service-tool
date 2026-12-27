# 配置目录

providers/<name>/provider.yaml 定义供应商、API 地址和认证配置。每个 workflows/<operation>.yaml 定义一个 HTTP 操作；可选的 composed_workflows/<name>.yaml 定义多步骤流程。JSON 请求体模板位于供应商目录内。

供应商 discover 响应映射可参考 [统一目录模板规范](../docs/CATALOG_TEMPLATES.md)。规范由文档定义，供应商 workflow 使用现有 mapping、defaults 和 enrichments 能力输出统一 JSON；不需要在 UST 运行时加载模板。

复制 credentials.example.yaml 为 credentials.yaml，填写本地凭证并限制文件权限。不要提交凭证。运行 ust providers validate 检查配置；ust providers list 查看配置状态。

详细格式见 [PROVIDER_FORMAT](../docs/PROVIDER_FORMAT.md)，工具入口见 [TOOL_CONTRACT](../docs/TOOL_CONTRACT.md)。
