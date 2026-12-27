# VPS 模板

模板标识：vps

适用于云服务器、虚拟机实例和 VPS 套餐。每条独立可采购的实例方案输出为一个目录项目，不要求把同一系列的规格聚合成 SKU。

## 标准属性

| key | 中文名称 | 类型 | 单位/取值 | 要求 |
|---|---|---|---|---|
| cpu | CPU 核心 | number | 核 | 建议必需 |
| memory | 内存 | number | 必须明确标注 MB、MiB 或 GiB | 建议必需 |
| disk | 磁盘容量 | number | GB、GiB 等真实单位 | 可选 |
| storage | 存储容量 | number | GB、GiB 等真实单位 | 可选 |
| storage_tier | 存储类型 | string | 供应商原始类型 | 可选 |
| bandwidth | 月流量 | number | GB、GiB 等真实单位 | 可选 |
| network_speed | 网络速度 | number | Mbps | 可选 |
| region | 地区 | string 或 array | 供应商地区标识 | 可选 |
| ipv4 | IPv4 数量 | number | 个 | 可选 |
| family | 实例规格族 | string | 供应商原始值 | 可选 |

## 约束

- CPU、内存应使用统一英文 key；供应商原始字段名不得直接暴露为标准字段名。
- 不得假定所有供应商都有磁盘、带宽、独立 IPv4 或地区列表。
- 内存、磁盘、流量必须附带真实单位。当前映射不执行数值换算，不能把 GiB 数值直接标成 MiB。
- 供应商采购成本统一放在 `attributes.purchase_price`，字段对象使用 `{label, type, value}`；币种和计价单位分别放在 `attributes.purchase_currency`、`attributes.purchase_unit`，也使用 `{label, type, value}`。计价单位应明确区分 hour、month 等周期。
- 供应商未返回价格时省略 purchase_price，不得使用销售价格或虚构价格。

## 当前映射

- Vultr：cpu、memory、disk、bandwidth、region 和月采购价格。
- UpCloud：cpu、memory、storage、storage_tier、region 和小时采购价格。
- 阿里云 ECS：cpu、memory（GiB）、family；discover 当前只查询规格信息，不代表指定地域可购买，也不提供采购价格；官方接口默认最多返回 100 条，当前配置未自动追踪 NextToken。磁盘和网络规格也不在当前响应映射中。
