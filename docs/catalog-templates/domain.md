# 域名注册与管理统一输出契约

模板标识：`domain`  
契约版本：`1`  
机器可读参考定义：[`contracts/domain.yaml`](../../contracts/domain.yaml)

适用于域名对象、域名后缀报价及注册/续费/转入服务。域名对象与域名报价是两个不同概念：同一个域名可以有多种操作报价；域名后缀目录报价也不等于某个具体域名的可注册状态。

## 输出结构

根节点可包含 `domains` 和 `tld_offers`。只查询其中一种数据时，只输出实际查询得到的根节点，不得用空对象伪装未实现能力。

```json
{
  "domains": [
    {
      "id": "example.com",
      "domain_name": "example.com",
      "tld": ".com",
      "available": true,
      "status": "available",
      "dnssec": false,
      "privacy_protection": true,
      "nameservers": ["ns1.example.net", "ns2.example.net"],
      "purchase_options": [
        {
          "operation": "registration",
          "period_years": 1,
          "purchase_price": 9.99,
          "purchase_currency": "USD",
          "purchase_unit": "domain/year"
        }
      ]
    }
  ],
  "tld_offers": [
    {
      "id": ".com",
      "tld": ".com",
      "purchase_options": [
        {
          "operation": "registration",
          "period_years": 1,
          "purchase_price": 9.99,
          "purchase_currency": "USD",
          "purchase_unit": "domain/year"
        }
      ]
    }
  ]
}
```

## 主要字段

- `domains`：具体域名对象，包含稳定 ID、完整域名、TLD、可注册状态、域名状态、DNSSEC、隐私保护、Nameservers 及该域名真实可用的报价。
- `tld_offers`：后缀级报价目录，包含 TLD 和对应的注册、续费、转入报价。
- `purchase_options`：报价数组，每项必须明确操作类型、年限、价格、币种和计价单位。

## Purchase option

| 字段 | JSON 类型 | 要求 | 语义 |
|---|---|---|---|
| operation | string | 必需 | registration、renewal 或 transfer |
| period_years | integer | 必需 | 报价对应年限 |
| purchase_price | number | 有报价时必需 | 供应商采购成本 |
| purchase_currency | string | 有价格时必需 | ISO 4217 币种代码 |
| purchase_unit | string | 有价格时必需 | 通常为 domain/year |

注册、续费、转入必须是不同操作；不同年限必须是不同选项。附加隐私保护费用、赎回费用、溢价域名费用等不得混入注册价。

## 业务语义约束

- TLD 目录报价不代表任意具体域名可注册。
- `available` 只能依据供应商明确返回的域名可用性映射。
- “支持隐私保护”与“当前已启用隐私保护”不是同一语义。
- “支持 DNSSEC”与“当前已启用 DNSSEC”不是同一语义。
- 域名状态保留供应商原始状态；标准状态只能依据官方定义映射。
- 域名规范化、大小写、Unicode/IDN 与 punycode 处理必须保留可追溯原值。
- 供应商不支持的操作不生成对应报价；没有真实价格时不生成报价，不得填 0。

## 当前供应商边界

阿里云域名目前只有注册任务提交工作流。返回 TaskNo 代表任务已受理，不代表注册成功；当前没有完整的域名发现、可用性、续费、转入工作流。因此不能据此伪造 `domains` 或 `tld_offers` 数据。

本文件是使用者和 AI 的参考规范，不由 UST Runtime 加载或执行。
