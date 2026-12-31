# OnesProxy 动态住宅

本供应商的所有工作流最终输出均使用统一数据契约：根节点为 `data`，契约定义见 [统一输出契约示例](../../../contracts/data.yaml)，规则见[契约规范](../../../docs/reference/OUTPUT_CONTRACT.md)。单次操作的最终结构由各自 workflow YAML 的 `output` 声明；目录发现由 composed workflow 统一组织。

## 官方来源

- [API 通用规范](https://help.onesproxy.com/docs/onesAPI-jie-kou-wen-dang-gui-fan)
- [动态套餐价格](https://help.onesproxy.com/docs/huo-qu-dong-tai-lei-xing-dai-li-liu-liang-tao-can-jia-ge-lie-biao)
- [新购动态代理](https://help.onesproxy.com/docs/xin-gou-dong-tai-lei-xing-dai-li)
- [动态代理详情](https://help.onesproxy.com/docs/huo-qu-dong-tai-lei-xing-dai-li-xiang-xi-xin-xi)
- [动态可用地区](https://help.onesproxy.com/docs/huo-qu-dong-tai-zhu-zhai-dai-li-ke-yong-di-qu)
- [生成动态连接](https://help.onesproxy.com/docs/sheng-cheng-dong-tai-lei-xing-dai-li-xin-xi)

生产 API Base URL：`https://thirdapi.onesproxy.com`

## 已配置操作

| 操作 | API / 用途 | 最终输出 |
|---|---|---|
| `discover` | POST `/v1/openApi/openApiDynamicGetVersionPrice`，查询动态套餐 | `data` 中的稀疏规格目录 |
| `area_list` | POST `/v1/openApi/openApiDynamicGetResidentialAreaList` | 地区记录集合 |
| `balance` | GET `/v1/openApi/user/balance` | 账户余额记录 |
| `account_get` / `resource_get` | POST `/v1/openApi/openApiDynamicGetIPDetailInfo` | 单个代理资源记录 |
| `subaccount_list` / `subaccount_detail` / `subaccount_simple_list` | 子账户列表、详情和简要列表 | 子账户记录集合 |
| `generate` | POST `/v1/openApi/openApiDynamicGenerateProxyRule` | 连接信息记录 |
| `purchase` | POST `/v1/openApi/openApiDynamicPurchaseNewIp` | 订单、受理状态、数量、套餐、金额和余额 |

`discover` 的规格维度由 YAML 声明，包括代理模式、代理格式、流量和使用时长。使用时长统一采用字段注册表中的 `duration`，最终值为 ISO 8601 Duration（例如 `P30D`）；每条真实报价对应一条稀疏数据行，不生成笛卡尔积。采购输出保留官方响应中的订单编号、代理类型、购买数量、流量、使用时长、金额和账户余额。状态 `accepted` 表示供应商已受理，不代表代理已交付。

## 履约边界

当前没有配置可可靠返回动态住宅全部已购资源的列表接口。详情接口按代理 ID 查询，不能代替账户资源列表。因此不得将动态住宅商品线路自动启用销售；只有补齐可验证的资源列表与交付查询后，才能开放自动履约。

## 认证

使用 `Userid` 与 `Token` 请求头。凭证保存在本地 `config/credentials.yaml`，不得提交真实凭证到仓库。
