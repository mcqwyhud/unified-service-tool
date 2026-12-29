# UpCloud Provider

本供应商所有工作流的最终输出均使用统一数据契约：根节点为 `data`，定义见 [统一输出契约示例](../../../contracts/data.yaml)，规则见[契约规范](../../../docs/OUTPUT_CONTRACT_TEMPLATES.md)。单次操作和目录组合工作流均由 YAML 声明最终输出。

## 官方文档

- [UpCloud API - Server](https://developers.upcloud.com/api/1.3/server)
- [UpCloud API - Plan](https://developers.upcloud.com/api/1.3/plan)
- [UpCloud API - Price](https://developers.upcloud.com/api/1.3/price)
- [UpCloud API Zones](https://developers.upcloud.com/api/1.3/zone)
- [API Token 认证指南](https://upcloud.com/docs/guides/getting-started-upcloud-api/)

认证使用 Bearer API Token。真实 Token 只保存在本地 `config/credentials.yaml`。

## 已配置操作

- `discover`：GET `/1.3/plan` 读取套餐目录，再按 `input.parameters.zone` 调用 GET `/1.3/price` 获取该区域价格。输出 `data` 稀疏目录，规格维度包括 CPU、内存、存储容量、存储类型、区域和公网流量额度；采购价格、币种和小时计价单位按 SKU 输出。内存单位按官方 API 保留 MiB，存储单位保留 GiB，公网流量额度保留 GB。
- `purchase`：POST `/1.3/server` 创建云服务器。返回服务器 UUID 和 `provisioning` 状态；HTTP 202 表示异步创建已受理，不代表服务器已进入 started 状态。
- `resource_get`：GET `/1.3/server/{uuid}` 查询服务器详情。
- `release`：DELETE `/1.3/server/{uuid}`，成功返回 HTTP 204；输出保留输入资源 ID 和 released 结果。
- 未配置独立 `renew` 操作。

## 地区与采购输入

`discover` 的 `parameters.zone` 使用 UpCloud zone ID。输出中的 `region_code` 保留原始 zone ID；中文名称仅用于展示。UpCloud 套餐可用于多个 zone，但价格可能因 zone 而异，因此按指定 zone 查询价格。

创建请求中的 `template_storage_uuid` 必须是账户可访问且可用于克隆的模板存储 UUID；`ssh_keys` 是公钥字符串数组；存储大小保留数字类型。

## 释放注意事项

官方 API 要求服务器处于 stopped 状态才能删除；started 状态可能被拒绝（HTTP 409）。UST 不会自动 stop 服务器。删除服务器也不一定删除关联存储和备份，本配置不擅自启用存储或备份删除参数。

配置静态校验不等于真实账户验证。本目录尚未执行真实账户采购或释放。
