# 配置目录

providers/<name>/provider.yaml 定义供应商、API 地址和认证配置。每个 workflows/<operation>.yaml 定义一个 HTTP 操作；可选的 composed_workflows/<name>.yaml 定义多步骤流程。JSON 请求体模板位于供应商目录内。

所有业务共用一套统一数据输出契约，根节点为 `data`。数据集合、属性定义和值、可选规格定义、数据列定义及稀疏数组行均由 workflow YAML 的 `output` 表达式组织；不同业务可以定义各自的数据集合和供应商专属字段；正式通用字段的编号与语义必须复用统一字段注册表，不得各自定义同义字段。完整规则见 [统一输出契约规范](../docs/reference/OUTPUT_CONTRACT.md)，完整示例见 [统一输出契约 YAML 示例](../contracts/data.yaml)，字段标准见 [统一字段注册入口](../contracts/fields/registry.yaml) 和 [字段注册规则](../contracts/fields/README.md)。该文档供使用者和 AI 生成、审查 YAML 时参考；Runtime 不加载契约模板。

在本地 `config/credentials.yaml` 中填写实际使用的供应商凭证；未使用的字段留空。该文件属于本地敏感配置，**不得提交真实凭证到 Git**。运行 `ust providers validate` 检查配置；运行 `ust providers list` 查看配置状态。

详细格式见 [PROVIDER_FORMAT](../docs/reference/PROVIDER_FORMAT.md)，工具入口见 [TOOL_CONTRACT](../docs/reference/TOOL_CONTRACT.md)。


## 供应商展示资料

每个 `provider.yaml` 的 `provider` 下可配置以下非凭证资料，供 `ust providers list` 和总控供应商卡片使用：

- `description`：供应商简介。
- `website`：官方网站链接，使用完整 HTTP(S) URL。
- `logo_url`：可选 Logo 图片 URL；留空时总控使用默认图标。
- `product_types`：产品类型列表，例如 `vps`、`residential_ip`、`domain`。

示例：

```yaml
provider:
  id: vultr
  name: Vultr
  description: 全球云计算服务商，提供云服务器、裸金属和网络服务。
  website: https://www.vultr.com
  logo_url: ""
  product_types: [vps]
```

这些字段仅用于展示，不影响供应商请求、资源发现或凭证配置。产品类型标签不代表资源已发现或已启售。
