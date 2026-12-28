# UpCloud Provider

VPS 目录发现输出遵循 [VPS 统一输出契约](../../../docs/catalog-templates/vps.md)。
官方 API 文档：

- [UpCloud API - Server](https://developers.upcloud.com/api/1.3/server)
- [UpCloud API - Plan](https://developers.upcloud.com/api/1.3/plan)
- [UpCloud API Token 认证指南](https://upcloud.com/docs/guides/getting-started-upcloud-api/)

## 认证

在 UpCloud 控制台创建 API Token，并写入 config/credentials.yaml：

```yaml
schema_version: "1"
providers:
  upcloud:
    main:
      token: "ucat_..."
```

使用 Bearer Token。真实 Token 只保存在本地 credentials.yaml，该文件已被 Git 忽略；程序不从环境变量读取 API 凭据。

## 地区标准化

`discover` 的 `parameters.zone` 使用 UpCloud zone ID。字段元数据将官方列出的 zone ID 映射为中文城市名，并将同一城市的不同机房（例如 `fi-hel1`、`fi-hel2`）归一到同一个标准地区值；原始 zone ID 仍保留在 SKU 规格中，采购请求继续使用原始 zone ID。映射依据：[UpCloud API Zones](https://developers.upcloud.com/api/1.3/zone) 和 [UpCloud Locations](https://upcloud.com/docs/getting-started/locations/)。

## 当前配置的操作

- `discover`：必须通过 `input.parameters.zone` 指定数据中心区域；先请求 `GET /1.3/plan` 读取套餐目录，再按 zone 请求 `GET /1.3/price`，将价格合并到统一标准目录 `products`，每个套餐作为商品并包含对应 SKU。规格按 VPS 契约统一输出 `cpu_cores`、`memory_value/memory_unit`、`storage_value/storage_unit`、`storage_type` 和 `region_code`；商品使用 `id/name/template/type/attributes/skus`；采购成本、币种和计价单位位于 SKU 的 `purchase_price`、`purchase_currency`、`purchase_unit`。价格币种取自账户，计价周期为小时。
- `purchase`：`POST /1.3/server`，使用独立 JSON 模板构造服务器和系统盘。
- `resource_get`：`GET /1.3/server/{uuid}`，按 UUID 查询服务器。
- `release`：`DELETE /1.3/server/{uuid}`，成功状态为 HTTP 204。
- 没有 `renew.yaml`：当前不声明独立续费能力。

## 创建操作输入示例

作为 `provider.execute` 的输入（示例值须替换为账户可用值）：

```json
{
  "provider_id": "upcloud",
  "operation": "purchase",
  "idempotency_key": "upcloud-create-001",
  "input": {
    "offer": {"product_id": "plan-id"},
    "parameters": {
      "zone": "fi-hel1",
      "title": "node",
      "login_username": "upclouduser",
      "ssh_keys": ["ssh-ed25519 AAAA..."],
      "template_storage_uuid": "template-uuid",
      "storage_size": 25,
      "storage_tier": "maxiops"
    }
  }
}
```

说明：

- UpCloud 官方文档说明所有套餐均可用于所有 zone，但价格可能因 zone 而异；zone 由调用方通过 `parameters.zone` 指定。
- `template_storage_uuid` 必须是账户可访问、可用于克隆的存储模板 UUID。
- `storage_size` 使用 API 所需的数值类型；模板会保留数字类型。
- `ssh_keys` 是 SSH 公钥字符串数组。
- `metadata: yes` 按官方创建示例启用 metadata 服务；本配置没有虚构 user_data 字段。
- UpCloud 官方提供 `GET /1.3/price`，可通过 `zone` 查询参数筛选地区；返回 `prices.currency` 和按 zone 分组的资源价格。固定套餐价格以 `server_plan_<套餐名称>` 形式出现在对应 zone 的价格对象中，按小时计价。价格币种来自调用账户，而不是固定 USD。详见 [UpCloud Pricing API](https://developers.upcloud.com/api/1.3/price) 与 [官方计价说明](https://developers.upcloud.com/1.3/4-pricing/)。
- `discover` 的输入需要 `parameters.zone` 以查询地区价格。跨供应商选择和价格比较由调用方负责。

## 释放注意事项

UpCloud 官方 API 要求服务器处于 stopped 状态才能删除。如果服务器仍处于 started 状态，删除请求可能被 UpCloud 拒绝（HTTP 409）。调用方应先核对状态；UST 不会自动执行 stop。

该 DELETE API 默认不删除附属 storage；因此释放服务器不等于删除所有磁盘/备份。需要单独核对存储和备份的保留策略。本配置不擅自添加 `storages=true` 或备份删除参数。

本配置来自官方 API 文档的静态映射，已通过本项目配置加载与模板结构验证；尚未使用真实 UpCloud 账户进行端到端采购/释放。
