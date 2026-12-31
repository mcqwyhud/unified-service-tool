# Rainproxy Dedicated ISP

本供应商工作流最终输出使用统一数据契约：根节点为 `data`，定义见 [统一输出契约示例](../../../contracts/data.yaml)，规则见[契约规范](../../../docs/reference/OUTPUT_CONTRACT.md)。所有操作的输出结构由 YAML `output` 声明。

## 官方来源

- [Rainproxy Public API OpenAPI 规范](https://b2.rainproxy.io/api/v1/openapi)
- [Rainproxy API 集成说明](https://rainproxy.io/)
- [Dedicated ISP 产品说明](https://rainproxy.io/products/isp-proxies)
- [服务条款](https://rainproxy.io/terms-of-service)
- [Reseller Program](https://rainproxy.io/reseller)

API Base URL：`https://b2.rainproxy.io/api/v1`。认证使用 Bearer Public API Key。官方限速为每分钟 120 次请求，其中代理连接生成接口每分钟最多 30 次。

## 已配置操作

| 操作 | API / 用途 |
|---|---|
| `discover` | GET `/isp/pools`，按 1、7、30 天查询 ISP 池、库存和价格；最终输出使用标准字段 `duration`（ISO 8601 Duration） |
| `isp_locations` | GET `/isp/locations`，查询国家/城市类别、价格和库存 |
| `plans` | GET `/plans`，查询当前账户套餐、用量、到期和自动续费状态 |
| `plan_usage` | GET `/plans/{id}/usage`，查询套餐用量汇总和是否提供历史曲线 |
| `plan_usage_history` | 同一端点读取历史曲线，仅在 `history_available=true` 时调用 |
| `account_get` | GET `/account`，查询钱包余额和币种 |
| `locations` | GET `/locations`，查询套餐可用国家 |
| `locations_by_country` | GET `/locations`，查询指定国家的州和城市 |
| `locations_postcodes` | GET `/locations/postcodes`，按国家和地点前缀搜索可定位邮编 |
| `locations_zips` | GET `/locations/zips`，按偏移分页查询当前在线邮编区域库存 |
| `isp_subnets` | GET `/isp/subnets`，查询共享 ISP 子网和 IP 数量 |
| `isp_subnet_get` | GET `/isp/subnets?subnet=...`，查询指定共享子网内的 IP 地址 |
| `purchase` | POST `/isp/orders`，支持 pool、country 或 city 方式下单 |
| `order_get` | GET `/isp/orders/{id}`，查询订单状态 |
| `generate` | POST `/proxy-strings`，为已有 plan_id 生成代理连接字符串 |
| `cancel` | POST `/isp/ips/{id}/cancel`，取消指定 ISP IP 的续费 |
| `cancel_undo` | DELETE `/isp/ips/{id}/cancel`，撤销取消操作 |

`plans` 输出将套餐剩余有效天数标准化为注册字段 `duration`（ISO 8601 Duration，例如 `P7D`），到期日期仍单独保留；采购与地区报价输出的租用期限也使用 `duration`。`plans` 输出不包含 API 返回的登录密码；代理连接凭据只通过用户明确调用的 `generate` 操作返回。生成连接时使用 `plans` 返回的套餐编号。

## 订单和生命周期语义

- ISP 订单 `active` 表示 IP 已就绪，`processing` 表示订单已付款但仍在配置，`failed` 表示未交付。
- `order_id` 是订单编号，`plan_id` 是实际套餐/单个 IP 的资源编号，两者不能混用。
- `cancel` 使用 plan_id。取消后 IP 仍可用至当前到期日，不退款，并关闭续费。
- `cancel_undo` 只保留 IP，不会重新开启自动续费；需要恢复自动续费时须在供应商控制台单独开启。
- 重新购买相同 ISP 不等于续费原 IP；当前没有将其映射为 `renew`。

## 尚未配置的官方 API

当前尚未接入套餐密码重置和子用户管理等端点。密码重置会使旧代理连接失效，属于有影响的凭证变更；子用户操作涉及创建、邀请、停用和删除，后续应按明确的权限与风险策略单独接入。

## 商业使用限制

技术上能够发现和采购不代表获得转售许可。Rainproxy 服务条款对转售、再许可和重新分发访问权限设有限制；若将资源作为面向终端用户的销售商品，必须先与 Rainproxy 确认并签署适用的书面 reseller agreement。

API Key 只保存在本地凭证文件，不得提交到仓库。本配置尚未执行真实购买或真实账户端到端验证。
