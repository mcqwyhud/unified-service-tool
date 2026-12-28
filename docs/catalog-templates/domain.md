# 域名注册与管理输出契约

模板标识：`domain`  
契约版本：`1`

适用于域名注册、续费、转入、域名状态查询及域名相关服务。域名对象与域名报价是两个不同概念：同一个域名可以有多种操作报价；域名后缀目录报价也不等于某个具体域名的可注册状态。

## 本模板的范围与请求操作边界\n\n本模板只定义域名对象及域名报价数据的输出结构，不是域名 API 的完整操作清单，更不是 UST 的全局请求能力限制。`purchase_options.operation` 中的 registration、renewal、transfer 仅用于区分报价类型。域名供应商还可能提供查询、注册联系人管理、DNS 记录增删改、Nameserver 修改、域名锁定/解锁、隐私保护设置、DNSSEC 设置、Auth Code 获取、转移状态查询等 API；只要供应商官方 API 存在且当前 UST HTTP Runtime 能表达，就可以分别配置为独立 operation。其他业务类型同样不受这些域名报价动作限制。\n\n## 输出结构

根节点固定为 `domains`，用于具体域名记录；`tld_offers` 用于后缀级注册/续费/转入报价。某工作流只查询其中一种数据时，只输出对应根节点，不得用空对象伪装未实现能力。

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
          "nameservers": [],
          "purchase_options": [
            {
              "operation": "registration",
              "period_years": 1,
              "purchase_price": 9.99,
              "purchase_currency": "USD",
              "purchase_unit": "domain/year"
            },
            {
              "operation": "renewal",
              "period_years": 1,
              "purchase_price": 14.99,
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

以上仅为结构示例，不代表任何供应商的实时价格、可用性或功能支持。

## 域名记录字段

| 字段 | JSON 类型 | 要求 | 语义 |
|---|---|---|---|
| id | string | 必需 | 稳定域名对象 ID，通常为规范化后的完整域名 |
| domain_name | string | 必需 | 完整域名，保留正确的 Unicode/IDN 语义；可另行保存 punycode |
| tld | string | 必需 | 后缀，统一包含前导点，如 .com |
| available | boolean | 查询可用性时必需 | 仅由供应商明确的可注册状态映射 |
| status | string | 可选 | 供应商状态的标准化值；未知状态保留原始值或按扩展字段策略处理 |
| dnssec | boolean | 可选 | 是否启用/支持 DNSSEC，必须区分“已启用”和“可支持” |
| privacy_protection | boolean | 可选 | 是否启用隐私保护；若只是可购买选项，不能映射为已启用 |
| nameservers | array[string] | 可选 | 当前域名的权威 DNS 服务器 |
| purchase_options | array | 可选 | 该域名实际可用的操作报价 |

## TLD 报价字段

| 字段 | JSON 类型 | 要求 | 语义 |
|---|---|---|---|
| id | string | 必需 | 后缀稳定 ID |
| tld | string | 必需 | 后缀，包含前导点 |
| purchase_options | array | 必需 | 一个或多个操作报价 |

## Purchase option

| 字段 | JSON 类型 | 要求 | 语义 |
|---|---|---|---|
| operation | string | 必需 | registration、renewal 或 transfer |
| period_years | integer | 必需 | 报价对应年限 |
| purchase_price | number | 有报价时必需 | 供应商采购成本 |
| purchase_currency | string | 有价格时必需 | ISO 4217 币种代码 |
| purchase_unit | string | 有价格时必需 | 通常为 domain/year，按实际报价定义 |

注册、续费、转入必须是不同的 operation。不同年限的报价必须是不同选项，不能合并为一个含义不明的 price。附加隐私保护费用、赎回费用、溢价域名费用等应在契约扩展中使用独立字段表达，不得混入注册价。

## 业务语义约束

- 域名目录报价（TLD offer）不代表任意具体域名可注册。
- 域名查询成功不代表 available=true；必须读取并映射供应商明确的可用性结果。
- “支持隐私保护”与“当前已启用隐私保护”不是同一语义。
- “支持 DNSSEC”与“当前已启用 DNSSEC”不是同一语义。
- 域名状态应保留供应商原始状态；标准状态只能依据官方定义映射。
- 域名规范化、大小写、IDN 与 punycode 处理必须在契约中一致；不能丢失用户实际查询的域名。
- 没有配置 discover/availability 工作流的供应商，不得因为存在 purchase 工作流而输出虚构的域名目录或可用状态。

## 价格与缺失值

采购报价与平台销售价格分离。报价必须包含明确币种、年限和操作类型；没有价格时省略报价字段，不得填 0。可选字段统一采用缺失则省略策略。供应商不支持某项操作时，不生成该操作的 purchase option。
