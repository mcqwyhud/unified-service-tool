# 住宅 IP 输出契约示例

模板标识：residential_ip

适用于动态住宅代理、静态住宅代理和住宅 IP 资源池。本文件定义住宅 IP 业务的一种可复用契约示例，不是 UST 全局输出要求。其他业务类型无需使用 Product/SKU 结构。

## 对象组织

对于需要将同一资源商品下多个可购买规格组合归并的业务，可采用以下层级：

- Product：代表稳定的供应商资源商品或资源系列，使用稳定业务 ID。
- SKU：代表一个可独立识别、报价或采购的规格组合，使用稳定规格 ID。
- Specs：保存 SKU 的原始规格值，供筛选、身份计算和采购参数使用。
- Attributes：保存商品或 SKU 层级的其他业务属性；具体层级由契约决定。
- Purchase fields：保存供应商采购报价，必须与平台销售价分离。

该业务示例的对象结构采用 products → Product → skus → SKU → specs。Product 使用稳定 id、name、template、type、attributes；SKU 使用稳定 id、specs，并可包含 purchase_price、purchase_currency、purchase_unit 和 setup_fee。采购字段按真实报价粒度输出，不能复用总控销售 SKU 的 price 字段。

是否使用 SKU 由业务语义决定，不取决于某个规格当前有几个取值。地区只有一个选项时，也可以作为 SKU 规格维度。若业务没有独立规格组合，则无需人为创建 SKU。

## 推荐字段

| key | 中文名称 | 类型 | 单位/取值 | 要求 |
|---|---|---|---|---|
| proxy_mode | 代理类型 | string | dynamic / static | 建议必需 |
| proxy_format | 代理格式 | string | 供应商支持的格式 | 可作为 SKU 规格 |
| country_name | 国家名称 | string | 供应商原始国家名称 | 可选 |
| country_code | 国家代码 | string | ISO 3166-1 alpha-2，仅限确认的国家代码 | 可选 |
| region_code | 供应商地区代码 | string | 原始地区/城市标识，不要求是 ISO 代码 | 可作为 SKU 规格 |
| region_name | 供应商地区名称 | string | 供应商返回的展示名称 | 可选展示属性 |
| city_name | 城市名称 | string | 供应商原始城市名称 | 可选 |
| cities | 城市列表 | array[string] | 供应商原始城市值 | 可选 |
| isp | ISP | string | 供应商原始值 | 可选 |
| asn | ASN | string | 供应商原始值统一输出 string | 可选 |
| resource_pool | 资源池 | string | 供应商资源池标识 | 可选 |
| traffic_gib | 流量 | number | GiB | 规格或权益 |
| duration_days | 使用天数 | integer | 天 | 可作为 SKU 规格 |
| ip_count | IP 数量 | number | 个 | 可作为 SKU 规格 |
| bandwidth_mbps | 带宽 | number | Mbps | 可作为 SKU 规格 |
| udp_status | UDP 支持状态 | integer | 供应商原始值 0/1；标准化值为 boolean | 可作为 SKU 规格 |
| session_type | 会话类型 | string | 供应商原始值 | 可选 |
| protocols | 支持协议 | array | 供应商原始值 | 可选 |
| is_allowed_direct | 是否允许直连 | boolean | — | 可选 |

## 地区与枚举值

地区及其他枚举值应区分三种语义：

- 原始值：供应商返回值，必须保留并用于稳定标识、筛选或采购请求。
- 标准值：通过 YAML 映射明确归一化后的值；无法确认时不生成。
- 展示值：通过 YAML 映射生成的界面名称；未知值回退显示原始值。

地区代码必须区分供应商自定义区域标识、ISO 国家代码和城市/数据中心代码。不能把城市 slug 写入 country_code，也不能仅凭字符串形态推断地区含义。

## 采购与身份约束

- proxy_mode 只表示动态或静态资源类型，不代表采购协议或连接协议。
- 国家名称和国家代码是不同字段。
- 流量、带宽、使用期限、IP 数量分别表达，不得互相替代。
- 采购成本必须放在契约定义的采购报价字段，不能复用平台销售价字段。
- Product 和 SKU ID 必须稳定；SKU ID 应覆盖全部影响采购的规格维度。
- 同一 SKU 可以由多个供应商报价来源提供；来源映射由上层系统维护。
- 真实供应商凭证不得进入输出契约或面向外部用户的数据对象。

## 当前仓库映射示例

- OnesProxy 动态住宅：代理类型、代理格式、流量、使用天数和采购成本。
- OnesProxy 静态住宅：代理格式、期限、带宽、UDP 组合成为 SKU；地区作为 SKU 的 region_code 数组规格选项，不参与 SKU ID。地区不同导致的采购价差异必须保留在 purchase_prices_by_region（地区原始值 → 采购价格）中，不能为了合并 SKU 丢弃或随意选取某个地区的价格。
- Rainproxy：当前接入静态 Dedicated ISP IP 资源池，映射代理模式、资源池、ISP、国家、ASN、城市和可用天数。


## 多值 SKU 规格聚合

当某个可选规格需要提供多个选择值，但不应为每个选择值生成独立 SKU 时，使用组合工作流的通用变体选项聚合能力：

- collect_variant_option_fields：将同一变体的多个原始选项值去重合并为数组。
- collect_variant_option_value_fields：按选项原始值聚合与之对应的值，例如地区采购价映射。
- 该规格不得同时放入 collect_variant_id_from；否则每个选项仍会生成独立 SKU。
- SKU ID 只包含真正定义独立变体的维度；不得因选项数组中存在多个值而展开 SKU。
- 所有原始选项值必须保留；展示标签和标准值只能通过明确的 field_metadata 映射生成。
