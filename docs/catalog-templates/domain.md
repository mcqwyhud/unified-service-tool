# 域名输出契约示例

模板标识：domain

适用于域名注册、续费、转入和域名相关服务。本文件是业务字段语义示例，不代表仓库已有完整供应商 discover 映射，也不是 UST Runtime 的内置 schema。

## 字段示例

| key | 中文名称 | 类型 | 单位/取值 | 要求 |
|---|---|---|---|---|
| domain_name | 域名 | string | 完整域名 | 有具体域名报价时必需 |
| tld | 域名后缀 | string | 例如 .com | 可选 |
| registration_years | 注册年限 | number | 年 | 可选 |
| registration_price | 注册价格 | number | 币种必须明确 | 可选 |
| renewal_price | 续费价格 | number | 币种必须明确 | 可选 |
| transfer_price | 转入价格 | number | 币种必须明确 | 可选 |
| dnssec | DNSSEC | boolean | — | 可选 |
| privacy_protection | 隐私保护 | boolean | — | 可选 |
| nameservers | DNS 服务器 | array | 域名列表 | 可选 |
| available | 可注册状态 | boolean | — | 必须基于供应商明确返回的状态 |

## 约束

- 注册、续费和转入价格是不同业务报价，不得合并成一个含义不明的价格。
- 采购成本、币种和计价单位的层级由契约明确规定，不得与平台销售价混用。
- 域名是否可注册必须来自供应商明确的查询结果，不能把 API 请求成功当作可注册。
- 注册年限、隐私保护、DNSSEC 等选项由对应采购 workflow 定义。
- 不同供应商缺少可选字段时，遵循同一契约规定的省略或 null 策略。
