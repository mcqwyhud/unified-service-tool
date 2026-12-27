# 住宅 IP 模板

模板标识：residential_ip

适用于动态住宅代理、静态住宅代理和住宅 IP 资源池。每个独立套餐或资源池作为一个目录项目，不强制合并不同套餐。

## 标准属性

| key | 中文名称 | 类型 | 单位/取值 | 要求 |
|---|---|---|---|---|
| proxy_mode | 代理类型 | string | dynamic / static | 建议必需 |
| proxy_format | 代理格式 | string | 供应商支持的格式 | 可选 |
| country | 国家 | string | 国家名称或 ISO 代码 | 可选 |
| country_code | 国家代码 | string | ISO 3166-1 alpha-2（仅限真实 ISO 代码） | 可选 |
| region_code | 供应商地区代码 | string | 供应商原始地区/城市标识，不要求是 ISO 代码 | 可选 |
| region_name | 供应商地区名称 | string | 供应商返回的地区显示名称 | 可选 |
| city | 城市 | string 或 array | 供应商原始值 | 可选 |
| cities | 可用城市 | array | 供应商原始值 | 可选 |
| isp | ISP | string | 供应商原始值 | 可选 |
| asn | ASN | string 或 number | 供应商原始值 | 可选 |
| resource_pool | 资源池 | string | 供应商资源池标识 | 可选 |
| traffic_gib | 流量 | number | GiB | 可选 |
| duration_days | 使用天数 | number | 天 | 可选 |
| ip_count | IP 数量 | number | 个 | 可选 |
| bandwidth_mbps | 带宽 | number | Mbps | 可选 |
| session_type | 会话类型 | string | 供应商原始值 | 可选 |
| protocols | 支持协议 | array | 供应商原始值 | 可选 |
| setup_fee | 安装费 | number | 货币单位必须明确 | 可选 |
| is_allowed_direct | 是否允许直连 | boolean | — | 可选 |

## 约束

- proxy_mode 只表示动态或静态资源类型，不代表采购协议或连接协议。
- 国家名称和国家代码是不同字段；不要将国家名称写入 country_code。
- 供应商自定义地区标识（例如城市 slug）必须写入 region_code，不能伪装成 ISO country_code；仅在供应商真实返回 ISO alpha-2 代码时填写 country_code。
- 流量、带宽、使用期限、IP 数量分别表达，不得互相替代。
- 动态住宅和静态住宅可使用同一模板，具体差异由实际存在的属性表达。
- 安装费若与基础采购价分开返回，保留独立字段；不要擅自把它加进基础价格。
- 供应商采购成本统一放在 `attributes.purchase_price`，币种和计价单位分别放在 `attributes.purchase_currency`、`attributes.purchase_unit`；三者均使用 `{label, type, value}` 字段对象。没有报价的资源池不应伪造金额。

## 当前映射

- OnesProxy 动态住宅：代理类型、代理格式、流量、使用天数和采购成本。
- OnesProxy 静态住宅：代理类型、供应商地区代码/名称、代理格式、安装费和采购成本；其 discover 的 country_code 是地区 slug（例如 newyork），不是 ISO 国家代码。
- Rainproxy：当前接入的是静态 Dedicated ISP IP 资源池，映射 `proxy_mode=static`、资源池、ISP、国家、ASN、城市和可用天数；当前响应未提供采购价格。
