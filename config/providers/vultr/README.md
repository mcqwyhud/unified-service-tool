# Vultr

VPS 目录发现输出遵循 [VPS 统一输出契约](../../../docs/catalog-templates/vps.md)。
配置位于本目录。凭证通过 `config/credentials.yaml` 的 vultr/main 配置，勿提交真实密钥。

- discover：VPS 套餐目录，输出标准 `products` 数组，每个套餐为商品并包含 SKU；按 VPS 契约统一输出 `cpu_cores`、`memory_value/memory_unit`、`storage_value/storage_unit`、`traffic_value/traffic_unit` 和 `available_region_codes`；采购成本、币种和计价单位位于 SKU 的 `purchase_price`、`purchase_currency`、`purchase_unit`。
- 地区代码映射依据 Vultr 文档中的 RegionID/location 示例；已知代码显示中文并归一化为稳定地区值，未知代码仍保留原始值。参考：[Vultr Regions API 使用说明](https://docs.vultr.com/how-to-establish-a-private-connection-between-vultr-and-amazon-web-services-aws) 与 [Vultr RegionID 示例](https://docs.vultr.com/vultr-server-status-json-endpoints)。
- os_list、list、resource_get：只读查询
- purchase：创建实例（write）
- release：删除实例（destructive，可能不可逆）

使用 `provider.call`、`provider.execute` 或 `provider.destroy`，输入字段参见对应 YAML 与 JSON 模板。删除前由调用方核实实例 ID、备份和授权。结果未知时先查询供应商，不自动重试。
