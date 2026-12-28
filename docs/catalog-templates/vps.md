# VPS / 云服务器统一输出契约

契约标识：`vps`  
契约版本：`1`  
YAML 契约模板：[`contracts/vps.yaml`](../../contracts/vps.yaml)

适用于 VPS、云服务器和可独立选购的虚拟机套餐。同一集成内所有 VPS 供应商必须输出相同的根节点、Product/SKU 层级和字段语义。

## 输出结构

最终 API 输出为 JSON，根节点为 `products`。Product 表示稳定的套餐系列；SKU 表示可独立采购的一种规格与计费组合。即使只有一个可采购规格，也保留一个 SKU。

契约 YAML 使用 `${...}` 表示待映射值。字符串占位符加引号；数值、布尔值、数组和对象占位符不加引号。它们只是模板标记，不是最终输出值；映射完成后必须替换为对应 JSON 原生类型。模板不使用 `type: string`、`required: true` 等重复类型声明。

## Product 与 SKU

- `Product.id`：稳定套餐系列 ID。
- `Product.name`：套餐系列名称。
- `Product.template`、`Product.type`：固定为 `vps`。
- `Product.attributes`：套餐系列级属性；没有属性时为空对象。
- `Product.skus`：可独立采购的规格与计费组合数组。
- `SKU.id`：稳定 ID，必须覆盖所有影响采购内容或价格的差异。
- `SKU.specs`：规格属性对象。
- `SKU.purchase_price`、`purchase_currency`、`purchase_unit`：同一笔真实供应商采购报价；没有报价时三个字段均省略。

## Specs 字段

字段是否出现取决于实际供应商数据。没有提供或不适用的可选字段直接省略。

| 字段 | 语义 |
|---|---|
| cpu_cores | CPU 核心数，不得把线程数冒充核心数 |
| memory_value / memory_unit | 内存数值及单位 |
| storage_value / storage_unit | 存储容量及单位 |
| storage_type | SSD、NVMe、HDD 或供应商原始类型 |
| traffic_value / traffic_unit | 流量数值、容量单位及周期 |
| network_speed_mbps | 网络速率，统一 Mbps；无法可靠换算时省略 |
| region_code | 单一地域的供应商原始代码 |
| available_region_codes | 多地域可用代码列表 |
| instance_family | 实例规格族 |
| ipv4_count | IPv4 数量 |
| operating_systems | 明确支持的操作系统或镜像 |
| billing_period | hour、month、year 等计费周期 |

## 计费模式与价格

同一套餐如果支持多种计费模式，必须拆成多个 SKU。例如同一规格按小时和按月计费，应有两个 SKU，且 SKU ID 必须区分计费周期。

小时价不能标成月价；没有真实采购报价时省略价格字段，不得输出 0 或自行推算。采购价格与平台销售价格分离。一次性安装费、流量超额费和折扣价只有在契约明确扩展独立字段后才能输出。

## 单位、身份与缺失规则

- 数值与单位必须同时出现。
- 不得混淆 GB/GiB、MB/MiB；无法确认换算规则时保留真实原始单位。
- 地域代码保留供应商原始值；标准地域代码和展示名称只能通过明确映射补充。
- SKU ID 必须覆盖套餐、地域、计费周期及其他影响采购内容或报价的规格差异。
- 可选字段缺失时统一省略；不能用 null、空字符串或虚构默认值替代。
- 规格目录不代表地域有库存；不能把可用地域列表解释为实时库存。

本文件解释契约语义；机器可读模板见 YAML 文件。契约仅供使用者和 AI 参考，不由 UST Runtime 加载或执行。
