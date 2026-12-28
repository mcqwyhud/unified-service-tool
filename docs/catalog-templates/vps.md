# VPS / 云服务器输出契约

模板标识：`vps`  
契约版本：`1`

适用于 VPS、云服务器和可独立选购的虚拟机套餐。此契约是具体业务类型的统一输出约定，不是 UST Runtime 内置模型。同一集成中的所有 VPS 提供者必须使用相同根节点、Product/SKU 层级、字段名和 JSON 类型。

## 固定输出结构

根节点固定为 `products`。Product 表示稳定的套餐系列；SKU 表示可独立采购的规格组合。即使只有一个可采购规格，也必须保留一个 SKU。

    {
      "products": [
        {
          "id": "provider-plan-family-id",
          "name": "套餐系列名称",
          "template": "vps",
          "type": "vps",
          "attributes": {},
          "skus": [
            {
              "id": "stable-plan-region-billing-id",
              "specs": {
                "cpu_cores": 4,
                "memory_value": 8192,
                "memory_unit": "MiB",
                "storage_value": 80,
                "storage_unit": "GiB",
                "storage_type": "ssd",
                "traffic_value": 2,
                "traffic_unit": "TiB/month",
                "network_speed_mbps": 1000,
                "region_code": "us-west",
                "available_region_codes": ["us-west", "us-east"],
                "instance_family": "general"
              },
              "purchase_price": 24.5,
              "purchase_currency": "USD",
              "purchase_unit": "instance/month"
            }
          ]
        }
      ]
    }

示例数值仅说明类型，不是供应商默认值。

## Product 与 SKU

| 字段 | JSON 类型 | 要求 | 语义 |
|---|---|---|---|
| Product.id | string | 必需 | 稳定套餐系列 ID |
| Product.name | string | 必需 | 套餐名称 |
| Product.template | string | 必需 | 固定 vps |
| Product.type | string | 必需 | 固定 vps |
| Product.attributes | object | 必需 | 套餐级属性；无属性时为空对象 |
| Product.skus | array | 必需 | 至少一个 SKU |
| SKU.id | string | 必需 | 稳定规格组合 ID |
| SKU.specs | object | 必需 | VPS 规格对象 |
| SKU.purchase_price | number | 可选 | 供应商采购成本 |
| SKU.purchase_currency | string | 有价格时必需 | ISO 4217 币种代码 |
| SKU.purchase_unit | string | 有价格时必需 | 例如 instance/hour、instance/month |

## 固定 Specs 字段

所有提供者使用以下相同字段名和类型。可选字段在来源未提供时省略，不能改名或改变类型。

| 字段 | JSON 类型 | 要求 | 语义 |
|---|---|---|---|
| cpu_cores | number | 有 CPU 信息时必需 | CPU 核心数，不得把线程数冒充核心数 |
| memory_value | number | 有内存信息时必需 | 内存数值 |
| memory_unit | string | 与 memory_value 同时出现 | 原始/标准单位，如 MB、MiB、GiB |
| storage_value | number | 有单一主存储容量时使用 | 存储容量数值 |
| storage_unit | string | 与 storage_value 同时出现 | 原始/标准单位，如 GB、GiB |
| storage_type | string | 可选 | SSD、NVMe、HDD 或供应商原始类型 |
| traffic_value | number | 有流量额度时使用 | 流量数值 |
| traffic_unit | string | 与 traffic_value 同时出现 | 必须包含容量单位和周期，如 GB/month |
| network_speed_mbps | number | 可选 | 网络速率，统一 Mbps；无法可靠换算时不得填写 |
| region_code | string | 单一查询/销售地域时使用 | 供应商原始地域代码 |
| available_region_codes | array[string] | 多地域可用列表时使用 | 供应商原始地域代码数组 |
| instance_family | string | 可选 | 实例规格族/系列原始值 |
| ipv4_count | integer | 可选 | IPv4 数量 |
| operating_systems | array[string] | 可选 | 明确支持的操作系统/镜像类型 |
| billing_period | string | 可选 | hour、month、year 等计费周期 |

## 单位和原始值

- value 与 unit 必须同时出现；不得只用中文展示标签暗示单位。
- 不同供应商的内存、磁盘和流量单位可以不同，但必须按上述同一 value/unit 字段表达。若要跨供应商直接比较数值，调用方应先执行有依据的单位换算。
- 不得把 GB 与 GiB、MB 与 MiB 混为一谈；无法确认换算规则时保留真实原始单位。
- 地域代码保留供应商原始值；标准地域代码和展示名称只能通过明确映射补充。
- 不得将规格信息、可售库存和实际可购买状态混为一谈。规格目录不代表地域有库存。

## SKU 身份与价格

SKU ID 必须覆盖所有影响采购内容或报价的维度，例如套餐 ID、地域、计费周期、镜像、存储方案及供应商区分的网络规格。不得使用数组下标或查询顺序生成 ID。

采购价格按真实报价粒度落在 SKU。小时价不能标成月价；没有真实采购报价时省略价格字段，不得输出 0 或自行推算。币种使用 ISO 4217，采购价格与平台销售价格分离。一次性安装费、流量超额费和折扣价只有在契约扩展中定义独立字段后才能输出。

## 缺失规则

可选字段统一采用缺失则省略策略。必需身份字段缺失时不得伪造 ID；应按工作流规则跳过或报错。不能让不同 VPS 提供者分别输出不同字段名、不同 JSON 类型或不同层级。
