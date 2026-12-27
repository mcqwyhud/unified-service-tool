# Rainproxy 配置说明

当前仅接入官方 Public API 已明确记录的静态 Dedicated ISP IP 购买流程。

## 凭证

在 `config/credentials.yaml` 中配置：

```yaml
schema_version: "1"
providers:
  rainproxy:
    main:
      token: "你的 Rainproxy Public API Key"
```

API Key 需要在 Rainproxy Dashboard 的 Public API 页面创建；官方当前说明 API Key 可在首次购买后获取。请求使用 Bearer Token。

## 已配置操作

- `discover`：必须通过 `input.parameters.days` 指定查询天数，查询可购买的 Dedicated ISP 池；最终通过组合工作流按资源池聚合为 `products`，1、7、30 天分别成为 SKU。官方 `/isp/pools` 响应还会在顶层返回按期限区分的 `prices` 价格矩阵；UST Runtime 已支持通过通用 `join` 关联独立响应数组，但本 Provider 仍需根据真实 API 响应样例确认价格矩阵的关联键和期限字段后，才能配置该关联。当前 SKU 暂不输出采购价格，不得把缺失价格解释为免费或自行推算。
- `purchase`：按池、天数和数量下单。支付从 Rainproxy 钱包余额扣除。

购买参数：
- `input.parameters.days`：必填，官方 API 支持 1、7、30 天。
- `input.quantity`：必填，数量 1–500。
- `input.parameters.pool`：由 discover 返回的 ISP pool 标识；总控将其作为 SKU 的供应商参数保存，并在 purchase 时传入。

当前标准住宅 IP 履约仍不能启用 Rainproxy：官方公开 API 虽提供 `GET /plans` 和 `POST /proxy-strings`，但现有 UST 标准资源列表契约要求逐条返回 host、port、username、password、protocol、status 和 expiry。Rainproxy 的公开接口需要额外生成并解析代理字符串，当前 UST 尚未完成这一标准化适配。总控转换只能生成禁用草稿，不得启用销售。

## 暂未配置的操作

- `resource_get`：官方公开 API 的 `GET /plans` 是列表接口，没有单个 plan 的详情接口；当前 Runtime 没有通用集合结果按 ID 选取能力，不能安全地伪装成单资源查询。
- `renew`：官方说明延长静态 ISP IP 使用期的方式是再次订购同一 ISP；没有确认这是延长原 IP，而非新分配，因此不映射为续费。
- `release`：官方取消接口会关闭续费，但 IP 仍可使用至当前到期日且不退款，不符合立即终止资源的释放语义；因此不配置 release。

官方文档：
- https://b2.rainproxy.io/api/v1/openapi

本配置未执行真实购买，也未进行真实账户 API 验证。不要用真实账户进行未经授权的下单测试。
