# 住宅 IP 输出契约示例

模板标识：residential_ip

适用于动态住宅代理、静态住宅代理和住宅 IP 资源池。本文件定义住宅 IP 业务的一种可复用契约示例，不是 UST 全局输出要求。Product/SKU 与维度组合是不同的表达方式；具体供应商按真实数据和集成契约选择。其他业务类型无需使用 Product/SKU 结构。

## 对象与组合组织

住宅 IP 数据可以采用以下任一结构，不能将某一种结构视为 Runtime 强制要求：

- **Product/SKU 结构**：Product 代表稳定的供应商资源商品或资源系列；SKU 代表一个可独立识别、报价或采购的规格组合；Specs 保存该 SKU 的原始规格值。
- **维度/组合结构**：dimensions 分别保存规格维度的实际选项；combinations 只保存供应商真实返回的合法组合。每条组合记录可保存稳定 ID 和该组合对应的采购报价。适合一个资源目录中存在大量共享维度值、但只有部分笛卡尔积组合真实可购买的场景。
- **普通记录结构**：如果数据本身就是独立资源记录，或规模和结构不需要压缩，可直接输出对象数组。

是否使用维度由业务语义、真实数据及 YAML 决定。某维度当前只有一个取值，也可以保留为维度；但不能仅因存在多个字段就推导它们之间的全部组合。组合列表必须代表真实存在的合法组合，不得凭维度选项笛卡尔积伪造商品或报价。

## 推荐字段

| key | 中文名称 | 类型 | 单位/取值 | 要求 |
|---|---|---|---|---|
| proxy_mode | 代理类型 | string | dynamic / static | 建议必需 |
| proxy_format | 代理格式 | string | 供应商支持的格式 | 可作为 SKU 字段或维度 |
| country_name | 国家名称 | string | 供应商原始国家名称 | 可选 |
| country_code | 国家代码 | string | ISO 3166-1 alpha-2，仅限确认的国家代码 | 可选 |
| region_code | 供应商地区代码 | string | 原始地区/城市标识，不要求是 ISO 代码 | 可作为 SKU 字段或维度 |
| region_name | 供应商地区名称 | string | 供应商返回的展示名称 | 可选展示属性 |
| city_name | 城市名称 | string | 供应商原始城市名称 | 可选 |
| cities | 城市列表 | array[string] | 供应商原始城市值 | 可选 |
| isp | ISP | string | 供应商原始值 | 可选 |
| asn | ASN | string | 供应商原始值统一输出 string | 可选 |
| resource_pool | 资源池 | string | 供应商资源池标识 | 可选 |
| traffic_gib | 流量 | number | GiB | 规格或权益 |
| duration_days | 使用天数 | integer | 天 | 可作为 SKU 字段或维度 |
| ip_count | IP 数量 | number | 个 | 可作为 SKU 字段或维度 |
| bandwidth_mbps | 带宽 | number | Mbps | 可作为 SKU 字段或维度 |
| udp_status | UDP 支持状态 | integer | 供应商原始值 0/1；标准化值为 boolean | 可作为 SKU 字段或维度 |
| session_type | 会话类型 | string | 供应商原始值 | 可选 |
| protocols | 支持协议 | array | 供应商原始值 | 可选 |
| is_allowed_direct | 是否允许直连 | boolean | — | 可选 |

## 维度组合编码约定

使用 UST 的可选 output_encoding.format: sparse_index_rows 时：

1. dimensions 定义维度名称和来源字段路径；每个维度值在 dimensions 对应数组中只保存一次。
2. dimension_order 明确组合行中维度索引的顺序，不能依赖调用方猜测。
3. combinations 仅保存真实存在的组合。每行先按 dimension_order 保存维度索引，再按 combination_fields 顺序保存该行的其他字段。
4. combination_fields 定义组合行后半部分的字段顺序；稳定记录 ID、采购价格等可按需纳入。
5. defaults 保存所有记录共享的字段默认值；与默认值不同的记录通过 overrides 保存差异。默认值不能覆盖真实差异。
6. field_definitions 可定义维度/字段的 label、type、unit 和 options。每个 option 使用显式 value 与 label；可选 standard_value 只能在有明确标准化依据时提供。
7. 维度坐标必须唯一。相同坐标出现多条记录时，应确认业务模型是否遗漏了影响唯一性的维度，不能静默覆盖。

不使用稀疏编码时，普通对象数组或 Product/SKU 结构同样有效。Runtime 不自动选择编码方式，也不根据维度选项生成组合。

## 地区与枚举值

地区及其他枚举值应区分三种语义：

- 原始值：供应商返回值，必须保留并用于稳定标识、筛选或采购请求。
- 标准值：通过 YAML 映射明确归一化后的值；无法确认时不生成。
- 展示值：通过 options 中的 label 提供界面名称；未知值回退显示原始值。

地区代码必须区分供应商自定义区域标识、ISO 国家代码和城市/数据中心代码。不能把城市 slug 写入 country_code，也不能仅凭字符串形态推断地区含义。中文地区名称是展示标签，不得替换地区代码或其他原始标识。

## 采购与身份约束

- proxy_mode 只表示动态或静态资源类型，不代表采购协议或连接协议。
- 国家名称和国家代码是不同字段。
- 流量、带宽、使用期限、IP 数量分别表达，不得互相替代。
- 采购成本必须放在契约定义的采购报价字段，不能复用平台销售价字段。
- Product ID、SKU ID 或组合记录 ID 必须稳定；其身份应覆盖全部影响采购的规格维度。
- 同一 SKU/组合可以由多个供应商报价来源提供；来源映射由上层系统维护。
- 真实供应商凭证不得进入输出契约或面向外部用户的数据对象。

## 当前仓库映射示例

- OnesProxy 动态住宅：当前使用 Product/SKU 结构，映射代理类型、代理格式、流量、使用天数和采购成本。
- OnesProxy 静态住宅：当前使用 sparse_index_rows。地区、代理格式、期限、带宽、UDP 是维度；组合行保存真实存在的组合、稳定 ID 和采购价格。币种、计价单位、价格角色及安装费通过 defaults 表达；差异值由 overrides 表达。地区代码保留供应商原始值，中文地区名称通过 field_definitions.options 的 label 展示。
- Rainproxy：当前接入静态 Dedicated ISP IP 资源池，映射代理模式、资源池、ISP、国家、ASN、城市和可用天数；当前仍使用 Product/SKU 结构。

以上只是当前供应商 YAML 的选择，不构成 UST Runtime 或住宅 IP 契约必须采用的唯一结构。
