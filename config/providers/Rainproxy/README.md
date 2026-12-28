# Rainproxy Dedicated ISP

本供应商的工作流最终输出均使用统一数据契约：根节点为 `data`，定义见 [contracts/data.yaml](../../../contracts/data.yaml)。各操作的最终输出由 YAML `output` 声明。

## 官方来源

- [Rainproxy Public API OpenAPI 规范](https://b2.rainproxy.io/api/v1/openapi)
- [Rainproxy API 集成说明](https://rainproxy.io/)
- [Dedicated ISP 产品说明](https://rainproxy.io/products/isp-proxies)
- [服务条款](https://rainproxy.io/terms-of-service)
- [Reseller Program](https://rainproxy.io/reseller)

API Base URL：`https://b2.rainproxy.io/api/v1`。认证使用 Bearer Public API Key。

## 已配置操作

- `discover`：GET `/isp/pools?days=...`，按 1、7、30 天读取 ISP 池、库存、价格表和批量折扣。组合工作流保留响应根级的 currency、prices、volume_discounts，并把真实池记录组织为 `data` 中的稀疏规格目录。
- `purchase`：POST `/isp/orders`，传入 pool、days、quantity。输出包含 order_id、plan_id、status、ISP、天数、数量、单价、实际扣款和钱包余额。

采购状态需按官方语义解释：`active` 表示 IP 已就绪，`processing` 表示订单已扣款但仍在配置中。返回 `plan_id` 不能被误认为订单编号；`order_id` 才是订单标识。需要后续确认时可查询官方 `GET /isp/orders/{id}`。

## 尚未配置的资源操作

- 官方 `GET /plans` 返回当前账户的计划列表；目前尚未将计划与每条静态 IP 的标准资源记录及连接信息完整关联。
- 连接串可通过 `POST /proxy-strings` 生成，但当前配置尚未把代理串解析为标准 host、port、username、password 和 protocol 字段。
- 官方取消接口会关闭续费，但 IP 仍可使用至当前到期日且不退款，不等于立即释放资源，因此不配置为 `release`。
- 再次订购同一 ISP 不保证续费原 IP，不映射为 `renew`。

因此当前不能将 Rainproxy 静态 ISP 商品线路自动启用标准自动履约。补齐计划、订单、代理连接串关联及客户隔离后，再评估启用。

## 商业使用限制

技术上能够发现和采购不代表获得转售许可。Rainproxy 服务条款对转售、再许可和重新分发访问权限设有限制；若将资源作为面向终端用户的销售商品，必须先与 Rainproxy 确认并签署适用的书面 reseller agreement。

API Key 只保存在本地凭证文件，不得提交到仓库。本配置尚未执行真实购买或真实账户端到端验证。
