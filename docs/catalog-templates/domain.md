# 域名模板

模板标识：domain

适用于域名注册、续费、转入和域名相关服务。当前模板只定义统一字段，不代表仓库已有供应商 discover 映射。

## 标准属性

| key | 中文名称 | 类型 | 单位/取值 | 要求 |
|---|---|---|---|---|
| domain_name | 域名 | string | 完整域名 | 有具体域名报价时必需 |
| tld | 域名后缀 | string | 例如 .com | 可选 |
| registration_years | 注册年限 | number | 年 | 可选 |
| registration_price | 注册价格 | number | 货币由 attribute 元数据或报价字段标注 | 可选 |
| renewal_price | 续费价格 | number | 同上 | 可选 |
| transfer_price | 转入价格 | number | 同上 | 可选 |
| dnssec | DNSSEC | boolean | — | 可选 |
| privacy_protection | 隐私保护 | boolean | — | 可选 |
| nameservers | DNS 服务器 | array | 域名列表 | 可选 |
| available | 可注册状态 | boolean | — | 应基于供应商明确返回的可注册状态 |

## 约束

- 注册、续费和转入价格是不同业务报价，不得合并成一个含义不明的价格。
- 顶层 purchase_price 只表示该目录项目对应采购动作的供应商成本；各类附加报价可放在对应标准 attribute 中。
- 域名是否可注册必须来自供应商明确的查询结果，不能把 API 请求成功当作域名可注册。
- 注册年限、隐私保护、DNSSEC 等采购选项由对应采购 workflow 定义。
- 当前没有域名供应商 discover 映射，接入时再按真实 API 响应完善字段映射。
