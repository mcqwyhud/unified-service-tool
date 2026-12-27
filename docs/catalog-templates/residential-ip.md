# 住宅 IP 模板

模板标识：residential_ip

适用于动态住宅代理、静态住宅代理和住宅 IP 资源池。目录以商品为聚合单位，实际可购买组合放在商品的 `skus` 数组中；不同供应商、不同模板均由 YAML 决定聚合维度和字段映射。

## 商品级字段

标准商品记录包含 `id`、`name`、`template`、`type`、`attributes` 和 `skus`。商品级属性只放该商品所有 SKU 共享的地区、资源池、代理模式等信息。商品 ID 必须由稳定业务维度生成，不得直接使用某次查询的临时序号。

## SKU 字段

每个 SKU 至少包含稳定 `id` 和 `specs`。报价属于 SKU，而不是商品共享属性：

- `specs`：可购买规格组合，例如代理格式、期限、带宽、UDP。
- `purchase_price`：采购金额及元数据。
- `purchase_currency`：采购币种。
- `purchase_unit`：采购计价单位。
- `setup_fee`：如随规格变化，应放在 SKU，而不是错误地当成商品共享属性。
- 供应商 offer 标识及采购来源只作为内部来源引用，不得被当作对外销售线路名称。

## 标准属性

| key | 中文名称 | 类型 | 单位/取值 | 要求 |
|---|---|---|---|---|
| proxy_mode | 代理类型 | string | dynamic / static | 建议必需 |
| proxy_format | 代理格式 | string | 供应商支持的格式 | SKU 规格 |
| country | 国家 | string | 国家名称或 ISO 代码 | 可选 |
| country_code | 国家代码 | string | ISO 3166-1 alpha-2（仅限真实 ISO 代码） | 可选 |
| region_code | 供应商地区代码 | string | 供应商原始地区/城市标识，不要求是 ISO 代码 | 可选 |
| region_name | 供应商地区名称 | string | 供应商返回的地区显示名称 | 可选 |
| city / cities | 城市 | string / array | 供应商原始值 | 可选 |
| isp | ISP | string | 供应商原始值 | 可选 |
| asn | ASN | string 或 number | 供应商原始值 | 可选 |
| resource_pool | 资源池 | string | 供应商资源池标识 | 可选 |
| traffic_gib | 流量 | number | GiB | SKU 规格或权益 |
| duration_days | 使用天数 | number | 天 | SKU 规格 |
| ip_count | IP 数量 | number | 个 | SKU 规格 |
| bandwidth_mbps | 带宽 | number | Mbps | SKU 规格 |
| session_type | 会话类型 | string | 供应商原始值 | 可选 |
| protocols | 支持协议 | array | 供应商原始值 | 可选 |
| setup_fee | 安装费 | number | 货币单位必须明确 | 商品或 SKU 级，依报价语义 |
| is_allowed_direct | 是否允许直连 | boolean | — | 可选 |

## 约束

- proxy_mode 只表示动态或静态资源类型，不代表采购协议或连接协议。
- 国家名称和国家代码是不同字段；不要将国家名称写入 country_code。
- 供应商自定义地区标识（例如城市 slug）必须写入 region_code，不能伪装成 ISO country_code。
- 流量、带宽、使用期限、IP 数量分别表达，不得互相替代。
- 采购成本必须放在 SKU 的采购字段，不能复用总控 ProductSku.price（平台销售价）。
- 目录商品和 SKU ID 必须稳定；SKU ID 应覆盖全部影响采购的规格维度。
- 同一商品可有多个 SKU；同一 SKU 也可由多个供应商报价来源提供。来源映射由总控内部维护。
- 真实供应商名称、Provider ID、凭证和采购成本不得进入面向外部用户的商品/线路 DTO。

## YAML 驱动的聚合示例

组合工作流可通过 `collect_group_by` 按地区或资源池聚合商品，通过 `collect_variant_fields` 将每次查询的规格和报价放入 `skus`，并分别配置商品 ID、SKU ID 及不应出现在商品级的字段。UST Runtime 不理解住宅 IP 语义，不内置任何模板名称或业务字段。

## 当前映射

- OnesProxy 动态住宅：代理类型、代理格式、流量、使用天数和采购成本。
- OnesProxy 静态住宅：按地区聚合，代理格式、期限、带宽、UDP 组合成为 SKU；地区代码（例如 newyork）写入 region_code，不伪装成 ISO 国家代码。
- Rainproxy：当前接入的是静态 Dedicated ISP IP 资源池，映射代理模式、资源池、ISP、国家、ASN、城市和可用天数。
