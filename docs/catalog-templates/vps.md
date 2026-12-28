# VPS / 云服务器统一输出契约

模板标识：`vps`  
契约版本：`1`  
机器可读参考定义：[`contracts/vps.yaml`](../../contracts/vps.yaml)

适用于 VPS、云服务器和可独立选购的虚拟机套餐。同一集成内所有 VPS 供应商必须使用相同根节点、Product/SKU 层级、字段名和 JSON 类型。

## 固定输出结构

根节点固定为 `products`。Product 表示稳定的套餐系列；SKU 表示可独立采购的一种规格与计费组合。即使只有一个可采购规格，也保留一个 SKU。

```json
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
            "storage_type": "nvme",
            "traffic_value": 2,
            "traffic_unit": "TiB/month",
            "network_speed_mbps": 1000,
            "region_code": "us-west",
            "billing_period": "month"
          },
          "purchase_price": 24.5,
          "purchase_currency": "USD",
          "purchase_unit": "instance/month"
        }
      ]
    }
  ]
}
```

## Product 与 SKU

| 字段 | JSON 类型 | 要求 | 语义 |
|---|---|---|---|
| Product.id | string | 必需 | 稳定套餐系列 ID |
| Product.name | string | 必需 | 套餐名称 |
| Product.template | string | 必需 | 固定 vps |
| Product.type | string | 必需 | 固定 vps |
| Product.attributes | object | 必需 | 套餐级属性；无属性时为空对象 |
| Product.skus | array | 必需 | 至少一个 SKU |
| SKU.id | string | 必需 | 稳定规格与计费组合 ID |
| SKU.specs | object | 必需 | VPS 规格对象 |
| SKU.purchase_price | number | 可选 | 供应商采购成本 |
| SKU.purchase_currency | string | 有价格时必需 | ISO 4217 币种代码 |
| SKU.purchase_unit | string | 有价格时必需 | 例如 instance/hour、instance/month |

## Specs 字段

| 字段 | JSON 类型 | 语义 |
|---|---|---|
| cpu_cores | number | CPU 核心数，不得把线程数冒充核心数 |
| memory_value / memory_unit | number / string | 内存数值及单位 |
| storage_value / storage_unit | number / string | 存储容量及单位 |
| storage_type | string | SSD、NVMe、HDD 或供应商原始类型 |
| traffic_value / traffic_unit | number / string | 流量数值及容量单位、周期 |
| network_speed_mbps | number | 网络速率，统一 Mbps；无法可靠换算时省略 |
| region_code | string | 单一地域时的供应商原始代码 |
| available_region_codes | array[string] | 多地域可用代码列表 |
| instance_family | string | 实例规格族 |
| ipv4_count | integer | IPv4 数量 |
| operating_systems | array[string] | 明确支持的操作系统/镜像 |
| billing_period | string | hour、month、year 等计费周期 |

## 计费模式与价格

同一套餐如果支持多种计费模式，必须拆成多个 SKU。例如同一规格按小时计费和按月计费，应有两个 SKU，且 SKU ID 必须区分计费周期。

小时价不能标成月价；没有真实采购报价时省略价格字段，不得输出 0 或自行推算。采购价格与平台销售价格分离。一次性安装费、流量超额费和折扣价只有在契约扩展中定义独立字段后才能输出。

## 单位、身份与缺失规则

- value 与 unit 必须同时出现。
- 不得混淆 GB/GiB、MB/MiB；无法确认换算规则时保留真实原始单位。
- 地域代码保留供应商原始值；标准地域代码和展示名称只能通过明确映射补充。
- SKU ID 必须覆盖套餐、地域、计费周期及其他影响采购内容或报价的规格差异。
- 可选字段缺失时统一省略；不能用 null、空字符串或虚构默认值替代。
- 规格目录不代表地域有库存；不能把可用地域列表解释为实时库存。

本文件是使用者和 AI 的参考规范，不由 UST Runtime 加载或执行。
