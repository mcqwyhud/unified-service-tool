# 住宅 IP 统一输出契约

契约标识：`residential_ip`  
契约版本：`1`  
YAML 契约模板：[`contracts/residential_ip.yaml`](../../contracts/residential_ip.yaml)

模板占位符遵循统一写法：字符串占位符加引号；数字、布尔值、数组和对象占位符不加引号。最终 JSON 必须使用实际原生类型。

## 目标

动态住宅、静态住宅和住宅 ISP 资源池属于同一住宅 IP 业务类型。最终 JSON 统一使用 `catalog → data` 稀疏索引结构。供应商可以拥有不同维度，但必须遵循相同的稀疏组合表达规则。

供应商提供无法可靠拆分到单条组合的共享价格矩阵时，可将原始结构保留在可选的 `catalog.pricing`，不得自行分摊或推算。

## 数据表达

- `dimension_order`：每条组合记录中维度索引的顺序。
- `dimensions`：每个维度去重后的真实选项数组。
- `combination_fields`：组合行中维度索引之后的字段顺序。
- `combinations`：真实存在且由供应商 API 返回的合法组合。
- `defaults`：所有组合共享的字段值。
- `overrides`：与默认值不同的记录值。
- `field_definitions`：维度和组合字段的标签、单位、枚举等展示元数据，不参与组合身份或坐标计算。

每条组合行先按 `dimension_order` 写入维度索引，再按 `combination_fields` 写入对应字段值。解码方必须按这两个顺序还原，不能自行猜测。

## 可用业务字段

字段是否出现取决于供应商真实提供的数据。没有提供的可选字段直接省略。

| 字段 | 语义 |
|---|---|
| proxy_mode | dynamic / static |
| proxy_format | 代理格式原始值 |
| country_code | 有依据的 ISO 3166-1 alpha-2 国家代码 |
| region_code | 供应商原始地区、城市或资源池代码 |
| country_name | 国家/地区展示名称 |
| city_name | 城市名称 |
| cities | 城市列表 |
| isp | ISP |
| asn | ASN，统一以字符串保留 |
| resource_pool | 资源池标识 |
| duration_days | 使用期限，天 |
| traffic_gib | 流量，GiB |
| bandwidth_mbps | 带宽，Mbps |
| ip_count | IP 数量 |
| udp_status | 供应商原始 UDP 状态，通常为 0/1 |
| session_type | 会话模式 |
| protocols | 支持的协议 |
| is_allowed_direct | 供应商原始直连状态，通常为 0/1 |
| available | 供应商明确返回的可购买/库存状态 |
| purchase_price | 供应商采购成本 |
| purchase_currency | ISO 4217 币种 |
| purchase_unit | 真实计价单位 |
| price_role | 价格角色；采购成本固定为 supplier_purchase_cost |
| setup_fee | 独立的一次性安装费 |

上述字段不是每家供应商都必须全部提供。字段可作为维度还是组合字段，取决于它是否区分真实组合坐标，以及是否需要随单条组合变化。不得丢失影响采购内容或报价的差异。

## 必须遵守的规则

1. 只记录真实存在的组合；严禁根据维度数组生成笛卡尔积。
2. 每条组合必须有稳定 ID，不能使用数组下标或查询顺序。
3. 维度坐标不得重复；如果相同坐标出现不同价格或属性，必须补充能区分它们的维度或组合字段，不能覆盖。
4. 地区代码保留供应商原始值；中文名称只用于展示，不能替代地区代码。
5. 国家代码、供应商地区代码、城市代码和资源池代码是不同语义，不能混用。
6. 流量、带宽、期限、IP 数量分别表达，不能互相替代。
7. 未知枚举保留原始值；标准值只能在有明确映射依据时提供。
8. 采购成本、币种和计价单位必须来自真实报价；未知价格不能填 0。
9. 可选字段全体缺失时省略；仅部分记录缺失时，可用 `defaults: {field: null}` 与 `overrides` 表示已知值。null 表示该组合未提供字段，不表示 0。
10. `available` 只能来自供应商明确返回的库存/可购买状态；未知时保持 null 或省略，不能推断。
11. `field_definitions` 是展示元数据，与组合业务值分开理解；不改变组合坐标或身份。

## 实际配置核对

- OnesProxy 静态住宅：现有配置使用稀疏索引编码，维度包括地区、代理类型、格式、期限、带宽和 UDP 状态。
- OnesProxy 动态住宅：现有配置已声明稀疏索引编码，维度包括代理类型、格式、流量和期限。
- Rainproxy：现有配置使用稀疏索引编码，并将无法可靠分摊到单条组合的共享价格矩阵保留在 `catalog.pricing`。

这些是供应商配置的具体选择，不代表其他供应商必须拥有相同维度。契约仅供使用者和 AI 参考，不由 UST Runtime 加载或执行。
