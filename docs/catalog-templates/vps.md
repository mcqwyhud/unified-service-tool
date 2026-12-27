# VPS 模板

模板标识：vps

适用于云服务器、虚拟机实例和 VPS 套餐。是否输出 SKU 由供应商实际销售/采购模型决定：存在可独立采购的套餐、地区、规格或计费周期组合时，可将其表示为 SKU；没有独立规格组合时可只输出商品。某个维度即使当前只有一个取值，也仍可按业务语义保留为 SKU 规格。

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
| region | 地区 | string 或 array | 供应商地区标识 | 可作为 SKU 规格 |
| ipv4 | IPv4 数量 | number | 个 | 可选 |
| family | 实例规格族 | string | 供应商原始值 | 可选 |

## 约束

- CPU、内存应使用统一英文 key；供应商原始字段名不得直接暴露为标准字段名。
- 不得假定所有供应商都有磁盘、带宽、独立 IPv4 或地区列表。
- 内存、磁盘、流量必须附带真实单位。当前映射不执行数值换算，不能把 GiB 数值直接标成 MiB。
- 供应商采购成本按报价粒度放在 SKU 的 `purchase_price`，币种和计价单位分别放在 SKU 的 `purchase_currency`、`purchase_unit`；三个字段均使用 `{label, type, value}`。计价单位应明确区分 hour、month 等周期，不得放入商品共享属性或覆盖平台销售价。
- 供应商未返回价格时省略 purchase_price，不得使用销售价格或虚构价格。
- SKU 的 `specs` 保存规格原始值；SKU 对象的 `_display.specs` 按规格 key 保存 label、type、unit、display_value 和 standard_value。地区代码和英文地区名通过供应商 YAML 映射中文展示；未知值保留原样。

## 当前映射

- Vultr：cpu、memory、disk、bandwidth、region 和月采购价格。
- UpCloud：cpu、memory、storage、storage_tier、region 和小时采购价格。
- 阿里云 ECS：cpu、memory（GiB）、family 和查询地域 SKU 规格；discover 当前只查询规格信息，不代表指定地域可购买，也不提供采购价格。磁盘和网络规格也不在当前响应映射中。
