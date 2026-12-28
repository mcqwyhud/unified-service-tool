# Rainproxy 配置说明

本目录的目录发现输出遵循 [住宅 IP 统一输出契约](../../../docs/catalog-templates/residential-ip.md)。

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

- `discover`：必须通过 `input.parameters.days` 指定查询天数，查询可购买的 Dedicated ISP 池；最终通过组合工作流将资源池与期限组织为住宅 IP 统一契约的 `catalog → data` 稀疏索引结构；`duration_days` 按 integer 输出。国家、城市、ISP、ASN 与期限按住宅 IP 契约放入稀疏组合的维度或组合字段；国家原始英文名称保留在 `country_name`，通过 `field_definitions.options` 提供中文展示和已确认的标准国家代码，未知值不猜测。单次响应的根级 `currency`、`prices` 和 `volume_discounts` 通过通用根字段映射保留；循环收集时要求这些根级字段在各次响应中一致，并只保留一份，输出在 `catalog.pricing` 中，不复制到每条组合记录。`prices` 是按 `days` 区分的全局单 IP 价格表，`volume_discounts` 是按 `from_ips` 定义的数量折扣规则；两者均保留原始结构。当前组合记录暂不输出采购价格，尚未把共享价格矩阵与组合记录自动 Join，也不计算折后采购价。真实 API 响应确认各期限价格表的一致性、计价单位和账户实际语义后，再决定是否通过通用 Join 关联；不能把缺失价格解释为免费或自行推算。官网公开目录价不能替代 API 的账户级采购报价。
- `purchase`：按池、天数和数量下单。支付从 Rainproxy 钱包余额扣除。

购买参数：
- `input.parameters.days`：必填，官方 API 支持 1、7、30 天。
- `input.quantity`：必填，数量 1–500。
- `input.parameters.pool`：由 discover 返回的 ISP pool 标识；总控将其作为 SKU 的供应商参数保存，并在 purchase 时传入。

当前标准住宅 IP 履约仍不能启用 Rainproxy：现有 UST 标准资源列表契约要求逐条返回 host、port、username、password、protocol、status 和 expiry。Rainproxy 公开 API 需要组合查询订单/计划并调用 `POST /proxy-strings` 生成连接串；当前尚未完成可验证的资源列表、订单归属过滤及连接串标准化适配。因此总控目录导入只能新增默认禁用的 SKU，不得启用销售。

## 暂未配置的操作

- `resource_get`：官方公开 API 的 `GET /plans` 是列表接口，没有单个 plan 的详情接口；当前 Runtime 没有通用集合结果按 ID 选取能力，不能安全地伪装成单资源查询。
- `renew`：官方说明延长静态 ISP IP 使用期的方式是再次订购同一 ISP；没有确认这是延长原 IP，而非新分配，因此不映射为续费。
- `release`：官方取消接口会关闭续费，但 IP 仍可使用至当前到期日且不退款，不符合立即终止资源的释放语义；因此不配置 release。

官方文档：
- https://b2.rainproxy.io/api/v1/openapi

商业使用限制：Rainproxy 服务条款规定，代理、账户和 API 默认供客户自用，未经书面 reseller agreement 不得转售、再许可或重新分发访问权限。Rainproxy 已公开提供 Reseller Program，支持按客户创建 sub-user、独立用量管理、API 自动化及协商批发价，并明确列出 ISP Proxies 为可转售产品。若 UST / SUI-Master 计划将 Rainproxy 资源作为面向终端用户的销售商品，应先联系 Rainproxy 签署书面 reseller agreement，并确认账号、子用户、客户隔离、价格及 API 权限。技术上可发现或采购不代表已取得转售许可。

官方商业资料：
- Reseller Program：https://rainproxy.io/reseller
- Terms of Service：https://rainproxy.io/terms-of-service

本配置未执行真实购买，也未进行真实账户 API 验证。不要用真实账户进行未经授权的下单测试。
