# OnesProxy 动态住宅 API 接入说明

本目录的目录发现输出遵循 [住宅 IP 统一输出契约](../../../docs/catalog-templates/residential-ip.md)。

## 官方来源

- API 通用规范：https://help.onesproxy.com/docs/onesAPI-jie-kou-wen-dang-gui-fan
- 动态套餐价格：https://help.onesproxy.com/docs/huo-qu-dong-tai-lei-xing-dai-li-liu-liang-tao-can-jia-ge-lie-biao
- 动态代理详情：https://help.onesproxy.com/docs/huo-qu-dong-tai-lei-xing-dai-li-xiang-xi-xin-xi
- 动态可用地区：https://help.onesproxy.com/docs/huo-qu-dong-tai-zhu-zhai-dai-li-ke-yong-di-qu
- 生成动态连接：https://help.onesproxy.com/docs/sheng-cheng-dong-tai-lei-xing-dai-li-xin-xi

生产 API Base URL：`https://thirdapi.onesproxy.com`

## 已配置工作流

- `discover`：POST `/v1/openApi/openApiDynamicGetVersionPrice`，读取动态住宅流量套餐价格；`gigabyte` 是数字筛选值。UST 最终按住宅 IP 统一契约输出 `catalog → data` 稀疏索引；套餐流量、期限、采购报价和装机费按真实组合编码。
- `area_list`：POST `/v1/openApi/openApiDynamicGetResidentialAreaList`，按国家/州读取可用城市。每个城市使用 city_code 作为目录项 ID，避免同一国家多城市时 ID 重复。
- `balance`：GET `/v1/openApi/user/balance`，查询账户余额。
- `account_get` / `resource_get`：POST `/v1/openApi/openApiDynamicGetIPDetailInfo`，按代理 ID 查询资源详情。
- `subaccount_list` / `subaccount_detail` / `subaccount_simple_list`：查询动态住宅子账户列表、详情和简要列表。
- `generate`：POST `/v1/openApi/openApiDynamicGenerateProxyRule`，按代理 ID、粘性/轮转模式、协议、连接格式和地区生成连接字符串。
- `purchase`：POST `/v1/openApi/openApiDynamicPurchaseNewIp`，当前按官方字段保留独立购买工作流。

## 履约限制

动态住宅目前没有满足总控标准履约契约的完整资源列表工作流。虽然官方提供单产品详情和连接生成接口，但当前配置没有可靠的账户资源集合查询能力；因此动态住宅商品线路保持禁用，不得将单个详情接口误当成资源列表，也不得启用自动销售。

## 认证

请求头使用 `Userid` 与 `Token`。UST 的 headers 认证字段支持分次保存；未提交字段保留原值。
