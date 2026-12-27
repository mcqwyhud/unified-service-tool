# 配置目录

providers/<name>/provider.yaml 定义供应商、API 地址和认证配置。每个 workflows/<operation>.yaml 定义一个 HTTP 操作；可选的 composed_workflows/<name>.yaml 定义多步骤流程。JSON 请求体模板位于供应商目录内。

供应商 discover 最终必须输出统一 `products` 商品目录；`offers` 仅可作为组合工作流内部收集供应商原始响应的变量名。商品/SKU 聚合由 YAML 声明。字段规范见 [统一目录模板规范](../docs/CATALOG_TEMPLATES.md)。规范由文档定义，供应商 workflow 使用现有 mapping、defaults、enrichments 和组合工作流能力输出标准 JSON；不需要在 UST 运行时加载模板。

直接编辑本目录中的 credentials.yaml，填写实际使用的供应商凭证；未使用的字段默认留空。该文件是正式配置文件，会随项目提交，不再使用示例文件。运行 ust providers validate 检查配置；ust providers list 查看配置状态。

详细格式见 [PROVIDER_FORMAT](../docs/PROVIDER_FORMAT.md)，工具入口见 [TOOL_CONTRACT](../docs/TOOL_CONTRACT.md)。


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
