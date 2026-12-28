# OnesProxy 静态住宅 API 接入说明

本目录的目录发现输出遵循 [住宅 IP 统一输出契约](../../../docs/catalog-templates/residential-ip.md)。

## 官方来源

- API 通用规范：https://help.onesproxy.com/docs/onesAPI-jie-kou-wen-dang-gui-fan
- 静态套餐价格：https://help.onesproxy.com/docs/huo-qu-jing-tai-dai-li-tao-can-dan-jia-biao
- 新购静态代理：https://help.onesproxy.com/docs/xin-gou-jing-tai-lei-xing-dai-li
- 静态代理列表：https://help.onesproxy.com/docs/huo-qu-jing-tai-lei-xing-label-lie-biao-ye-wu-biao-qian-ID-xin-xi
- 静态代理详情：https://help.onesproxy.com/docs/huo-qu-jing-tai-lei-xing-dai-li-xiang-xi-xin-xi
- 批量续费：https://help.onesproxy.com/docs/pi-liang-xu-fei-jing-tai-lei-xing-dai-li

生产 API Base URL：`https://thirdapi.onesproxy.com`

## 认证

所有 API 请求使用 `Userid` 与 `Token` 请求头。配置字段名大小写必须保持为 `Userid` 和 `Token`。UST 的 headers 认证字段允许分次保存，未提交的字段保留原值。

## 已配置工作流

| UST operation | 官方 API | 用途 |
|---|---|---|
| discover | 组合工作流：通过 `for_each_matrix` 声明维度，自动调用最多 16 次 POST `/v1/openApi/openApiStaticGetVersionPrice`（2 种代理格式 × 4 种期限 × 2 种 UDP 状态） | 遍历 2 种代理格式 × 4 种期限，汇总地区报价并按住宅 IP 统一契约输出 `catalog → data` 稀疏索引结构 |
| bandwidth_list | POST `/v1/openApi/openApiStaticGetBandwidths` | 带宽标签目录 |
| label_list | POST `/v1/openApi/openApiStaticGetLabels` | 业务标签目录 |
| balance | GET `/v1/openApi/user/balance` | 查询账户余额 |
| purchase | POST `/v1/openApi/openApiStaticPurchaseNewIp` | 购买静态 IP |
| renew | POST `/v1/openApi/openApiStaticRenewalIp` | 单个静态 IP 续费 |
| list | POST `/v1/openApi/openApiStaticGetList` | 按代理 ID、订单或分页查询资源 |
| resource_get | POST `/v1/openApi/openApiStaticGetIPDetailInfo` | 查询单个静态 IP |
| renew_batch | POST `/v1/openApi/openApiStaticRenewalIpBatch` | 批量续费 |

## 请求次数与配置说明

官方价格目录接口要求 `proxy_type`、`proxy_format` 和 `days`，一次响应只返回当前请求条件下的地区及价格；`udp_status` 可选，不传默认关闭。因此完整覆盖两种代理格式、四种期限和两种 UDP 状态仍需最多 16 次价格请求。UST 的 `for_each_matrix` 只负责自动展开维度，避免手写 16 组参数，不会虚构跨条件价格，也不会把供应商 API 必需的请求压缩成一次。

总控保存的是符合住宅 IP 统一契约的 `catalog` 目录快照；重复的原始响应不再另存一份。后续导入使用快照中的供应商采购成本，平台销售价格由管理员独立设置。

## 重要字段语义

- discover 的 `data.results[].country_code` 在静态住宅价格接口中实际是供应商地区标识，例如 `newyork`、`losangeles`，并非 ISO 3166-1 alpha-2 国家代码。UST 将其保留为 `region_code`，不能写入 `country_code`；完整组合工作流将地区代码作为稀疏索引维度，即使该地区当前只有一个值也保留在维度定义中。地区代码始终保留供应商原始值；中文名称只通过 field_definitions 的 options.label 展示，不另建 region_name 维度或重复字段。
- 因此，转换为总控 SKU 时必须保留 region_code；如果没有独立 ISO 国家代码，countryCode 保持待补充，SKU 不得自动启用。
- `per_proxy_price` 是单 IP 价格，官方说明在启用 UDP 时该价格已包含 UDP 费用；不要再次叠加 UDP 价格。
- 价格接口支持 30、90、180、360 天；带宽和业务标签是可选筛选条件；UDP 默认关闭，可通过 `udp_status=0/1` 分别查询关闭/开启状态。开启 UDP 时 `per_proxy_price` 已包含 UDP 费用，不得重复加价。
- `discover` 通过 UST 组合工作流自动执行两种代理格式、四种期限与两种 UDP 状态的 16 种组合，所有组合的原始 `offers` 仅在组合工作流内部平铺收集，最终按住宅 IP 统一契约编码为 `catalog.data` 中的真实稀疏组合；每条 offer 都保留代理格式、期限、带宽、UDP 状态和地区等真实维度，并使用“地区:代理格式:天数:带宽:UDP状态”确定唯一组合坐标及稳定记录 ID，避免不同期限或格式的同一地区互相覆盖。
- 新购请求使用 `buy_data: [{country_code, count}]`，其中 country_code 使用供应商 discover 返回的地区标识；`auto_extend` 为 1 或 -1。
- list 响应中的资源字段包括 proxy_id、host、port、username、password、protocols、proxy_status、country_code 和 expired_at_unix。

## 静态地区代码与中文标签

- 地区代码与中文标签依据 [OnesProxy 官方静态代理国家代码表](https://docs.google.com/spreadsheets/d/1J7mVVOUiHMhRsPvAjS2FgI9UshobsQjqsO7HyC5LQXw/edit?gid=0) 配置在单次 discover 工作流的 `field_metadata.options` 和组合工作流的 `output_encoding.field_definitions.region_code.options` 中。
- 表格包含国家代码、城市/地区代码及供应商自定义优享代码；住宅 IP 稀疏输出中保留 API 返回的原始 `region_code` 作为维度值，只补充中文展示标签，不将城市代码伪装成 ISO 国家代码；总控导入后如需映射到 SKU，也必须保留该原始代码。
- 官方表格注明地区可能新增、下架或变更，且以 `openApiStaticGetVersionPrice` 实时返回为准。映射表用于标签展示，不代表该地区当前一定可购买；官方表格中标记下架的 `milan` 也仅保留历史识别标签。
- `frankfurt` 在官方表格中出现重复记录，标签按“德国·法兰克福”合并表达，避免同一代码产生冲突标签。

## 尚需真实账户验证的关联字段

官方新购示例返回 `data.results.order_no`（示例前缀 TO），静态列表示例返回 `data.results[].order_id`（示例前缀 OD），文档对列表查询参数的描述又称其为购买/续费返回的订单编号。UST list 工作流按官方描述把 purchase 的 order_no 作为 list 的 order_id 查询参数，并在每条标准资源上附加 `_meta.order_filter_applied=true`，声明订单过滤已由供应商 API 执行；Master 只信任该明确标记，不会对其他供应商放宽本地订单过滤。仍必须用测试账户验证该参数确实只返回对应订单资源。未完成真实账户验证前，不应声称真实下单到资源交付已完成。

## 安全边界

配置和静态校验不等于真实账户验证。不得用真实余额进行未经授权的购买或续费测试。总控只有在 UST 同时声明 purchase 与 list 工作流时才允许提交静态住宅采购；缺少 list 时必须在写操作前阻止，避免扣款后无法确认和交付资源。
