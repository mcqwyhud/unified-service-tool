# 阿里云域名

本供应商工作流最终输出使用统一数据契约：根节点为 `data`，定义见 [contracts/data.yaml](../../../contracts/data.yaml)。当前仅配置域名注册任务提交，不具备完整域名目录发现能力。

## 官方文档

- [SaveSingleTaskForCreatingOrderActivate](https://www.alibabacloud.com/help/zh/dws/developer-reference/api-savesingletaskforcreatingorderactivate)
- [域名服务 API 操作列表](https://www.alibabacloud.com/help/en/dws/developer-reference/list-of-operations-by-function)

## 已配置操作

- `purchase`：调用 `SaveSingleTaskForCreatingOrderActivate` 提交单个域名注册任务，输出 TaskNo 及受理状态。

未配置发现、资源查询、续费或释放工作流；没有对应工作流文件即表示当前不支持这些操作。

## 购买参数

| 参数 | 必填 | 说明 |
|---|---|---|
| `domain_name` | 是 | 要注册的域名 |
| `registrant_profile_id` | 是 | 已完成实名认证的域名信息模板 ID |
| `subscription_duration` | 否 | 注册年限，阿里云默认 1 年，最多 10 年 |
| `enable_domain_proxy` | 否 | 是否启用域名隐私保护 |
| `permit_premium_activation` | 否 | 是否允许注册白金词 |

阿里云要求使用已实名认证的域名信息模板关联持有者信息。当前配置将 `registrant_profile_id` 设为必填，不使用直接传入持有人信息的旧方式。

## 异步任务语义

注册接口返回 `TaskNo`，表示注册任务编号，不代表域名已经注册成功。阿里云要求通过 `QueryTaskDetailList` 等任务查询接口确认最终结果。本目录尚未配置任务查询工作流，因此购买结果必须理解为“任务已受理”，不能当作域名已成功注册。

## 凭证

在本地 `config/credentials.yaml` 中配置 `aliyun-domain.main.access_key_id` 和 `access_key_secret`。建议使用权限最小化的 RAM 用户。域名注册可能产生实际费用；静态配置校验不会调用真实购买 API。
