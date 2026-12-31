# OnesProxy 静态住宅

本供应商的所有工作流最终输出均使用统一数据契约：根节点为 `data`，定义见 [统一输出契约示例](../../../contracts/data.yaml)，规则见[契约规范](../../../docs/reference/OUTPUT_CONTRACT.md)。各操作的最终结构由 YAML `output` 声明；目录发现通过 composed workflow 生成稀疏规格目录。

## 官方来源

- [API 通用规范](https://help.onesproxy.com/docs/onesAPI-jie-kou-wen-dang-gui-fan)
- [静态套餐价格](https://help.onesproxy.com/docs/huo-qu-jing-tai-dai-li-tao-can-dan-jia-biao)
- [新购静态代理](https://help.onesproxy.com/docs/xin-gou-jing-tai-lei-xing-dai-li)
- [续费静态代理](https://help.onesproxy.com/docs/xu-fei-jing-tai-lei-xing-dai-li)
- [批量续费](https://help.onesproxy.com/docs/pi-liang-xu-fei-jing-tai-lei-xing-dai-li)
- [静态代理列表与业务标签](https://help.onesproxy.com/docs/huo-qu-jing-tai-lei-xing-label-lie-biao-ye-wu-biao-qian-ID-xin-xi)
- [静态代理详情](https://help.onesproxy.com/docs/huo-qu-jing-tai-lei-xing-dai-li-xiang-xi-xin-xi)
- [静态代理自动续费开关](https://help.onesproxy.com/docs/jing-tai-lei-xing-dai-li-zi-dong-xu-fei-shi-fou-kai-qi)

生产 API Base URL：`https://thirdapi.onesproxy.com`

## 已配置操作

| 操作 | 用途 |
|---|---|
| `discover` | 遍历两种代理格式、四种期限和两种 UDP 状态，汇总真实地区报价 |
| `bandwidth_list` | 带宽标签目录 |
| `label_list` | 业务标签目录 |
| `balance` | 账户余额 |
| `purchase` | 购买静态 IP |
| `renew` / `renew_batch` | 单个或批量续费 |
| `list` | 按代理 ID、订单等参数查询资源 |
| `auto_renew_toggle` | 批量开启或关闭静态代理自动续费 |
| `resource_get` | 查询单个静态 IP |

所有操作均返回 `data` 根节点。自动续费设置通过官方 `openApiStaticToggleAutoRenewal` 接口批量操作，`auto_extend=1` 开启、`-1` 关闭。采购与续费结果保留订单号、数量、使用时长、金额和余额；批量续费另外保留总数、成功数、失败数及逐项结果。列表结果保留 `_meta.order_filter_applied` 查询元数据，供调用方判断订单过滤是否由供应商执行。

## 目录与地区代码

`discover` 使用 `for_each_matrix` 展开 2 种代理格式 × 4 种期限 × 2 种 UDP 状态，最多 16 次官方价格请求。规格维度为地区、代理模式、代理格式、使用时长、带宽和 UDP 状态；使用时长统一使用注册字段 `duration`，值为 ISO 8601 Duration（例如 `P30D`）；只输出 API 实际返回的组合，不生成笛卡尔积。

地区代码保留供应商原始值。供应商地区标识可能是国家代码，也可能是城市或自定义代码（例如 `newyork`、`losangeles`），不能一律当作 ISO 国家代码。中文名称通过 composed workflow 中的 `$lookup` 映射，只作为展示名称，不替换原始代码。可参考 [OnesProxy 官方地区代码表](https://docs.google.com/spreadsheets/d/1J7mVVOUiHMhRsPvAjS2FgI9UshobsQjqsO7HyC5LQXw/edit?gid=0)；实时可售组合仍以价格 API 响应为准。

## 价格语义与履约边界

- `per_proxy_price` 是单 IP 价格；官方说明启用 UDP 时该价格已包含 UDP 费用，不得重复加价。
- 价格接口支持 30、90、180、360 天；UDP 状态通过 `udp_status=0/1` 分别查询。
- 新购请求使用 `buy_data: [{country_code, count}]`，其中 `country_code` 应使用 discover 返回的原始地区标识。
- 官方新购/续费接口返回订单号和订单金额；订单受理不等于资源已成功交付。实际交付需通过资源列表与详情接口确认。

认证使用 `Userid` 和 `Token` 请求头。真实下单、续费和资源过滤关联尚需在测试账户中验证；静态配置验证不等于真实账户端到端验证。
