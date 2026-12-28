# 住宅 IP 统一输出契约

契约标识：`residential_ip`  
契约版本：`1`  
机器可读参考定义：[`contracts/residential_ip.yaml`](../../contracts/residential_ip.yaml)

## 目标

动态住宅、静态住宅和住宅 ISP 资源池属于同一住宅 IP 业务类型。本集成统一采用：

```text
catalog
└── data
    ├── dimension_order
    ├── dimensions
    ├── combination_fields
    ├── combinations
    ├── defaults       (可选)
    ├── overrides      (可选)
    └── field_definitions (可选)
```

所有住宅 IP 供应商最终都必须输出相同的 `catalog → data` 稀疏索引结构。若供应商提供无法可靠拆分到单条组合的共享价格矩阵，可将原始结构保留在可选的 `catalog.pricing`，不得自行分摊或推算。不再允许某家供应商最终输出 Product/SKU、另一家输出稀疏索引、第三家输出普通记录数组。

此契约是使用者和 AI 的参考规范，不由 UST Runtime 加载或强制校验。供应商 YAML 通过现有可选 `output_encoding.format: sparse_index_rows` 能力组织数据。

## 数据表达

- `dimension_order`：每条组合记录中维度索引的顺序。
- `dimensions`：每个维度去重后的真实选项数组。
- `combination_fields`：组合行中维度索引之后的字段顺序。
- `combinations`：真实存在且由供应商 API 返回的合法组合。
- `defaults`：所有组合共享的字段值。
- `overrides`：与默认值不同的记录值。
- `field_definitions`：字段标签、JSON 类型、单位和枚举展示信息。

每条组合行先按 `dimension_order` 写入维度索引，再按 `combination_fields` 写入对应字段值。解码方必须按这两个顺序还原，不能自行猜测。

可选字段处理：某字段对所有记录都不可用时，完全不加入 `fields`；如果只有部分记录缺失，可在 `defaults` 中将该字段设为 `null`，实际存在的值写入 `overrides`。解码时 `null` 表示该组合未提供此字段，不得解释为 0 或空字符串。

## 可用业务字段

字段是否出现取决于供应商真实提供的数据。没有提供的可选字段直接省略，不得伪造。

| 字段 | 类型 | 语义 |
|---|---|---|
| proxy_mode | string | dynamic / static |
| proxy_format | string | 代理格式原始值 |
| country_code | string | 有依据的 ISO 3166-1 alpha-2 国家代码 |
| region_code | string | 供应商原始地区、城市或资源池代码 |
| country_name | string | 国家/地区展示名称 |
| city_name | string | 城市名称 |
| cities | array[string] | 城市列表 |
| isp | string | ISP |
| asn | string | ASN，统一 string |
| resource_pool | string | 资源池标识 |
| duration_days | integer | 使用期限，天 |
| traffic_gib | number | 流量，GiB |
| bandwidth_mbps | number | 带宽，Mbps |
| ip_count | integer | IP 数量 |
| udp_status | integer | 供应商原始 UDP 状态，通常为 0/1；可通过 standard_value 表达 boolean |
| session_type | string | 会话模式 |
| protocols | array[string] | 支持的协议 |
| is_allowed_direct | integer | 是否允许直连，供应商原始值 0/1，可通过 standard_value 表达 boolean |
| available | boolean | 供应商明确返回的可购买/库存状态 |
| purchase_price | number | 供应商采购成本 |
| purchase_currency | string | ISO 4217 币种 |
| purchase_unit | string | 真实计价单位 |
| price_role | string | 固定为 supplier_purchase_cost |
| setup_fee | number | 独立的一次性安装费 |

其中 `proxy_mode`、`proxy_format`、地区、资源池、期限、流量、带宽、IP 数量、UDP 状态等可以根据真实数据成为维度；ISP、ASN、城市、报价等也可以作为组合字段。维度与组合字段的选择由契约字段语义和实际数据决定，不能丢失影响采购或报价的差异。

## 必须遵守的规则

1. 只记录真实存在的组合；严禁根据维度数组生成笛卡尔积。
2. 每条组合必须有稳定 ID，不能使用数组下标或查询顺序。
3. 维度坐标不得重复；如果相同坐标出现不同价格或属性，必须补充能区分它们的维度或组合字段，不能覆盖。
4. 地区代码保留供应商原始值；中文名称只用于展示，不能替代代码。
5. 国家代码、供应商地区代码、城市代码是不同语义，不能混用。
6. 流量、带宽、期限、IP 数量分别表达，不能互相替代。
7. 未知枚举保留原始值；标准值只能在有明确映射依据时提供。
8. 采购成本、币种和计价单位必须来自真实报价；未知价格不能填 0。
9. 不同供应商缺少可选字段时统一省略；若只有部分组合缺失，可使用 `defaults: {field: null}` 与 `overrides` 保留已知值。
10. `available` 只能来自供应商明确返回的库存/可购买状态；未知时保持 null 或省略，不能推断。

## 迁移目标

- OnesProxy 动态住宅：从当前 Product/SKU 输出迁移为本契约的稀疏索引结构。
- OnesProxy 静态住宅：保留现有稀疏索引编码，调整字段与元数据以符合本契约。
- Rainproxy：从当前 Product/SKU 输出迁移为本契约的稀疏索引结构。

迁移时必须保留供应商返回的所有真实规格、合法组合、采购价格和原始地区代码。不得为了统一结构而丢弃数据。
