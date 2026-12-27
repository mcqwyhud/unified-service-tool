# 住宅 IP 模板

模板标识：residential_ip

适用于动态住宅代理、静态住宅代理和住宅 IP 资源池。存在多个可独立采购组合时，目录以商品为聚合单位，将组合放在商品的 `skus` 数组中；若某类资源没有独立 SKU 语义，也可只输出商品及其属性。不同供应商的聚合维度和字段映射均由 YAML 决定。本模板描述 SKU 化场景的字段约定，不构成 UST 全局输出要求。

## 商品级字段

使用本模板的 SKU 化目录记录通常包含 `id`、`name`、`template`、`type`、`attributes` 和 `skus`；若无独立 SKU 组合，`skus` 可以省略，相关属性保留在商品级 `attributes`。商品级属性只放商品共享的地区、资源池、代理模式等信息。商品 ID 必须由稳定业务维度生成，不得直接使用某次查询的临时序号。

## SKU 字段

每个 SKU 至少包含稳定 `id` 和 `specs`。报价属于 SKU，而不是商品共享属性：

- `specs`：可购买规格组合，例如代理格式、期限、带宽、UDP。
- `purchase_price`：采购金额及元数据。
- `purchase_currency`：采购币种。
- `purchase_unit`：采购计价单位。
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

## SKU 规格归类与地区展示

地区、国家、城市、带宽、期限、代理格式等字段可按供应商实际采购语义归入 SKU。即使某个地区目前只有一个值，也不应因此自动提升为商品级属性。资源池、ISP、UDP、直连等字段则根据它们是否影响可独立采购的规格组合决定归属。

地区及其他枚举值应区分：
- 原始值：供应商返回值，必须保留并用于需要原始参数的采购流程。
- 标准值：通过 YAML 映射明确归一化后的值；无法确认时不生成。
- 展示值：通过 YAML 映射生成的中文名称；未知值回退显示原始值。

SKU 的 `specs` 保存实际规格值；SKU 对象的 `_display.specs` 按规格 key 保存 label、type、unit、display_value 和 standard_value 等展示元数据。展示元数据变化不得改变 SKU ID。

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

组合工作流可通过 `join` 将独立响应数组中的价格/规格信息关联到资源记录，再通过 `collect_group_by` 按地区或资源池聚合商品，通过 `collect_variant_fields` 将规格和报价放入 `skus`。关联键、商品 ID、SKU ID 和字段路径均由 YAML 配置；UST Runtime 不理解住宅 IP 语义，不内置任何模板名称或业务字段。

## 当前映射

- OnesProxy 动态住宅：代理类型、代理格式、流量、使用天数和采购成本。
- OnesProxy 静态住宅：按地区聚合，代理格式、期限、带宽、UDP 组合成为 SKU；地区代码（例如 newyork）写入 region_code，不伪装成 ISO 国家代码。
- Rainproxy：当前接入的是静态 Dedicated ISP IP 资源池，映射代理模式、资源池、ISP、国家、ASN、城市和可用天数。
